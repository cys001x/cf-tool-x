package client

import (
	"strings"
	"testing"
	"time"
)

func TestRaceCountdownOutput(t *testing.T) {
	for _, tc := range []struct {
		name         string
		interactive  bool
		shellUpdates bool
		want         string
	}{
		{"terminal", true, false, "Countdown: 00:00:02\rCountdown: 00:00:01\rCountdown: 00:00:00\n"},
		{"pipe", false, false, "Countdown: 00:00:02\n"},
		{"shell job", false, true, "Countdown: 00:00:02\nCountdown: 00:00:01\nCountdown: 00:00:00\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out strings.Builder
			var waited time.Duration
			waitForRaceCountdown(&out, 2, tc.interactive, tc.shellUpdates, func(delay time.Duration) { waited += delay })
			if got := out.String(); got != tc.want {
				t.Errorf("countdown output = %q, want %q", got, tc.want)
			}
			if waited != 2*time.Second {
				t.Errorf("countdown waited %v, want 2s", waited)
			}
		})
	}
}
