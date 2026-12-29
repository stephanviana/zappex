package flowtiming

import (
	"testing"
	"time"
)

func TestFlowPauses(t *testing.T) {
	for _, tc := range []struct {
		name     string
		draw     func() time.Duration
		min, max time.Duration
	}{
		{"image", BeforeImage, 20 * time.Second, 30 * time.Second},
		{"video", BeforeVideo, 30 * time.Second, 45 * time.Second},
		{"next take", AfterDownload, 90 * time.Second, 120 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var shortest, longest = tc.max, tc.min
			for range 100 {
				delay := tc.draw()
				if delay < tc.min || delay > tc.max {
					t.Fatalf("delay %v outside [%v, %v]", delay, tc.min, tc.max)
				}
				shortest, longest = min(shortest, delay), max(longest, delay)
			}
			if shortest == longest {
				t.Fatalf("delay stayed fixed at %v", shortest)
			}
		})
	}
}
