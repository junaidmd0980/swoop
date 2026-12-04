package transfer

import (
	"net"
	"sync"
	"time"
)

type RateLimiter struct {
	mu       sync.Mutex
	failures map[string][]time.Time
	maxFails int
	window   time.Duration
}

func NewRateLimiter(maxFails int, window time.Duration) *RateLimiter {
	return &RateLimiter{
		failures: make(map[string][]time.Time),
		maxFails: maxFails,
		window:   window,
	}
}

func (l *RateLimiter) Allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	valid := l.pruneLocked(ip, now)
	return len(valid) < l.maxFails
}

func (l *RateLimiter) RecordFailure(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	valid := l.pruneLocked(ip, now)
	l.failures[ip] = append(valid, now)
}

func (l *RateLimiter) pruneLocked(ip string, now time.Time) []time.Time {
	cutoff := now.Add(-l.window)
	attempts := l.failures[ip]

	var valid []time.Time
	for _, t := range attempts {
		if t.After(cutoff) {
			valid = append(valid, t)
		}
	}

	if len(valid) == 0 {
		delete(l.failures, ip)
		return nil
	}

	l.failures[ip] = valid
	return valid
}

func ExtractIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return remoteAddr
	}
	return host
}
