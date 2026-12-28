package clips

import (
	"runtime"
	"testing"
)

func TestRecommendAIAudioConcurrency_ScalesByHardware(t *testing.T) {
	cases := []struct {
		name string
		cap  HardwareCapacity
		want int
	}{
		{
			name: "low_ram_clamped_to_floor_2",
			cap:  HardwareCapacity{LogicalCPUs: 4, AvailRAMMB: 1100, TotalRAMMB: 8192},
			want: 2,
		},
		{
			name: "dual_core_4_thread_moderate_ram_5_workers",
			cap:  HardwareCapacity{LogicalCPUs: 4, AvailRAMMB: 2500, TotalRAMMB: 8192},
			want: 5, // (2500 - 768) / 320 = 5 (< cpuCap 8)
		},
		{
			name: "dual_core_4_thread_ample_ram_8_workers",
			cap:  HardwareCapacity{LogicalCPUs: 4, AvailRAMMB: 4096, TotalRAMMB: 8192},
			want: 8, // cpuCap = 4*2 = 8, memCap = 10 -> capped at 8
		},
		{
			name: "high_spec_desktop_capped_at_8",
			cap:  HardwareCapacity{LogicalCPUs: 16, AvailRAMMB: 24000, TotalRAMMB: 32768},
			want: 8,
		},
		{
			name: "non_windows_cpu_only_fallback",
			cap:  HardwareCapacity{LogicalCPUs: 3, AvailRAMMB: 0, TotalRAMMB: 0},
			want: 6,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := RecommendAIAudioConcurrency(tc.cap); got != tc.want {
				t.Fatalf("RecommendAIAudioConcurrency(%+v) = %d, want %d", tc.cap, got, tc.want)
			}
		})
	}
}

func TestDetectHardwareCapacity_LiveProbe(t *testing.T) {
	cap := DetectHardwareCapacity()
	if cap.LogicalCPUs < 1 {
		t.Fatalf("expected LogicalCPUs >= 1, got %+v", cap)
	}
	if runtime.GOOS == "windows" && (cap.TotalRAMMB <= 0 || cap.AvailRAMMB <= 0) {
		t.Fatalf("expected non-zero TotalRAMMB & AvailRAMMB on Windows, got %+v", cap)
	}
	rec := RecommendAIAudioConcurrency(cap)
	if rec < aiAudioMinWorkers || rec > aiAudioMaxWorkers {
		t.Fatalf("recommended workers %d out of bounds [%d, %d]", rec, aiAudioMinWorkers, aiAudioMaxWorkers)
	}
}
