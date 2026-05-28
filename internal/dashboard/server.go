package dashboard

import (
	"log/slog"
	"net/http"

	"github.com/gorilla/websocket"
	"github.com/yudjinn/heimdall/internal/engine"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true // allow all origins during development
	},
}

type Server struct {
	hub  *engine.Hub
	addr string
	mux  *http.ServeMux
}

func NewServer(addr string, hub *engine.Hub) *Server {
	s := &Server{
		hub:  hub,
		addr: addr,
		mux:  http.NewServeMux(),
	}

	s.mux.HandleFunc("GET /ws", s.handleWebSocket)
	s.mux.Handle("GET /", http.FileServer(http.Dir("static")))
	return s
}

func (s *Server) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	factoryID := r.URL.Query().Get("factory")
	if factoryID == "" {
		http.Error(w, "missing factory query parameter", http.StatusBadRequest)
		return
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		slog.Warn("websocket upgrade failed", "err", err)
		return
	}

	client := engine.NewClient(s.hub, conn, factoryID)
	s.hub.Register <- client

	go client.WritePump()
	client.ReadPump() // blocks until disconnect
}

func (s *Server) Serve() error {
	slog.Info("dashboard server started", "addr", s.addr)
	return http.ListenAndServe(s.addr, s.mux)
}
