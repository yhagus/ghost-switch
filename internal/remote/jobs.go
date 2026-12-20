package remote

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"sync"

	"github.com/yhagus/ghost-switch/internal/access"
)

type job struct {
	permit access.Permit
	cancel context.CancelFunc
	output *outputBuffer
	state  string
	code   *int
}

type jobRegistry struct {
	mu   sync.Mutex
	byID map[string]*job
	// A burst of paginated synchronous results must not evict background jobs.
	syncResults, finished []string
}

func (j *jobRegistry) retain(order *[]string, id string) {
	const capacity = 32
	*order = append(*order, id)
	if len(*order) > capacity {
		delete(j.byID, (*order)[0])
		*order = (*order)[1:]
	}
}

func (j *jobRegistry) lookup(id string) *job {
	j.mu.Lock()
	entry := j.byID[id]
	j.mu.Unlock()
	if entry == nil || !entry.permit.Valid() {
		return nil
	}
	return entry
}

func (r *Client) Run(ctx context.Context, in Command) (Result, error) {
	if in.Command == "" || strings.ContainsRune(in.Command, 0) {
		return Result{}, errors.New("invalid command")
	}
	timeout := r.limits.SyncTimeout
	if in.Async {
		ctx = r.ctx
		timeout = r.limits.JobTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	c, out, err := r.prepareCommand(ctx, in)
	if err != nil {
		cancel()
		return Result{}, err
	}
	entry := &job{permit: c.permit, output: out.buffer, state: "running"}
	if in.Async {
		id := rand.Text()
		entry.cancel = cancel
		r.jobs.mu.Lock()
		r.jobs.byID[id] = entry
		r.jobs.mu.Unlock()
		r.shutdown.Add(1)
		go func() {
			defer r.shutdown.Done()
			defer cancel()
			code, state := r.runCommand(ctx, c, out)
			r.jobs.mu.Lock()
			defer r.jobs.mu.Unlock()
			entry.state = state
			if code >= 0 {
				entry.code = &code
			}
			r.jobs.retain(&r.jobs.finished, id)
		}()
		return Result{JobID: id, State: "running"}, nil
	}
	defer cancel()
	code, state := r.runCommand(ctx, c, out)
	if state == "timed_out" {
		return Result{}, errors.New("command timed out")
	}
	if state != "completed" {
		return Result{}, connectionFailure
	}
	entry.state, entry.code = state, &code
	result := entry.page("", 0, r.limits.ResponseBytes)
	if result.More {
		result.JobID = rand.Text()
		r.jobs.mu.Lock()
		r.jobs.byID[result.JobID] = entry
		r.jobs.retain(&r.jobs.syncResults, result.JobID)
		r.jobs.mu.Unlock()
	}
	return result, nil
}

func (j *job) page(id string, offset int64, limit int) Result {
	return Result{Page: j.output.page(offset, limit, j.state != "running"), JobID: id, State: j.state, ExitCode: j.code}
}

func (r *Client) Status(in StatusInput) (Result, error) {
	if in.Offset < 0 {
		return Result{}, errors.New("invalid offset")
	}
	entry := r.jobs.lookup(in.JobID)
	if entry == nil {
		return Result{}, access.Denied
	}
	r.jobs.mu.Lock()
	defer r.jobs.mu.Unlock()
	return entry.page(in.JobID, in.Offset, r.limits.ResponseBytes), nil
}

func (r *Client) Cancel(id string) error {
	entry := r.jobs.lookup(id)
	if entry == nil || entry.cancel == nil {
		return access.Denied
	}
	entry.cancel()
	return nil
}
