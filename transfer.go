package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type transferPath struct {
	Host string `json:"host"`
	Path string `json:"path"`
}
type uploadInput struct {
	transferPath
	Data   string `json:"data"`
	Append bool   `json:"append,omitempty"`
}
type uploadResult struct {
	Written int `json:"written"`
}
type downloadInput struct {
	transferPath
	Offset int64 `json:"offset,omitempty"`
}
type downloadResult struct {
	Data       string `json:"data"`
	NextOffset int64  `json:"next_offset"`
	More       bool   `json:"more"`
}

func init() { registerRuntime = append(registerRuntime, registerTransfers) }
func registerTransfers(s *mcp.Server, r *clientRuntime) {
	mcp.AddTool(s, &mcp.Tool{Name: "upload", Description: "Write a base64 chunk to a remote path on a public host. Overwrites by default. Set append=true for subsequent chunks."}, r.upload)
	mcp.AddTool(s, &mcp.Tool{Name: "download", Description: "Read a base64 chunk from a remote path on a public host. Pass next_offset as the byte offset while more is true."}, r.download)
}

func (r *clientRuntime) upload(ctx context.Context, _ *mcp.CallToolRequest, in uploadInput) (*mcp.CallToolResult, uploadResult, error) {
	data, err := base64.StdEncoding.DecodeString(in.Data)
	if err != nil {
		return nil, uploadResult{}, errors.New("invalid base64 chunk")
	}
	command := "cat > "
	if in.Append {
		command = "cat >> "
	}
	_, err = r.transfer(ctx, in.transferPath, command, data, 0)
	if err != nil {
		return nil, uploadResult{}, err
	}
	return nil, uploadResult{len(data)}, nil
}

func (r *clientRuntime) download(ctx context.Context, _ *mcp.CallToolRequest, in downloadInput) (*mcp.CallToolResult, downloadResult, error) {
	// Leave room for base64 expansion and read one extra byte to detect EOF.
	size := r.limits.ResponseBytes / 4 * 3
	if size == 0 || in.Offset < 0 {
		return nil, downloadResult{}, errors.New("need a nonnegative offset and response-bytes >= 4")
	}
	command := fmt.Sprintf("dd bs=1 skip=%d count=%d < ", in.Offset, size+1)
	data, err := r.transfer(ctx, in.transferPath, command, nil, size+1)
	if err != nil {
		return nil, downloadResult{}, err
	}
	chunk := data[:min(size, len(data))]
	return nil, downloadResult{base64.StdEncoding.EncodeToString(chunk), in.Offset + int64(len(chunk)), len(data) > size}, nil
}

type transferBuffer struct {
	buf   bytes.Buffer
	limit int
}

func (w *transferBuffer) Write(p []byte) (int, error) {
	if len(p) > w.limit-w.buf.Len() {
		return 0, connectionFailure
	}
	return w.buf.Write(p)
}

func (r *clientRuntime) transfer(parent context.Context, target transferPath, command string, data []byte, limit int) ([]byte, error) {
	if target.Path == "" || strings.ContainsRune(target.Path, 0) {
		return nil, errors.New("invalid remote path")
	}
	ctx, cancel := context.WithTimeout(parent, r.limits.SyncTimeout)
	defer cancel()
	conn, err := r.connect(ctx, target.Host, command+"'"+strings.ReplaceAll(target.Path, "'", "'\\''")+"'")
	if err != nil {
		return nil, err
	}
	defer conn.close()
	out := transferBuffer{limit: limit}
	conn.cmd.Stdin = bytes.NewReader(data)
	conn.cmd.Stdout = &out
	if conn.cmd.Run() != nil || conn.ctx.Err() != nil || !conn.valid() {
		return nil, errors.New("remote transfer failed or interrupted")
	}
	return out.buf.Bytes(), nil
}
