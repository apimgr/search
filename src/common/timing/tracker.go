package timing

import (
	"context"
	"sync/atomic"
	"time"
)

type contextKey struct{}

// Tracker accumulates response-local durations without sharing values between requests.
type Tracker struct {
	databaseNanos atomic.Int64
	renderNanos   atomic.Int64
}

// NewTracker creates a request-scoped timing tracker.
func NewTracker() *Tracker { return &Tracker{} }

// WithTracker attaches a tracker to a request context.
func WithTracker(ctx context.Context, tracker *Tracker) context.Context {
	return context.WithValue(ctx, contextKey{}, tracker)
}

// AddDatabase records time spent performing database work for this request.
func AddDatabase(ctx context.Context, duration time.Duration) {
	if tracker, ok := ctx.Value(contextKey{}).(*Tracker); ok && duration > 0 {
		tracker.databaseNanos.Add(int64(duration))
	}
}

// AddRender records template rendering time for this request.
func AddRender(ctx context.Context, duration time.Duration) {
	if tracker, ok := ctx.Value(contextKey{}).(*Tracker); ok && duration > 0 {
		tracker.renderNanos.Add(int64(duration))
	}
}

// Durations returns accumulated database and template rendering durations.
func (tracker *Tracker) Durations() (time.Duration, time.Duration) {
	return time.Duration(tracker.databaseNanos.Load()), time.Duration(tracker.renderNanos.Load())
}
