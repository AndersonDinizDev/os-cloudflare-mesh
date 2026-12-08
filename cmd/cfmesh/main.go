package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/AndersonDinizDev/os-cloudflare-mesh/internal/config"
	"github.com/AndersonDinizDev/os-cloudflare-mesh/internal/host"
	"github.com/AndersonDinizDev/os-cloudflare-mesh/internal/register"
	"github.com/AndersonDinizDev/os-cloudflare-mesh/internal/service"
	"github.com/AndersonDinizDev/os-cloudflare-mesh/internal/state"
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
  cfmesh register --uuid <uuid> [--name <device-name>] [--ifname cfm0] [--mtu 1236] [--token-file <path>] [--json]
  cfmesh unregister --uuid <uuid> [--dir <nodes-dir>] [--json]
  cfmesh daemon --config <path>
  cfmesh status [--json] [--uuid <uuid>] [--dir <nodes-dir>]
  cfmesh service <start|stop|restart|status> [--uuid <uuid>] [--dir <nodes-dir>] [--json]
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
	newUnregisterer  = func() nodeUnregisterer { return register.NewClient() }
	generateIdentity = register.GenerateKeyPair
	newServiceRunner = func() *service.Runner { return service.NewRunner(defaultBinaryPath) }
	stateDir         = config.RunDir
)

type nodeRegistrar interface {
	RegisterNode(ctx context.Context, token *register.NodeToken, publicKeySPKI []byte, device register.DeviceInfo) (*register.Result, error)
}

type nodeUnregisterer interface {
	UnregisterNode(ctx context.Context, registrationID, deviceToken string) error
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
	case "unregister":
		return runUnregister(args[1:], stdout, stderr)
	case "daemon":
		return runDaemon(args[1:], stdout, stderr)
	case "status":
		return runService(append([]string{"status"}, args[1:]...), stdout, stderr)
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
	ifname := fs.String("ifname", "", "TUN interface name (default derived from the UUID)")
	mtu := fs.Int("mtu", config.DefaultMTU, "interface MTU")
	tokenFile := fs.String("token-file", "", "file holding the node token (reads stdin when empty)")
	dir := fs.String("dir", config.NodesDir, "directory for node configurations")
	asJSON := fs.Bool("json", false, "print a machine readable result")

	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if *uuid == "" {
		fmt.Fprintln(stderr, "cfmesh: --uuid is required")
		return exitUsage
	}

	token, err := readToken(*tokenFile, stdin)
	if err != nil {
		return reportFailure(stdout, stderr, *asJSON, err)
	}

	identity, err := generateIdentity()
	if err != nil {
		return reportFailure(stdout, stderr, *asJSON, fmt.Errorf("generate identity: %w", err))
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
		return reportFailure(stdout, stderr, *asJSON, err)
	}

	if !result.IsConnector {
		fmt.Fprintf(stderr, "cfmesh: warning: registration is not a connector\n")
	}

	node := &config.Node{
		UUID:          *uuid,
		DeviceName:    *name,
		InterfaceName: *ifname,
		MTU:           *mtu,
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
		return reportFailure(stdout, stderr, *asJSON, fmt.Errorf("save configuration: %w", err))
	}

	message := fmt.Sprintf("node %s registered: id=%s ipv4=%s ipv6=%s endpoint=%s",
		node.UUID, short(result.RegistrationID), result.ClientIPv4, result.ClientIPv6, result.EndpointV4)

	if *asJSON {
		return writeJSON(stdout, stderr, map[string]any{
			"status":   "ok",
			"message":  message,
			"uuid":     node.UUID,
			"ipv4":     result.ClientIPv4,
			"ipv6":     result.ClientIPv6,
			"endpoint": result.EndpointV4,
		})
	}

	fmt.Fprintln(stdout, message)
	return exitOK
}

func runUnregister(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("unregister", flag.ContinueOnError)
	fs.SetOutput(stderr)
	uuid := fs.String("uuid", "", "node UUID used for the configuration file")
	dir := fs.String("dir", config.NodesDir, "directory for node configurations")
	asJSON := fs.Bool("json", false, "print a machine readable result")

	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if *uuid == "" {
		fmt.Fprintln(stderr, "cfmesh: --uuid is required")
		return exitUsage
	}

	node, err := loadNode(*dir, *uuid)
	if err != nil {
		return reportFailure(stdout, stderr, *asJSON, err)
	}

	if pid := service.ReadPID(node.PIDFile); pid > 0 && service.PIDAlive(pid) {
		return reportFailure(stdout, stderr, *asJSON,
			fmt.Errorf("node %s is running (pid %d), stop it first", node.UUID, pid))
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	if err := newUnregisterer().UnregisterNode(ctx, node.Registration.ID, node.Registration.DeviceToken); err != nil {
		return reportFailure(stdout, stderr, *asJSON, err)
	}

	if err := os.Remove(node.ConfigPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return reportFailure(stdout, stderr, *asJSON, fmt.Errorf("remove node file: %w", err))
	}
	if err := state.Remove(state.Path(stateDir, node.UUID)); err != nil {
		return reportFailure(stdout, stderr, *asJSON, fmt.Errorf("remove state file: %w", err))
	}

	if *asJSON {
		return writeJSON(stdout, stderr, map[string]any{
			"status":  "ok",
			"message": fmt.Sprintf("node %s unregistered", node.UUID),
			"uuid":    node.UUID,
		})
	}

	fmt.Fprintf(stdout, "node %s unregistered\n", node.UUID)
	return exitOK
}

func reportFailure(stdout, stderr io.Writer, asJSON bool, err error) int {
	if asJSON {
		return writeJSON(stdout, stderr, map[string]any{
			"status":  "failed",
			"message": err.Error(),
		})
	}

	fmt.Fprintf(stderr, "cfmesh: %v\n", err)
	return exitError
}

func writeJSON(stdout, stderr io.Writer, payload map[string]any) int {
	encoded, err := json.Marshal(payload)
	if err != nil {
		fmt.Fprintf(stderr, "cfmesh: %v\n", err)
		return exitError
	}

	fmt.Fprintln(stdout, string(encoded))
	if payload["status"] == "ok" {
		return exitOK
	}
	return exitError
}

func readToken(path string, stdin io.Reader) (*register.NodeToken, error) {
	var raw string

	if path != "" {
		data, err := os.ReadFile(path) // #nosec G304 -- the operator chooses the token file path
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

	ifName := node.InterfaceName
	if ifName == "" {
		ifName = tun.IfName(node.UUID)
	}
	device, err := newDevice(node.Registration.ClientIPv4, node.Registration.ClientIPv6, ifName, node.MTU)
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

	profileRoutes, ignored := config.RemoteRoutes(node.Registration.IncludeRoutes)
	logf("routes: %d to install, %d ignored", len(profileRoutes), len(ignored))
	routes := tun.NewRoutes(device.Name())
	if err := routes.Apply(profileRoutes); err != nil {
		logf("routes: %v", err)
	}
	defer func() { _ = routes.Remove() }()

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

	statePath := state.Path(stateDir, node.UUID)
	deviceName := device.Name()
	runCtx, stopRun := context.WithCancel(context.Background())
	var writerGroup sync.WaitGroup
	writerGroup.Add(1)
	go func() {
		defer writerGroup.Done()
		(state.Writer{
			Path: statePath,
			Logf: func(format string, args ...any) {
				fmt.Fprintf(stderr, "cfmesh: "+format+"\n", args...)
			},
			Snapshot: func() state.Report {
				snapshot := stats.Snapshot()
				return state.Report{
					UUID:          node.UUID,
					PID:           os.Getpid(),
					Interface:     deviceName,
					Connected:     snapshot.Connected,
					Since:         state.Timestamp(snapshot.Since),
					LastHandshake: state.Timestamp(snapshot.LastHandshake),
					HandshakeMS:   snapshot.HandshakeMS,
					Sessions:      snapshot.Sessions,
					BytesIn:       snapshot.BytesIn,
					BytesOut:      snapshot.BytesOut,
					PacketsIn:     snapshot.PacketsIn,
					PacketsOut:    snapshot.PacketsOut,
					LastError:     snapshot.LastError,
				}
			},
		}).Run(runCtx)
	}()

	fmt.Fprintf(stdout, "node %s: interface %s up, mesh route %s, connecting to %s\n",
		node.UUID, device.Name(), tun.MeshRange, node.Registration.EndpointV4)

	err = maintain(ctx, tunnel.Config{
		Dialer:       dialer,
		Device:       device,
		Stats:        stats,
		LocalV4:      node.Registration.ClientIPv4,
		MTU:          node.MTU,
		InitialDelay: time.Duration(node.ReconnectSeconds) * time.Second,
		Logf:         logf,
	})

	stopRun()
	writerGroup.Wait()
	if err := state.Remove(statePath); err != nil {
		fmt.Fprintf(stderr, "cfmesh: remove state: %v\n", err)
	}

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
	uuid := fs.String("uuid", "", "restrict the action to one node")
	asJSON := fs.Bool("json", false, "print machine readable status")

	if err := fs.Parse(args[1:]); err != nil {
		return exitUsage
	}

	switch action {
	case "status":
		return printStatus(*dir, *uuid, *asJSON, stdout, stderr)
	case "start", "stop", "restart":
		if *uuid != "" {
			return runNodeAction(action, *dir, *uuid, stdout, stderr)
		}
		return runAllNodes(action, *dir, stdout, stderr)
	default:
		fmt.Fprintf(stderr, "cfmesh: unknown service action %q\n", action)
		return exitUsage
	}
}

func writeSummary(stdout, stderr io.Writer, summary string, err error) int {
	fmt.Fprintln(stdout, summary)
	if err != nil {
		fmt.Fprintf(stderr, "cfmesh: %v\n", err)
		return exitError
	}
	return exitOK
}

func runAllNodes(action, dir string, stdout, stderr io.Writer) int {
	runner := newServiceRunner()

	var summary string
	var err error
	switch action {
	case "start":
		summary, err = runner.StartAll(dir)
	case "stop":
		summary, err = runner.StopAll(dir)
	case "restart":
		_, _ = runner.StopAll(dir)
		summary, err = runner.StartAll(dir)
	}
	return writeSummary(stdout, stderr, summary, err)
}

func runNodeAction(action, dir, uuid string, stdout, stderr io.Writer) int {
	node, err := loadNode(dir, uuid)
	if err != nil {
		fmt.Fprintf(stderr, "cfmesh: %v\n", err)
		return exitError
	}

	runner := newServiceRunner()
	switch action {
	case "start":
		err = runner.Start(node)
	case "stop":
		err = runner.Stop(node)
	case "restart":
		if err = runner.Stop(node); err == nil {
			err = runner.Start(node)
		}
	}
	if err != nil {
		fmt.Fprintf(stderr, "cfmesh: %v\n", err)
		return exitError
	}

	fmt.Fprintf(stdout, "%s %s\n", action, node.UUID)
	return exitOK
}

func printStatus(dir, uuid string, asJSON bool, stdout, stderr io.Writer) int {
	reports, err := service.Reports(dir, stateDir, time.Now())
	if err != nil {
		fmt.Fprintf(stderr, "cfmesh: %v\n", err)
		return exitError
	}

	if uuid != "" {
		reports = filterReports(reports, uuid)
		if len(reports) == 0 {
			fmt.Fprintf(stderr, "cfmesh: node %s not found\n", uuid)
			return exitError
		}
	}

	if asJSON {
		payload := struct {
			Nodes []service.Report `json:"nodes"`
		}{Nodes: reports}
		if err := json.NewEncoder(stdout).Encode(payload); err != nil {
			fmt.Fprintf(stderr, "cfmesh: %v\n", err)
			return exitError
		}
		return exitOK
	}

	if len(reports) == 0 {
		fmt.Fprintln(stdout, "no nodes configured")
		return exitOK
	}
	for _, report := range reports {
		fmt.Fprintf(stdout, "%s\t%s\t%s\n", report.UUID, report.Name, report.Status)
	}
	return exitOK
}

func filterReports(reports []service.Report, uuid string) []service.Report {
	filtered := make([]service.Report, 0, 1)
	for _, report := range reports {
		if report.UUID == uuid {
			filtered = append(filtered, report)
		}
	}
	return filtered
}

func loadNode(dir, uuid string) (*config.Node, error) {
	node, err := config.Load(filepath.Join(dir, uuid+".json"))
	if err != nil {
		return nil, fmt.Errorf("load node %s: %w", uuid, err)
	}
	return node, nil
}

func decodeBase64(value string) ([]byte, error) {
	if value == "" {
		return nil, nil
	}
	return base64.StdEncoding.DecodeString(value)
}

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
	return os.WriteFile(path, []byte(strconv.Itoa(os.Getpid())+"\n"), 0o600)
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
