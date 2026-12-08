package engine

import "testing"

func TestPickDevicesLeavesOutBuiltInGraphics(t *testing.T) {
	out := `ggml_vulkan: Found 2 Vulkan devices:
Available devices:
  Vulkan0: AMD Radeon RX 9060 XT (16304 MiB, 15419 MiB free)
  Vulkan1: AMD Radeon(TM) Graphics (16208 MiB, 15397 MiB free)
`
	list := parseDevices(out)
	if len(list) != 2 || list[0].Integrated || !list[1].Integrated || list[0].MemoryMB != 16304 {
		t.Fatalf("parsed %+v", list)
	}
	if got := pickDevices(list); got != "Vulkan0" {
		t.Fatalf("picked %q, want Vulkan0", got)
	}
	cases := []struct {
		out, want string
	}{
		{"  Vulkan0: NVIDIA GeForce RTX 4070 (12282 MiB, 11000 MiB free)\n", ""},
		{"  Vulkan0: Intel(R) UHD Graphics 770 (8000 MiB, 7000 MiB free)\n  Vulkan1: NVIDIA GeForce RTX 3060 (12288 MiB, 12000 MiB free)\n", "Vulkan1"},
		{"  CUDA0: NVIDIA GeForce RTX 3090 (24576 MiB, 24000 MiB free)\n  CUDA1: NVIDIA GeForce RTX 3090 (24576 MiB, 24000 MiB free)\n", ""},
		{"  Vulkan0: AMD Radeon(TM) 780M (16000 MiB, 15000 MiB free)\n", ""},
		{"  Vulkan0: Intel(R) Arc(TM) A770 Graphics (16256 MiB, 16000 MiB free)\n  Vulkan1: Intel(R) Arc(TM) Graphics (8000 MiB, 8000 MiB free)\n", "Vulkan0"},
	}
	for _, c := range cases {
		if got := pickDevices(parseDevices(c.out)); got != c.want {
			t.Errorf("%q: picked %q, want %q", c.out, got, c.want)
		}
	}
	if !hasDevice([]string{"-dev", "Vulkan1"}) || !hasDevice([]string{"--device=Vulkan0"}) || hasDevice([]string{"-c", "4096"}) {
		t.Error("hasDevice")
	}
}
