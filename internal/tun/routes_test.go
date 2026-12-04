package tun

import (
	"net/netip"
	"strings"
	"testing"
)

type routeRunner struct {
	calls [][]string
	out   string
	err   error
}

func (f *routeRunner) run(args ...string) (string, error) {
	f.calls = append(f.calls, args)
	return f.out, f.err
}

func TestRoutesApplyAndRemove(t *testing.T) {
	runner := &routeRunner{}
	routes := newRoutes("cfm0", runner.run, nil)

	prefixes := []netip.Prefix{
		netip.MustParsePrefix("10.99.99.0/24"),
		netip.MustParsePrefix("2606:4700:cf1:9000::/64"),
	}
	if err := routes.Apply(prefixes); err != nil {
		t.Fatalf("Apply() = %v, want nil", err)
	}

	wantAdd := [][]string{
		{"add", "-net", "10.99.99.0/24", "-interface", "cfm0"},
		{"add", "-inet6", "2606:4700:cf1:9000::/64", "-interface", "cfm0"},
	}
	if len(runner.calls) != len(wantAdd) {
		t.Fatalf("calls = %v, want %v", runner.calls, wantAdd)
	}
	for i := range wantAdd {
		if strings.Join(runner.calls[i], " ") != strings.Join(wantAdd[i], " ") {
			t.Errorf("call %d = %v, want %v", i, runner.calls[i], wantAdd[i])
		}
	}

	if err := routes.Apply(prefixes); err != nil {
		t.Fatalf("second Apply() = %v, want nil", err)
	}
	if len(runner.calls) != len(wantAdd) {
		t.Fatalf("second Apply added calls: %v", runner.calls)
	}

	runner.calls = nil
	if err := routes.Remove(); err != nil {
		t.Fatalf("Remove() = %v, want nil", err)
	}
	wantDelete := [][]string{
		{"delete", "-net", "10.99.99.0/24"},
		{"delete", "-inet6", "2606:4700:cf1:9000::/64"},
	}
	if len(runner.calls) != len(wantDelete) {
		t.Fatalf("remove calls = %v, want %v", runner.calls, wantDelete)
	}
}

func TestRoutesLeavesExistingRouteAlone(t *testing.T) {
	runner := &routeRunner{}
	lookup := func(string) (string, error) { return "gateway: link#7\ninterface: cfm0", nil }
	routes := newRoutes("cfm0", runner.run, lookup)

	if err := routes.Apply([]netip.Prefix{netip.MustParsePrefix("192.168.100.0/24")}); err != nil {
		t.Fatalf("Apply() = %v, want nil", err)
	}
	if len(runner.calls) != 0 {
		t.Fatalf("calls = %v, want none", runner.calls)
	}

	if err := routes.Remove(); err != nil {
		t.Fatalf("Remove() = %v, want nil", err)
	}
	if len(runner.calls) != 0 {
		t.Fatalf("Remove deleted a route it did not own: %v", runner.calls)
	}
}

func TestRoutesTreatsFileExistsAsPresent(t *testing.T) {
	runner := &routeRunner{out: "route: 10.99.99.0/24: File exists", err: errFake}
	routes := newRoutes("cfm0", runner.run, nil)

	if err := routes.Apply([]netip.Prefix{netip.MustParsePrefix("10.99.99.0/24")}); err != nil {
		t.Fatalf("Apply() = %v, want nil", err)
	}

	runner.calls = nil
	if err := routes.Remove(); err != nil {
		t.Fatalf("Remove() = %v, want nil", err)
	}
	if len(runner.calls) != 0 {
		t.Fatalf("Remove deleted a foreign route: %v", runner.calls)
	}
}

func TestRoutesReturnsOtherErrors(t *testing.T) {
	runner := &routeRunner{out: "route: permission denied", err: errFake}
	routes := newRoutes("cfm0", runner.run, nil)

	err := routes.Apply([]netip.Prefix{netip.MustParsePrefix("10.99.99.0/24")})
	if err == nil {
		t.Fatal("Apply() = nil, want error")
	}
	if !strings.Contains(err.Error(), "10.99.99.0/24") {
		t.Errorf("error = %v, want it to name the prefix", err)
	}
}

var errFake = &fakeError{}

type fakeError struct{}

func (e *fakeError) Error() string { return "exit status 1" }
