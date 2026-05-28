package engine

import (
	"time"

	"github.com/yudjinn/heimdall/internal/model"
)

const expectedPartsPerHour = 60

func ComputeOEE(state *model.MachineState) model.OEESnapshot {
	total := state.RunningDuration + state.IdleDuration + state.StoppedDuration

	var availability float64
	if total > 0 {
		availability = float64(state.RunningDuration) / float64(total)
	}

	// Performance: actual parts vs expected parts given running time
	expectedParts := float64(state.RunningDuration.Hours()) * expectedPartsPerHour
	var performance float64
	if expectedParts > 0 {
		performance = float64(state.TotalParts) / expectedParts
	}

	// Quality: simulate a realistic quality ratio
	// In production, this would come from a defect counter sensor

	quality := 0.98
	if state.Status == model.StatusIdle {
		quality = 0.95
	}

	return model.OEESnapshot{
		Availability: clamp01(availability),
		Performance:  clamp01(performance),
		Quality:      quality,
		Overall:      clamp01(availability * performance * quality),
		Timestamp:    time.Now(),
	}
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}

	return v
}
