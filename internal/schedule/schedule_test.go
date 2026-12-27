// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package schedule

import (
	"testing"
	"time"
	_ "time/tzdata"
)

func TestNext(t *testing.T) {
	loc, err := time.LoadLocation("America/Chicago")
	if err != nil {
		t.Fatal(err)
	}
	daily := []int{0, 1, 2, 3, 4, 5, 6}
	for _, c := range []struct {
		name        string
		s           Schedule
		after, want string
	}{
		{"later today", Schedule{Kind: Weekly, Days: daily, Time: "07:00"}, "2026-12-28 06:59", "2026-12-28 07:00"},
		{"exactly then is the next one", Schedule{Kind: Weekly, Days: daily, Time: "07:00"}, "2026-12-28 07:00", "2026-12-29 07:00"},
		{"weekdays skip the weekend", Schedule{Kind: Weekly, Days: []int{1, 2, 3, 4, 5}, Time: "07:00"}, "2027-01-01 08:00", "2027-01-04 07:00"},
		{"one day a week", Schedule{Kind: Weekly, Days: []int{0}, Time: "18:30"}, "2026-12-27 19:00", "2027-01-03 18:30"},
		{"still 7 after clocks go forward", Schedule{Kind: Weekly, Days: daily, Time: "07:00"}, "2027-03-13 07:00", "2027-03-14 07:00"},
		{"still 7 after clocks go back", Schedule{Kind: Weekly, Days: daily, Time: "07:00"}, "2027-11-06 07:00", "2027-11-07 07:00"},
		{"the 31st in a short month", Schedule{Kind: Monthly, Day: 31, Time: "09:00"}, "2027-01-31 09:00", "2027-02-28 09:00"},
		{"the 31st again", Schedule{Kind: Monthly, Day: 31, Time: "09:00"}, "2027-02-28 09:00", "2027-03-31 09:00"},
		{"every 6 hours", Schedule{Kind: Hourly, Every: 6, Time: "07:15"}, "2026-12-28 07:15", "2026-12-28 13:15"},
		{"every 6 hours over midnight", Schedule{Kind: Hourly, Every: 6, Time: "07:15"}, "2026-12-28 19:15", "2026-12-29 01:15"},
		{"once", Schedule{Kind: Once, Date: "2026-12-30", Time: "12:00"}, "2026-12-28 07:00", "2026-12-30 12:00"},
		{"once, already past", Schedule{Kind: Once, Date: "2026-12-27", Time: "12:00"}, "2026-12-28 07:00", ""},
	} {
		after, _ := time.ParseInLocation("2006-01-02 15:04", c.after, loc)
		got := ""
		if n := c.s.Next(after); !n.IsZero() {
			got = n.Format("2006-01-02 15:04")
		}
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
	// A time the clocks skip still runs once that day, and only once.
	s := Schedule{Kind: Weekly, Days: daily, Time: "02:30"}
	at := time.Date(2027, 3, 14, 0, 0, 0, 0, loc)
	first := s.Next(at)
	if first.Day() != 14 || s.Next(first).Day() != 15 {
		t.Errorf("skipped time: %v then %v", first, s.Next(first))
	}
}

func TestCheck(t *testing.T) {
	for _, s := range []Schedule{{}, {Kind: Weekly, Time: "07:00"}, {Kind: Weekly, Time: "25:00", Days: []int{1}}, {Kind: Weekly, Time: "07:00", Days: []int{7}},
		{Kind: Monthly, Time: "07:00"}, {Kind: Hourly, Every: 5, Time: "07:00"}, {Kind: Once, Date: "soon", Time: "07:00"}} {
		if s.Check() == nil {
			t.Errorf("%+v was accepted", s)
		}
		if !s.Next(time.Now()).IsZero() {
			t.Errorf("%+v has a next time", s)
		}
	}
}
