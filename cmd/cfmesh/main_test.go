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
	"github.com/AndersonDinizDev/os-cloudflare-mesh/internal/register"
	"github.com/AndersonDinizDev/os-cloudflare-mesh/internal/tun"
	"github.com/AndersonDinizDev/os-cloudflare-mesh/internal/tunnel"
)

func runCLI(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := run(args, strings.NewReader(stdin), &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestVersion(t *testing.T) {
	code, out, _ := runCLI(t, "", "version")
	if code != exitOK {
		t.Fatalf("exit = %d, want %d", code, exitOK)
	}
	if !strings.HasPrefix(out, "cfmesh ") {
		t.Errorf("run(version) stdout = %q, want prefix %q", out, "cfmesh ")
	}
}

func TestNoArgsShowsUsage(t *testing.T) {
	code, _, errOut := runCLI(t, "")
	if code != exitUsage {
		t.Fatalf("exit = %d, want %d", code, exitUsage)
	}
	if !strings.Contains(errOut, "Usage:") {
		t.Errorf("run() stderr = %q, want it to contain %q", errOut, "Usage:")
	}
}

func TestUnknownCommand(t *testing.T) {
	code, _, errOut := runCLI(t, "", "nope")
	if code != exitUsage {
		t.Fatalf("exit = %d, want %d", code, exitUsage)
	}
	if !strings.Contains(errOut, "unknown command") {
		t.Errorf("run(nope) stderr = %q, want it to contain %q", errOut, "unknown command")
	}
}

func tokenPayload() string {
	return base64.StdEncoding.EncodeToString([]byte(
		`{"a":"0123456789abcdef0123456789abcdef","t":"01a22cb2-831a-148f-9271-8ffda4985dc0","s":"topsecret"}`))
}

type fakeRegistrar struct {
	result *register.Result
	err    error
	token  *register.NodeToken
	key    []byte
	device register.DeviceInfo
	calls  int
}

func (f *fakeRegistrar) RegisterNode(_ context.Context, token *register.NodeToken, key []byte, device register.DeviceInfo) (*register.Result, error) {
	f.calls++
	f.token = token
	f.key = key
	f.device = device
	return f.result, f.err
}

// useRegistrar replaces the registrar seams and returns a restore function.
func useRegistrar(t *testing.T, registrar *fakeRegistrar) func() {
	t.Helper()

	origRegistrar, origIdentity := newRegistrar, generateIdentity
	newRegistrar = func() nodeRegistrar { return registrar }
	generateIdentity = func() (*register.KeyPair, error) {
		return &register.KeyPair{
			PrivateKeyPKCS8: []byte("private-key"),
			PublicKeySPKI:   []byte("public-key"),
			CertificateDER:  []byte("certificate"),
		}, nil
	}

	return func() { newRegistrar, generateIdentity = origRegistrar, origIdentity }
}

func successResult() *register.Result {
	return &register.Result{
		RegistrationID: "t.01a22c81-562d-1cbd-a616-1943aebbe640",
		AccountTag:     "0123456789abcdef0123456789abcdef",
		Organization:   "example-team",
		IsConnector:    true,
		ClientIPv4:     "100.96.0.2",
		ClientIPv6:     "2606:4700:cf1:1000::2",
		EndpointV4:     "162.159.197.2",
		EndpointV6:     "2606:4700:102::2",
		Ports:          []int{443, 500},
		PeerPublicKey:  "-----BEGIN PUBLIC KEY-----\nMFkw\n-----END PUBLIC KEY-----",
	}
}

func TestRegisterCreatesNode(t *testing.T) {
	dir := t.TempDir()
	fake := &fakeRegistrar{result: successResult()}
	defer useRegistrar(t, fake)()

	uuid := "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	code, out, errOut := runCLI(t, tokenPayload(), "register", "--uuid", uuid, "--dir", dir, "--name", "fw1")
	if code != exitOK {
		t.Fatalf("exit = %d, want %d (stderr: %s)", code, exitOK, errOut)
	}
	if !strings.Contains(out, "registered") {
		t.Errorf("run(register) stdout = %q, want it to contain %q", out, "registered")
	}
	if fake.calls != 1 {
		t.Fatalf("registrar calls = %d, want 1", fake.calls)
	}
	if fake.device.Name != "fw1" {
		t.Errorf("registered device name = %q, want %q", fake.device.Name, "fw1")
	}
	if string(fake.key) != "public-key" {
		t.Errorf("forwarded public key = %q, want %q", fake.key, "public-key")
	}

	path := filepath.Join(dir, uuid+".json")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("os.Stat(%q) error = %v, want the node file to exist", path, err)
	}
	if perm := info.Mode().Perm(); perm != config.FileMode {
		t.Errorf("file mode = %o, want %o", perm, config.FileMode)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "topsecret") {
		t.Error("saved configuration contains the node token, want it absent")
	}

	node, err := config.Load(path)
	if err != nil {
		t.Fatalf("config.Load(%q) error = %v, want nil", path, err)
	}
	if node.Registration.ID != "t.01a22c81-562d-1cbd-a616-1943aebbe640" {
		t.Errorf("Registration.ID = %q, want %q", node.Registration.ID, "t.01a22c81-562d-1cbd-a616-1943aebbe640")
	}
	if wantKey := base64.StdEncoding.EncodeToString([]byte("private-key")); node.Registration.PrivateKeyDER != wantKey {
		t.Errorf("PrivateKeyDER = %q, want base64 %q", node.Registration.PrivateKeyDER, wantKey)
	}
	if !node.Registration.IsConnector {
		t.Error("Registration.IsConnector = false, want true")
	}
}

func TestRegisterInvalidToken(t *testing.T) {
	dir := t.TempDir()
	fake := &fakeRegistrar{result: successResult()}
	defer useRegistrar(t, fake)()

	code, _, errOut := runCLI(t, "not-a-token", "register", "--uuid", "x", "--dir", dir)
	if code != exitError {
		t.Fatalf("exit = %d, want %d", code, exitError)
	}
	if !strings.Contains(errOut, "invalid node token") {
		t.Errorf("run(register) stderr = %q, want it to contain %q", errOut, "invalid node token")
	}
	if fake.calls != 0 {
		t.Errorf("registrar calls = %d, want 0 for an invalid token", fake.calls)
	}
}

func TestRegisterRequiresUUID(t *testing.T) {
	code, _, errOut := runCLI(t, tokenPayload(), "register", "--dir", t.TempDir())
	if code != exitUsage {
		t.Fatalf("exit = %d, want %d", code, exitUsage)
	}
	if !strings.Contains(errOut, "--uuid is required") {
		t.Errorf("run(register) stderr = %q, want it to contain %q", errOut, "--uuid is required")
	}
}

func TestRegisterPropagatesAPIError(t *testing.T) {
	dir := t.TempDir()
	fake := &fakeRegistrar{err: errors.New("cloudflare api: http 409")}
	defer useRegistrar(t, fake)()

	code, _, errOut := runCLI(t, tokenPayload(), "register", "--uuid", "x", "--dir", dir)
	if code != exitError {
		t.Fatalf("exit = %d, want %d", code, exitError)
	}
	if !strings.Contains(errOut, "409") {
		t.Errorf("run(register) stderr = %q, want it to contain %q", errOut, "409")
	}
}

func TestRegisterFromTokenFile(t *testing.T) {
	dir := t.TempDir()
	tokenPath := filepath.Join(dir, "token.txt")
	if err := os.WriteFile(tokenPath, []byte(tokenPayload()+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	fake := &fakeRegistrar{result: successResult()}
	defer useRegistrar(t, fake)()

	code, _, errOut := runCLI(t, "", "register", "--uuid", "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
		"--dir", dir, "--token-file", tokenPath)
	if code != exitOK {
		t.Fatalf("exit = %d, want %d (stderr: %s)", code, exitOK, errOut)
	}
	if fake.token == nil || fake.token.AccountTag != "0123456789abcdef0123456789abcdef" {
		t.Errorf("registrar token = %v, want AccountTag %q", fake.token, "0123456789abcdef0123456789abcdef")
	}
}

func TestDaemonRequiresConfig(t *testing.T) {
	code, _, errOut := runCLI(t, "", "daemon")
	if code != exitUsage {
		t.Fatalf("exit = %d, want %d", code, exitUsage)
	}
	if !strings.Contains(errOut, "--config is required") {
		t.Errorf("run(daemon) stderr = %q, want it to contain %q", errOut, "--config is required")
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

	restore := usePlatform(t)
	defer restore()

	code, out, _ := runCLI(t, "", "daemon", "--config", filepath.Join(dir, node.UUID+".json"))
	if code != exitOK {
		t.Fatalf("exit = %d, want %d", code, exitOK)
	}
	if !strings.Contains(out, "cfm48879") {
		t.Errorf("run(daemon) stdout = %q, want it to contain %q", out, "cfm48879")
	}
	if !strings.Contains(out, "stopped") {
		t.Errorf("run(daemon) stdout = %q, want it to contain %q", out, "stopped")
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

	code, _, errOut := runCLI(t, "", "daemon", "--config", filepath.Join(dir, node.UUID+".json"))
	if code != exitError {
		t.Fatalf("exit = %d, want %d", code, exitError)
	}
	if !strings.Contains(errOut, "no tun here") {
		t.Errorf("run(daemon) stderr = %q, want it to contain %q", errOut, "no tun here")
	}
}

func TestServiceStatusEmpty(t *testing.T) {
	code, out, _ := runCLI(t, "", "service", "status", "--dir", t.TempDir())
	if code != exitOK {
		t.Fatalf("exit = %d, want %d", code, exitOK)
	}
	if !strings.Contains(out, "no nodes configured") {
		t.Errorf("run(service status) stdout = %q, want it to contain %q", out, "no nodes configured")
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

	code, out, _ := runCLI(t, "", "service", "status", "--dir", dir)
	if code != exitOK {
		t.Fatalf("exit = %d, want %d", code, exitOK)
	}
	if !strings.Contains(out, "lab") || !strings.Contains(out, "stopped") {
		t.Errorf("run(service status) stdout = %q, want it to contain %q and %q", out, "lab", "stopped")
	}
}

func TestServiceStartWithoutNodes(t *testing.T) {
	code, out, _ := runCLI(t, "", "service", "start", "--dir", t.TempDir())
	if code != exitOK {
		t.Fatalf("exit = %d, want %d", code, exitOK)
	}
	if !strings.Contains(out, "no nodes configured") {
		t.Errorf("run(service start) stdout = %q, want it to contain %q", out, "no nodes configured")
	}
}

func TestServiceUnknownAction(t *testing.T) {
	code, _, errOut := runCLI(t, "", "service", "wat", "--dir", t.TempDir())
	if code != exitUsage {
		t.Fatalf("exit = %d, want %d", code, exitUsage)
	}
	if !strings.Contains(errOut, "unknown service action") {
		t.Errorf("run(service wat) stderr = %q, want it to contain %q", errOut, "unknown service action")
	}
}

// fakeDevice satisfies tun.Device without touching the system.
type fakeDevice struct{ name string }

func (d *fakeDevice) Name() string             { return d.name }
func (d *fakeDevice) MTU() int                 { return 1280 }
func (d *fakeDevice) Read([]byte) (int, error) { return 0, io.EOF }
func (d *fakeDevice) Write([]byte) error       { return nil }
func (d *fakeDevice) Close() error             { return nil }

type fakeDialer struct{}

func (d *fakeDialer) Dial(context.Context) (tunnel.Conn, error) {
	return nil, errors.New("no network in tests")
}

func usePlatform(t *testing.T) func() {
	t.Helper()

	origDevice, origDialer, origMaintain := newDevice, newDialer, maintain

	newDevice = func(_, _, ifName string, _ int) (tun.Device, error) {
		return &fakeDevice{name: ifName}, nil
	}
	newDialer = func(tunnel.Endpoint) (tunnel.Dialer, error) {
		return &fakeDialer{}, nil
	}
	maintain = func(context.Context, tunnel.Config) error { return nil }

	return func() {
		newDevice, newDialer, maintain = origDevice, origDialer, origMaintain
	}
}
