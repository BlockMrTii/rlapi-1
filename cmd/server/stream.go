package main

import (
	"net/http"
	"time"

	"github.com/gorilla/websocket"
)

// stream is read-only and uses gorilla's same-origin check. A slow viewer
// skips intermediate snapshots and never holds up the collector.
func (d *dashboard) stream(w http.ResponseWriter, r *http.Request) {
	upgrader := websocket.Upgrader{HandshakeTimeout: 5 * time.Second}
	ws, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer ws.Close()
	done := make(chan struct{})
	ws.SetReadLimit(1024)
	_ = ws.SetReadDeadline(time.Now().Add(75 * time.Second))
	ws.SetPongHandler(func(string) error { return ws.SetReadDeadline(time.Now().Add(75 * time.Second)) })
	go func() {
		defer close(done)
		// Reading processes control frames. Application messages are not allowed.
		_, _, _ = ws.NextReader()
	}()
	heartbeat := time.NewTicker(30 * time.Second)
	defer heartbeat.Stop()
	for {
		current, changed := d.current()
		_ = ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if ws.WriteJSON(current) != nil {
			return
		}
	wait:
		for {
			select {
			case <-done:
				return
			case <-r.Context().Done():
				return
			case <-changed:
				break wait
			case <-heartbeat.C:
				if ws.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second)) != nil {
					return
				}
			}
		}
	}
}
