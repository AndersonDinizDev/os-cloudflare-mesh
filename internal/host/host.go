// Package host reads the hardware and OS identifiers reported at enrollment.
package host

// Info is the device identity sent to Cloudflare when a node registers.
type Info struct {
	Model        string
	OSVersion    string
	Manufacturer string
	MachineID    string
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
