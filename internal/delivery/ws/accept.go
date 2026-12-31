//go:build !js

package ws

import (
	"net/http"

	"github.com/coder/websocket"
)

// accept upgrades r to a WebSocket; it has answered when it can't.
func accept(w http.ResponseWriter, r *http.Request) (*websocket.Conn, error) {
	return websocket.Accept(w, r, nil)
}
