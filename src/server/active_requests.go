package server

import "sync"

type activeRequestLimiter struct {
	mu     sync.Mutex
	limit  int
	active int
}

func newActiveRequestLimiter(limit int) *activeRequestLimiter {
	if limit < 1 {
		limit = 1
	}
	return &activeRequestLimiter{limit: limit}
}

func (limiter *activeRequestLimiter) TryAcquire() bool {
	limiter.mu.Lock()
	defer limiter.mu.Unlock()
	if limiter.active >= limiter.limit {
		return false
	}
	limiter.active++
	return true
}

func (limiter *activeRequestLimiter) Release() {
	limiter.mu.Lock()
	if limiter.active > 0 {
		limiter.active--
	}
	limiter.mu.Unlock()
}

func (limiter *activeRequestLimiter) SetLimit(limit int) {
	if limit < 1 {
		return
	}
	limiter.mu.Lock()
	limiter.limit = limit
	limiter.mu.Unlock()
}
