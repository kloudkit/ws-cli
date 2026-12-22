package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"sync"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type frame struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params struct {
		RequestID json.RawMessage `json:"requestId"`
	} `json:"params"`
}

func frames(line []byte) []frame {
	var batch []frame
	if json.Unmarshal(line, &batch) == nil {
		return batch
	}

	var one frame
	if json.Unmarshal(line, &one) == nil {
		return []frame{one}
	}

	return nil
}

func identified(id json.RawMessage) bool {
	return len(id) > 0 && string(id) != "null"
}

type inflight struct {
	mu       sync.Mutex
	idle     *sync.Cond
	ids      map[string]bool
	released bool
}

func newInflight(ctx context.Context) *inflight {
	calls := &inflight{ids: map[string]bool{}}
	calls.idle = sync.NewCond(&calls.mu)
	context.AfterFunc(ctx, calls.release)

	return calls
}

func (c *inflight) received(line []byte) {
	c.update(func() {
		for _, msg := range frames(line) {
			switch {
			case msg.Method == "notifications/cancelled":
				delete(c.ids, string(msg.Params.RequestID))
			case msg.Method != "" && identified(msg.ID):
				c.ids[string(msg.ID)] = true
			}
		}
	})
}

func (c *inflight) answered(line []byte) {
	c.update(func() {
		for _, msg := range frames(line) {
			if msg.Method == "" && identified(msg.ID) {
				delete(c.ids, string(msg.ID))
			}
		}
	})
}

func (c *inflight) release() {
	c.update(func() { c.released = true })
}

func (c *inflight) update(change func()) {
	c.mu.Lock()
	change()
	c.mu.Unlock()
	c.idle.Broadcast()
}

func (c *inflight) wait() {
	c.mu.Lock()
	defer c.mu.Unlock()

	for len(c.ids) > 0 && !c.released {
		c.idle.Wait()
	}
}

type lines struct {
	buf    []byte
	handle func([]byte)
}

func (l *lines) feed(data []byte) {
	l.buf = append(l.buf, data...)

	for {
		end := bytes.IndexByte(l.buf, '\n')
		if end < 0 {
			return
		}

		l.handle(l.buf[:end])
		l.buf = l.buf[end+1:]
	}
}

func (l *lines) flush() {
	if len(bytes.TrimSpace(l.buf)) > 0 {
		l.handle(l.buf)
	}

	l.buf = nil
}

type drainingReader struct {
	in    io.Reader
	calls *inflight
	lines lines
}

// Read holds back end of input until every request read so far is answered,
// because go-sdk cancels the requests still in flight when its reader ends.
func (r *drainingReader) Read(p []byte) (int, error) {
	n, err := r.in.Read(p)
	r.lines.feed(p[:n])

	if !errors.Is(err, io.EOF) {
		return n, err
	}

	if n > 0 {
		return n, nil
	}

	r.lines.flush()
	r.calls.wait()

	return 0, io.EOF
}

func (r *drainingReader) Close() error {
	r.calls.release()

	if closer, ok := r.in.(io.Closer); ok {
		return closer.Close()
	}

	return nil
}

type answerWriter struct {
	out   io.Writer
	calls *inflight
	lines lines
}

func (w *answerWriter) Write(p []byte) (int, error) {
	n, err := w.out.Write(p)
	w.lines.feed(p[:n])

	if err != nil {
		w.calls.release()
	}

	return n, err
}

func (w *answerWriter) Close() error {
	return nil
}

func stdio(ctx context.Context, in io.Reader, out io.Writer) sdk.Transport {
	calls := newInflight(ctx)

	return &sdk.IOTransport{
		Reader: &drainingReader{in: in, calls: calls, lines: lines{handle: calls.received}},
		Writer: &answerWriter{out: out, calls: calls, lines: lines{handle: calls.answered}},
	}
}
