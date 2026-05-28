package ingestion

import "github.com/yudjinn/heimdall/internal/model"

func ValidatePacket(pkt model.TelemetryPacket) bool {
	return pkt.DeviceID != "" && pkt.FactoryID != "" && !pkt.Timestamp.IsZero()
}
