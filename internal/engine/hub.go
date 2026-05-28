package engine

import (
	"log/slog"
	"time"

	"github.com/yudjinn/heimdall/internal/model"
)

const backlogThreshold = 5 * time.Second

type Hub struct {
	// Channels - the Hub's 'mailbox'
	Telemetry  chan model.TelemetryPacket
	Register   chan *Client
	Unregister chan *Client

	// State
	clients  map[*Client]bool
	machines map[string]*model.MachineState //keyed by deviceID
}

func NewHub() *Hub {
	return &Hub{
		Telemetry:  make(chan model.TelemetryPacket, 256),
		Register:   make(chan *Client),
		Unregister: make(chan *Client),
		clients:    make(map[*Client]bool),
		machines:   make(map[string]*model.MachineState),
	}
}

func (h *Hub) HandlePacket(pkt model.TelemetryPacket) {
	select {
	case h.Telemetry <- pkt:
	default:
		slog.Warn("telemetry channel full, dropping packet.", "device", pkt.DeviceID)
	}
}

func (h *Hub) Run() {
	for {
		select {
		case pkt := <-h.Telemetry:
			h.processTelemetry(pkt)

		case client := <-h.Register:
			h.clients[client] = true
			slog.Info("client registered",
				"remote", client.RemoteAddr,
				"factory", client.FactoryID,
				"total", len(h.clients))

		case client := <-h.Unregister:
			if h.clients[client] {
				delete(h.clients, client)
				close(client.Send)
				slog.Info("client unregistered", "remote", client.RemoteAddr, "total", len(h.clients))
			}
		}
	}
}

func (h *Hub) processTelemetry(pkt model.TelemetryPacket) {
	newStatus := model.ClassifyStatus(pkt.LightValue, pkt.Current)

	state, exists := h.machines[pkt.DeviceID]
	if !exists {
		state = &model.MachineState{
			DeviceID:    pkt.DeviceID,
			FactoryID:   pkt.FactoryID,
			Status:      newStatus,
			StatusSince: pkt.Timestamp,
			LastUpdated: pkt.Timestamp,
		}
		h.machines[pkt.DeviceID] = state
	}
	now := pkt.Timestamp
	elapsed := now.Sub(state.LastUpdated)

	// Accumulate time in the current status bucket
	switch state.Status {
	case model.StatusIdle:
		state.IdleDuration += elapsed
	case model.StatusRunning:
		state.RunningDuration += elapsed
	case model.StatusStopped:
		state.StoppedDuration += elapsed
	}

	// Detect state transition
	if newStatus != state.Status {
		slog.Info("State transition", "device", pkt.DeviceID, "from", state.Status, "to", newStatus)
		state.Status = newStatus
		state.StatusSince = now
	}

	state.LastUpdated = now

	if state.Status == model.StatusRunning {
		expectedCycle := time.Hour / expectedPartsPerHour
		if elapsed >= expectedCycle {
			state.TotalParts += int64(elapsed / expectedCycle)
		}
	}

	// Only broadcast on live packets — backlog updates state silently
	if time.Since(pkt.Timestamp) > backlogThreshold {
		return
	}

	h.broadcast(pkt.FactoryID, model.DashboardMessage{
		Type:      "state_update",
		FactoryID: pkt.FactoryID,
		DeviceID:  pkt.DeviceID,
		State:     state,
	})

	oee := ComputeOEE(state)
	h.broadcast(pkt.FactoryID, model.DashboardMessage{
		Type:      "oee_update",
		FactoryID: pkt.FactoryID,
		DeviceID:  pkt.DeviceID,
		OEE:       &oee,
	})
}

func (h *Hub) broadcast(factoryID string, msg model.DashboardMessage) {
	for client := range h.clients {
		if client.FactoryID != factoryID {
			continue
		}
		select {
		case client.Send <- msg:
		default:
			// Client's Send buffer is full - too slow, disconnect it
			delete(h.clients, client)
			close(client.Send)
			slog.Warn("slow client evicted", "remote", client.RemoteAddr)
		}
	}
}
