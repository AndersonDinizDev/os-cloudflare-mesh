package telemetry

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AndersonDinizDev/os-cloudflare-mesh/internal/version"
)

func TestSendReportsState(t *testing.T) {
	var gotPath, gotAuth string
	var gotBody map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &gotBody)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	client := NewClient("0123456789abcdef", "01a23892-51f6", "device-token")
	client.BaseURL = srv.URL

	err := client.Send(context.Background(), Report{
		Connected:       true,
		HandshakeMS:     12,
		BytesSent:       1000,
		BytesReceived:   2000,
		PacketsSent:     10,
		PacketsReceived: 20,
	})
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}

	if gotPath != "/v0/accounts/0123456789abcdef/reg/01a23892-51f6/devicestate" {
		t.Errorf("path = %q", gotPath)
	}
	if gotAuth != "Bearer device-token" {
		t.Errorf("Authorization = %q", gotAuth)
	}
	if gotBody["status"] != "Connected" || gotBody["reg_id"] != "01a23892-51f6" {
		t.Errorf("body = %v", gotBody)
	}
	if gotBody["client_version"] != version.Agent || gotBody["tunnel_type"] != "masque" {
		t.Errorf("body = %v", gotBody)
	}
	if gotBody["handshake_latency_ms"] != float64(12) {
		t.Errorf("handshake_latency_ms = %v", gotBody["handshake_latency_ms"])
	}
}

func TestSendNeedsIdentity(t *testing.T) {
	client := NewClient("", "", "")
	if err := client.Send(context.Background(), Report{}); err != nil {
		t.Errorf("Send() without identity = %v, want nil", err)
	}
}

func TestSendReturnsAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"success":false}`))
	}))
	defer srv.Close()

	client := NewClient("a", "d", "t")
	client.BaseURL = srv.URL

	err := client.Send(context.Background(), Report{})
	if err == nil || !strings.Contains(err.Error(), "400") {
		t.Fatalf("Send() error = %v, want an HTTP 400 error", err)
	}
}
