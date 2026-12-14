package inbound

import (
	"context"
	"io"
	"mime"
	"net/http"
	"sync"
	"time"
)

// StreamConfig configures SSE responses (docs/04 §9.1
// inbound.proxy.streaming). A zero duration turns that part off.
type StreamConfig struct {
	// IdleTimeout closes an SSE stream whose upstream has sent no bytes
	// for this long (default 300s). Keep-alive comments do not count.
	IdleTimeout time.Duration
	// KeepAliveInterval sends the comment line ": keep-alive" on an SSE
	// stream that has sent the caller nothing for this long (default 30s;
	// owner decision on 09 Q-61: Cloudflare resets streams silent ~125 s).
	KeepAliveInterval time.Duration
}

// Defaults of StreamConfig (docs/04 §9.1).
const (
	DefaultStreamIdleTimeout       = 300 * time.Second
	DefaultStreamKeepAliveInterval = 30 * time.Second
)

// keepAlive is the SSE comment sent on a silent stream. A comment line is
// ignored by SSE parsers and, without a blank line after it, never
// dispatches an event, so it may sit between the lines of an event.
var keepAlive = []byte(": keep-alive\n")

// streamState carries what happened to a stream back to the request's log
// line.
type streamState struct {
	idleClosed bool
}

type streamStateKey struct{}

// isEventStream reports whether the response is an SSE stream.
func isEventStream(res *http.Response) bool {
	mt, _, err := mime.ParseMediaType(res.Header.Get("Content-Type"))
	return err == nil && mt == "text/event-stream"
}

// wrapStream replaces the body of an SSE response so that the stream is
// ended after the idle timeout and keep-alive comments are added. Other
// responses are left alone.
func (c StreamConfig) wrapStream(res *http.Response) {
	if (c.IdleTimeout <= 0 && c.KeepAliveInterval <= 0) || !isEventStream(res) {
		return
	}
	var st *streamState
	if res.Request != nil {
		st, _ = res.Request.Context().Value(streamStateKey{}).(*streamState)
	}
	res.Body = newSSEBody(res.Body, c, st)
}

func withStreamState(ctx context.Context, st *streamState) context.Context {
	return context.WithValue(ctx, streamStateKey{}, st)
}

// sseBody is an SSE response body read by the ReverseProxy. A pump
// goroutine reads the upstream body; Read hands its bytes on and, when
// nothing comes, either inserts a keep-alive comment (only at the start of
// a line, so no line or event is split) or, after the idle timeout, closes
// the upstream body and ends the stream with io.EOF (a clean end for the
// caller).
type sseBody struct {
	src      io.ReadCloser
	cfg      StreamConfig
	state    *streamState
	chunks   chan chunk
	done     chan struct{} // closed by Close
	pumpDone chan struct{} // closed when the pump goroutine has ended
	once     sync.Once

	idle, keep *time.Timer // nil when off
	pending    []byte      // bytes taken from a chunk but not yet read
	err        error       // sticky end of the stream
	sent       bool        // a byte was handed out
	last       byte        // the last byte handed out
}

type chunk struct {
	b   []byte
	err error
}

func newSSEBody(src io.ReadCloser, cfg StreamConfig, st *streamState) *sseBody {
	s := &sseBody{
		src: src, cfg: cfg, state: st,
		chunks: make(chan chunk), done: make(chan struct{}), pumpDone: make(chan struct{}),
	}
	if cfg.IdleTimeout > 0 {
		s.idle = time.NewTimer(cfg.IdleTimeout)
	}
	if cfg.KeepAliveInterval > 0 {
		s.keep = time.NewTimer(cfg.KeepAliveInterval)
	}
	go s.pump()
	return s
}

func (s *sseBody) pump() {
	defer close(s.pumpDone)
	for {
		buf := make([]byte, 32*1024)
		n, err := s.src.Read(buf)
		select {
		case s.chunks <- chunk{b: buf[:n], err: err}:
		case <-s.done:
			return
		}
		if err != nil {
			return
		}
	}
}

func timerC(t *time.Timer) <-chan time.Time {
	if t == nil {
		return nil
	}
	return t.C
}

func reset(t *time.Timer, d time.Duration) {
	if t != nil {
		t.Reset(d)
	}
}

func (s *sseBody) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for len(s.pending) == 0 {
		if s.err != nil {
			return 0, s.err
		}
		select {
		case c := <-s.chunks:
			if c.err != nil {
				s.err = c.err
			}
			if len(c.b) > 0 {
				s.pending = c.b
				reset(s.idle, s.cfg.IdleTimeout)
			}
		case <-timerC(s.idle):
			if s.state != nil {
				s.state.idleClosed = true
			}
			s.err = io.EOF
			_ = s.Close()
		case <-timerC(s.keep):
			// Never inside a line; after a lone '\r' the next byte may be
			// its '\n', so wait for more.
			if !s.sent || s.last == '\n' {
				s.pending = keepAlive
			} else {
				reset(s.keep, s.cfg.KeepAliveInterval)
			}
		}
	}
	n := copy(p, s.pending)
	s.pending = s.pending[n:]
	s.sent, s.last = true, p[n-1]
	reset(s.keep, s.cfg.KeepAliveInterval)
	return n, nil
}

// Close ends the stream and the pump goroutine; it closes the upstream body.
func (s *sseBody) Close() error {
	var err error
	s.once.Do(func() {
		close(s.done)
		if s.idle != nil {
			s.idle.Stop()
		}
		if s.keep != nil {
			s.keep.Stop()
		}
		err = s.src.Close()
	})
	return err
}
