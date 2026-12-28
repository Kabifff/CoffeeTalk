// SPDX-License-Identifier: LGPL-2.0-only
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

// Package shine makes MP3 files. It's a copy of github.com/braheezy/shine-mp3 v0.2.0, a Go version
// of the shine encoder, under the GNU Library General Public License 2 (see LICENSE).
//
// Changed by CoffeeTalk in December 2026: the bits left over in a frame go after its sound, as
// padding every player skips, instead of being counted as part of the sound (ReservoirDrain in
// reservoir.go and l3bitstream.go). Chrome, and so the Android app, stopped at the first frame made
// the old way: "malformed stream: mpa: huffman decode overrun".
package shine
