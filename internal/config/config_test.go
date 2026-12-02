package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func testNode() *Node {
	return &Node{
		UUID:       "11111111-2222-3333-4444-555555555555",
		DeviceName: "opnsense-node",
		Registration: Registration{
			ID:            "t.01a22cb2-831a-148f-9271-8ffda4985dc0",
			AccountTag:    "0123456789abcdef0123456789abcdef",
			IsConnector:   true,
			ClientIPv4:    "100.96.0.2",
			EndpointV4:    "162.159.197.2",
			Ports:         []int{443, 500, 1701},
			TunnelType:    "masque",
			PeerPublicKey: "-----BEGIN PUBLIC KEY-----\nMFkw\n-----END PUBLIC KEY-----",
		},
	}
}

func TestApplyDefaults(t *testing.T) {
	n := testNode()
	n.ApplyDefaults()

	if n.MTU != DefaultMTU {
		t.Errorf("MTU = %d, want %d", n.MTU, DefaultMTU)
	}
	if n.ReconnectSeconds != 5 {
		t.Errorf("ReconnectSeconds = %d, want 5", n.ReconnectSeconds)
	}
	if want := filepath.Join(RunDir, "cfmesh-"+n.UUID+".pid"); n.PIDFile != want {
		t.Errorf("PIDFile = %q, want %q", n.PIDFile, want)
	}
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name   string
		modify func(*Node)
		want   error
	}{
		{name: "ok", want: nil},
		{
			name:   "no uuid",
			modify: func(n *Node) { n.UUID = "" },
			want:   ErrNoUUID,
		},
		{
			name:   "no registration",
			modify: func(n *Node) { n.Registration = Registration{} },
			want:   ErrNoRegistration,
		},
		{
			name: "no endpoint",
			modify: func(n *Node) {
				n.Registration.EndpointV4 = ""
				n.Registration.EndpointV6 = ""
			},
			want: ErrNoEndpoint,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			node := testNode()
			if tc.modify != nil {
				tc.modify(node)
			}
			if err := node.Validate(); !errors.Is(err, tc.want) {
				t.Errorf("Validate() = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	src := testNode()

	if err := src.Save(dir); err != nil {
		t.Fatalf("config.Node.Save(%q) error = %v, want nil", dir, err)
	}

	path := filepath.Join(dir, src.UUID+".json")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("os.Stat(%q) error = %v, want nil", path, err)
	}
	if perm := info.Mode().Perm(); perm != FileMode {
		t.Errorf("file mode = %o, want %o", perm, FileMode)
	}

	got, err := Load(path)
	if err != nil {
		t.Fatalf("config.Load(%q) error = %v, want nil", path, err)
	}
	if got.UUID != src.UUID || got.Registration.ID != src.Registration.ID {
		t.Errorf("config.Load() = %+v, want UUID %q and Registration.ID %q", got, src.UUID, src.Registration.ID)
	}
	if got.MTU != DefaultMTU {
		t.Errorf("config.Load() MTU = %d, want %d", got.MTU, DefaultMTU)
	}
}

func TestLoadRejectsInvalid(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "broken.json")

	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("Load() of invalid JSON returned no error")
	}

	if _, err := Load(filepath.Join(dir, "missing.json")); err == nil {
		t.Fatal("Load() of missing file returned no error")
	}
}

func TestPathFor(t *testing.T) {
	got := PathFor("abc")
	want := filepath.Join(NodesDir, "abc.json")
	if got != want {
		t.Errorf("PathFor() = %q, want %q", got, want)
	}
}
