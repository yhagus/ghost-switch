package main

import (
	"context"
	"database/sql"
	"errors"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"os/exec"
	"sync"
	"time"
)

var registerRuntime []func(*mcp.Server, *clientRuntime)
var recordExecution = func(*sql.DB, string, time.Time, int) {}
var connectionFailure = errors.New("SSH connection failed or interrupted")

type clientRuntime struct {
	shutdown  sync.WaitGroup
	db        *sql.DB
	ctx       context.Context
	limits    limits
	mu        sync.Mutex
	active    int
	startJob  func(execInput) (execResult, error)
	jobStatus func(statusInput) (execResult, error)
}
type connection struct {
	cmd        *exec.Cmd
	ctx        context.Context
	generation int64
	close      func()
	valid      func() bool
}

func (r *clientRuntime) connect(parent context.Context, host, command string) (*connection, error) {
	d, g, e := authorize(r.db, host)
	if e != nil {
		return nil, denied
	}
	r.mu.Lock()
	if r.active >= r.limits.Connections {
		r.mu.Unlock()
		return nil, errors.New("connection limit reached")
	}
	r.active++
	r.mu.Unlock()
	release := func() { r.mu.Lock(); r.active--; r.mu.Unlock() }
	ctx, cancel := context.WithCancel(parent)
	cmd, cleanup, e := sshCommand(ctx, d, r.limits.ConnectTimeout, command)
	if e != nil {
		cancel()
		release()
		return nil, connectionFailure
	}
	stop := context.AfterFunc(r.ctx, cancel)
	valid := func() bool { _, now, e := authorize(r.db, host); return e == nil && now == g }
	go func() {
		tick := time.NewTicker(250 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if !valid() {
					cancel()
					return
				}
			}
		}
	}()
	return &connection{cmd, ctx, g, sync.OnceFunc(func() { stop(); cancel(); cleanup(); release() }), valid}, nil
}
