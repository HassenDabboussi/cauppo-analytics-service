package websocket

import (
	"net/http"
	"time"

	"github.com/cauppo/analytics-service/internal/middleware"
	"github.com/gin-gonic/gin"
	ws "github.com/gorilla/websocket"
)

const (
	managerLiveStatusEventType      = "analytics.live_status"
	managerLiveStatusDegraded       = "degraded"
	managerLiveStatusReasonRESTOnly = "REST_SNAPSHOT_ONLY"
)

type managerLiveEnvelope struct {
	Type      string               `json:"type"`
	Timestamp string               `json:"timestamp"`
	Data      managerLiveEventData `json:"data"`
}

type managerLiveEventData struct {
	Status string `json:"status"`
	Reason string `json:"reason"`
}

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

	_ = conn.SetWriteDeadline(time.Now().UTC().Add(5 * time.Second))
	if err := conn.WriteJSON(managerLiveEnvelope{
		Type:      managerLiveStatusEventType,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Data: managerLiveEventData{
			Status: managerLiveStatusDegraded,
			Reason: managerLiveStatusReasonRESTOnly,
		},
	}); err != nil {
		_ = conn.Close()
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
