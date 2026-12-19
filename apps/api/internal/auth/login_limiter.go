package auth

import (
	"sync"
	"time"
)

type loginWindow struct {
	attempts int
	expires  time.Time
}

type loginLimiter struct {
	mu      sync.Mutex
	peers   map[string]loginWindow
	limit   int
	maxKeys int
	window  time.Duration
}

func newLoginLimiter(limit, maxKeys int, window time.Duration) *loginLimiter {
	return &loginLimiter{peers: make(map[string]loginWindow), limit: limit, maxKeys: maxKeys, window: window}
}

func (l *loginLimiter) reserve(peer string, now time.Time) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()

	window, exists := l.peers[peer]
	if !exists && len(l.peers) == l.maxKeys {
		var firstExpiry time.Time
		for key, entry := range l.peers {
			if !entry.expires.After(now) {
				delete(l.peers, key)
				continue
			}
			if firstExpiry.IsZero() || entry.expires.Before(firstExpiry) {
				firstExpiry = entry.expires
			}
		}
		if len(l.peers) == l.maxKeys {
			return firstExpiry.Sub(now)
		}
	}
	if !window.expires.After(now) {
		window = loginWindow{expires: now.Add(l.window)}
	}
	if window.attempts >= l.limit {
		return window.expires.Sub(now)
	}
	window.attempts++
	l.peers[peer] = window
	return 0
}
