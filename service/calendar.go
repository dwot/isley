package service

import (
	"context"
	"sort"
	"time"

	"isley/chrono"
)

// CalendarKind is what a calendar event records.
type CalendarKind string

const (
	// CalendarActivity is a logged activity: watering, feeding, a note.
	CalendarActivity CalendarKind = "activity"
	// CalendarStatus is a stage change other than the plant's harvest.
	CalendarStatus CalendarKind = "status"
	// CalendarStart is the day the plant was started.
	CalendarStart CalendarKind = "start"
	// CalendarHarvest is the plant's first harvested status (Drying,
	// Curing or Success): the day it came down.
	CalendarHarvest CalendarKind = "harvest"
	// CalendarSuggestion is a detected watering waiting to be logged.
	CalendarSuggestion CalendarKind = "suggestion"
)

// CalendarMaxDays caps how many days one calendar request covers: a
// month grid shows at most six weeks, so three months leaves room.
const CalendarMaxDays = 93

// CalendarFilter selects the events for a stretch of days. From and To are
// instance-zone days, both inclusive. PlantID and ZoneID narrow it when set.
type CalendarFilter struct {
	From, To chrono.Date
	PlantID  int
	ZoneID   int
	// Suggestions adds pending watering suggestions (for logged-in users).
	Suggestions bool
}

// CalendarEvent is one thing that happened to a plant on a day.
type CalendarEvent struct {
	Kind CalendarKind
	// Day is the instance-zone day it falls on; At is the instant (the
	// day's midnight for a start).
	Day   chrono.Date
	At    time.Time
	Plant Ref
	// Activity is set for CalendarActivity.
	Activity *ActivityEntry
	// Status is set for CalendarStatus and CalendarHarvest.
	Status *StatusEntry
	// Suggestion is set for CalendarSuggestion.
	Suggestion *Suggestion
}

// Calendar returns the activities, stage changes, starts and harvests that
// fall between f.From and f.To, oldest first.
func (s *ActivityService) Calendar(ctx context.Context, f CalendarFilter) ([]CalendarEvent, error) {
	v := &Validation{}
	if f.From.IsZero() {
		v.Add("from", "is required")
	}
	if f.To.IsZero() {
		v.Add("to", "is required")
	}
	if !f.From.IsZero() && !f.To.IsZero() {
		if f.To.Before(f.From) {
			v.Add("to", "is before from")
		} else if f.To.DaysSince(f.From) >= CalendarMaxDays {
			v.Add("to", "is too far after from")
		}
	}
	if err := v.Err(); err != nil {
		return nil, err
	}
	inRange := func(d chrono.Date) bool { return !d.Before(f.From) && !f.To.Before(d) }

	out := []CalendarEvent{}

	from, to := f.From, f.To
	acts, _, err := s.Log(ctx, ActivityFilter{PlantID: f.PlantID, ZoneID: f.ZoneID, From: &from, To: &to, Order: OldestFirst})
	if err != nil {
		return nil, err
	}
	for i := range acts {
		a := &acts[i]
		out = append(out, CalendarEvent{
			Kind: CalendarActivity, Day: s.deps.Zones.DateOf(a.At), At: a.At,
			Plant: a.Plant, Activity: a,
		})
	}

	plants, _, err := s.plants().List(ctx, PlantFilter{ZoneID: f.ZoneID})
	if err != nil {
		return nil, err
	}
	ids := []int{}
	byID := map[int]Plant{}
	for _, p := range plants {
		if f.PlantID > 0 && p.ID != f.PlantID {
			continue
		}
		ids = append(ids, p.ID)
		byID[p.ID] = p
	}
	if len(ids) > 0 {
		histories, err := s.plants().histories(ctx, ids)
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			p := byID[id]
			ref := Ref{ID: p.ID, Name: p.Name}
			if !p.StartDay.IsZero() && inRange(p.StartDay) {
				out = append(out, CalendarEvent{Kind: CalendarStart, Day: p.StartDay, At: p.StartedAt, Plant: ref})
			}
			// histories are oldest first; the first harvested status is
			// the harvest, the rest are ordinary stage changes.
			harvested := false
			for i := range histories[id] {
				e := histories[id][i]
				kind := CalendarStatus
				if !harvested && e.Status.IsHarvested() {
					kind, harvested = CalendarHarvest, true
				}
				day := s.deps.Zones.DateOf(e.At)
				if !inRange(day) {
					continue
				}
				out = append(out, CalendarEvent{Kind: kind, Day: day, At: e.At, Plant: ref, Status: &e})
			}
		}
	}

	if f.Suggestions && len(ids) > 0 {
		pending, err := (&WateringService{deps: s.deps}).List(ctx, SuggestionPending)
		if err != nil {
			return nil, err
		}
		for i := range pending {
			sg := pending[i]
			day := s.deps.Zones.DateOf(sg.DetectedAt)
			if _, ok := byID[sg.Plant.ID]; !ok || !inRange(day) {
				continue
			}
			out = append(out, CalendarEvent{Kind: CalendarSuggestion, Day: day, At: sg.DetectedAt, Plant: sg.Plant, Suggestion: &sg})
		}
	}

	sort.SliceStable(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	return out, nil
}
