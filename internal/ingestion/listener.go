package ingestion

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"

	"github.com/yudjinn/heimdall/internal/model"
)

type Listener struct {
	addr    string
	handler PacketHandler
}

type PacketHandler interface {
	HandlePacket(pkt model.TelemetryPacket)
}

func NewListener(addr string, handler PacketHandler) *Listener {
	return &Listener{
		addr:    addr,
		handler: handler,
	}
}

func (l *Listener) Serve(ctx context.Context) error {
	lc := net.ListenConfig{}
	ln, err := lc.Listen(ctx, "tcp", l.addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", l.addr, err)
	}
	defer ln.Close()

	slog.Info("ingestion listener started", "addr", l.addr)

	go func() {
		<-ctx.Done()
		ln.Close()
	}()

	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			slog.Warn("accept error", "err", err)
			continue
		}
		go l.handleConn(conn)
	}
}

func (l *Listener) handleConn(conn net.Conn) {
	defer conn.Close()

	remote := conn.RemoteAddr().String()
	slog.Info("sensor connected", "remote", remote)
	defer slog.Info("sensor disconnected", "remote", remote)

	dec := json.NewDecoder(conn)

	for dec.More() {
		var pkt model.TelemetryPacket
		if err := dec.Decode(&pkt); err != nil {
			slog.Warn("decode error", "remote", remote, "err", err)
			return
		}
		if !ValidatePacket(pkt) {
			slog.Warn("invalid packet, skipping", "remote", remote, "device", pkt.DeviceID)
			continue
		}
		l.handler.HandlePacket(pkt)
	}
}
