package auth

import (
	"strings"
	"sync"
	"time"
)

// Ограничение неудачных попыток входа: не больше NameLimit ошибок на одно имя и IPLimit на один адрес
// за окно Window. После этого вход блокируется до тех пор, пока самая старая ошибка не выйдет из окна.
const (
	NameLimit = 5
	IPLimit   = 20
	Window    = 15 * time.Minute
)

// Limiter хранит неудачные попытки в памяти (после перезапуска счётчики обнуляются).
type Limiter struct {
	mu    sync.Mutex
	fails map[string][]time.Time
	Now   func() time.Time
}

// NewLimiter создаёт ограничитель.
func NewLimiter() *Limiter { return &Limiter{fails: map[string][]time.Time{}, Now: time.Now} }

func nameKeyOf(name string) string { return "u:" + strings.ToLower(strings.TrimSpace(name)) }

// recent — ошибки по ключу внутри окна (старые выбрасываются).
func (l *Limiter) recent(key string, now time.Time) []time.Time {
	var out []time.Time
	for _, t := range l.fails[key] {
		if now.Sub(t) < Window {
			out = append(out, t)
		}
	}
	if len(out) == 0 {
		delete(l.fails, key)
	} else {
		l.fails[key] = out
	}
	return out
}

// Wait — сколько ещё ждать до следующей попытки (0 — можно пробовать).
func (l *Limiter) Wait(name, ip string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.Now()
	var wait time.Duration
	for key, limit := range map[string]int{nameKeyOf(name): NameLimit, "ip:" + ip: IPLimit} {
		ts := l.recent(key, now)
		if len(ts) >= limit {
			if w := ts[len(ts)-limit].Add(Window).Sub(now); w > wait {
				wait = w
			}
		}
	}
	return wait
}

// Fail записывает неудачную попытку.
func (l *Limiter) Fail(name, ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.Now()
	for _, key := range []string{nameKeyOf(name), "ip:" + ip} {
		l.fails[key] = append(l.recent(key, now), now)
	}
}

// Success сбрасывает ошибки по имени после удачного входа.
func (l *Limiter) Success(name string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.fails, nameKeyOf(name))
}
