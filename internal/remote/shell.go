package remote

import (
	"context"
	"crypto/rand"
	"io"
	"sync"
	"time"

	"github.com/yhagus/ghost-switch/internal/access"
)

type shellSession struct {
	conn   *connection
	input  io.WriteCloser
	output *outputBuffer
	cancel context.CancelFunc
	done   chan struct{}
	idle   *time.Timer
}

type shellRegistry struct {
	mu   sync.Mutex
	byID map[string]*shellSession
}

func (r *Client) session(id string) (*shellSession, error) {
	r.shells.mu.Lock()
	s := r.shells.byID[id]
	r.shells.mu.Unlock()
	if s == nil || !s.conn.valid() {
		return nil, access.Denied
	}
	r.shells.mu.Lock()
	defer r.shells.mu.Unlock()
	if r.shells.byID[id] != s || !s.idle.Reset(r.limits.ShellTimeout) {
		return nil, access.Denied
	}
	return s, nil
}

func (r *Client) OpenShell(ctx context.Context, host string) (string, error) {
	parent, cancel := context.WithCancel(r.ctx)
	c, e := r.connect(parent, host, "printf '.'; exec \"${SHELL:-/bin/sh}\" -i")
	if e != nil {
		cancel()
		return "", e
	}
	c.cmd.Args = append([]string{c.cmd.Args[0], "-tt", "-e", "none"}, c.cmd.Args[1:]...)
	input, e := c.cmd.StdinPipe()
	out := newBuffer(r.limits.BufferBytes)
	ready := make(chan struct{})
	c.cmd.Stdout = &shellStream{ready, out}
	if e != nil || c.cmd.Start() != nil {
		cancel()
		c.close()
		return "", connectionFailure
	}
	id := rand.Text()
	s := &shellSession{
		conn: c, input: input, output: out, cancel: cancel,
		done: make(chan struct{}),
		idle: time.AfterFunc(r.limits.ShellTimeout, cancel),
	}
	r.shells.mu.Lock()
	r.shells.byID[id] = s
	r.shells.mu.Unlock()
	r.shutdown.Add(1)
	go func() {
		defer r.shutdown.Done()
		c.cmd.Wait()
		cancel()
		r.shells.mu.Lock()
		delete(r.shells.byID, id)
		s.idle.Stop()
		r.shells.mu.Unlock()
		c.close()
		close(s.done)
	}()
	select {
	case <-ready:
		if c.valid() {
			return id, nil
		}
	case <-ctx.Done():
	case <-c.ctx.Done():
	}
	cancel()
	return "", connectionFailure
}

func (r *Client) WriteShell(ctx context.Context, id, input string) error {
	s, err := r.session(id)
	if err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, s.cancel)
	defer stop()
	if _, err := io.WriteString(s.input, input); err != nil {
		return connectionFailure
	}
	return nil
}

func (r *Client) ReadShell(id string, offset int64) (Page, error) {
	s, err := r.session(id)
	if err != nil || offset < 0 {
		return Page{}, access.Denied
	}
	return s.output.page(offset, r.limits.ResponseBytes, false), nil
}

func (r *Client) CloseShell(id string) error {
	s, err := r.session(id)
	if err != nil {
		return err
	}
	s.cancel()
	<-s.done
	return nil
}

// Consume the remote readiness byte before exposing terminal output.
type shellStream struct {
	ready chan struct{}
	out   *outputBuffer
}

func (w *shellStream) Write(p []byte) (int, error) {
	n := len(p)
	if w.ready != nil && n > 0 {
		close(w.ready)
		w.ready = nil
		p = p[1:]
	}
	w.out.Write(p)
	return n, nil
}
