package notifier

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestBreakerOpensAfterTheThresholdAndRecoversThroughAHalfOpenProbe(t *testing.T) {
	now := time.Now()
	cb := NewCircuitBreaker(3, time.Minute)
	cb.now = func() time.Time { return now }

	for i := 0; i < 2; i++ {
		assert.True(t, cb.Allow())
		cb.RecordFailure()
	}
	assert.Equal(t, CircuitClosed, cb.State(), "below the threshold it stays closed")

	assert.True(t, cb.Allow())
	cb.RecordFailure()
	assert.Equal(t, CircuitOpen, cb.State())
	assert.False(t, cb.Allow())
	assert.Equal(t, now.Add(time.Minute), cb.RetryAt())

	now = now.Add(61 * time.Second)
	assert.True(t, cb.Allow(), "after the timeout one probe is let through")
	assert.Equal(t, CircuitHalfOpen, cb.State())
	assert.False(t, cb.Allow(), "only one probe at a time")

	cb.RecordSuccess()
	assert.Equal(t, CircuitClosed, cb.State(), "a successful probe closes it")
	assert.True(t, cb.Allow())
}

func TestBreakerReopensWhenTheProbeFails(t *testing.T) {
	now := time.Now()
	cb := NewCircuitBreaker(1, time.Minute)
	cb.now = func() time.Time { return now }
	cb.Allow()
	cb.RecordFailure()

	now = now.Add(2 * time.Minute)
	assert.True(t, cb.Allow())
	cb.RecordFailure()

	assert.Equal(t, CircuitOpen, cb.State())
	assert.False(t, cb.Allow())
	assert.Equal(t, now.Add(time.Minute), cb.RetryAt(), "the timeout restarts from the failed probe")
}

func TestBreakerCountsOnlyConsecutiveFailures(t *testing.T) {
	cb := NewCircuitBreaker(3, time.Minute)
	for i := 0; i < 10; i++ {
		cb.Allow()
		cb.RecordFailure()
		cb.Allow()
		cb.RecordFailure()
		cb.Allow()
		cb.RecordSuccess()
	}
	assert.Equal(t, CircuitClosed, cb.State())
}

func TestReleasingAnUnusedProbeLetsTheNextCallerThrough(t *testing.T) {
	now := time.Now()
	cb := NewCircuitBreaker(1, time.Minute)
	cb.now = func() time.Time { return now }
	cb.Allow()
	cb.RecordFailure()
	now = now.Add(2 * time.Minute)
	assert.True(t, cb.Allow())

	cb.Release()

	assert.True(t, cb.Allow())
}

func TestBackoffDoublesFromTheBaseAndCapsAtAnHour(t *testing.T) {
	d := &Dispatcher{baseRetryDelay: 5 * time.Second}
	want := []time.Duration{5 * time.Second, 10 * time.Second, 20 * time.Second, 40 * time.Second, 80 * time.Second}
	for i, w := range want {
		assert.Equal(t, w, d.backoff(i+1), "after attempt %d", i+1)
	}
	assert.Equal(t, time.Hour, d.backoff(40), "capped, and no overflow for a large attempt count")
}
