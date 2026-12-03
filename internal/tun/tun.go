// Package tun creates and manages the TUN interface used by the Mesh tunnel.
package tun

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Platform and naming errors returned by New.
var (
	ErrUnsupported = errors.New("tun: unsupported platform")
	ErrInvalidName = errors.New("tun: invalid interface name")
)

// Interface naming limits.
const (
	IfNamePrefix = "cfm"
	MaxIfNameLen = 15
	MeshRange    = "100.96.0.0/12"

	maxNameAttempts = 10
)

// Device is one open TUN interface.
type Device interface {
	Name() string
	Read(buf []byte) (int, error)
	Write(pkt []byte) error
	Close() error
}

// New opens the TUN interface for one node.
func New(clientIPv4, clientIPv6, ifName string, mtu int) (Device, error) {
	if err := validateName(ifName); err != nil {
		return nil, err
	}
	if mtu <= 0 {
		return nil, fmt.Errorf("tun: invalid MTU %d", mtu)
	}
	return newPlatform(clientIPv4, clientIPv6, ifName, mtu)
}

// IfName derives a deterministic interface name from a node UUID.
func IfName(uuid string) string {
	clean := strings.ReplaceAll(uuid, "-", "")
	if len(clean) < 4 {
		return IfNamePrefix + "0"
	}

	value, err := strconv.ParseUint(clean[len(clean)-4:], 16, 16)
	if err != nil {
		return IfNamePrefix + "0"
	}
	return IfNamePrefix + strconv.FormatUint(value, 10)
}

// validateName keeps a bad UUID from reaching exec.Command as an argument.
func validateName(name string) error {
	if name == "" || len(name) > MaxIfNameLen {
		return ErrInvalidName
	}
	for _, r := range name {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '_' {
			return ErrInvalidName
		}
	}
	return nil
}

// uniqueName returns base when it is free, otherwise the first free numeric
// successor within maxNameAttempts.
func uniqueName(base string, exists func(string) bool) string {
	prefix, number, ok := splitName(base)
	if !ok {
		return base
	}

	for i := 0; i <= maxNameAttempts; i++ {
		candidate := prefix + strconv.Itoa(number+i)
		if len(candidate) > MaxIfNameLen {
			continue
		}
		if !exists(candidate) {
			return candidate
		}
	}
	return base
}

func splitName(name string) (prefix string, number int, ok bool) {
	i := len(name)
	for i > 0 && name[i-1] >= '0' && name[i-1] <= '9' {
		i--
	}
	if i == len(name) {
		return "", 0, false
	}

	number, err := strconv.Atoi(name[i:])
	if err != nil {
		return "", 0, false
	}
	return name[:i], number, true
}
