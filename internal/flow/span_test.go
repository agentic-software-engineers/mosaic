package flow

import (
	"testing"
	"time"
)

func TestSpanSaysWholeMinutesInMinutesAndEverythingElseAsGoWritesIt(t *testing.T) {
	cases := map[time.Duration]string{
		AgentTime:             "60 minutes",
		time.Minute:           "1 minute",
		90 * time.Second:      "1m30s",
		10 * time.Millisecond: "10ms",
		0:                     "0s",
	}
	for d, want := range cases {
		if got := span(d); got != want {
			t.Errorf("span(%v) = %q, want %q", d, got, want)
		}
	}
}
