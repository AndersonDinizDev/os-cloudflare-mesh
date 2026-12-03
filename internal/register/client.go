package register

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	apiBaseURL      = "https://api.cloudflareclient.com"
	apiPath         = "/v1/accounts/%s/warp_connector"
	regPath         = "/v0/reg/%s"
	apiUserAgent    = "WARP for Android"
	apiClientHeader = "a-6.35-4471"
	keyTypeECDSA    = "secp256r1"
	tunnelTypeMASQ  = "masque"
	deviceTypeLinux = "linux"
	requestTimeout  = 30 * time.Second
)

// APIError is returned when Cloudflare rejects the request.
type APIError struct {
	Status   int
	Messages []string
}

// Error implements the error interface.
func (e *APIError) Error() string {
	if len(e.Messages) == 0 {
		return fmt.Sprintf("cloudflare api: http %d", e.Status)
	}
	return fmt.Sprintf("cloudflare api: http %d: %s", e.Status, strings.Join(e.Messages, "; "))
}

// Result is the subset of the enrollment response the plugin needs.
type Result struct {
	RegistrationID string
	AccountTag     string
	Organization   string
	IsConnector    bool
	DeviceToken    string
	ClientIPv4     string
	ClientIPv6     string
	EndpointV4     string
	EndpointV6     string
	Ports          []int
	PeerPublicKey  string
	Routes         []string
	VirtualNetwork string
	IncludeRoutes  []string
}

// Client talks to the Cloudflare device API.
type Client struct {
	BaseURL string
	HTTP    *http.Client
}

// NewClient returns a client pointed at the production API.
func NewClient() *Client {
	return &Client{
		BaseURL: apiBaseURL,
		HTTP:    &http.Client{Timeout: requestTimeout},
	}
}

// DeviceInfo is the hardware identity sent with the enrollment request.
type DeviceInfo struct {
	Name         string
	Model        string
	OSVersion    string
	Manufacturer string
	MachineID    string
}

type registerRequest struct {
	Key                string `json:"key"`
	KeyType            string `json:"key_type"`
	TunnelType         string `json:"tunnel_type"`
	WarpConnectorToken string `json:"warp_connector_token"`
	Type               string `json:"type"`
	Name               string `json:"name,omitempty"`
	Model              string `json:"model,omitempty"`
	OSVersion          string `json:"os_version,omitempty"`
	Manufacturer       string `json:"manufacturer,omitempty"`
	GatewayDeviceID    string `json:"gateway_device_id,omitempty"`
	TOS                string `json:"tos,omitempty"`
}

type registerResponse struct {
	Result struct {
		ID          string `json:"id"`
		IsConnector bool   `json:"is_connector"`
		Token       string `json:"token"`
		DeviceType  string `json:"device_type"`
		Account     struct {
			ID           string `json:"id"`
			Organization string `json:"organization"`
		} `json:"account"`
		Config struct {
			Interface struct {
				Addresses struct {
					V4 string `json:"v4"`
					V6 string `json:"v6"`
				} `json:"addresses"`
			} `json:"interface"`
			Peers []struct {
				PublicKey string `json:"public_key"`
				Endpoint  struct {
					V4    string `json:"v4"`
					V6    string `json:"v6"`
					Ports []int  `json:"ports"`
				} `json:"endpoint"`
			} `json:"peers"`
		} `json:"config"`
		Routes struct {
			IPv4 []string `json:"ipv4"`
			IPv6 []string `json:"ipv6"`
		} `json:"routes"`
		Policy struct {
			VirtualNetworks struct {
				Default string `json:"default"`
			} `json:"virtual_networks"`
			Include []struct {
				Address string `json:"address"`
			} `json:"include"`
		} `json:"policy"`
	} `json:"result"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
	Success bool `json:"success"`
}

// RegisterNode enrolls this host as a Mesh node and returns the assigned
// addresses and the edge information.
func (c *Client) RegisterNode(ctx context.Context, token *NodeToken, publicKeySPKI []byte, device DeviceInfo) (*Result, error) {
	if token == nil {
		return nil, ErrInvalidToken
	}
	if len(publicKeySPKI) == 0 {
		return nil, errors.New("register: public key is required")
	}

	body := registerRequest{
		Key:                base64.StdEncoding.EncodeToString(publicKeySPKI),
		KeyType:            keyTypeECDSA,
		TunnelType:         tunnelTypeMASQ,
		WarpConnectorToken: token.raw,
		Type:               deviceTypeLinux,
		Name:               device.Name,
		Model:              device.Model,
		OSVersion:          device.OSVersion,
		Manufacturer:       device.Manufacturer,
		GatewayDeviceID:    device.MachineID,
		TOS:                time.Now().UTC().Format(time.RFC3339Nano),
	}

	encoded, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}

	url := fmt.Sprintf(c.BaseURL+apiPath, token.AccountTag)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(encoded))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token.TunnelSecret)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", apiUserAgent)
	req.Header.Set("CF-Client-Version", apiClientHeader)

	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: requestTimeout}
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("register: %w", err)
	}
	defer resp.Body.Close()

	payload, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("register: read body: %w", err)
	}

	var parsed registerResponse
	if len(payload) > 0 {
		if err := json.Unmarshal(payload, &parsed); err != nil && resp.StatusCode == http.StatusOK {
			return nil, fmt.Errorf("register: parse response: %w", err)
		}
	}

	if resp.StatusCode != http.StatusOK {
		apiErr := &APIError{Status: resp.StatusCode}
		for _, item := range parsed.Errors {
			apiErr.Messages = append(apiErr.Messages, item.Message)
		}
		if len(apiErr.Messages) == 0 {
			apiErr.Messages = []string{strings.TrimSpace(string(payload))}
		}
		return nil, apiErr
	}

	result := &Result{
		RegistrationID: parsed.Result.ID,
		AccountTag:     parsed.Result.Account.ID,
		Organization:   parsed.Result.Account.Organization,
		IsConnector:    parsed.Result.IsConnector,
		DeviceToken:    parsed.Result.Token,
		ClientIPv4:     parsed.Result.Config.Interface.Addresses.V4,
		ClientIPv6:     parsed.Result.Config.Interface.Addresses.V6,
		Routes:         append(parsed.Result.Routes.IPv4, parsed.Result.Routes.IPv6...),
		VirtualNetwork: parsed.Result.Policy.VirtualNetworks.Default,
	}

	for _, include := range parsed.Result.Policy.Include {
		if include.Address != "" {
			result.IncludeRoutes = append(result.IncludeRoutes, include.Address)
		}
	}

	if len(parsed.Result.Config.Peers) > 0 {
		peer := parsed.Result.Config.Peers[0]
		result.PeerPublicKey = peer.PublicKey
		result.Ports = peer.Endpoint.Ports
		result.EndpointV4 = stripPort(peer.Endpoint.V4)
		result.EndpointV6 = stripBrackets(peer.Endpoint.V6)
	}

	if result.RegistrationID == "" {
		return nil, errors.New("register: response has no registration id")
	}
	if result.ClientIPv4 == "" && result.ClientIPv6 == "" {
		return nil, errors.New("register: response has no assigned address")
	}

	return result, nil
}

func (c *Client) UnregisterNode(ctx context.Context, registrationID, deviceToken string) error {
	if registrationID == "" {
		return errors.New("register: registration id is required")
	}
	if deviceToken == "" {
		return errors.New("register: device token is required")
	}

	url := c.BaseURL + fmt.Sprintf(regPath, registrationID)
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+deviceToken)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", apiUserAgent)
	req.Header.Set("CF-Client-Version", apiClientHeader)

	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: requestTimeout}
	}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("unregister: %w", err)
	}
	defer resp.Body.Close()

	payload, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("unregister: read body: %w", err)
	}

	switch resp.StatusCode {
	case http.StatusOK, http.StatusNoContent, http.StatusNotFound:
		return nil
	}

	apiErr := &APIError{Status: resp.StatusCode}
	var parsed registerResponse
	if len(payload) > 0 && json.Unmarshal(payload, &parsed) == nil {
		for _, item := range parsed.Errors {
			apiErr.Messages = append(apiErr.Messages, item.Message)
		}
	}
	if len(apiErr.Messages) == 0 {
		apiErr.Messages = []string{strings.TrimSpace(string(payload))}
	}
	return apiErr
}

// stripPort removes the trailing :port from an IPv4 endpoint.
func stripPort(value string) string {
	if value == "" {
		return ""
	}
	if idx := strings.LastIndex(value, ":"); idx != -1 {
		return value[:idx]
	}
	return value
}

func stripBrackets(value string) string {
	value = strings.TrimPrefix(value, "[")
	if idx := strings.Index(value, "]"); idx != -1 {
		return value[:idx]
	}
	return value
}
