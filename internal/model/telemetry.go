package model

import (
	"encoding/json"
	"time"
)

type MachineStatus int

const (
	StatusRunning MachineStatus = iota //0
	StatusIdle                         //1
	StatusStopped                      //2
)

func (s MachineStatus) String() string {
	switch s {
	case StatusIdle:
		return "idle"
	case StatusRunning:
		return "running"
	case StatusStopped:
		return "stopped"
	default:
		return "unknown"
	}
}

func (s MachineStatus) MarshalJSON() ([]byte, error) {
	return json.Marshal(s.String())
}

type TelemetryPacket struct {
	DeviceID   string    `json:"device_id"`
	FactoryID  string    `json:"factory_id"`
	LightValue int       `json:"light_value"`
	Current    float64   `json:"current"`
	Timestamp  time.Time `json:"timestamp"`
}

type MachineState struct {
	DeviceID        string        `json:"device_id"`
	FactoryID       string        `json:"factory_id"`
	Status          MachineStatus `json:"status"`
	StatusSince     time.Time     `json:"status_since"`
	RunningDuration time.Duration `json:"-"`
	IdleDuration    time.Duration `json:"-"`
	StoppedDuration time.Duration `json:"-"`
	TotalParts      int64         `json:"total_parts"`
	LastUpdated     time.Time     `json:"last_updated"`
}

type OEESnapshot struct {
	Availability float64   `json:"availability"`
	Performance  float64   `json:"performance"`
	Quality      float64   `json:"quality"`
	Overall      float64   `json:"overall"`
	Timestamp    time.Time `json:"timestamp"`
}

type DashboardMessage struct {
	Type      string        `json:"type"`
	FactoryID string        `json:"factory_id"`
	DeviceID  string        `json:"device_id"`
	State     *MachineState `json:"state,omitempty"`
	OEE       *OEESnapshot  `json:"oee,omitempty"`
}

func ClassifyStatus(lightValue int, current float64) MachineStatus {
	switch {
	case lightValue > 700 || current > 5.0:
		return StatusRunning
	case lightValue > 300 || current > 1.0:
		return StatusIdle
	default:
		return StatusStopped
	}
}
