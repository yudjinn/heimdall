package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net"
	"os"
	"os/signal"
	"sync"
	"time"

	"github.com/yudjinn/heimdall/internal/model"
)

func main() {
	addr := flag.String("addr", "localhost:9000", "server address to connect to")
	sensors := flag.Int("sensors", 50, "number of simulated sensors")
	interval := flag.Duration("interval", 1*time.Second, "send interval per sensor")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	factories := []string{"factory-osaka-01", "factory-osaka-02", "factory-nagoya-01", "factory-fukuoka-01", "factory-tokyo-01"}

	var wg sync.WaitGroup

	for i := range *sensors {
		wg.Add(1)
		go func() {
			defer wg.Done()
			deviceID := fmt.Sprintf("device-%04d", i)
			factoryID := factories[rand.IntN(len(factories))]
			runSensor(ctx, *addr, deviceID, factoryID, *interval)
		}()
	}

	slog.Info("simulator started", "sensors", *sensors, "target", *addr, "interval", *interval)

	wg.Wait()
	slog.Info("simulator shutdown")
}

func runSensor(ctx context.Context, addr, deviceID, factoryID string, interval time.Duration) {
	status := model.StatusRunning

	for {
		if err := ctx.Err(); err != nil {
			return
		}

		conn, err := net.Dial("tcp", addr)
		if err != nil {
			slog.Warn("Connection failed, retrying", "device", deviceID, "factory", factoryID)
			select {
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Second):
				continue
			}
		}

		slog.Info("connected", "device", deviceID, "factory", factoryID)
		status = streamTelemetry(ctx, conn, deviceID, factoryID, interval, status)
		conn.Close()
	}
}

func streamTelemetry(ctx context.Context, conn net.Conn, deviceID, factoryID string, interval time.Duration, status model.MachineStatus) model.MachineStatus {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	enc := json.NewEncoder(conn)
	var backlog []model.TelemetryPacket

	for {
		select {
		case <-ctx.Done():
			return status
		case <-ticker.C:
			status = nextStatus(status)
			lightValue, current := sensorValues(status)

			pkt := model.TelemetryPacket{
				DeviceID:   deviceID,
				FactoryID:  factoryID,
				LightValue: lightValue,
				Current:    current,
				Timestamp:  time.Now(),
			}

			// Simulate disconnects
			if shouldDisconnect() && len(backlog) == 0 {
				slog.Info("simulating offline period", "device", deviceID)
				backlog = simulateOffline(ctx, deviceID, factoryID, interval, &status)
				if ctx.Err() != nil {
					return status
				}

				// Dump backlog
				slog.Info("flushing backlog", "device", deviceID, "packets", len(backlog))
				for _, p := range backlog {
					if err := enc.Encode(p); err != nil {
						return status
					}
				}
				backlog = nil
				continue
			}

			if err := enc.Encode(pkt); err != nil {
				slog.Warn("write failed", "device", deviceID, "factory", factoryID)
				return status
			}
		}
	}
}

func nextStatus(current model.MachineStatus) model.MachineStatus {
	roll := rand.Float64()
	switch current {
	case model.StatusRunning:
		switch {
		case roll < 0.80:
			return model.StatusRunning
		case roll < 0.95:
			return model.StatusIdle
		default:
			return model.StatusStopped
		}
	case model.StatusIdle:
		switch {
		case roll < 0.50:
			return model.StatusRunning
		case roll < 0.85:
			return model.StatusIdle
		default:
			return model.StatusStopped
		}
	case model.StatusStopped:
		switch {
		case roll < 0.30:
			return model.StatusRunning
		case roll < 0.60:
			return model.StatusIdle
		default:
			return model.StatusStopped
		}
	}

	return current
}

func sensorValues(status model.MachineStatus) (lightValue int, current float64) {
	switch status {
	case model.StatusRunning:
		return 800 + rand.IntN(224), 5.0 + rand.Float64()*10.0
	case model.StatusIdle:
		return 400 + rand.IntN(300), 1.5 + rand.Float64()*3.0
	default:
		return rand.IntN(300), rand.Float64() * 0.8
	}
}

func shouldDisconnect() bool {
	return rand.Float64() < 0.02 // 2% per tick
}

func simulateOffline(ctx context.Context, deviceID, factoryID string, interval time.Duration, status *model.MachineStatus) []model.TelemetryPacket {
	// Simulate 5-30 of buffered readings
	offlineTicks := 5 + rand.IntN(26)
	backlog := make([]model.TelemetryPacket, 0, offlineTicks)

	baseTime := time.Now()
	for i := range offlineTicks {
		if ctx.Err() != nil {
			return backlog
		}

		*status = nextStatus(*status)
		lightValue, current := sensorValues(*status)

		backlog = append(backlog, model.TelemetryPacket{
			DeviceID:   deviceID,
			FactoryID:  factoryID,
			LightValue: lightValue,
			Current:    current,
			Timestamp:  baseTime.Add(time.Duration(i) * interval),
		})
	}

	// sleep to simulate actual gap
	select {
	case <-ctx.Done():
	case <-time.After(2 * time.Second):
	}

	return backlog
}
