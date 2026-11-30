package version

import "testing"

func TestString(t *testing.T) {
	Version, Commit, BuildTime = "1.2.3", "abc123", "2026-11-30T00:00:00Z"

	got := String()
	want := "1.2.3 (abc123, 2026-11-30T00:00:00Z)"
	if got != want {
		t.Fatalf("String() = %q, want %q", got, want)
	}
}
