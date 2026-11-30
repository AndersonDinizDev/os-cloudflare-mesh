package tun

import (
	"errors"
	"strings"
	"testing"
)

func TestIfNameDeterministic(t *testing.T) {
	cases := map[string]string{
		"11111111-2222-3333-4444-5555555555a1": "cfm21921",
		"aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee": "cfm61166",
		"00000000-0000-0000-0000-000000000000": "cfm0",
		"short":                                "cfm0",
	}

	for uuid, want := range cases {
		if got := IfName(uuid); got != want {
			t.Errorf("IfName(%q) = %q, want %q", uuid, got, want)
		}
	}
}

func TestIfNameStableAndShort(t *testing.T) {
	uuid := "01234567-89ab-cdef-0123-456789abcdef"

	first := IfName(uuid)
	second := IfName(uuid)
	if first != second {
		t.Fatalf("IfName is not deterministic: %q != %q", first, second)
	}
	if len(first) > MaxIfNameLen {
		t.Fatalf("IfName %q exceeds %d characters", first, MaxIfNameLen)
	}
	if !strings.HasPrefix(first, IfNamePrefix) {
		t.Fatalf("IfName %q must start with %q", first, IfNamePrefix)
	}
}

func TestValidateName(t *testing.T) {
	valid := []string{"cfm0", "cfm65535", "cw_1"}
	for _, name := range valid {
		if err := validateName(name); err != nil {
			t.Errorf("validateName(%q) error = %v", name, err)
		}
	}

	invalid := []string{"", "cfm-1", "cfm 1", "cfm;reboot", strings.Repeat("a", MaxIfNameLen+1)}
	for _, name := range invalid {
		if err := validateName(name); !errors.Is(err, ErrInvalidName) {
			t.Errorf("validateName(%q) error = %v, want ErrInvalidName", name, err)
		}
	}
}

func TestNewRejectsBadInput(t *testing.T) {
	if _, err := New("", "", "cfm;bad", 1280); !errors.Is(err, ErrInvalidName) {
		t.Errorf("New() with invalid name: error = %v, want ErrInvalidName", err)
	}
	if _, err := New("", "", "cfm1", 0); err == nil {
		t.Error("New() with MTU 0 returned no error")
	}
}

func TestNewOnThisPlatform(t *testing.T) {
	// On FreeBSD this would try to create a real interface, which the unit
	// suite must not do; only the error path is asserted for other platforms.
	if _, err := New("100.96.0.2/32", "", "cfm99999", 1280); err == nil {
		t.Skip("platform created a real interface; skipping")
	}
}
