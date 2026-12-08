package engine

import (
	"slices"
	"testing"
)

func TestCacheArgs(t *testing.T) {
	cases := []struct {
		set  ModelSettings
		want []string
	}{
		{ModelSettings{}, nil},
		{ModelSettings{CacheType: "q8_0"}, []string{"-ctk", "q8_0", "-ctv", "q8_0"}},
		{ModelSettings{CacheType: "q4_0", FlashAttn: "on"}, []string{"-ctk", "q4_0", "-ctv", "q4_0"}},
		// llama.cpp refuses a quantized V cache without flash attention.
		{ModelSettings{CacheType: "q8_0", FlashAttn: "off"}, []string{"-ctk", "q8_0"}},
		{ModelSettings{CacheType: "f16"}, nil},
	}
	for _, c := range cases {
		if got := cacheArgs(c.set); !slices.Equal(got, c.want) {
			t.Errorf("%+v: got %v, want %v", c.set, got, c.want)
		}
	}
}
