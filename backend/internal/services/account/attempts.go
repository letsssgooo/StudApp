package account

import (
	"sync"
	"time"
)

const (
	attemptWindow                   = time.Minute
	maxAttemptsPerOperation         = 120
	maxLoginAttemptsPerEmail        = 20
	maxRegistrationAttemptsPerEmail = 5
)

// Общий предел ограничивает вычисления и размер карты при переборе разных адресов.
type attempts struct {
	mu            sync.Mutex
	start         time.Time
	limitPerEmail int
	total         int
	byEmail       map[string]int
}

func (a *attempts) allow(email string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	if now.Sub(a.start) >= attemptWindow {
		a.start = now
		a.total = 0
		a.byEmail = make(map[string]int)
	}
	if a.total >= maxAttemptsPerOperation || a.byEmail[email] >= a.limitPerEmail {
		return false
	}
	a.total++
	a.byEmail[email]++
	return true
}
