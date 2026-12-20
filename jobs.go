package main

import (
	"context"
	"crypto/rand"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type backgroundJob struct {
	valid  func() bool
	cancel context.CancelFunc
	output *outputBuffer
	state  string
	code   *int
}

func init() { registerRuntime = append(registerRuntime, registerJobs) }
func registerJobs(server *mcp.Server, r *clientRuntime) {
	var mu sync.Mutex
	jobs := make(map[string]*backgroundJob)
	var finished []string
	lookup := func(id string) *backgroundJob {
		mu.Lock()
		job := jobs[id]
		mu.Unlock()
		if job == nil || !job.valid() {
			return nil
		}
		return job
	}
	r.jobStatus = func(in statusInput) (execResult, error) {
		job := lookup(in.JobID)
		if job == nil {
			return execResult{}, denied
		}
		mu.Lock()
		defer mu.Unlock()
		return execResult{job.output.page(in.Offset, r.limits.ResponseBytes), in.JobID, job.state, job.code}, nil
	}
	r.startJob = func(in execInput) (execResult, error) {
		ctx, cancel := context.WithTimeout(r.ctx, r.limits.JobTimeout)
		c, err := r.connect(ctx, in.Host, remoteCommand(in.Command))
		if err != nil {
			cancel()
			return execResult{}, err
		}
		id := rand.Text()
		out := &commandOutput{buffer: newBuffer(r.limits.BufferBytes)}
		c.cmd.Stdout = out
		job := &backgroundJob{valid: c.valid, cancel: cancel, output: out.buffer, state: "running"}
		mu.Lock()
		jobs[id] = job
		mu.Unlock()
		started := time.Now()
		r.shutdown.Add(1)
		go func() {
			defer r.shutdown.Done()
			runErr := c.cmd.Run()
			code, statusErr := out.status()
			state := "completed"
			if runErr != nil || statusErr != nil || c.ctx.Err() != nil || !c.valid() {
				code = -1
				state = "failed"
				if ctx.Err() == context.DeadlineExceeded {
					state = "timed_out"
				} else if ctx.Err() == context.Canceled {
					state = "cancelled"
				}
				if runErr != nil {
					out.buffer.Write(out.trailer)
				}
			}
			c.close()
			cancel()
			recordExecution(r.db, in.Host, started, code)
			mu.Lock()
			defer mu.Unlock()
			job.state = state
			if code >= 0 {
				job.code = &code
			}
			finished = append(finished, id)
			if len(finished) > 32 {
				delete(jobs, finished[0])
				finished = finished[1:]
			}
		}()
		return execResult{JobID: id, State: "running"}, nil
	}
	type cancelInput struct {
		JobID string `json:"job_id"`
	}
	mcp.AddTool(server, &mcp.Tool{Name: "job_cancel", Description: "Request cancellation of an owned job. Check job_status for the final state."}, func(_ context.Context, _ *mcp.CallToolRequest, in cancelInput) (*mcp.CallToolResult, cancelInput, error) {
		job := lookup(in.JobID)
		if job == nil {
			return nil, cancelInput{}, denied
		}
		job.cancel()
		return nil, in, nil
	})
}
