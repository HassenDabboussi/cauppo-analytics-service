package contract_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/cauppo/analytics-service/internal/middleware"
)

const (
	analyticsActiveRoleWebSocketProtocol          = "cauppo.ws.active-role.v1"
	analyticsActiveRoleWebSocketProofOnlyProtocol = "cauppo.ws.proof-only.v1"
	analyticsBearerProtocolPrefix                 = "cauppo.bearer."
	analyticsSessionProtocolPrefix                = "cauppo.active-role."
)

type analyticsHandshakeErrorEnvelope struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	TraceID string `json:"traceId"`
	Path    string `json:"path"`
}

func TestSprint18Task1AnalyticsActiveRoleWebSocketConsumerContract(t *testing.T) {
	t.Parallel()

	t.Run("manager live analytics requires the shared proof-only carrier instead of query auth", func(t *testing.T) {
		t.Parallel()

		server := httptest.NewServer(newAnalyticsContractRouter(map[string]middleware.AuthClaims{
			"analytics-manager-token": managerClaims("rest-001"),
		}))
		defer server.Close()

		response, err := performAnalyticsWebSocketHandshake(server.URL, "/v1/manager/analytics/live", nil, analyticsCarrierProtocols("analytics-manager-token", "analytics-session-ref-manager"))
		if err != nil {
			t.Fatalf("perform analytics websocket handshake: %v", err)
		}
		defer func() { _ = response.Body.Close() }()

		if response.StatusCode != http.StatusSwitchingProtocols {
			body, _ := io.ReadAll(io.LimitReader(response.Body, 8*1024))
			t.Fatalf("status = %d, want %d; body = %s", response.StatusCode, http.StatusSwitchingProtocols, string(body))
		}

		if got := response.Header.Get("Sec-WebSocket-Protocol"); got != analyticsActiveRoleWebSocketProtocol {
			t.Fatalf("selected subprotocol = %q, want %q", got, analyticsActiveRoleWebSocketProtocol)
		}
	})

	t.Run("owner realtime stays excluded with an explicit upgrade failure envelope", func(t *testing.T) {
		t.Parallel()

		server := httptest.NewServer(newAnalyticsContractRouter(map[string]middleware.AuthClaims{
			"analytics-owner-token": ownerClaims("org-001"),
		}))
		defer server.Close()

		response, err := performAnalyticsWebSocketHandshake(server.URL, "/v1/manager/analytics/live", nil, analyticsCarrierProtocols("analytics-owner-token", "analytics-session-ref-owner"))
		if err != nil {
			t.Fatalf("perform analytics websocket handshake: %v", err)
		}

		envelope := decodeAnalyticsHandshakeErrorEnvelope(t, response)
		if response.StatusCode != http.StatusForbidden {
			t.Fatalf("status = %d, want %d; envelope = %#v", response.StatusCode, http.StatusForbidden, envelope)
		}
		if envelope.Error.Code != "WEBSOCKET_OWNER_REALTIME_FORBIDDEN" {
			t.Fatalf("error.code = %q, want %q", envelope.Error.Code, "WEBSOCKET_OWNER_REALTIME_FORBIDDEN")
		}
		if envelope.Path != "/v1/manager/analytics/live" {
			t.Fatalf("path = %q, want %q", envelope.Path, "/v1/manager/analytics/live")
		}
	})

	t.Run("revoked active-role admission fails closed with the shared envelope", func(t *testing.T) {
		t.Parallel()

		server := httptest.NewServer(newAnalyticsContractRouter(map[string]middleware.AuthClaims{
			"analytics-manager-token": managerClaims("rest-001"),
		}))
		defer server.Close()

		response, err := performAnalyticsWebSocketHandshake(server.URL, "/v1/manager/analytics/live", nil, analyticsCarrierProtocols("analytics-manager-token", "analytics-session-ref-revoked"))
		if err != nil {
			t.Fatalf("perform analytics websocket handshake: %v", err)
		}

		envelope := decodeAnalyticsHandshakeErrorEnvelope(t, response)
		if response.StatusCode != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d; envelope = %#v", response.StatusCode, http.StatusUnauthorized, envelope)
		}
		if envelope.Error.Code != "WEBSOCKET_SESSION_REVOKED" {
			t.Fatalf("error.code = %q, want %q", envelope.Error.Code, "WEBSOCKET_SESSION_REVOKED")
		}
		if envelope.Path != "/v1/manager/analytics/live" {
			t.Fatalf("path = %q, want %q", envelope.Path, "/v1/manager/analytics/live")
		}
	})
}

func performAnalyticsWebSocketHandshake(baseURL string, path string, query url.Values, protocols []string) (*http.Response, error) {
	requestURL, err := url.Parse(baseURL)
	if err != nil {
		return nil, err
	}

	requestURL.Path = path
	if query != nil {
		requestURL.RawQuery = query.Encode()
	} else {
		requestURL.RawQuery = ""
	}

	request, err := http.NewRequest(http.MethodGet, requestURL.String(), nil)
	if err != nil {
		return nil, err
	}

	request.Header.Set("Connection", "Upgrade")
	request.Header.Set("Upgrade", "websocket")
	request.Header.Set("Sec-WebSocket-Version", "13")
	request.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
	request.Header.Set("Sec-WebSocket-Protocol", strings.Join(protocols, ", "))

	return http.DefaultClient.Do(request)
}

func decodeAnalyticsHandshakeErrorEnvelope(t *testing.T, response *http.Response) analyticsHandshakeErrorEnvelope {
	t.Helper()
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode == http.StatusSwitchingProtocols {
		t.Fatalf("expected websocket handshake failure envelope, got successful upgrade")
	}

	body, err := io.ReadAll(io.LimitReader(response.Body, 8*1024))
	if err != nil {
		t.Fatalf("read analytics websocket handshake response: %v", err)
	}

	var envelope analyticsHandshakeErrorEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatalf("decode analytics websocket handshake response %q: %v", string(body), err)
	}

	return envelope
}

func analyticsCarrierProtocols(token string, activeRoleSessionRef string) []string {
	return []string{
		analyticsActiveRoleWebSocketProtocol,
		analyticsBearerProtocolPrefix + token,
		analyticsSessionProtocolPrefix + activeRoleSessionRef,
		analyticsActiveRoleWebSocketProofOnlyProtocol,
	}
}

func analyticsLiveDualCarrierProtocols(token string, activeRoleSessionRef string) []string {
	return []string{
		analyticsActiveRoleWebSocketProtocol,
		analyticsBearerProtocolPrefix + token,
		analyticsSessionProtocolPrefix + activeRoleSessionRef,
	}
}
