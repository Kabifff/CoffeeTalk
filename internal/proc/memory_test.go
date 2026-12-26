// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package proc

import (
	"os"
	"testing"
)

func TestMemory(t *testing.T) {
	total, free, ok := Memory()
	if !ok {
		t.Skip("not known on this system")
	}
	if total < 256<<20 || free <= 0 || free > total {
		t.Fatalf("total %d, free %d", total, free)
	}
	if n := MemoryOf(os.Getpid()); n < 1<<20 || n > total {
		t.Fatalf("this process holds %d", n)
	}
	if n := MemoryOf(-1); n != 0 {
		t.Fatalf("no such process holds %d", n)
	}
}
