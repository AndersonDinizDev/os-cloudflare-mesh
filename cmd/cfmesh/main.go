// Command cfmesh is the Cloudflare Mesh backend for the OPNsense plugin.
package main

import (
	"context"
	"encoding/base64"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/AndersonDinizDev/os-cloudflare-mesh/internal/config"
	"github.com/AndersonDinizDev/os-cloudflare-mesh/internal/host"
	"github.com/AndersonDinizDev/os-cloudflare-mesh/internal/register"
	"github.com/AndersonDinizDev/os-cloudflare-mesh/internal/service"
	"github.com/AndersonDinizDev/os-cloudflare-mesh/internal/telemetry"
	"github.com/AndersonDinizDev/os-cloudflare-mesh/internal/tun"
	"github.com/AndersonDinizDev/os-cloudflare-mesh/internal/tunnel"
	"github.com/AndersonDinizDev/os-cloudflare-mesh/internal/version"
)

// Exit codes are part of the configd contract.
const (
	exitOK    = 0
	exitError = 1
	exitUsage = 2
)

const usageText = `cfmesh — Cloudflare Mesh backend for OPNsense

Usage:
  cfmesh version
  cfmesh register --uuid <uuid> [--name <device-name>] [--mtu 1300] [--token-file <path>]
  cfmesh daemon --config <path>
  cfmesh service <start|stop|restart|status> [--dir <nodes-dir>]
`

const defaultBinaryPath = "/usr/local/sbin/cfmesh"

const (
	telemetryInterval = 30 * time.Second
	registerTimeout   = 60 * time.Second
)

// Seams replaced in tests.
var (
	newDevice        = tun.New
	newDialer        = tunnel.NewMasqueDialer
	maintain         = tunnel.Maintain
	newRegistrar     = func() nodeRegistrar { return register.NewClient() }
	generateIdentity = register.GenerateKeyPair
	newServiceRunner = func() *service.Runner { return service.NewRunner(defaultBinaryPath) }
)

type nodeRegistrar interface {
	RegisterNode(ctx context.Context, token *register.NodeToken, publicKeySPKI []byte, device register.DeviceInfo) (*register.Result, error)
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usageText)
		return exitUsage
	}

	switch args[0] {
	case "version", "--version", "-v":
		fmt.Fprintf(stdout, "cfmesh %s\n", version.String())
		return exitOK
	case "register":
		return runRegister(args[1:], stdin, stdout, stderr)
	case "daemon":
		return runDaemon(args[1:], stdout, stderr)
	case "service":
		return runService(args[1:], stdout, stderr)
	case "help", "--help", "-h":
		fmt.Fprint(stdout, usageText)
		return exitOK
	default:
		fmt.Fprintf(stderr, "cfmesh: unknown command %q\n\n%s", args[0], usageText)
		return exitUsage
	}
}

func runRegister(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("register", flag.ContinueOnError)
	fs.SetOutput(stderr)
	uuid := fs.String("uuid", "", "node UUID used for the configuration file")
	name := fs.String("name", "OPNsense", "device name reported to Cloudflare")
	mtu := fs.Int("mtu", config.DefaultMTU, "interface MTU")
	tokenFile := fs.String("token-file", "", "file holding the node token (reads stdin when empty)")
	dir := fs.String("dir", config.NodesDir, "directory for node configurations")

	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if *uuid == "" {
		fmt.Fprintln(stderr, "cfmesh: --uuid is required")
		return exitUsage
	}

	token, err := readToken(*tokenFile, stdin)
	if err != nil {
		fmt.Fprintf(stderr, "cfmesh: %v\n", err)
		return exitError
	}

	identity, err := generateIdentity()
	if err != nil {
		fmt.Fprintf(stderr, "cfmesh: generate identity: %v\n", err)
		return exitError
	}

	ctx, cancel := context.WithTimeout(context.Background(), registerTimeout)
	defer cancel()

	info := host.Read()

	result, err := newRegistrar().RegisterNode(ctx, token, identity.PublicKeySPKI, register.DeviceInfo{
		Name:         *name,
		Model:        info.Model,
		OSVersion:    info.OSVersion,
		Manufacturer: info.Manufacturer,
		MachineID:    info.MachineID,
	})
	if err != nil {
		fmt.Fprintf(stderr, "cfmesh: %v\n", err)
		return exitError
	}

	if !result.IsConnector {
		fmt.Fprintf(stderr, "cfmesh: warning: registration is not a connector\n")
	}

	node := &config.Node{
		UUID:       *uuid,
		DeviceName: *name,
		MTU:        *mtu,
		Registration: config.Registration{
			ID:             result.RegistrationID,
			AccountTag:     result.AccountTag,
			DeviceID:       strings.TrimPrefix(result.RegistrationID, "t."),
			DeviceToken:    result.DeviceToken,
			IsConnector:    result.IsConnector,
			ClientIPv4:     result.ClientIPv4,
			ClientIPv6:     result.ClientIPv6,
			EndpointV4:     result.EndpointV4,
			EndpointV6:     result.EndpointV6,
			Ports:          result.Ports,
			PeerPublicKey:  result.PeerPublicKey,
			PrivateKeyDER:  base64.StdEncoding.EncodeToString(identity.PrivateKeyPKCS8),
			CertificateDER: base64.StdEncoding.EncodeToString(identity.CertificateDER),
			TunnelType:     "masque",
			VirtualNetwork: result.VirtualNetwork,
			IncludeRoutes:  result.IncludeRoutes,
			Routes:         result.Routes,
		},
	}

	if err := node.Save(*dir); err != nil {
		fmt.Fprintf(stderr, "cfmesh: save configuration: %v\n", err)
		return exitError
	}

	fmt.Fprintf(stdout, "node %s registered: id=%s ipv4=%s ipv6=%s endpoint=%s\n",
		node.UUID, short(result.RegistrationID), result.ClientIPv4, result.ClientIPv6, result.EndpointV4)
	return exitOK
}

func readToken(path string, stdin io.Reader) (*register.NodeToken, error) {
	var raw string

	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read token file: %w", err)
		}
		raw = strings.TrimSpace(string(data))
	} else {
		data, err := io.ReadAll(io.LimitReader(stdin, 8192))
		if err != nil {
			return nil, fmt.Errorf("read token: %w", err)
		}
		raw = strings.TrimSpace(string(data))
	}

	return register.ParseToken(raw)
}

func runDaemon(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("daemon", flag.ContinueOnError)
	fs.SetOutput(stderr)
	cfgPath := fs.String("config", "", "path to the node configuration file")

	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if *cfgPath == "" {
		fmt.Fprintln(stderr, "cfmesh: --config is required")
		return exitUsage
	}

	node, err := config.Load(*cfgPath)
	if err != nil {
		fmt.Fprintf(stderr, "cfmesh: %v\n", err)
		return exitError
	}

	device, err := newDevice(node.Registration.ClientIPv4, node.Registration.ClientIPv6, tun.IfName(node.UUID), node.MTU)
	if err != nil {
		fmt.Fprintf(stderr, "cfmesh: create interface: %v\n", err)
		return exitError
	}
	defer device.Close()

	privateKey, err := decodeBase64(node.Registration.PrivateKeyDER)
	if err != nil {
		fmt.Fprintf(stderr, "cfmesh: private key: %v\n", err)
		return exitError
	}
	certificate, err := decodeBase64(node.Registration.CertificateDER)
	if err != nil {
		fmt.Fprintf(stderr, "cfmesh: certificate: %v\n", err)
		return exitError
	}

	logf := func(format string, args ...any) {
		fmt.Fprintf(stderr, "cfmesh: "+format+"\n", args...)
	}

	dialer, err := newDialer(tunnel.Endpoint{
		HostV4:         node.Registration.EndpointV4,
		HostV6:         node.Registration.EndpointV6,
		LocalV4:        node.Registration.ClientIPv4,
		LocalV6:        node.Registration.ClientIPv6,
		VirtualNetwork: node.Registration.VirtualNetwork,
		IncludeRoutes:  node.Registration.IncludeRoutes,
		Port:           firstPort(node.Registration.Ports),
		PinnedKeyPEM:   node.Registration.PeerPublicKey,
		PrivateKeyDER:  privateKey,
		CertificateDER: certificate,
		Logf:           logf,
	})
	if err != nil {
		fmt.Fprintf(stderr, "cfmesh: %v\n", err)
		return exitError
	}

	if err := writePID(node.PIDFile); err != nil {
		fmt.Fprintf(stderr, "cfmesh: pid file: %v\n", err)
		return exitError
	}
	defer removePID(node.PIDFile)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	stats := &tunnel.Stats{}
	go reportLoop(ctx, node, stats, stderr)

	fmt.Fprintf(stdout, "node %s: interface %s up, connecting to %s\n",
		node.UUID, device.Name(), node.Registration.EndpointV4)

	err = maintain(ctx, tunnel.Config{
		Dialer:       dialer,
		Device:       device,
		Stats:        stats,
		LocalV4:      node.Registration.ClientIPv4,
		MTU:          node.MTU,
		InitialDelay: time.Duration(node.ReconnectSeconds) * time.Second,
		Logf:         logf,
	})
	if err != nil {
		fmt.Fprintf(stderr, "cfmesh: %v\n", err)
		return exitError
	}

	fmt.Fprintf(stdout, "node %s: stopped\n", node.UUID)
	return exitOK
}

func reportLoop(ctx context.Context, node *config.Node, stats *tunnel.Stats, stderr io.Writer) {
	registration := node.Registration
	if registration.DeviceToken == "" || registration.DeviceID == "" || registration.AccountTag == "" {
		return
	}

	client := telemetry.NewClient(registration.AccountTag, registration.DeviceID, registration.DeviceToken)
	ticker := time.NewTicker(telemetryInterval)
	defer ticker.Stop()

	for {
		snapshot := stats.Snapshot()
		err := client.Send(ctx, telemetry.Report{
			Connected:       snapshot.Connected,
			HandshakeMS:     snapshot.HandshakeMS,
			BytesSent:       snapshot.BytesOut,
			BytesReceived:   snapshot.BytesIn,
			PacketsSent:     snapshot.PacketsOut,
			PacketsReceived: snapshot.PacketsIn,
		})
		if err != nil {
			fmt.Fprintf(stderr, "cfmesh: %v\n", err)
		}

		select {
		case <-ctx.Done():
			stopCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			_ = client.Send(stopCtx, telemetry.Report{})
			cancel()
			return
		case <-ticker.C:
		}
	}
}

func runService(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, "cfmesh: service requires an action (start|stop|restart|status)\n")
		return exitUsage
	}

	action := args[0]
	fs := flag.NewFlagSet("service", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", config.NodesDir, "directory holding node configurations")

	if err := fs.Parse(args[1:]); err != nil {
		return exitUsage
	}

	switch action {
	case "status":
		return printStatus(*dir, stdout, stderr)
	case "start":
		summary, err := newServiceRunner().StartAll(*dir)
		return writeSummary(stdout, stderr, summary, err)
	case "stop":
		summary, err := newServiceRunner().StopAll(*dir)
		return writeSummary(stdout, stderr, summary, err)
	case "restart":
		runner := newServiceRunner()
		_, _ = runner.StopAll(*dir)
		summary, err := runner.StartAll(*dir)
		return writeSummary(stdout, stderr, summary, err)
	default:
		fmt.Fprintf(stderr, "cfmesh: unknown service action %q\n", action)
		return exitUsage
	}
}

// writeSummary prints the runner summary and maps the error to an exit code.
func writeSummary(stdout, stderr io.Writer, summary string, err error) int {
	fmt.Fprintln(stdout, summary)
	if err != nil {
		fmt.Fprintf(stderr, "cfmesh: %v\n", err)
		return exitError
	}
	return exitOK
}

func printStatus(dir string, stdout, stderr io.Writer) int {
	nodes, err := service.ListNodes(dir)
	if err != nil {
		fmt.Fprintf(stderr, "cfmesh: %v\n", err)
		return exitError
	}
	if len(nodes) == 0 {
		fmt.Fprintln(stdout, "no nodes configured")
		return exitOK
	}
	for _, node := range nodes {
		fmt.Fprintf(stdout, "%s\t%s\t%s\n", node.UUID, node.DeviceName, service.NodeStatus(node))
	}
	return exitOK
}

func decodeBase64(value string) ([]byte, error) {
	if value == "" {
		return nil, nil
	}
	return base64.StdEncoding.DecodeString(value)
}

// firstPort returns the first advertised port, or 0 to use the endpoint default.
func firstPort(ports []int) int {
	if len(ports) == 0 {
		return 0
	}
	return ports[0]
}

func writePID(path string) error {
	if path == "" {
		return nil
	}
	return os.WriteFile(path, []byte(strconv.Itoa(os.Getpid())+"\n"), 0o644)
}

func removePID(path string) {
	if path != "" {
		_ = os.Remove(path)
	}
}

func short(s string) string {
	if len(s) > 8 {
		return s[:8]
	}
	return s
}
