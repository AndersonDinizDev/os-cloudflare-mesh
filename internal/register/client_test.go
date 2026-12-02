package register

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const successBody = `{
  "result": {
    "id": "t.01a22c81-562d-1cbd-a616-1943aebbe640",
    "is_connector": true,
    "token": "094187b9-f344-4043-8023-2aad3a6e641b",
    "device_type": "linux",
    "account": {"id": "ee5a42c13a3ff84dd0ed6dff0c322e29", "organization": "example-team"},
    "config": {
      "interface": {"addresses": {"v4": "100.96.0.2", "v6": "2606:4700:cf1:1000::2"}},
      "peers": [{
        "public_key": "-----BEGIN PUBLIC KEY-----\nMFkw\n-----END PUBLIC KEY-----",
        "endpoint": {"v4": "162.159.197.2:0", "v6": "[2606:4700:102::2]:0", "ports": [443, 500, 1701]}
      }]
    },
    "routes": {"ipv4": ["10.0.0.0/24"], "ipv6": []}
  },
  "success": true
}`

func testToken(t *testing.T) *NodeToken {
	t.Helper()
	raw := base64.StdEncoding.EncodeToString([]byte(
		`{"a":"0123456789abcdef0123456789abcdef","t":"01a22cb2-831a-148f-9271-8ffda4985dc0","s":"topsecret"}`))

	token, err := ParseToken(raw)
	if err != nil {
		t.Fatalf("ParseToken() error = %v", err)
	}
	return token
}

func TestRegisterNodeSuccess(t *testing.T) {
	var gotPath, gotAuth string
	var gotBody map[string]string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")

		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &gotBody)

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(successBody))
	}))
	defer srv.Close()

	client := &Client{BaseURL: srv.URL, HTTP: srv.Client()}
	result, err := client.RegisterNode(context.Background(), testToken(t), []byte("spki-bytes"), DeviceInfo{
		Name:         "opnsense",
		Model:        "OPNsense",
		OSVersion:    "15.1-RELEASE-p8",
		Manufacturer: "QEMU",
		MachineID:    "782d8859-cb53-4e1e-882d-f4b3f9eb4ec1",
	})
	if err != nil {
		t.Fatalf("RegisterNode() error = %v", err)
	}

	if gotPath != "/v1/accounts/0123456789abcdef0123456789abcdef/warp_connector" {
		t.Errorf("path = %q", gotPath)
	}
	if gotAuth != "Bearer topsecret" {
		t.Errorf("Authorization = %q", gotAuth)
	}
	if gotBody["type"] != "linux" || gotBody["key_type"] != "secp256r1" || gotBody["tunnel_type"] != "masque" {
		t.Errorf("body = %v", gotBody)
	}
	if gotBody["key"] != base64.StdEncoding.EncodeToString([]byte("spki-bytes")) {
		t.Errorf("key = %q", gotBody["key"])
	}
	if gotBody["warp_connector_token"] == "" {
		t.Error("warp_connector_token was not forwarded")
	}
	if gotBody["name"] != "opnsense" || gotBody["model"] != "OPNsense" {
		t.Errorf("device identity = %v", gotBody)
	}
	if gotBody["os_version"] != "15.1-RELEASE-p8" || gotBody["manufacturer"] != "QEMU" {
		t.Errorf("device hardware = %v", gotBody)
	}
	if gotBody["gateway_device_id"] != "782d8859-cb53-4e1e-882d-f4b3f9eb4ec1" {
		t.Errorf("gateway_device_id = %q", gotBody["gateway_device_id"])
	}
	if gotBody["tos"] == "" {
		t.Error("tos was not sent")
	}

	if result.RegistrationID != "t.01a22c81-562d-1cbd-a616-1943aebbe640" {
		t.Errorf("RegistrationID = %q", result.RegistrationID)
	}
	if !result.IsConnector {
		t.Error("IsConnector = false")
	}
	if result.ClientIPv4 != "100.96.0.2" || result.ClientIPv6 == "" {
		t.Errorf("addresses = %q / %q", result.ClientIPv4, result.ClientIPv6)
	}
	if result.EndpointV4 != "162.159.197.2" {
		t.Errorf("EndpointV4 = %q", result.EndpointV4)
	}
	if result.EndpointV6 != "2606:4700:102::2" {
		t.Errorf("EndpointV6 = %q", result.EndpointV6)
	}
	if len(result.Ports) != 3 || result.Ports[0] != 443 {
		t.Errorf("Ports = %v", result.Ports)
	}
	if result.Organization != "example-team" {
		t.Errorf("Organization = %q", result.Organization)
	}
	if len(result.Routes) != 1 || result.Routes[0] != "10.0.0.0/24" {
		t.Errorf("Routes = %v", result.Routes)
	}
}

func TestRegisterNodeAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"success":false,"errors":[{"message":"invalid device operating system"}]}`))
	}))
	defer srv.Close()

	client := &Client{BaseURL: srv.URL, HTTP: srv.Client()}
	_, err := client.RegisterNode(context.Background(), testToken(t), []byte("k"), DeviceInfo{Name: "opnsense"})

	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %v, want *APIError", err)
	}
	if apiErr.Status != http.StatusBadRequest {
		t.Errorf("Status = %d", apiErr.Status)
	}
	if !strings.Contains(apiErr.Error(), "invalid device operating system") {
		t.Errorf("message = %q", apiErr.Error())
	}
}

func TestRegisterNodeConflict(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"success":false,"errors":[{"message":"public key already in use"}]}`))
	}))
	defer srv.Close()

	client := &Client{BaseURL: srv.URL, HTTP: srv.Client()}
	_, err := client.RegisterNode(context.Background(), testToken(t), []byte("k"), DeviceInfo{Name: "opnsense"})

	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusConflict {
		t.Fatalf("error = %v, want 409 APIError", err)
	}
}

func TestRegisterNodeMalformedResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`not json`))
	}))
	defer srv.Close()

	client := &Client{BaseURL: srv.URL, HTTP: srv.Client()}
	if _, err := client.RegisterNode(context.Background(), testToken(t), []byte("k"), DeviceInfo{Name: "opnsense"}); err == nil {
		t.Fatal("malformed response was accepted")
	}
}

func TestRegisterNodeMissingIdentity(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"result":{"id":"","config":{}}}`))
	}))
	defer srv.Close()

	client := &Client{BaseURL: srv.URL, HTTP: srv.Client()}
	if _, err := client.RegisterNode(context.Background(), testToken(t), []byte("k"), DeviceInfo{Name: "opnsense"}); err == nil {
		t.Fatal("response without id was accepted")
	}
}

func TestRegisterNodeValidation(t *testing.T) {
	client := NewClient()

	if _, err := client.RegisterNode(context.Background(), nil, []byte("k"), DeviceInfo{Name: "n"}); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("nil token: %v", err)
	}
	if _, err := client.RegisterNode(context.Background(), testToken(t), nil, DeviceInfo{Name: "n"}); err == nil {
		t.Error("empty public key was accepted")
	}
}

func TestStripHelpers(t *testing.T) {
	if got := stripPort("162.159.197.2:0"); got != "162.159.197.2" {
		t.Errorf("stripPort = %q", got)
	}
	if got := stripPort("162.159.197.2"); got != "162.159.197.2" {
		t.Errorf("stripPort = %q", got)
	}
	if got := stripBrackets("[2606:4700:102::2]:0"); got != "2606:4700:102::2" {
		t.Errorf("stripBrackets = %q", got)
	}
}
