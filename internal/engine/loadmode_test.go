package engine

import (
	"strings"
	"testing"
)

func TestHasLoadMode(t *testing.T) {
	for _, tc := range []struct {
		args string
		want bool
	}{
		{"", false},
		{"-dev Vulkan0", false},
		{"-lm none -dev Vulkan0", true},
		{"--load-mode=mmap", true},
		{"--no-mmap", true},
		{"--mlock", true},
	} {
		if got := hasLoadMode(SplitArgs(tc.args)); got != tc.want {
			t.Errorf("hasLoadMode(%q) = %v, want %v", tc.args, got, tc.want)
		}
	}
}

func TestTuningArgs(t *testing.T) {
	set := ModelSettings{Threads: 8, Batch: 1024, RopeBase: 1e6, CPUMoE: 12, NoKVOffload: true, ContextShift: true}
	got := strings.Join(tuningArgs(set, nil, "/t/x.jinja"), " ")
	want := "-t 8 -b 1024 --rope-freq-base 1000000 --n-cpu-moe 12 -nkvo --context-shift --chat-template-file /t/x.jinja"
	if got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	// Options typed under "Extra llama.cpp options" win.
	got = strings.Join(tuningArgs(set, []string{"--threads", "4", "--cpu-moe"}, ""), " ")
	if strings.Contains(got, "-t 8") || strings.Contains(got, "n-cpu-moe") {
		t.Fatalf("extra options should win: %q", got)
	}
	if got := tuningArgs(ModelSettings{CPUMoE: -1}, nil, ""); strings.Join(got, " ") != "--cpu-moe" {
		t.Fatalf("all experts on the processor: %v", got)
	}
}

func TestLoadArgs(t *testing.T) {
	for _, tc := range []struct {
		name        string
		set         ModelSettings
		extra       string
		bundled, lm bool
		want        string
	}{
		{"desktop", ModelSettings{}, "", false, true, "-lm none"},
		{"desktop, keep in memory", ModelSettings{KeepInRAM: true}, "", false, true, "-lm mlock"},
		{"desktop, older engine", ModelSettings{NoMmap: true}, "", false, false, "--no-mmap"},
		{"desktop, older engine, keep in memory", ModelSettings{NoMmap: true, KeepInRAM: true}, "", false, false, "--mlock"},
		{"phone", ModelSettings{}, "", true, true, ""},
		{"phone, plain reads", ModelSettings{NoMmap: true}, "", true, true, "-lm none"},
		{"phone, keep in memory", ModelSettings{KeepInRAM: true}, "", true, true, "-lm mlock"},
		{"typed options win", ModelSettings{KeepInRAM: true}, "-lm mmap", false, true, ""},
	} {
		if got := strings.Join(loadArgs(tc.set, SplitArgs(tc.extra), tc.bundled, tc.lm), " "); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}
