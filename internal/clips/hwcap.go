package clips

// HardwareCapacity snapshots runtime CPU and RAM resources for sizing parallel AI workers.
type HardwareCapacity struct {
	LogicalCPUs int
	AvailRAMMB  int64
	TotalRAMMB  int64
}

const (
	aiAudioMinWorkers       = 2
	aiAudioMaxWorkers       = 8
	aiAudioOSHeadroomMB     = int64(768)
	aiAudioPerWorkerRAMMB   = int64(320)
)

// RecommendAIAudioConcurrency computes safe parallel AI Audio chunk worker capacity
// from local CPU threads and available physical RAM, clamped to [2, 8] to prevent OOM
// on low-memory laptops while avoiding upstream 429 bursts on high-core desktops.
func RecommendAIAudioConcurrency(cap HardwareCapacity) int {
	cpus := cap.LogicalCPUs
	if cpus < 1 {
		cpus = 1
	}
	// AI Audio turns spend most wall time awaiting remote inference rather than saturating CPU.
	cpuCap := cpus * 2
	if cpuCap < aiAudioMinWorkers {
		cpuCap = aiAudioMinWorkers
	}
	if cpuCap > aiAudioMaxWorkers {
		cpuCap = aiAudioMaxWorkers
	}

	workers := cpuCap
	if cap.AvailRAMMB > 0 {
		usableMB := cap.AvailRAMMB - aiAudioOSHeadroomMB
		memCap := int(usableMB / aiAudioPerWorkerRAMMB)
		if memCap < aiAudioMinWorkers {
			memCap = aiAudioMinWorkers
		}
		if memCap < workers {
			workers = memCap
		}
	}

	if workers < aiAudioMinWorkers {
		return aiAudioMinWorkers
	}
	if workers > aiAudioMaxWorkers {
		return aiAudioMaxWorkers
	}
	return workers
}
