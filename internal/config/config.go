// Package config defines the runtime configuration consumed by the daemon and
// the persisted enrollment state produced by the register command.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const (
	// BaseDir is the root directory for node configuration.
	BaseDir = "/usr/local/etc/cloudflaremesh"

	// NodesDir holds one JSON file per node.
	NodesDir = BaseDir + "/nodes"

	// RunDir holds the daemon PID files.
	RunDir = "/var/run"

	// FileMode is the permission bits of a saved node configuration.
	FileMode os.FileMode = 0o600

	// DirMode is the permission bits of the nodes directory.
	DirMode os.FileMode = 0o700

	// DefaultMTU is the interface MTU used when a node does not set one.
	DefaultMTU = 1300
)

// Validation errors returned by Validate.
var (
	ErrNoUUID         = errors.New("config: uuid is required")
	ErrNoRegistration = errors.New("config: registration state is missing")
	ErrNoEndpoint     = errors.New("config: registration has no endpoint")
)

// Registration is the state obtained at enrollment.
type Registration struct {
	ID             string   `json:"id"`
	AccountTag     string   `json:"account_tag"`
	DeviceID       string   `json:"device_id,omitempty"`
	DeviceToken    string   `json:"device_token,omitempty"`
	IsConnector    bool     `json:"is_connector"`
	ClientIPv4     string   `json:"client_ipv4"`
	ClientIPv6     string   `json:"client_ipv6"`
	EndpointV4     string   `json:"endpoint_v4"`
	EndpointV6     string   `json:"endpoint_v6"`
	Ports          []int    `json:"ports"`
	PeerPublicKey  string   `json:"peer_public_key"`
	PrivateKeyDER  string   `json:"private_key_der_b64"`
	CertificateDER string   `json:"certificate_der_b64"`
	TunnelType     string   `json:"tunnel_type"`
	VirtualNetwork string   `json:"virtual_network,omitempty"`
	IncludeRoutes  []string `json:"include_routes,omitempty"`
	Routes         []string `json:"routes,omitempty"`
}

// Node is one Mesh node configured on this firewall.
type Node struct {
	UUID             string       `json:"uuid"`
	DeviceName       string       `json:"device_name"`
	MTU              int          `json:"mtu"`
	ReconnectSeconds int          `json:"reconnect_delay_seconds"`
	AlwaysReconnect  bool         `json:"always_reconnect"`
	PIDFile          string       `json:"pid_file"`
	Registration     Registration `json:"registration"`

	path string
}

// Path returns the file the node was loaded from, or an empty string when the
// node was never saved or loaded.
func (n *Node) Path() string { return n.path }

// ConfigPath returns the file this node is read from.
func (n *Node) ConfigPath() string {
	if n.path != "" {
		return n.path
	}
	return PathFor(n.UUID)
}

// Validate reports whether the node has the fields the daemon needs.
func (n *Node) Validate() error {
	if n.UUID == "" {
		return ErrNoUUID
	}
	if n.Registration.ID == "" {
		return ErrNoRegistration
	}
	if n.Registration.EndpointV4 == "" && n.Registration.EndpointV6 == "" {
		return ErrNoEndpoint
	}
	return nil
}

// ApplyDefaults fills the optional fields with their production defaults.
func (n *Node) ApplyDefaults() {
	if n.MTU == 0 {
		n.MTU = DefaultMTU
	}
	if n.ReconnectSeconds == 0 {
		n.ReconnectSeconds = 5
	}
	if n.PIDFile == "" && n.UUID != "" {
		n.PIDFile = filepath.Join(RunDir, "cfmesh-"+n.UUID+".pid")
	}
}

// PathFor returns the configuration file path for a node UUID.
func PathFor(uuid string) string {
	return filepath.Join(NodesDir, uuid+".json")
}

// Load reads and validates a node configuration from disk.
func Load(path string) (*Node, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var node Node
	if err := json.Unmarshal(data, &node); err != nil {
		return nil, fmt.Errorf("config: parse %s: %w", path, err)
	}
	node.path = path
	node.ApplyDefaults()

	if err := node.Validate(); err != nil {
		return nil, fmt.Errorf("config: %s: %w", path, err)
	}
	return &node, nil
}

// Save writes the node configuration atomically with mode 0600.
func (n *Node) Save(dir string) error {
	n.ApplyDefaults()
	if err := n.Validate(); err != nil {
		return err
	}

	if dir == "" {
		dir = NodesDir
	}
	if err := os.MkdirAll(dir, DirMode); err != nil {
		return err
	}

	data, err := json.MarshalIndent(n, "", "  ")
	if err != nil {
		return err
	}

	dst := filepath.Join(dir, n.UUID+".json")
	tmp, err := os.CreateTemp(dir, ".cfmesh-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if err := tmp.Chmod(FileMode); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}

	n.path = dst
	return os.Rename(tmpName, dst)
}
