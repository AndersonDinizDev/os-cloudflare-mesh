package host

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
