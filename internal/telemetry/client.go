// Package telemetry reports tunnel state to the Cloudflare device API.
package telemetry

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/AndersonDinizDev/os-cloudflare-mesh/internal/version"
)

const (
	apiBaseURL     = "https://api.cloudflareclient.com"
	reportPath     = "/v0/accounts/%s/reg/%s/devicestate"
	requestTimeout = 15 * time.Second
	clientPlatform = "linux"
	tunnelType     = "masque"
)

// Client posts device state for one registered node.
type Client struct {
	BaseURL     string
	HTTP        *http.Client
	AccountTag  string
	DeviceID    string
	DeviceToken string
}

// NewClient returns a client for the Cloudflare device API.
func NewClient(accountTag, deviceID, deviceToken string) *Client {
	return &Client{
		BaseURL:     apiBaseURL,
		HTTP:        &http.Client{Timeout: requestTimeout},
		AccountTag:  accountTag,
		DeviceID:    deviceID,
		DeviceToken: deviceToken,
	}
}

// Report is the tunnel state sent with each telemetry call.
type Report struct {
	Connected       bool
	Mode            string
	HandshakeMS     int64
	BytesSent       uint64
	BytesReceived   uint64
	PacketsSent     uint64
	PacketsReceived uint64
}

type deviceState struct {
	Timestamp          string      `json:"timestamp"`
	AccountID          string      `json:"account_id"`
	Status             string      `json:"status"`
	Mode               string      `json:"mode"`
	AlwaysOn           bool        `json:"always_on"`
	RegID              string      `json:"reg_id"`
	ClientVersion      string      `json:"client_version"`
	ClientPlatform     string      `json:"client_platform"`
	HandshakeLatencyMS int64       `json:"handshake_latency_ms"`
	TunnelType         string      `json:"tunnel_type"`
	Upstream           tunnelStats `json:"tunnelStatsUpstream"`
	Downstream         tunnelStats `json:"tunnelStatsDownstream"`
}

type tunnelStats struct {
	PacketsSent  uint64 `json:"packets_sent"`
	PacketsRecvd uint64 `json:"packets_recvd"`
	BytesSent    uint64 `json:"bytes_sent"`
	BytesRecvd   uint64 `json:"bytes_recvd"`
}

// Send posts one report. It is a no-op when the client has no credentials.
func (c *Client) Send(ctx context.Context, report Report) error {
	if c.DeviceToken == "" || c.DeviceID == "" || c.AccountTag == "" {
		return nil
	}

	status := "Disconnected"
	if report.Connected {
		status = "Connected"
	}
	mode := report.Mode
	if mode == "" {
		mode = "warp"
	}

	body := deviceState{
		Timestamp:          time.Now().UTC().Format(time.RFC3339Nano),
		AccountID:          c.AccountTag,
		Status:             status,
		Mode:               mode,
		AlwaysOn:           true,
		RegID:              c.DeviceID,
		ClientVersion:      version.Agent,
		ClientPlatform:     clientPlatform,
		HandshakeLatencyMS: report.HandshakeMS,
		TunnelType:         tunnelType,
		Upstream: tunnelStats{
			PacketsSent: report.PacketsSent,
			BytesSent:   report.BytesSent,
		},
		Downstream: tunnelStats{
			PacketsRecvd: report.PacketsReceived,
			BytesRecvd:   report.BytesReceived,
		},
	}

	encoded, err := json.Marshal(body)
	if err != nil {
		return err
	}

	url := fmt.Sprintf(c.BaseURL+reportPath, c.AccountTag, c.DeviceID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(encoded))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.DeviceToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "cfmesh")

	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: requestTimeout}
	}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("telemetry: %w", err)
	}
	defer resp.Body.Close()

	// The body only enriches the error message, so a read failure is ignored.
	payload, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("telemetry: http %d: %s", resp.StatusCode, strings.TrimSpace(string(payload)))
	}
	return nil
}
