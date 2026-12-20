package remote

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

type transferPath struct {
	Host string `json:"host"`
	Path string `json:"path"`
}

type UploadInput struct {
	transferPath
	Data   string `json:"data"`
	Append bool   `json:"append,omitempty"`
}

type UploadResult struct {
	Written int `json:"written"`
}

type DownloadInput struct {
	transferPath
	Offset int64 `json:"offset,omitempty"`
}

type DownloadResult struct {
	Data       string `json:"data"`
	NextOffset int64  `json:"next_offset"`
	More       bool   `json:"more"`
}

func (r *Client) Upload(ctx context.Context, in UploadInput) (UploadResult, error) {
	data, err := base64.StdEncoding.DecodeString(in.Data)
	if err != nil {
		return UploadResult{}, errors.New("invalid base64 chunk")
	}
	command := "cat > "
	if in.Append {
		command = "cat >> "
	}
	_, err = r.transfer(ctx, in.transferPath, command, data, 0)
	if err != nil {
		return UploadResult{}, err
	}
	return UploadResult{len(data)}, nil
}

func (r *Client) Download(ctx context.Context, in DownloadInput) (DownloadResult, error) {
	// Leave room for base64 expansion and read one extra byte to detect EOF.
	size := r.limits.ResponseBytes / 4 * 3
	if size == 0 || in.Offset < 0 {
		return DownloadResult{}, errors.New("need a nonnegative offset and response-bytes >= 4")
	}
	command := fmt.Sprintf("dd bs=1 skip=%d count=%d < ", in.Offset, size+1)
	data, err := r.transfer(ctx, in.transferPath, command, nil, size+1)
	if err != nil {
		return DownloadResult{}, err
	}
	chunk := data[:min(size, len(data))]
	return DownloadResult{base64.StdEncoding.EncodeToString(chunk), in.Offset + int64(len(chunk)), len(data) > size}, nil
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

func (r *Client) transfer(parent context.Context, target transferPath, command string, data []byte, limit int) ([]byte, error) {
	if target.Path == "" || strings.ContainsRune(target.Path, 0) {
		return nil, errors.New("invalid remote path")
	}
	ctx, cancel := context.WithTimeout(parent, r.limits.SyncTimeout)
	defer cancel()
	conn, err := r.connect(ctx, target.Host, command+"'"+strings.ReplaceAll(target.Path, "'", "'\\''")+"'")
	if err != nil {
		return nil, err
	}

	out := transferBuffer{limit: limit}
	conn.cmd.Stdin = bytes.NewReader(data)
	conn.cmd.Stdout = &out
	if conn.run() != nil {
		return nil, errors.New("remote transfer failed or interrupted")
	}
	return out.buf.Bytes(), nil
}
