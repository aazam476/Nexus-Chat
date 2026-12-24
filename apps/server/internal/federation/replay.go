package federation

import (
	"sync"
	"time"
)

// replayWindow is how long a nonce is remembered (protocol §4): longer
// than a signature's five minutes either side of the clock.
const replayWindow = 10 * time.Minute

// replays remembers the nonces of recent requests per sending instance.
type replays struct {
	mutex sync.Mutex
	seen  map[string]time.Time
	swept time.Time
}

func newReplays() *replays {
	return &replays{seen: map[string]time.Time{}}
}

// first records domain's nonce and reports whether it is new.
func (cache *replays) first(domain, nonce string, now time.Time) bool {
	cache.mutex.Lock()
	defer cache.mutex.Unlock()
	if now.Sub(cache.swept) > replayWindow {
		for key, at := range cache.seen {
			if now.Sub(at) > replayWindow {
				delete(cache.seen, key)
			}
		}
		cache.swept = now
	}
	key := domain + "\x00" + nonce
	if at, found := cache.seen[key]; found && now.Sub(at) <= replayWindow {
		return false
	}
	cache.seen[key] = now
	return true
}
