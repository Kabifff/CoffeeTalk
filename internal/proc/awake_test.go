// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package proc

import (
	"slices"
	"testing"
)

// A reply ending while a model still loads mustn't let the computer sleep.
func TestStayAwakeUntilTheLastOneIsDone(t *testing.T) {
	var asked []bool
	awake.set = func(on bool) { asked = append(asked, on) }
	defer func() { awake.set = nil }()
	reply, load := StayAwake(), StayAwake()
	reply()
	reply() // a second call does nothing
	if !slices.Equal(asked, []bool{true}) {
		t.Fatalf("after the first is done: %v", asked)
	}
	load()
	if !slices.Equal(asked, []bool{true, false}) {
		t.Fatalf("after both are done: %v", asked)
	}
}
