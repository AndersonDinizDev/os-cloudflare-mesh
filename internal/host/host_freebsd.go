//go:build freebsd

package host

import (
	"os/exec"
	"strings"

	"golang.org/x/sys/unix"
)

// Read reports the hardware and OS identifiers used when registering the node.
func Read() Info {
	return Info{
		Model:        firstNonEmpty(kenv("smbios.system.product"), sysctl("hw.model")),
		OSVersion:    sysctl("kern.osrelease"),
		Manufacturer: kenv("smbios.system.maker"),
		MachineID:    sysctl("kern.hostuuid"),
	}
}

func sysctl(name string) string {
	value, err := unix.Sysctl(name)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(value)
}

func kenv(name string) string {
	value, err := exec.Command("kenv", name).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(value))
}
