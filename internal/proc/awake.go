// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package proc

import "sync"

var awake struct {
	sync.Mutex
	n   int
	set func(on bool) // replaced in tests
}

// StayAwake keeps the computer from going to sleep until the function it returns is called. Several
// things can ask at once (a reply being written, a model loading): it may sleep again when the last
// of them is done.
func StayAwake() (done func()) {
	change := func(by int) {
		awake.Lock()
		defer awake.Unlock()
		before := awake.n > 0
		awake.n += by
		if on := awake.n > 0; on != before {
			if awake.set != nil {
				awake.set(on)
			} else {
				keepAwake(on)
			}
		}
	}
	change(1)
	return sync.OnceFunc(func() { change(-1) })
}
