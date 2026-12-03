package main

import "time"

// Событие спавна по настенным часам: minutes — минуты в часе (xx:MM:00).
type spawnEvent struct {
	name    string
	minutes []int
}

// ЛП: 00, 30 • СП: 15, 45 • СЛП: 10, 40 • ЭП: 10, 50
var spawnEvents = []spawnEvent{
	{"ЛП", []int{0, 30}},
	{"СП", []int{15, 45}},
	{"СЛП", []int{10, 40}},
	{"ЭП", []int{10, 50}},
}

// Ближайший спавн строго после now.
func nextSlot(now time.Time, minutes ...int) time.Time {
	var best time.Time
	for dh := 0; dh <= 1; dh++ {
		for _, m := range minutes {
			c := time.Date(now.Year(), now.Month(), now.Day(), now.Hour()+dh, m, 0, 0, now.Location())
			if c.After(now) && (best.IsZero() || c.Before(best)) {
				best = c
			}
		}
	}
	return best
}

// Индексы событий, которые открываются в эту минуту (в xx:10 — сразу СЛП и ЭП).
func eventsAtMinute(now time.Time) []int {
	var out []int
	for i, e := range spawnEvents {
		for _, m := range e.minutes {
			if now.Minute() == m {
				out = append(out, i)
				break
			}
		}
	}
	return out
}
