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

// Only remote stderr goes into stdout. A three-byte trailer distinguishes
// remote exit 255 from an OpenSSH failure without reading local stderr.
func remoteCommand(command string) string {
	return "sh -c '" + strings.ReplaceAll(command, "'", "'\\''") + "' 2>&1; printf '%03d' \"$?\""
}

type commandOutput struct {
	buffer  *outputBuffer
	trailer []byte
}

func (w *commandOutput) Write(p []byte) (int, error) {
	all := append(w.trailer, p...)
	end := max(0, len(all)-3)
	w.buffer.Write(all[:end])
	w.trailer = append(w.trailer[:0], all[end:]...)
	return len(p), nil
}
func (w *commandOutput) status() (int, error) {
	code, e := strconv.Atoi(string(w.trailer))
	if e != nil || len(w.trailer) != 3 || code < 0 || code > 255 {
		return -1, connectionFailure
	}
	return code, nil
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
		c, e := r.connect(ctx, in.Host, remoteCommand(in.Command))
		if e != nil {
			return nil, result, e
		}
		defer c.close()
		started := time.Now()
		out := &commandOutput{buffer: newBuffer(r.limits.BufferBytes)}
		c.cmd.Stdout = out
		runErr := c.cmd.Run()
		code, e := out.status()
		if runErr != nil || e != nil || c.ctx.Err() != nil || !c.valid() {
			recordExecution(r.db, c.alias, started, -1)
			if ctx.Err() == context.DeadlineExceeded {
				return nil, result, errors.New("command timed out")
			}
			return nil, result, connectionFailure
		}
		recordExecution(r.db, c.alias, started, code)
		result = execResult{outputPage: out.buffer.page(0, r.limits.ResponseBytes), State: "completed", ExitCode: &code}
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
		return nil, execResult{job.output.page(in.Offset, r.limits.ResponseBytes), in.JobID, "completed", &job.code}, nil
	})
}
