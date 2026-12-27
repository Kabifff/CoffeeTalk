// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

// Package schedule says when a scheduled task runs next. Times are wall-clock times on the computer
// CoffeeTalk runs on, so "every morning at 7" stays at 7 when the clocks change.
package schedule

import (
	"errors"
	"slices"
	"time"
)

// The kinds of schedule.
const (
	Once    = "once"    // on Date at Time
	Weekly  = "weekly"  // at Time on each of Days
	Monthly = "monthly" // at Time on day Day, or the month's last day when it's shorter
	Hourly  = "hourly"  // every Every hours, all day, counted from Time
)

// Schedule is when a task runs.
type Schedule struct {
	Kind  string `json:"kind"`
	Time  string `json:"time"`            // "07:00"
	Date  string `json:"date,omitempty"`  // "2026-12-28"
	Days  []int  `json:"days,omitempty"`  // 0 is Sunday
	Day   int    `json:"day,omitempty"`   // 1 to 31
	Every int    `json:"every,omitempty"` // hours; divides a day evenly
}

// Check says what's wrong with a schedule, or nil.
func (s Schedule) Check() error {
	if _, _, ok := s.clock(); !ok {
		return errors.New("choose a time of day")
	}
	switch s.Kind {
	case Once:
		if _, err := time.Parse(time.DateOnly, s.Date); err != nil {
			return errors.New("choose a date")
		}
	case Weekly:
		if len(s.Days) == 0 {
			return errors.New("choose at least one day")
		}
		for _, d := range s.Days {
			if d < 0 || d > 6 {
				return errors.New("that isn't a day of the week")
			}
		}
	case Monthly:
		if s.Day < 1 || s.Day > 31 {
			return errors.New("choose a day of the month from 1 to 31")
		}
	case Hourly:
		if s.Every < 1 || s.Every > 12 || 24%s.Every != 0 {
			return errors.New("choose every 1, 2, 3, 4, 6, 8 or 12 hours")
		}
	default:
		return errors.New("choose how often it runs")
	}
	return nil
}

func (s Schedule) clock() (hour, minute int, ok bool) {
	t, err := time.Parse("15:04", s.Time)
	return t.Hour(), t.Minute(), err == nil
}

// Next is the first time after after that the schedule comes round, in after's time zone, or the
// zero time when it never does again.
func (s Schedule) Next(after time.Time) time.Time {
	if s.Check() != nil {
		return time.Time{}
	}
	hour, minute, _ := s.clock()
	loc := after.Location()
	if s.Kind == Once {
		d, _ := time.Parse(time.DateOnly, s.Date)
		if t := time.Date(d.Year(), d.Month(), d.Day(), hour, minute, 0, 0, loc); t.After(after) {
			return t
		}
		return time.Time{}
	}
	hours := []int{hour}
	if s.Kind == Hourly {
		hours = nil
		for h := hour % s.Every; h < 24; h += s.Every {
			hours = append(hours, h)
		}
	}
	y, m, d := after.Date()
	for i := 0; i <= 62; i++ { // every kind comes round within two months
		noon := time.Date(y, m, d+i, 12, 0, 0, 0, loc) // noon exists every day, whatever the clocks do
		if !s.on(noon) {
			continue
		}
		for _, h := range hours {
			if t := time.Date(noon.Year(), noon.Month(), noon.Day(), h, minute, 0, 0, loc); t.After(after) {
				return t
			}
		}
	}
	return time.Time{}
}

// on reports whether a repeating schedule runs on a day.
func (s Schedule) on(day time.Time) bool {
	switch s.Kind {
	case Weekly:
		return slices.Contains(s.Days, int(day.Weekday()))
	case Monthly:
		last := time.Date(day.Year(), day.Month()+1, 0, 12, 0, 0, 0, time.UTC).Day()
		return day.Day() == min(s.Day, last)
	}
	return true
}
