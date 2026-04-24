package websocket

import (
	"net/http"

	"github.com/cauppo/analytics-service/internal/middleware"
	"github.com/gin-gonic/gin"
	ws "github.com/gorilla/websocket"
)

type ManagerLiveHandler struct{}

var managerLiveUpgrader = ws.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
	Subprotocols: []string{middleware.ActiveRoleWebSocketProtocol},
}

func NewManagerLiveHandler() *ManagerLiveHandler {
	return &ManagerLiveHandler{}
}

func (handler *ManagerLiveHandler) Handle(c *gin.Context) {
	conn, err := managerLiveUpgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}

	go func() {
		defer func() { _ = conn.Close() }()
		for {
			if _, _, readErr := conn.ReadMessage(); readErr != nil {
				return
			}
		}
	}()
	}