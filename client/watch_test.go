package client

import (
	"errors"
	"net/http"
	"testing"
	"time"
)

func TestPollSubmissionDelayRange(t *testing.T) {
	for i := 0; i < 100; i++ {
		delay := pollSubmissionDelay()
		if delay < 2*time.Second || delay >= 3*time.Second {
			t.Fatalf("pollSubmissionDelay() = %v, want [2s, 3s)", delay)
		}
	}
}

func TestPollThrottleBackoff(t *testing.T) {
	throttleErr := &HTTPStatusError{URL: "https://codeforces.com/contest/1/my", StatusCode: http.StatusForbidden, Status: "403 Forbidden"}
	var throttle pollThrottle
	want := []time.Duration{4 * time.Second, 8 * time.Second, 16 * time.Second, 30 * time.Second}
	for i, w := range want {
		got, ok := throttle.next(throttleErr)
		if !ok || got != w {
			t.Fatalf("retry %d: next() = %v, %v; want %v, true", i, got, ok, w)
		}
	}
	if _, ok := throttle.next(throttleErr); ok {
		t.Fatal("expected retry budget to be exhausted")
	}
}

func TestPollThrottleIgnoresOtherErrors(t *testing.T) {
	var throttle pollThrottle
	if _, ok := throttle.next(&HTTPStatusError{StatusCode: http.StatusInternalServerError}); ok {
		t.Fatal("500 must not be treated as throttling")
	}
	if _, ok := throttle.next(errors.New("boom")); ok {
		t.Fatal("non-HTTP error must not be treated as throttling")
	}
	if _, ok := throttle.next(&HTTPStatusError{StatusCode: http.StatusTooManyRequests}); !ok {
		t.Fatal("429 must be treated as throttling")
	}
	// A successful poll or a non-throttle error resets the retry budget.
	if _, ok := throttle.next(errors.New("not throttled")); ok {
		t.Fatal("unexpected retry")
	}
	got, ok := throttle.next(&HTTPStatusError{StatusCode: http.StatusForbidden})
	if !ok || got != pollBackoffInitial {
		t.Fatalf("403 after reset: next() = %v, %v; want %v, true", got, ok, pollBackoffInitial)
	}
}
