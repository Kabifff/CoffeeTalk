// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package store

import (
	"testing"
	"time"
)

func TestNextStudy(t *testing.T) {
	at := time.Date(2026, 12, 28, 22, 30, 0, 0, time.Local)
	day := func(d int) int64 { return time.Date(2026, 12, 28+d, studyDayStarts, 0, 0, 0, time.Local).Unix() }
	for _, x := range []struct {
		stage int
		due   int64
		known bool
		at    time.Time
		next  int
		back  int64
	}{
		{0, 0, true, at, 1, day(1)},                              // new and known: tomorrow morning
		{1, at.Unix() - 60, true, at, 2, day(3)},                 // and then later and later
		{20, at.Unix(), true, at, 21, day(120)},                  // but not for ever
		{3, day(5), true, at, 3, day(5)},                         // known before it's due: no change
		{3, day(5), false, at, 0, at.Unix()},                     // missed, whenever: again now
		{0, 0, true, at.Add(3 * time.Hour), 1, day(1)},           // after midnight is still the same evening
		{0, at.Unix(), true, at.Add(time.Second * 9), 1, day(1)}, // missed and then known
	} {
		if n, b := NextStudy(x.stage, x.due, x.known, x.at); n != x.next || b != x.back {
			t.Errorf("%+v: got %d, %s", x, n, time.Unix(b, 0))
		}
	}
}
