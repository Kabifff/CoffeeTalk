// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package models

import (
	"context"
	"testing"
)

// A model is only ever saved inside the models folder, whatever the request asks for.
func TestModelsStayInTheirFolder(t *testing.T) {
	for _, r := range []Request{
		{Repo: "../b", Files: []string{"x.gguf"}},
		{Repo: "a/..", Files: []string{"x.gguf"}},
		{Repo: "a/b", Files: []string{"../../x.gguf"}},
		{Repo: "a/b", Files: []string{"x/../../../y.gguf"}},
		{Repo: "a/b", Files: []string{`..\x.gguf`}},
		{Repo: "a/b", Files: []string{`C:\x.gguf`}},
		{Repo: "a/b", Files: []string{"x.gguf"}, MMProj: "../p.gguf"},
	} {
		if _, err := (&Manager{jobs: map[string]*Job{}}).Start(r); err == nil {
			t.Errorf("Start accepted %+v", r)
		}
	}
	// The second check, where the names become places on the disk.
	m := &Manager{Dir: t.TempDir()}
	for _, x := range [][2]string{{"../b", "x.gguf"}, {"a/b", "../../../x.gguf"}, {"a/b", "/x.gguf"}} {
		if err := m.run(context.Background(), &Job{}, "id", "n", x[0], []string{x[1]}, "", ""); err == nil {
			t.Errorf("run accepted %v", x)
		}
	}
}
