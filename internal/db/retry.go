package db

import (
	"context"
	"errors"
	"math/rand"
	"strings"
	"time"
)

const (
	maxRetries  = 5
	baseDelay   = 100 * time.Millisecond
	maxDelay    = 5 * time.Second
	jitterRatio = 0.3
)

// IsLockError checks if an error is a SQLite lock error
func IsLockError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "database is locked") ||
		strings.Contains(msg, "SQLITE_BUSY") ||
		strings.Contains(msg, "SQLITE_LOCKED")
}

// RetryOnLock retries a function on SQLite lock errors with exponential backoff
func RetryOnLock(ctx context.Context, fn func() error) error {
	var lastErr error

	for attempt := 0; attempt < maxRetries; attempt++ {
		err := fn()
		if err == nil {
			return nil
		}

		if !IsLockError(err) {
			return err
		}

		lastErr = err

		// Calculate delay with exponential backoff and jitter
		delay := baseDelay * time.Duration(1<<attempt)
		if delay > maxDelay {
			delay = maxDelay
		}

		// Add jitter
		jitter := time.Duration(float64(delay) * jitterRatio * (rand.Float64()*2 - 1))
		delay += jitter

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
			// Continue to next attempt
		}
	}

	return errors.New("max retries exceeded: " + lastErr.Error())
}

// RetryOnLockWithResult retries a function that returns a result on lock errors
func RetryOnLockWithResult[T any](ctx context.Context, fn func() (T, error)) (T, error) {
	var result T
	var lastErr error

	for attempt := 0; attempt < maxRetries; attempt++ {
		var err error
		result, err = fn()
		if err == nil {
			return result, nil
		}

		if !IsLockError(err) {
			return result, err
		}

		lastErr = err

		// Calculate delay with exponential backoff and jitter
		delay := baseDelay * time.Duration(1<<attempt)
		if delay > maxDelay {
			delay = maxDelay
		}

		// Add jitter
		jitter := time.Duration(float64(delay) * jitterRatio * (rand.Float64()*2 - 1))
		delay += jitter

		select {
		case <-ctx.Done():
			return result, ctx.Err()
		case <-time.After(delay):
			// Continue to next attempt
		}
	}

	return result, errors.New("max retries exceeded: " + lastErr.Error())
}
