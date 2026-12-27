// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package proc

import (
	"os"
	"runtime"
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
	held := make([]byte, 32<<20)
	for i := range held {
		held[i] = 1 // memory counts once it's written to
	}
	if n := MemoryOf(os.Getpid()); n < int64(len(held)) || n > total {
		t.Fatalf("this process holds %d", n)
	}
	runtime.KeepAlive(held)
	if n := MemoryOf(-1); n != 0 {
		t.Fatalf("no such process holds %d", n)
	}
}
