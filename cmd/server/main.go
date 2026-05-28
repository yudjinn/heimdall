package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"

	"github.com/yudjinn/heimdall/internal/dashboard"
	"github.com/yudjinn/heimdall/internal/engine"
	"github.com/yudjinn/heimdall/internal/ingestion"
)

func main() {
	tcpAddr := flag.String("tcp", ":9000", "telemetry TCP listen address")
	httpAddr := flag.String("http", ":8080", "dashboard HTTP listen address")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	hub := engine.NewHub()
	go hub.Run()

	listener := ingestion.NewListener(*tcpAddr, hub)
	go func() {
		if err := listener.Serve(ctx); err != nil {
			slog.Error("ingestion listener failed", "err", err)
			os.Exit(1)
		}
	}()

	dash := dashboard.NewServer(*httpAddr, hub)
	go func() {
		if err := dash.Serve(); err != nil {
			slog.Error("dashboard server failed", "err", err)
			os.Exit(1)
		}
	}()

	slog.Info("heimdall started", "tcp", *tcpAddr, "http", *httpAddr)

	<-ctx.Done()
	slog.Info("shutting down")

}
