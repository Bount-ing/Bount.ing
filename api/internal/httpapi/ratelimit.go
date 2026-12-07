package httpapi

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// limiter counts requests per key in fixed windows, in memory only (client
// addresses are never stored).
type limiter struct {
	mu      sync.Mutex
	entries map[string]*window
	swept   time.Time
}

type window struct {
	count int
	reset time.Time
}

func newLimiter() *limiter { return &limiter{entries: map[string]*window{}} }

// allow counts one request for key and reports whether it is within limit
// for the window.
func (l *limiter) allow(key string, limit int, every time.Duration, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.swept) > 10*time.Minute {
		for k, w := range l.entries {
			if now.After(w.reset) {
				delete(l.entries, k)
			}
		}
		l.swept = now
	}
	w := l.entries[key]
	if w == nil || now.After(w.reset) {
		w = &window{reset: now.Add(every)}
		l.entries[key] = w
	}
	w.count++
	return w.count <= limit
}

// clientKey is the address the reverse proxy saw (first X-Forwarded-For
// entry; the API listens only behind the proxy), else the TCP peer.
func clientKey(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		return strings.TrimSpace(strings.Split(xff, ",")[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
