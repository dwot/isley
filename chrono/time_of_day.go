package chrono

import (
	"fmt"
	"time"
)

// TimeOfDay is a wall-clock time with no date and no zone, to the minute:
// when a zone's lights go on. It is minutes after midnight.
type TimeOfDay int

// ParseTimeOfDay reads "HH:MM" on the 24-hour clock.
func ParseTimeOfDay(s string) (TimeOfDay, error) {
	t, err := time.Parse("15:04", s)
	if err != nil || len(s) != len("15:04") {
		return 0, fmt.Errorf("invalid time of day %q: want HH:MM", s)
	}
	return TimeOfDay(t.Hour()*60 + t.Minute()), nil
}

// TimeOfDayOf returns the wall-clock time of t in t's own zone.
func TimeOfDayOf(t time.Time) TimeOfDay { return TimeOfDay(t.Hour()*60 + t.Minute()) }

// Within reports whether d is in the daily span from from (included) up to
// to (excluded). A span whose end is before its start runs past midnight;
// one that starts and ends at the same time is empty.
func (d TimeOfDay) Within(from, to TimeOfDay) bool {
	if from <= to {
		return from <= d && d < to
	}
	return d >= from || d < to
}
