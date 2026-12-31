package ws

import (
	"net/http"

	"github.com/coder/websocket"
)

// accept, in the demo (cmd/kipitchat/demo_js.go), takes the other end of the page's socket, which it numbered: there is
// no connection to upgrade, and the worker's WebSocket is web/src/demo/socket.ts.
func accept(_ http.ResponseWriter, r *http.Request) (*websocket.Conn, error) {
	c, _, err := websocket.Dial(r.Context(), r.URL.Query().Get("socket"), nil)
	return c, err
}
