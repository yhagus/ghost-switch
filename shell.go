package main

import (
	"context"
	"crypto/rand"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"io"
	"sync"
	"time"
)

type shellID struct {
	SessionID string `json:"session_id"`
}
type shellWrite struct {
	shellID
	Input string `json:"input"`
}
type shellRead struct {
	shellID
	Offset int64 `json:"offset,omitempty"`
}
type shellOpen struct {
	Host string `json:"host"`
}
type shellSession struct {
	conn   *connection
	input  io.WriteCloser
	output *outputBuffer
	cancel context.CancelFunc
	done   chan struct{}
	idle   *time.Timer
}

func init() { registerRuntime = append(registerRuntime, registerShell) }
func registerShell(server *mcp.Server, r *clientRuntime) {
	var mu sync.Mutex
	sessions := map[string]*shellSession{}
	get := func(id shellID) (*shellSession, error) {
		mu.Lock()
		defer mu.Unlock()
		s := sessions[id.SessionID]
		if s == nil || s.conn.ctx.Err() != nil || !s.conn.valid() || !s.idle.Reset(r.limits.ShellTimeout) {
			return nil, denied
		}
		return s, nil
	}
	mcp.AddTool(server, &mcp.Tool{Name: "shell_open", Description: "Start an interactive terminal on a public host."}, func(ctx context.Context, _ *mcp.CallToolRequest, in shellOpen) (*mcp.CallToolResult, shellID, error) {
		parent, cancel := context.WithCancel(r.ctx)
		c, e := r.connect(parent, in.Host, "printf '.'; exec \"${SHELL:-/bin/sh}\" -i")
		if e != nil {
			cancel()
			return nil, shellID{}, e
		}
		c.cmd.Args = append([]string{c.cmd.Args[0], "-tt", "-e", "none"}, c.cmd.Args[1:]...)
		input, e := c.cmd.StdinPipe()
		out := newBuffer(r.limits.BufferBytes)
		ready := make(chan struct{})
		c.cmd.Stdout = &shellStream{ready, out}
		if e != nil || c.cmd.Start() != nil {
			cancel()
			c.close()
			return nil, shellID{}, connectionFailure
		}
		id := shellID{rand.Text()}
		s := &shellSession{c, input, out, cancel, make(chan struct{}), time.AfterFunc(r.limits.ShellTimeout, cancel)}
		mu.Lock()
		sessions[id.SessionID] = s
		mu.Unlock()
		r.shutdown.Add(1)
		go func() {
			defer r.shutdown.Done()
			c.cmd.Wait()
			cancel()
			mu.Lock()
			delete(sessions, id.SessionID)
			s.idle.Stop()
			mu.Unlock()
			c.close()
			close(s.done)
		}()
		select {
		case <-ready:
			if c.valid() {
				return nil, id, nil
			}
		case <-ctx.Done():
		case <-c.ctx.Done():
		}
		cancel()
		return nil, shellID{}, connectionFailure
	})
	mcp.AddTool(server, &mcp.Tool{Name: "shell_write", Description: "Send terminal input verbatim. Include newline to submit a command."}, func(ctx context.Context, _ *mcp.CallToolRequest, in shellWrite) (*mcp.CallToolResult, struct{}, error) {
		s, e := get(in.shellID)
		if e == nil {
			stop := context.AfterFunc(ctx, s.cancel)
			defer stop()
			if _, err := io.WriteString(s.input, in.Input); err != nil {
				e = connectionFailure
			}
		}
		return nil, struct{}{}, e
	})
	mcp.AddTool(server, &mcp.Tool{Name: "shell_read", Description: "Read terminal output from a byte offset. Pass next_offset to continue."}, func(_ context.Context, _ *mcp.CallToolRequest, in shellRead) (*mcp.CallToolResult, outputPage, error) {
		s, e := get(in.shellID)
		if e != nil || in.Offset < 0 {
			return nil, outputPage{}, denied
		}
		return nil, s.output.page(in.Offset, r.limits.ResponseBytes, false), nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "shell_close", Description: "Disconnect an interactive terminal."}, func(_ context.Context, _ *mcp.CallToolRequest, id shellID) (*mcp.CallToolResult, struct{}, error) {
		s, e := get(id)
		if e == nil {
			s.cancel()
			<-s.done
		}
		return nil, struct{}{}, e
	})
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
