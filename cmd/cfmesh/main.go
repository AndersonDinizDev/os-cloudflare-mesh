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
	"github.com/AndersonDinizDev/os-cloudflare-mesh/internal/register"
	"github.com/AndersonDinizDev/os-cloudflare-mesh/internal/service"
	"github.com/AndersonDinizDev/os-cloudflare-mesh/internal/tun"
	"github.com/AndersonDinizDev/os-cloudflare-mesh/internal/tunnel"
	"github.com/AndersonDinizDev/os-cloudflare-mesh/internal/version"
)

// Exit codes are part of the configd contract.
const (
	exitOK       = 0
	exitError    = 1
	exitUsage    = 2
	exitNotReady = 3
)

const usageText = `cfmesh — Cloudflare Mesh backend for OPNsense

Usage:
  cfmesh version
  cfmesh register [--token <token>] [--name <device-name>]
  cfmesh daemon --config <path>
  cfmesh service <start|stop|restart|status> [--dir <nodes-dir>]
`

// Platform seams, replaced in tests.
var (
	newDevice = tun.New
	newDialer = tunnel.NewMasqueDialer
	maintain  = tunnel.Maintain
)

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
	token := fs.String("token", "", "node token (reads stdin when empty)")
	name := fs.String("name", "OPNsense", "device name reported to Cloudflare")

	if err := fs.Parse(args); err != nil {
		return exitUsage
	}

	raw := *token
	if raw == "" {
		data, err := io.ReadAll(io.LimitReader(stdin, 8192))
		if err != nil {
			fmt.Fprintf(stderr, "cfmesh: read token: %v\n", err)
			return exitError
		}
		raw = strings.TrimSpace(string(data))
	}

	parsed, err := register.ParseToken(raw)
	if err != nil {
		fmt.Fprintf(stderr, "cfmesh: %v\n", err)
		return exitError
	}

	// Phase 2 replaces this with the API call.
	fmt.Fprintf(stdout, "token ok: account=%s… tunnel=%s… device=%s\n",
		short(parsed.AccountTag), short(parsed.TunnelID), *name)
	fmt.Fprintln(stderr, "cfmesh: registration API is not implemented yet (phase 2)")
	return exitNotReady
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

	dialer, err := newDialer(tunnel.Endpoint{
		HostV4:         node.Registration.EndpointV4,
		HostV6:         node.Registration.EndpointV6,
		Port:           firstPort(node.Registration.Ports),
		PinnedKeyPEM:   node.Registration.PeerPublicKey,
		PrivateKeyDER:  privateKey,
		CertificateDER: certificate,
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

	fmt.Fprintf(stdout, "node %s: interface %s up, connecting to %s\n",
		node.UUID, device.Name(), node.Registration.EndpointV4)

	err = maintain(ctx, tunnel.Config{
		Dialer:       dialer,
		Device:       device,
		MTU:          node.MTU,
		InitialDelay: reconnectDelay(node.ReconnectSeconds),
		Logf: func(format string, args ...any) {
			fmt.Fprintf(stderr, "cfmesh: "+format+"\n", args...)
		},
	})
	if err != nil {
		fmt.Fprintf(stderr, "cfmesh: %v\n", err)
		return exitError
	}

	fmt.Fprintf(stdout, "node %s: stopped\n", node.UUID)
	return exitOK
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

	nodes, err := service.ListNodes(*dir)
	if err != nil {
		fmt.Fprintf(stderr, "cfmesh: %v\n", err)
		return exitError
	}

	switch action {
	case "status":
		if len(nodes) == 0 {
			fmt.Fprintln(stdout, "no nodes configured")
			return exitOK
		}
		for _, node := range nodes {
			fmt.Fprintf(stdout, "%s\t%s\t%s\n", node.UUID, node.DeviceName, service.NodeStatus(node))
		}
		return exitOK
	case "start", "stop", "restart":
		fmt.Fprintf(stderr, "cfmesh: service %s is not implemented yet (phase 2)\n", action)
		return exitNotReady
	default:
		fmt.Fprintf(stderr, "cfmesh: unknown service action %q\n", action)
		return exitUsage
	}
}

func decodeBase64(value string) ([]byte, error) {
	if value == "" {
		return nil, nil
	}
	return base64.StdEncoding.DecodeString(value)
}

func firstPort(ports []int) int {
	if len(ports) == 0 {
		return tunnel.DefaultPort
	}
	return ports[0]
}

func reconnectDelay(seconds int) time.Duration {
	if seconds <= 0 {
		return tunnel.DefaultInitialDelay
	}
	return time.Duration(seconds) * time.Second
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
