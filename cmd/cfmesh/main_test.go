package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AndersonDinizDev/os-cloudflare-mesh/internal/config"
	"github.com/AndersonDinizDev/os-cloudflare-mesh/internal/tun"
	"github.com/AndersonDinizDev/os-cloudflare-mesh/internal/tunnel"
)

func exec(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := run(args, strings.NewReader(stdin), &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestVersion(t *testing.T) {
	code, out, _ := exec(t, "", "version")
	if code != exitOK {
		t.Fatalf("exit = %d, want %d", code, exitOK)
	}
	if !strings.HasPrefix(out, "cfmesh ") {
		t.Errorf("unexpected output %q", out)
	}
}

func TestNoArgsShowsUsage(t *testing.T) {
	code, _, errOut := exec(t, "")
	if code != exitUsage {
		t.Fatalf("exit = %d, want %d", code, exitUsage)
	}
	if !strings.Contains(errOut, "Usage:") {
		t.Errorf("usage not printed: %q", errOut)
	}
}

func TestUnknownCommand(t *testing.T) {
	code, _, errOut := exec(t, "", "nope")
	if code != exitUsage {
		t.Fatalf("exit = %d, want %d", code, exitUsage)
	}
	if !strings.Contains(errOut, "unknown command") {
		t.Errorf("unexpected error %q", errOut)
	}
}

func tokenPayload() string {
	return base64.StdEncoding.EncodeToString([]byte(
		`{"a":"0123456789abcdef0123456789abcdef","t":"01a22cb2-831a-148f-9271-8ffda4985dc0","s":"topsecret"}`))
}

func TestRegisterFromStdin(t *testing.T) {
	code, out, errOut := exec(t, tokenPayload(), "register")
	if code != exitNotReady {
		t.Fatalf("exit = %d, want %d", code, exitNotReady)
	}
	if !strings.Contains(out, "token ok") {
		t.Errorf("stdout = %q", out)
	}
	if strings.Contains(out+errOut, "topsecret") {
		t.Error("secret leaked to stdout/stderr")
	}
}

func TestRegisterInvalidToken(t *testing.T) {
	code, _, errOut := exec(t, "not-a-token", "register")
	if code != exitError {
		t.Fatalf("exit = %d, want %d", code, exitError)
	}
	if !strings.Contains(errOut, "invalid node token") {
		t.Errorf("unexpected error %q", errOut)
	}
}

func TestDaemonRequiresConfig(t *testing.T) {
	code, _, errOut := exec(t, "", "daemon")
	if code != exitUsage {
		t.Fatalf("exit = %d, want %d", code, exitUsage)
	}
	if !strings.Contains(errOut, "--config is required") {
		t.Errorf("unexpected error %q", errOut)
	}
}

func TestDaemonLoadsNode(t *testing.T) {
	dir := t.TempDir()
	node := &config.Node{
		UUID:    "00000000-0000-0000-0000-00000000beef",
		PIDFile: filepath.Join(dir, "daemon.pid"),
		Registration: config.Registration{
			ID:         "t.01",
			EndpointV4: "162.159.197.2",
		},
	}
	if err := node.Save(dir); err != nil {
		t.Fatal(err)
	}

	restore := stubPlatform(t)
	defer restore()

	code, out, _ := exec(t, "", "daemon", "--config", filepath.Join(dir, node.UUID+".json"))
	if code != exitOK {
		t.Fatalf("exit = %d, want %d", code, exitOK)
	}
	if !strings.Contains(out, "cfm48879") {
		t.Errorf("unexpected interface name in %q", out)
	}
	if !strings.Contains(out, "stopped") {
		t.Errorf("expected a shutdown line, got %q", out)
	}
}

func TestDaemonFailsWithoutDevice(t *testing.T) {
	dir := t.TempDir()
	node := &config.Node{
		UUID:         "cafebabe-0000-0000-0000-000000000000",
		PIDFile:      filepath.Join(dir, "daemon.pid"),
		Registration: config.Registration{ID: "t.01", EndpointV4: "162.159.197.2"},
	}
	if err := node.Save(dir); err != nil {
		t.Fatal(err)
	}

	orig := newDevice
	newDevice = func(_, _, _ string, _ int) (tun.Device, error) {
		return nil, errors.New("no tun here")
	}
	defer func() { newDevice = orig }()

	code, _, errOut := exec(t, "", "daemon", "--config", filepath.Join(dir, node.UUID+".json"))
	if code != exitError {
		t.Fatalf("exit = %d, want %d", code, exitError)
	}
	if !strings.Contains(errOut, "no tun here") {
		t.Errorf("unexpected error %q", errOut)
	}
}

// stubDevice satisfies tun.Device without touching the system.
type stubDevice struct{ name string }

func (d *stubDevice) Name() string             { return d.name }
func (d *stubDevice) MTU() int                 { return 1280 }
func (d *stubDevice) Read([]byte) (int, error) { return 0, io.EOF }
func (d *stubDevice) Write([]byte) error       { return nil }
func (d *stubDevice) Close() error             { return nil }

// stubDialer never connects; Maintain is stubbed in the tests anyway.
type stubDialer struct{}

func (d *stubDialer) Dial(context.Context) (tunnel.Conn, error) {
	return nil, errors.New("no network in tests")
}

// stubPlatform replaces the platform seams and returns a restore function.
func stubPlatform(t *testing.T) func() {
	t.Helper()

	origDevice, origDialer, origMaintain := newDevice, newDialer, maintain

	newDevice = func(_, _, ifName string, _ int) (tun.Device, error) {
		return &stubDevice{name: ifName}, nil
	}
	newDialer = func(tunnel.Endpoint) (tunnel.Dialer, error) {
		return &stubDialer{}, nil
	}
	maintain = func(context.Context, tunnel.Config) error { return nil }

	return func() {
		newDevice, newDialer, maintain = origDevice, origDialer, origMaintain
	}
}

func TestServiceStatusEmpty(t *testing.T) {
	code, out, _ := exec(t, "", "service", "status", "--dir", t.TempDir())
	if code != exitOK {
		t.Fatalf("exit = %d, want %d", code, exitOK)
	}
	if !strings.Contains(out, "no nodes configured") {
		t.Errorf("stdout = %q", out)
	}
}

func TestServiceStatusListsNodes(t *testing.T) {
	dir := t.TempDir()
	node := &config.Node{
		UUID:       "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
		DeviceName: "lab",
		Registration: config.Registration{
			ID:         "t.01",
			EndpointV4: "162.159.197.2",
		},
	}
	if err := node.Save(dir); err != nil {
		t.Fatal(err)
	}

	code, out, _ := exec(t, "", "service", "status", "--dir", dir)
	if code != exitOK {
		t.Fatalf("exit = %d, want %d", code, exitOK)
	}
	if !strings.Contains(out, "lab") || !strings.Contains(out, "stopped") {
		t.Errorf("stdout = %q", out)
	}
}

func TestServiceActionNotImplemented(t *testing.T) {
	code, _, errOut := exec(t, "", "service", "start", "--dir", t.TempDir())
	if code != exitNotReady {
		t.Fatalf("exit = %d, want %d", code, exitNotReady)
	}
	if !strings.Contains(errOut, "phase 2") {
		t.Errorf("unexpected error %q", errOut)
	}
}

func TestMain(m *testing.M) {
	os.Exit(m.Run())
}
