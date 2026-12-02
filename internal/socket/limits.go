package socket

import (
	"sync"
	"time"
)

const (
	maxSocketsPerUser = 2
	streamBurst       = 6
	streamRefill      = time.Second
)

type socketLimits struct {
	mu    sync.Mutex
	users map[string]*socketUsage
}

type socketUsage struct {
	connections int
	tokens      float64
	refilledAt  time.Time
	cleanup     *time.Timer
}

func (l *socketLimits) acquire(userID string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	usage := l.users[userID]
	if usage == nil {
		usage = &socketUsage{tokens: streamBurst, refilledAt: time.Now()}
		l.users[userID] = usage
	}
	if usage.connections >= maxSocketsPerUser {
		return false
	}
	if usage.cleanup != nil {
		usage.cleanup.Stop()
		usage.cleanup = nil
	}
	usage.connections++
	return true
}

func (l *socketLimits) release(userID string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	usage := l.users[userID]
	usage.connections--
	if usage.connections != 0 {
		return
	}

	retention := streamBurst * streamRefill
	var cleanup *time.Timer
	cleanup = time.AfterFunc(retention, func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		if usage.cleanup == cleanup {
			delete(l.users, userID)
		}
	})
	usage.cleanup = cleanup
}

func (l *socketLimits) allowStream(userID string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	usage := l.users[userID]
	now := time.Now()
	usage.tokens = min(streamBurst, usage.tokens+float64(now.Sub(usage.refilledAt))/float64(streamRefill))
	usage.refilledAt = now
	if usage.tokens < 1 {
		return false
	}
	usage.tokens--
	return true
}

func (s *gameHandler) sendStreamRateLimit() {
	s.send(event{Type: eventTypeError, Code: errorCodeRateLimited, Message: "too many stream requests"})
}
