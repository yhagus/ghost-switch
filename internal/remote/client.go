// Package remote owns the connections, commands and shells of one MCP client.
package remote

import (
	"context"
	"database/sql"
	"errors"
	"os/exec"
	"sync"

	"github.com/yhagus/ghost-switch/internal/access"
	"github.com/yhagus/ghost-switch/internal/ssh"
	"github.com/yhagus/ghost-switch/internal/store"
)

var connectionFailure = errors.New("SSH connection failed or interrupted")

type Client struct {
	db       *sql.DB
	grants   *access.Grants
	ctx      context.Context
	cancel   context.CancelFunc
	shutdown sync.WaitGroup
	slots    chan struct{}
	limits   store.Limits
	jobs     jobRegistry
	shells   shellRegistry
}

func New(parent context.Context, db *sql.DB, grants *access.Grants, limits store.Limits) *Client {
	ctx, cancel := context.WithCancel(parent)
	return &Client{
		ctx:    ctx,
		cancel: cancel,
		db:     db,
		grants: grants,
		limits: limits,
		slots:  make(chan struct{}, limits.Connections),
		jobs:   jobRegistry{byID: make(map[string]*job)},
		shells: shellRegistry{byID: make(map[string]*shellSession)},
	}
}

func (r *Client) Close() {
	r.cancel()
	r.shutdown.Wait()
}

type connection struct {
	alias  string
	cmd    *exec.Cmd
	ctx    context.Context
	permit access.Permit
	close  func()
}

func (r *Client) connect(parent context.Context, host, command string) (*connection, error) {
	d, permit, err := r.grants.Acquire(host)
	if err != nil {
		return nil, access.Denied
	}
	select {
	case r.slots <- struct{}{}:
	default:
		return nil, errors.New("connection limit reached")
	}
	ctx, cancel := context.WithCancel(parent)
	cmd, cleanup, err := ssh.Command(ctx, d, r.limits.ConnectTimeout, command)
	if err != nil {
		cancel()
		<-r.slots
		return nil, connectionFailure
	}
	stop := context.AfterFunc(r.ctx, cancel)
	detach := permit.Watch(cancel)
	return &connection{
		alias:  d.Alias,
		cmd:    cmd,
		ctx:    ctx,
		permit: permit,
		close: func() {
			detach()
			stop()
			cancel()
			cleanup()
			<-r.slots
		},
	}, nil
}

func (c *connection) valid() bool { return c.ctx.Err() == nil && c.permit.Valid() }

func (c *connection) run() error {
	defer c.close()
	if c.cmd.Run() != nil || !c.valid() {
		return connectionFailure
	}
	return nil
}
