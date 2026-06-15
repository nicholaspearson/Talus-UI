package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

// sse wraps an http.ResponseWriter as a Server-Sent-Events stream.
type sse struct {
	w http.ResponseWriter
	f http.Flusher
}

func newSSE(w http.ResponseWriter) (*sse, bool) {
	f, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "no_stream", "response writer does not support streaming")
		return nil, false
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	f.Flush()
	return &sse{w: w, f: f}, true
}

func (s *sse) event(name string, payload any) {
	b, err := json.Marshal(payload)
	if err != nil {
		return
	}
	fmt.Fprintf(s.w, "event: %s\ndata: %s\n\n", name, b)
	s.f.Flush()
}

func (s *sse) ping() {
	fmt.Fprint(s.w, ": ping\n\n")
	s.f.Flush()
}

func (s *sse) fail(err error) {
	_, kind := httpStatusOf(err)
	s.event("error", map[string]string{"code": kind, "message": err.Error()})
}

func queryBool(r *http.Request, key string, def bool) bool {
	v := r.URL.Query().Get(key)
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
}

func queryInt32(r *http.Request, key string, def int32) int32 {
	v := r.URL.Query().Get(key)
	if v == "" {
		return def
	}
	n, err := strconv.ParseInt(v, 10, 32)
	if err != nil {
		return def
	}
	return int32(n)
}

const heartbeat = 15 * time.Second

// pump forwards channel items to the SSE stream with heartbeats, returning
// when the channel closes or the client disconnects.
func pump[T any](r *http.Request, out *sse, name string, ch <-chan T) {
	tick := time.NewTicker(heartbeat)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
			out.ping()
		case item, ok := <-ch:
			if !ok {
				out.event("end", map[string]bool{"done": true})
				return
			}
			out.event(name, item)
		}
	}
}

// GET /api/v1/stream/logs?nodes=&id=&namespace=&driver=&follow=&tail=
func (s *Server) handleStreamLogs(w http.ResponseWriter, r *http.Request) {
	nodes, err := s.nodesParam(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	id := r.URL.Query().Get("id")
	if id == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "id (service or container) is required")
		return
	}
	out, ok := newSSE(w)
	if !ok {
		return
	}
	ch, err := s.client.Logs(r.Context(), nodes,
		r.URL.Query().Get("namespace"), id, r.URL.Query().Get("driver"),
		queryBool(r, "follow", true), queryInt32(r, "tail", 100))
	if err != nil {
		out.fail(err)
		return
	}
	pump(r, out, "log", ch)
}

// GET /api/v1/stream/dmesg?nodes=&follow=
func (s *Server) handleStreamDmesg(w http.ResponseWriter, r *http.Request) {
	nodes, err := s.nodesParam(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out, ok := newSSE(w)
	if !ok {
		return
	}
	ch, err := s.client.Dmesg(r.Context(), nodes, queryBool(r, "follow", true))
	if err != nil {
		out.fail(err)
		return
	}
	pump(r, out, "log", ch)
}

// GET /api/v1/stream/events?nodes=&tail=
func (s *Server) handleStreamEvents(w http.ResponseWriter, r *http.Request) {
	nodes, err := s.nodesParam(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out, ok := newSSE(w)
	if !ok {
		return
	}
	ch, err := s.client.Events(r.Context(), nodes, queryInt32(r, "tail", 20))
	if err != nil {
		out.fail(err)
		return
	}
	pump(r, out, "event", ch)
}

// GET /api/v1/stream/health
func (s *Server) handleStreamHealth(w http.ResponseWriter, r *http.Request) {
	out, ok := newSSE(w)
	if !ok {
		return
	}
	ch, err := s.client.HealthCheck(r.Context())
	if err != nil {
		out.fail(err)
		return
	}
	type line struct {
		Message string `json:"message"`
	}
	wrapped := make(chan line, 8)
	go func() {
		defer close(wrapped)
		for msg := range ch {
			wrapped <- line{Message: msg}
		}
	}()
	pump(r, out, "health", wrapped)
}
