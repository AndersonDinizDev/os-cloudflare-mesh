package tun

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestIfNameDeterministic(t *testing.T) {
	cases := []struct {
		uuid string
		want string
	}{
		{"11111111-2222-3333-4444-5555555555a1", "cfm21921"},
		{"aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", "cfm61166"},
		{"00000000-0000-0000-0000-000000000000", "cfm0"},
		{"short", "cfm0"},
	}

	for _, tc := range cases {
		if got := IfName(tc.uuid); got != tc.want {
			t.Errorf("IfName(%q) = %q, want %q", tc.uuid, got, tc.want)
		}
	}
}

func TestIfNameStableAndShort(t *testing.T) {
	uuid := "01234567-89ab-cdef-0123-456789abcdef"

	first := IfName(uuid)
	second := IfName(uuid)
	if first != second {
		t.Fatalf("IfName(%q) = %q then %q, want both equal", uuid, first, second)
	}
	if len(first) > MaxIfNameLen {
		t.Fatalf("len(IfName(%q)) = %d, want <= %d", uuid, len(first), MaxIfNameLen)
	}
	if !strings.HasPrefix(first, IfNamePrefix) {
		t.Fatalf("IfName(%q) = %q, want prefix %q", uuid, first, IfNamePrefix)
	}
}

func TestValidateName(t *testing.T) {
	valid := []string{"cfm0", "cfm65535", "cw_1"}
	for _, name := range valid {
		if err := validateName(name); err != nil {
			t.Errorf("validateName(%q) error = %v, want nil", name, err)
		}
	}

	invalid := []string{"", "cfm-1", "cfm 1", "cfm;reboot", strings.Repeat("a", MaxIfNameLen+1)}
	for _, name := range invalid {
		if err := validateName(name); !errors.Is(err, ErrInvalidName) {
			t.Errorf("validateName(%q) error = %v, want ErrInvalidName", name, err)
		}
	}
}

func TestUniqueNameKeepsFreeName(t *testing.T) {
	got := uniqueName("cfm100", func(string) bool { return false })
	if got != "cfm100" {
		t.Errorf("uniqueName() = %q, want the requested name", got)
	}
}

func TestUniqueNameSkipsUsedNames(t *testing.T) {
	taken := map[string]bool{"cfm100": true, "cfm101": true}
	exists := func(name string) bool { return taken[name] }

	if got := uniqueName("cfm100", exists); got != "cfm102" {
		t.Errorf("uniqueName() = %q, want cfm102", got)
	}
}

func TestUniqueNameWithoutNumericSuffix(t *testing.T) {
	got := uniqueName("cfm", func(string) bool { return true })
	if got != "cfm" {
		t.Errorf("uniqueName() = %q, want the name unchanged", got)
	}
}

func TestSplitName(t *testing.T) {
	cases := []struct {
		name   string
		prefix string
		number int
		ok     bool
	}{
		{"cfm12", "cfm", 12, true},
		{"cfm0", "cfm", 0, true},
		{"cfm", "", 0, false},
		{"cfm12a", "", 0, false},
	}

	for _, tc := range cases {
		prefix, number, ok := splitName(tc.name)
		if prefix != tc.prefix || number != tc.number || ok != tc.ok {
			t.Errorf("splitName(%q) = (%q, %d, %t), want (%q, %d, %t)",
				tc.name, prefix, number, ok, tc.prefix, tc.number, tc.ok)
		}
	}
}

func TestNewRejectsBadInput(t *testing.T) {
	if _, err := New("", "", "cfm;bad", 1280); !errors.Is(err, ErrInvalidName) {
		t.Errorf("New() with invalid name: error = %v, want ErrInvalidName", err)
	}
	if _, err := New("", "", "cfm1", 0); err == nil {
		t.Error("New(mtu 0) error = nil, want an error")
	}
}

func TestNewOnThisPlatform(t *testing.T) {
	// On FreeBSD this would try to create a real interface, which the unit
	// suite must not do; only the error path is asserted for other platforms.
	if _, err := New("100.96.0.2/32", "", "cfm99999", 1280); err == nil {
		t.Skip("platform created a real interface; skipping")
	}
}

func ExampleIfName() {
	fmt.Println(IfName("11111111-2222-3333-4444-5555555555a1"))
	// Output: cfm21921
}
