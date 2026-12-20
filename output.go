package main

import (
	"sync"
	"unicode/utf8"
)

type outputPage struct {
	Output     string `json:"output"`
	NextOffset int64  `json:"next_offset"`
	Truncated  bool   `json:"truncated"`
	More       bool   `json:"more"`
}
type outputBuffer struct {
	mu       sync.Mutex
	capacity int
	data     []byte
	total    int64
}

func newBuffer(capacity int) *outputBuffer { return &outputBuffer{capacity: capacity} }
func (b *outputBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := len(p)
	if len(b.data) < b.capacity {
		count := min(len(p), b.capacity-len(b.data))
		b.data = append(b.data, p[:count]...)
		p = p[count:]
		b.total += int64(count)
	}
	if len(p) > b.capacity {
		b.total += int64(len(p) - b.capacity)
		p = p[len(p)-b.capacity:]
	}
	if len(p) > 0 {
		pos := int(b.total % int64(b.capacity))
		copied := copy(b.data[pos:], p)
		copy(b.data, p[copied:])
		b.total += int64(len(p))
	}
	return n, nil
}
func (b *outputBuffer) page(offset int64, limit int, final bool) outputPage {
	b.mu.Lock()
	defer b.mu.Unlock()
	first := b.total - int64(len(b.data))
	start := min(max(first, offset), b.total)
	count := min(limit, int(b.total-start))
	data := make([]byte, count)
	pos := int(start % int64(b.capacity))
	copied := copy(data, b.data[pos:])
	copy(data[copied:], b.data)
	more := start+int64(count) < b.total
	if more || !final {
		for i := count - 1; i >= 0 && i >= count-utf8.UTFMax; i-- {
			if utf8.RuneStart(data[i]) {
				if !utf8.FullRune(data[i:]) {
					data = data[:i]
				}
				break
			}
		}
	}
	next := start + int64(len(data))
	return outputPage{string(data), next, offset < first, more}
}
