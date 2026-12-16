package httpx

import (
	"net/http"
	"strconv"
	"sync"
	"time"
)

type Limit struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

// Take reserves one attempt. The returned function releases it on success
// when only failures count (login).
func (l *Limit) Take(w http.ResponseWriter, key string, max int, window time.Duration) (func(), error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.hits == nil {
		l.hits = make(map[string][]time.Time)
	}
	now := time.Now()
	if len(l.hits) >= 10000 {
		for k, times := range l.hits {
			if len(times) == 0 || now.Sub(times[len(times)-1]) >= window {
				delete(l.hits, k)
			}
		}
	}
	times := l.hits[key]
	for len(times) > 0 && now.Sub(times[0]) >= window {
		times = times[1:]
	}
	if len(times) >= max || len(times) == 0 && len(l.hits) >= 10000 {
		wait := window
		if len(times) > 0 {
			wait = window - now.Sub(times[0])
		}
		w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		return nil, Err(429, "Too many attempts. Please try again later.")
	}
	l.hits[key] = append(times, now)
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		a := l.hits[key]
		for i, v := range a {
			if v == now {
				l.hits[key] = append(a[:i], a[i+1:]...)
				break
			}
		}
		if len(l.hits[key]) == 0 {
			delete(l.hits, key)
		}
	}, nil
}
