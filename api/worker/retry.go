package worker

import (
	"context"
	"errors"
	"fmt"
	"time"
)

type PermanentError struct {
	Err error
}

func (e *PermanentError) Error() string { return e.Err.Error() }
func (e *PermanentError) Unwrap() error { return e.Err }

func Permanent(err error) error {
	if err == nil {
		return nil
	}
	return &PermanentError{Err: err}
}

func IsPermanent(err error) bool {
	var permanent *PermanentError
	if errors.As(err, &permanent) {
		return true
	}
	var statusErr *HTTPStatusError
	return errors.As(err, &statusErr) && statusErr.StatusCode >= 400 && statusErr.StatusCode < 500 && statusErr.StatusCode != 429
}

// Retry calls operation up to maxAttempts times with capped exponential delay.
func Retry(ctx context.Context, maxAttempts int, baseDelay time.Duration, operation func() error) error {
	return RetryWithSleep(ctx, maxAttempts, baseDelay, operation, waitContext)
}

// RetryWithSleep separates sleeping from retry policy for deterministic tests.
func RetryWithSleep(ctx context.Context, maxAttempts int, baseDelay time.Duration, operation func() error, sleep func(context.Context, time.Duration) error) error {
	if maxAttempts <= 0 {
		return errors.New("worker: maximum attempts must be positive")
	}
	if operation == nil || sleep == nil {
		return errors.New("worker: retry operation and sleep function are required")
	}
	var err error
	for attempt := range maxAttempts {
		if err = operation(); err == nil {
			return nil
		}
		if IsPermanent(err) {
			return err
		}
		if ctx.Err() != nil {
			return errors.Join(err, ctx.Err())
		}
		if attempt+1 == maxAttempts {
			break
		}
		delay := baseDelay * time.Duration(1<<attempt)
		if delay > 30*time.Second {
			delay = 30 * time.Second
		}
		if delay > 0 {
			if sleepErr := sleep(ctx, delay); sleepErr != nil {
				return fmt.Errorf("worker: retry wait: %w", sleepErr)
			}
		}
	}
	return err
}
