//go:build !freebsd

package host

// Read reports the hardware and OS identifiers used when registering the node.
// Off FreeBSD there is nothing to read, so the result is empty.
func Read() Info { return Info{} }
