package inbound

import (
	"bufio"
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// syncBuffer is a log sink safe for the server goroutines.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// streamEnv is a proxy (internal side) in front of upstream, with the
// given streaming settings.
func streamEnv(t *testing.T, upstream http.HandlerFunc, sc StreamConfig) (url string, log *syncBuffer) {
	t.Helper()
	up := httptest.NewServer(upstream)
	t.Cleanup(up.Close)
	rt := testTable()
	rt.Upstream = up.URL
	tab := mustParse(t, rt, bothSides)
	log = &syncBuffer{}
	srv := httptest.NewServer(NewHandler(HandlerConfig{
		Side:           SideInternal,
		Table:          func() *Table { return tab },
		Authenticators: Authenticators(),
		Filter:         StripFilter{},
		Identity:       JWTForwarder{Key: func() ([]byte, error) { return signingKey, nil }},
		Streaming:      sc,
		Logger:         slog.New(slog.NewTextHandler(log, nil)),
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/ep-open/at-beta-stub-a", log
}

func post(t *testing.T, url string) *http.Response {
	t.Helper()
	resp, err := http.Post(url, "application/json", strings.NewReader(`{"method":"SendStreamingMessage"}`))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

// readAll reads the rest of a body, failing after d.
func readAll(t *testing.T, r io.Reader, d time.Duration) []byte {
	t.Helper()
	type res struct {
		b   []byte
		err error
	}
	c := make(chan res, 1)
	go func() { b, err := io.ReadAll(r); c <- res{b, err} }()
	select {
	case x := <-c:
		if x.err != nil {
			t.Fatalf("stream did not end cleanly: %v", x.err)
		}
		return x.b
	case <-time.After(d):
		t.Fatalf("stream still open after %s", d)
		return nil
	}
}

func sse(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.WriteHeader(http.StatusOK)
	w.(http.Flusher).Flush()
}

func send(w http.ResponseWriter, s string) {
	_, _ = io.WriteString(w, s)
	w.(http.Flusher).Flush()
}

// withoutKeepAlives drops the whole lines ": keep-alive"; a comment put
// inside a line would stay and show up as a difference.
func withoutKeepAlives(b []byte) (string, int) {
	var out strings.Builder
	n := 0
	for _, line := range strings.SplitAfter(string(b), "\n") {
		if line == string(keepAlive) {
			n++
			continue
		}
		out.WriteString(line)
	}
	return out.String(), n
}

// IT-PROXY-18 idle part (adc-vg1.6): a stream whose upstream sends nothing
// for streaming.idleTimeout is closed (cleanly for the caller; the upstream
// connection is dropped); a stream with events keeps running; the pump
// goroutine ends.
func TestSSEIdleTimeout(t *testing.T) {
	t.Run("idle stream closed", func(t *testing.T) {
		upGone := make(chan struct{})
		url, log := streamEnv(t, func(w http.ResponseWriter, r *http.Request) {
			sse(w)
			send(w, "data: {\"n\":0}\n\n")
			<-r.Context().Done()
			close(upGone)
		}, StreamConfig{IdleTimeout: 150 * time.Millisecond})
		resp := post(t, url)
		if got := string(readAll(t, resp.Body, 5*time.Second)); got != "data: {\"n\":0}\n\n" {
			t.Errorf("stream %q", got)
		}
		select {
		case <-upGone:
		case <-time.After(5 * time.Second):
			t.Error("upstream request still open")
		}
		waitFor(t, func() bool { return strings.Contains(log.String(), "reason=stream_idle_timeout") }, log.String)
	})

	t.Run("stream with events kept", func(t *testing.T) {
		url, log := streamEnv(t, func(w http.ResponseWriter, r *http.Request) {
			sse(w)
			for i := 0; i < 12; i++ {
				send(w, "data: x\n\n")
				time.Sleep(25 * time.Millisecond)
			}
			send(w, "data: end\n\n")
		}, StreamConfig{IdleTimeout: 250 * time.Millisecond})
		resp := post(t, url)
		got := string(readAll(t, resp.Body, 10*time.Second))
		if want := strings.Repeat("data: x\n\n", 12) + "data: end\n\n"; got != want {
			t.Errorf("stream %q", got)
		}
		waitFor(t, func() bool { return strings.Contains(log.String(), "outcome=forwarded") }, log.String)
		if strings.Contains(log.String(), "stream_idle_timeout") {
			t.Errorf("closed as idle: %s", log.String())
		}
	})

	t.Run("pump goroutine ends", func(t *testing.T) {
		pr, pw := io.Pipe()
		b := newSSEBody(pr, StreamConfig{IdleTimeout: 50 * time.Millisecond}, nil)
		go func() { _, _ = pw.Write([]byte("data: 0\n\n")) }()
		got := readAll(t, b, 5*time.Second)
		if string(got) != "data: 0\n\n" {
			t.Errorf("read %q", got)
		}
		_ = b.Close()
		select {
		case <-b.pumpDone:
		case <-time.After(5 * time.Second):
			t.Error("pump goroutine still running")
		}
		// Closed by the caller before the end: the pump ends too.
		pr, _ = io.Pipe()
		b = newSSEBody(pr, StreamConfig{IdleTimeout: time.Hour, KeepAliveInterval: time.Hour}, nil)
		_ = b.Close()
		select {
		case <-b.pumpDone:
		case <-time.After(5 * time.Second):
			t.Error("pump goroutine still running after Close")
		}
	})
}

// adc-vg1.9 (owner decision on 09 Q-61): a silent SSE stream gets the
// comment line ": keep-alive" every streaming.keepAliveInterval, never
// inside a line; keep-alives do not hold off the idle timeout; other
// responses are not touched.
func TestSSEKeepAlive(t *testing.T) {
	t.Run("between and inside events, not inside a line", func(t *testing.T) {
		pr, pw := io.Pipe()
		const upstream = "data: 0\n\ndata: a\ndata: par" + "tial\n\n"
		go func() {
			_, _ = pw.Write([]byte("data: 0\n\n"))
			time.Sleep(120 * time.Millisecond) // between events
			_, _ = pw.Write([]byte("data: a\n"))
			time.Sleep(120 * time.Millisecond) // inside an event, at a line start
			_, _ = pw.Write([]byte("data: par"))
			time.Sleep(120 * time.Millisecond) // inside a line
			_, _ = pw.Write([]byte("tial\n\n"))
			_ = pw.Close()
		}()
		b := newSSEBody(pr, StreamConfig{KeepAliveInterval: 20 * time.Millisecond}, nil)
		got := readAll(t, b, 5*time.Second)
		_ = b.Close()
		rest, n := withoutKeepAlives(got)
		if rest != upstream {
			t.Errorf("stream changed beyond keep-alive lines: %q", got)
		}
		if n < 2 {
			t.Errorf("%d keep-alives in %q", n, got)
		}
		if strings.Contains(string(got), "data: par:") || strings.Contains(string(got), "data: a\n"+string(keepAlive)+"\n") {
			t.Errorf("keep-alive split a line or an event: %q", got)
		}
		<-b.pumpDone
	})

	t.Run("through the proxy, idle timeout still applies", func(t *testing.T) {
		url, log := streamEnv(t, func(w http.ResponseWriter, r *http.Request) {
			sse(w)
			send(w, "data: 0\n\n")
			<-r.Context().Done()
		}, StreamConfig{IdleTimeout: 300 * time.Millisecond, KeepAliveInterval: 20 * time.Millisecond})
		resp := post(t, url)
		rd := bufio.NewReader(resp.Body)
		got := readAll(t, rd, 5*time.Second)
		rest, n := withoutKeepAlives(got)
		if rest != "data: 0\n\n" || n == 0 {
			t.Errorf("stream %q", got)
		}
		waitFor(t, func() bool { return strings.Contains(log.String(), "reason=stream_idle_timeout") }, log.String)
	})

	t.Run("not an event stream", func(t *testing.T) {
		url, _ := streamEnv(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			send(w, "{")
			time.Sleep(200 * time.Millisecond)
			send(w, "}")
		}, StreamConfig{IdleTimeout: 50 * time.Millisecond, KeepAliveInterval: 20 * time.Millisecond})
		resp := post(t, url)
		if got := string(readAll(t, resp.Body, 5*time.Second)); got != "{}" {
			t.Errorf("body %q", got)
		}
	})
}

func waitFor(t *testing.T, cond func() bool, show func() string) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Errorf("condition not met: %s", show())
}
