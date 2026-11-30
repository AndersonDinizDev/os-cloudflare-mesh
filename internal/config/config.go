// Package config defines the runtime configuration consumed by the cfmesh daemon
// and the persisted enrollment state produced by the register command.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Paths used by the plugin on OPNsense.
const (
	// BaseDir holds per-node configuration and enrollment state.
	BaseDir = "/usr/local/etc/cloudflaremesh"
	// NodesDir holds one JSON file per configured node.
	NodesDir = BaseDir + "/nodes"
	// RunDir holds PID files.
	RunDir = "/var/run"
	// FileMode is the permission used for files containing secrets.
	FileMode os.FileMode = 0o600
	// DirMode is the permission used for directories.
	DirMode os.FileMode = 0o700
)

// DefaultMTU is the MASQUE interface MTU. The Cloudflare node guide recommends
// 1381 bytes; 1280 is the conservative IPv6-safe value.
const DefaultMTU = 1280

// Errors returned while loading or validating a node configuration.
var (
	ErrNoUUID      = errors.New("config: uuid is required")
	ErrNoRegistrat = errors.New("config: registration state is missing")
	ErrNoEndpoint  = errors.New("config: registration has no endpoint")
)

// Registration is the state obtained from the Cloudflare API when the node is
// enrolled. It is written once by the register command and read by the daemon.
type Registration struct {
	ID             string   `json:"id"`
	AccountTag     string   `json:"account_tag"`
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

	// path is the file this node was loaded from; not serialized.
	path string
}

// Path returns the file location of this node configuration.
func (n *Node) Path() string { return n.path }

// Validate checks the fields the daemon depends on.
func (n *Node) Validate() error {
	if n.UUID == "" {
		return ErrNoUUID
	}
	if n.Registration.ID == "" {
		return ErrNoRegistrat
	}
	if n.Registration.EndpointV4 == "" && n.Registration.EndpointV6 == "" {
		return ErrNoEndpoint
	}
	return nil
}

// ApplyDefaults fills optional fields with their standard values.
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

// Save writes the node configuration atomically with restrictive permissions.
// The file contains secrets, so it is never world readable and never partially
// written: a temporary file is renamed over the destination.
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
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}

	n.path = dst
	return os.Rename(tmpName, dst)
}
