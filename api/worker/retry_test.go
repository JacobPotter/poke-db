package worker

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRetryUsesExponentialBackoffAndAttemptLimit(t *testing.T) {
	attempts := 0
	var delays []time.Duration
	err := RetryWithSleep(context.Background(), 3, 100*time.Millisecond, func() error {
		attempts++
		return errors.New("temporary")
	}, func(_ context.Context, delay time.Duration) error {
		delays = append(delays, delay)
		return nil
	})
	require.ErrorContains(t, err, "temporary")
	require.Equal(t, 3, attempts)
	require.Equal(t, []time.Duration{100 * time.Millisecond, 200 * time.Millisecond}, delays)
}

func TestRetryStopsImmediatelyForPermanentError(t *testing.T) {
	attempts := 0
	var delays []time.Duration
	err := RetryWithSleep(context.Background(), 3, time.Second, func() error {
		attempts++
		return Permanent(errors.New("invalid task"))
	}, func(_ context.Context, delay time.Duration) error {
		delays = append(delays, delay)
		return nil
	})
	require.ErrorContains(t, err, "invalid task")
	require.Equal(t, 1, attempts)
	require.Empty(t, delays)
}

func TestRetryHonorsContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	attempts := 0
	err := RetryWithSleep(ctx, 3, time.Second, func() error {
		attempts++
		return errors.New("temporary")
	}, func(context.Context, time.Duration) error {
		cancel()
		return context.Canceled
	})
	require.ErrorIs(t, err, context.Canceled)
	require.Equal(t, 1, attempts)
}
