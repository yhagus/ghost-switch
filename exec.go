package main

import (
	"context"
	"crypto/rand"
	"errors"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type execInput struct {
	Host    string `json:"host"`
	Command string `json:"command"`
	Async   bool   `json:"async,omitempty"`
}
type statusInput struct {
	JobID  string `json:"job_id"`
	Offset int64  `json:"offset,omitempty"`
}
type execResult struct {
	outputPage
	JobID    string `json:"job_id,omitempty"`
	State    string `json:"state"`
	ExitCode *int   `json:"exit_code,omitempty"`
}

// A per-command marker distinguishes remote exit 255 from SSH failure.
// Local SSH diagnostics never enter the remote output stream.
type commandOutput struct {
	buffer  *outputBuffer
	marker  string
	trailer []byte
}

func (r *clientRuntime) prepareCommand(ctx context.Context, in execInput) (*connection, *commandOutput, error) {
	out := &commandOutput{buffer: newBuffer(r.limits.BufferBytes), marker: ":" + rand.Text() + ":"}
	command := "sh -c '" + strings.ReplaceAll(in.Command, "'", "'\\''") + "' 2>&1; printf '" + out.marker + "%03d' \"$?\""
	c, err := r.connect(ctx, in.Host, command)
	if err != nil {
		return nil, nil, err
	}
	c.cmd.Stdout = out
	return c, out, nil
}

func (w *commandOutput) Write(p []byte) (int, error) {
	all := append(w.trailer, p...)
	// Hold only a suffix that could still become the status trailer.
	end := max(0, len(all)-len(w.marker)-3)
	for end < len(all) {
		n := min(len(all)-end, len(w.marker))
		if string(all[end:end+n]) == w.marker[:n] {
			break
		}
		end++
	}
	w.buffer.Write(all[:end])
	w.trailer = append(w.trailer[:0], all[end:]...)
	return len(p), nil
}

func (r *clientRuntime) runCommand(ctx context.Context, c *connection, out *commandOutput) (int, string) {
	started := time.Now()
	defer c.close()
	runErr := c.cmd.Run()
	code := -1
	if len(out.trailer) == len(out.marker)+3 {
		if v, err := strconv.Atoi(string(out.trailer[len(out.marker):])); err == nil && v >= 0 && v <= 255 {
			code = v
		}
	}
	if code < 0 {
		out.buffer.Write(out.trailer)
	}
	state := "completed"
	if runErr != nil || code < 0 || c.ctx.Err() != nil || !c.valid() {
		code, state = -1, "failed"
		switch ctx.Err() {
		case context.DeadlineExceeded:
			state = "timed_out"
		case context.Canceled:
			state = "cancelled"
		}
	}
	recordExecution(r.db, c.alias, started, code)
	return code, state
}

type completed struct {
	valid  func() bool
	output *outputBuffer
	code   int
}

func init() { registerRuntime = append(registerRuntime, registerExec) }
func registerExec(server *mcp.Server, r *clientRuntime) {
	var mu sync.Mutex
	results := make(map[string]completed)
	var order []string
	mcp.AddTool(server, &mcp.Tool{Name: "exec", Description: "Execute a remote command on a public host. Read remaining output with job_status using job_id and next_offset."}, func(ctx context.Context, _ *mcp.CallToolRequest, in execInput) (*mcp.CallToolResult, execResult, error) {
		var result execResult
		if in.Command == "" || strings.ContainsRune(in.Command, 0) {
			return nil, result, errors.New("invalid command")
		}
		if in.Async {
			if r.startJob == nil {
				return nil, result, errors.New("async unavailable")
			}
			job, e := r.startJob(in)
			return nil, job, e
		}
		ctx, cancel := context.WithTimeout(ctx, r.limits.SyncTimeout)
		defer cancel()
		c, out, e := r.prepareCommand(ctx, in)
		if e != nil {
			return nil, result, e
		}
		code, state := r.runCommand(ctx, c, out)
		if state == "timed_out" {
			return nil, result, errors.New("command timed out")
		}
		if state != "completed" {
			return nil, result, connectionFailure
		}
		result = execResult{outputPage: out.buffer.page(0, r.limits.ResponseBytes, true), State: "completed", ExitCode: &code}
		if result.More {
			result.JobID = rand.Text()
			mu.Lock()
			if len(order) >= 32 {
				delete(results, order[0])
				order = order[1:]
			}
			order = append(order, result.JobID)
			results[result.JobID] = completed{c.valid, out.buffer, code}
			mu.Unlock()
		}
		return nil, result, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "job_status", Description: "Read job state and output from a byte offset."}, func(_ context.Context, _ *mcp.CallToolRequest, in statusInput) (*mcp.CallToolResult, execResult, error) {
		mu.Lock()
		job, ok := results[in.JobID]
		mu.Unlock()
		if in.Offset < 0 {
			return nil, execResult{}, errors.New("invalid offset")
		}
		if !ok && r.jobStatus != nil {
			res, e := r.jobStatus(in)
			return nil, res, e
		}
		if !ok || !job.valid() {
			return nil, execResult{}, denied
		}
		return nil, execResult{job.output.page(in.Offset, r.limits.ResponseBytes, true), in.JobID, "completed", &job.code}, nil
	})
}
