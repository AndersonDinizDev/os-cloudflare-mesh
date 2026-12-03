//go:build freebsd

package tun

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

// TUNSIFHEAD enables the 4-byte address-family header. _IOW('t', 96, int).
const tunSIFHead = 0x80047460

const afHeaderLen = 4

const staleDestroyTimeout = 3 * time.Second

func interfaceExists(name string) bool {
	_, err := net.InterfaceByName(name)
	return err == nil
}

func destroyStale() {
	ifaces, err := net.Interfaces()
	if err != nil {
		return
	}

	for _, iface := range ifaces {
		if !strings.HasPrefix(iface.Name, IfNamePrefix) || iface.Flags&net.FlagUp != 0 {
			continue
		}

		ctx, cancel := context.WithTimeout(context.Background(), staleDestroyTimeout)
		_ = exec.CommandContext(ctx, "ifconfig", iface.Name, "destroy").Run()
		cancel()
	}
}

type freebsdDevice struct {
	fd         *os.File
	name       string
	routeOwned bool
	pool       sync.Pool
}

func newPlatform(clientIPv4, clientIPv6, ifName string, mtu int) (Device, error) {
	out, err := exec.Command("ifconfig", "tun", "create").CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("ifconfig tun create: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	created := strings.TrimSpace(string(out))
	if created == "" {
		return nil, errors.New("ifconfig tun create: empty interface name")
	}

	fd, err := os.OpenFile("/dev/"+created, os.O_RDWR, 0)
	if err != nil {
		_ = exec.Command("ifconfig", created, "destroy").Run()
		return nil, fmt.Errorf("open /dev/%s: %w", created, err)
	}

	dev := &freebsdDevice{fd: fd, name: created}
	dev.pool.New = func() any {
		buf := make([]byte, mtu+afHeaderLen)
		return &buf
	}

	fail := func(format string, args ...any) (Device, error) {
		_ = fd.Close()
		_ = exec.Command("ifconfig", dev.name, "destroy").Run()
		return nil, fmt.Errorf(format, args...)
	}

	if err := unix.IoctlSetPointerInt(int(fd.Fd()), tunSIFHead, 1); err != nil {
		return fail("TUNSIFHEAD on %s: %w", created, err)
	}

	destroyStale()
	ifName = uniqueName(ifName, interfaceExists)
	if err := exec.Command("ifconfig", created, "name", ifName).Run(); err != nil {
		return fail("rename %s to %s: %w", created, ifName, err)
	}
	dev.name = ifName

	if err := exec.Command("ifconfig", ifName, "mtu", fmt.Sprintf("%d", mtu)).Run(); err != nil {
		return fail("set MTU on %s: %w", ifName, err)
	}

	if clientIPv4 != "" {
		address, mask, err := parseIPv4(clientIPv4)
		if err != nil {
			return fail("parse IPv4 %q: %w", clientIPv4, err)
		}
		if err := exec.Command("ifconfig", ifName, "inet", address, address, "netmask", mask).Run(); err != nil {
			return fail("set IPv4 on %s: %w", ifName, err)
		}
	}

	if clientIPv6 != "" {
		address, prefix, err := parseIPv6(clientIPv6)
		if err != nil {
			return fail("parse IPv6 %q: %w", clientIPv6, err)
		}
		_ = exec.Command("ifconfig", ifName, "inet6", fmt.Sprintf("%s/%d", address, prefix), "alias").Run()
	}

	if err := exec.Command("ifconfig", ifName, "up").Run(); err != nil {
		return fail("bring up %s: %w", ifName, err)
	}

	owned, err := addMeshRoute(ifName)
	if err != nil {
		return fail("mesh route: %w", err)
	}
	dev.routeOwned = owned

	return dev, nil
}

func addMeshRoute(ifName string) (bool, error) {
	out, err := exec.Command("/sbin/route", "add", "-net", MeshRange, "-interface", ifName).CombinedOutput()
	if err == nil {
		return true, nil
	}
	if !strings.Contains(string(out), "File exists") {
		return false, fmt.Errorf("route add %s: %w (%s)", MeshRange, err, strings.TrimSpace(string(out)))
	}

	current, getErr := exec.Command("/sbin/route", "-n", "get", "100.96.0.1").CombinedOutput()
	if getErr == nil && strings.Contains(string(current), "interface: "+ifName) {
		return true, nil
	}
	return false, fmt.Errorf("route %s already exists on another interface (%s)", MeshRange, strings.TrimSpace(string(current)))
}

func parseIPv4(value string) (address, netmask string, err error) {
	ip, network, parseErr := net.ParseCIDR(value)
	if parseErr != nil {
		ip = net.ParseIP(value)
		if ip == nil {
			return "", "", errors.New("not an IP address")
		}
		network = &net.IPNet{IP: ip, Mask: net.CIDRMask(32, 32)}
	}
	mask := network.Mask
	if len(mask) != net.IPv4len {
		return "", "", errors.New("not an IPv4 prefix")
	}
	return ip.String(), net.IP(mask).String(), nil
}

func parseIPv6(value string) (address string, prefix int, err error) {
	ip, network, parseErr := net.ParseCIDR(value)
	if parseErr != nil {
		ip = net.ParseIP(value)
		if ip == nil || ip.To4() != nil {
			return "", 0, errors.New("not an IPv6 address")
		}
		return ip.String(), 128, nil
	}
	ones, _ := network.Mask.Size()
	return ip.String(), ones, nil
}

func (d *freebsdDevice) Name() string { return d.name }

func (d *freebsdDevice) Read(buf []byte) (int, error) {
	staging := d.pool.Get().(*[]byte)
	defer d.pool.Put(staging)

	n, err := d.fd.Read(*staging)
	if err != nil {
		return 0, err
	}
	if n <= afHeaderLen {
		return 0, nil
	}
	return copy(buf, (*staging)[afHeaderLen:n]), nil
}

func (d *freebsdDevice) Write(pkt []byte) error {
	if len(pkt) == 0 {
		return nil
	}

	af := uint32(unix.AF_INET)
	if pkt[0]>>4 == 6 {
		af = uint32(unix.AF_INET6)
	}

	staging := d.pool.Get().(*[]byte)
	defer d.pool.Put(staging)

	buf := *staging
	if len(pkt)+afHeaderLen > cap(buf) {
		buf = make([]byte, len(pkt)+afHeaderLen)
	} else {
		buf = buf[:len(pkt)+afHeaderLen]
	}

	binary.BigEndian.PutUint32(buf[:afHeaderLen], af)
	copy(buf[afHeaderLen:], pkt)

	_, err := d.fd.Write(buf)
	return err
}

func (d *freebsdDevice) Close() error {
	if d.routeOwned {
		_ = exec.Command("/sbin/route", "delete", "-net", MeshRange, "-interface", d.name).Run()
	}
	_ = exec.Command("ifconfig", d.name, "down").Run()
	return d.fd.Close()
}
