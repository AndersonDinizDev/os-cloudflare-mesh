package service

import (
	"errors"
	"io/fs"
	"time"

	"github.com/AndersonDinizDev/os-cloudflare-mesh/internal/config"
	"github.com/AndersonDinizDev/os-cloudflare-mesh/internal/state"
)

const StateMaxAge = 30 * time.Second

type Report struct {
	UUID            string     `json:"uuid"`
	Name            string     `json:"name"`
	PID             int        `json:"pid"`
	Status          Status     `json:"status"`
	Connected       bool       `json:"connected"`
	Stale           bool       `json:"stale"`
	Interface       string     `json:"interface,omitempty"`
	MeshIPv4        string     `json:"mesh_ipv4,omitempty"`
	MeshIPv6        string     `json:"mesh_ipv6,omitempty"`
	Endpoint        string     `json:"endpoint,omitempty"`
	MTU             int        `json:"mtu"`
	Since           *time.Time `json:"since,omitempty"`
	LastHandshake   *time.Time `json:"last_handshake,omitempty"`
	HandshakeMS     int64      `json:"handshake_ms"`
	Sessions        uint64     `json:"sessions"`
	BytesIn         uint64     `json:"bytes_in"`
	BytesOut        uint64     `json:"bytes_out"`
	PacketsIn       uint64     `json:"packets_in"`
	PacketsOut      uint64     `json:"packets_out"`
	LastError       string     `json:"last_error,omitempty"`
	StateAgeSeconds int64      `json:"state_age_seconds"`
}

func Reports(dir, stateDir string, now time.Time) ([]Report, error) {
	nodes, err := ListNodes(dir)
	if err != nil {
		return nil, err
	}

	reports := make([]Report, 0, len(nodes))
	for _, node := range nodes {
		reports = append(reports, nodeReport(node, stateDir, now))
	}
	return reports, nil
}

func nodeReport(node *config.Node, stateDir string, now time.Time) Report {
	report := Report{
		UUID:     node.UUID,
		Name:     node.DeviceName,
		PID:      ReadPID(node.PIDFile),
		Status:   StatusStopped,
		MTU:      node.MTU,
		MeshIPv4: node.Registration.ClientIPv4,
		MeshIPv6: node.Registration.ClientIPv6,
		Endpoint: node.Registration.EndpointV4,
	}
	if report.Endpoint == "" {
		report.Endpoint = node.Registration.EndpointV6
	}
	if report.PID > 0 && PIDAlive(report.PID) {
		report.Status = StatusRunning
	}

	current, err := state.Read(state.Path(stateDir, node.UUID))
	if errors.Is(err, fs.ErrNotExist) {
		return report
	}
	if err != nil {
		report.LastError = err.Error()
		return report
	}

	age := now.Sub(current.UpdatedAt)
	if age < 0 {
		age = 0
	}

	report.Interface = current.Interface
	report.Connected = current.Connected
	report.Since = current.Since
	report.LastHandshake = current.LastHandshake
	report.HandshakeMS = current.HandshakeMS
	report.Sessions = current.Sessions
	report.BytesIn = current.BytesIn
	report.BytesOut = current.BytesOut
	report.PacketsIn = current.PacketsIn
	report.PacketsOut = current.PacketsOut
	report.LastError = current.LastError
	report.StateAgeSeconds = int64(age / time.Second)
	report.Stale = current.PID != report.PID || report.Status != StatusRunning || age > StateMaxAge

	if report.Stale {
		report.Connected = false
	}
	return report
}
