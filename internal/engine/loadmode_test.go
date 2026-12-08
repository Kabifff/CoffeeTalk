package engine

import "testing"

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
