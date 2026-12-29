// Package flowtiming defines pauses between Flow operations, separate from
// request timeouts and read-only status polling.
package flowtiming

import (
	"math/rand/v2"
	"time"
)

const MinAfterDownload = 90 * time.Second

func BeforeImage() time.Duration   { return between(20*time.Second, 30*time.Second) }
func BeforeVideo() time.Duration   { return between(30*time.Second, 45*time.Second) }
func AfterDownload() time.Duration { return between(MinAfterDownload, 120*time.Second) }

func between(minimum, maximum time.Duration) time.Duration {
	return minimum + time.Duration(rand.Int64N((maximum-minimum).Milliseconds()+1))*time.Millisecond
}
