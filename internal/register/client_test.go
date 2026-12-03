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
		t.Fatalf("ParseToken() error = %v, want nil", err)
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
		t.Fatalf("Client.RegisterNode() error = %v, want nil", err)
	}

	if wantPath := "/v1/accounts/0123456789abcdef0123456789abcdef/warp_connector"; gotPath != wantPath {
		t.Errorf("request path = %q, want %q", gotPath, wantPath)
	}
	if gotAuth != "Bearer topsecret" {
		t.Errorf("Authorization = %q, want %q", gotAuth, "Bearer topsecret")
	}
	if gotBody["type"] != "linux" || gotBody["key_type"] != "secp256r1" || gotBody["tunnel_type"] != "masque" {
		t.Errorf("body type/key_type/tunnel_type = %v/%v/%v, want linux/secp256r1/masque", gotBody["type"], gotBody["key_type"], gotBody["tunnel_type"])
	}
	if wantKey := base64.StdEncoding.EncodeToString([]byte("spki-bytes")); gotBody["key"] != wantKey {
		t.Errorf("body key = %q, want %q", gotBody["key"], wantKey)
	}
	if gotBody["warp_connector_token"] == "" {
		t.Error("body warp_connector_token is empty, want the node token")
	}
	if gotBody["name"] != "opnsense" || gotBody["model"] != "OPNsense" {
		t.Errorf("body name/model = %v/%v, want opnsense/OPNsense", gotBody["name"], gotBody["model"])
	}
	if gotBody["os_version"] != "15.1-RELEASE-p8" || gotBody["manufacturer"] != "QEMU" {
		t.Errorf("body os_version/manufacturer = %v/%v, want 15.1-RELEASE-p8/QEMU", gotBody["os_version"], gotBody["manufacturer"])
	}
	if gotBody["gateway_device_id"] != "782d8859-cb53-4e1e-882d-f4b3f9eb4ec1" {
		t.Errorf("body gateway_device_id = %q, want %q", gotBody["gateway_device_id"], "782d8859-cb53-4e1e-882d-f4b3f9eb4ec1")
	}
	if gotBody["tos"] == "" {
		t.Error("body tos is empty, want an RFC3339 timestamp")
	}

	if result.RegistrationID != "t.01a22c81-562d-1cbd-a616-1943aebbe640" {
		t.Errorf("result.RegistrationID = %q, want %q", result.RegistrationID, "t.01a22c81-562d-1cbd-a616-1943aebbe640")
	}
	if !result.IsConnector {
		t.Error("result.IsConnector = false, want true")
	}
	if result.ClientIPv4 != "100.96.0.2" || result.ClientIPv6 == "" {
		t.Errorf("result ClientIPv4/IPv6 = %q/%q, want %q and a non-empty IPv6", result.ClientIPv4, result.ClientIPv6, "100.96.0.2")
	}
	if result.EndpointV4 != "162.159.197.2" {
		t.Errorf("result.EndpointV4 = %q, want %q", result.EndpointV4, "162.159.197.2")
	}
	if result.EndpointV6 != "2606:4700:102::2" {
		t.Errorf("result.EndpointV6 = %q, want %q", result.EndpointV6, "2606:4700:102::2")
	}
	if len(result.Ports) != 3 || result.Ports[0] != 443 {
		t.Errorf("result.Ports = %v, want 3 ports starting with 443", result.Ports)
	}
	if result.Organization != "example-team" {
		t.Errorf("result.Organization = %q, want %q", result.Organization, "example-team")
	}
	if len(result.Routes) != 1 || result.Routes[0] != "10.0.0.0/24" {
		t.Errorf("result.Routes = %v, want [10.0.0.0/24]", result.Routes)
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
		t.Errorf("APIError.Status = %d, want %d", apiErr.Status, http.StatusBadRequest)
	}
	if !strings.Contains(apiErr.Error(), "invalid device operating system") {
		t.Errorf("APIError.Error() = %q, want it to contain %q", apiErr.Error(), "invalid device operating system")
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
		t.Errorf("RegisterNode(nil token) error = %v, want ErrInvalidToken", err)
	}
	if _, err := client.RegisterNode(context.Background(), testToken(t), nil, DeviceInfo{Name: "n"}); err == nil {
		t.Error("RegisterNode(empty key) error = nil, want an error")
	}
}

func TestStripHelpers(t *testing.T) {
	if got := stripPort("162.159.197.2:0"); got != "162.159.197.2" {
		t.Errorf("stripPort(%q) = %q, want %q", "162.159.197.2:0", got, "162.159.197.2")
	}
	if got := stripPort("162.159.197.2"); got != "162.159.197.2" {
		t.Errorf("stripPort(%q) = %q, want %q", "162.159.197.2", got, "162.159.197.2")
	}
	if got := stripBrackets("[2606:4700:102::2]:0"); got != "2606:4700:102::2" {
		t.Errorf("stripBrackets(%q) = %q, want %q", "[2606:4700:102::2]:0", got, "2606:4700:102::2")
	}
}

func TestUnregisterNode(t *testing.T) {
	var gotMethod, gotPath, gotAuth string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	client := &Client{BaseURL: srv.URL, HTTP: srv.Client()}
	err := client.UnregisterNode(context.Background(), "t.01a22c81-562d-1cbd-a616-1943aebbe640", "device-token")
	if err != nil {
		t.Fatalf("UnregisterNode() error = %v", err)
	}

	if gotMethod != http.MethodDelete {
		t.Errorf("method = %q, want %q", gotMethod, http.MethodDelete)
	}
	if gotPath != "/v0/reg/t.01a22c81-562d-1cbd-a616-1943aebbe640" {
		t.Errorf("path = %q", gotPath)
	}
	if gotAuth != "Bearer device-token" {
		t.Errorf("Authorization = %q", gotAuth)
	}
}

func TestUnregisterNodeStatusCodes(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		body    string
		wantErr bool
	}{
		{name: "ok", status: http.StatusOK, wantErr: false},
		{name: "no content", status: http.StatusNoContent, wantErr: false},
		{name: "already gone", status: http.StatusNotFound, wantErr: false},
		{
			name:    "unauthorized",
			status:  http.StatusUnauthorized,
			body:    `{"errors":[{"message":"invalid token"}]}`,
			wantErr: true,
		},
		{name: "server error", status: http.StatusInternalServerError, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
				if tt.body != "" {
					_, _ = w.Write([]byte(tt.body))
				}
			}))
			defer srv.Close()

			client := &Client{BaseURL: srv.URL, HTTP: srv.Client()}
			err := client.UnregisterNode(context.Background(), "t.01", "device-token")
			if gotErr := err != nil; gotErr != tt.wantErr {
				t.Fatalf("UnregisterNode() error = %v, want error presence = %t", err, tt.wantErr)
			}

			if tt.name == "unauthorized" {
				var apiErr *APIError
				if !errors.As(err, &apiErr) {
					t.Fatalf("UnregisterNode() error = %T, want *APIError", err)
				}
				if apiErr.Status != http.StatusUnauthorized {
					t.Errorf("APIError.Status = %d, want %d", apiErr.Status, http.StatusUnauthorized)
				}
				if len(apiErr.Messages) != 1 || apiErr.Messages[0] != "invalid token" {
					t.Errorf("APIError.Messages = %v", apiErr.Messages)
				}
			}
		})
	}
}

func TestUnregisterNodeValidation(t *testing.T) {
	client := &Client{BaseURL: "http://127.0.0.1:1"}

	if err := client.UnregisterNode(context.Background(), "", "token"); err == nil {
		t.Error("UnregisterNode() accepted an empty registration id")
	}
	if err := client.UnregisterNode(context.Background(), "t.01", ""); err == nil {
		t.Error("UnregisterNode() accepted an empty device token")
	}
}
