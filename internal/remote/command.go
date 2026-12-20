package remote

import (
	"context"
	"crypto/rand"
	"strconv"
	"strings"
	"time"

	"github.com/yhagus/ghost-switch/internal/store"
)

type Command struct {
	Host    string `json:"host"`
	Command string `json:"command"`
	Async   bool   `json:"async,omitempty"`
}

type StatusInput struct {
	JobID  string `json:"job_id"`
	Offset int64  `json:"offset,omitempty"`
}

type Result struct {
	Page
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

func (r *Client) prepareCommand(ctx context.Context, in Command) (*connection, *commandOutput, error) {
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

func (r *Client) runCommand(ctx context.Context, c *connection, out *commandOutput) (int, string) {
	started := time.Now()
	runErr := c.run()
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
	if runErr != nil || code < 0 {
		code, state = -1, "failed"
		switch ctx.Err() {
		case context.DeadlineExceeded:
			state = "timed_out"
		case context.Canceled:
			state = "cancelled"
		}
	}
	store.RecordExecution(r.db, c.alias, started, code)
	return code, state
}
