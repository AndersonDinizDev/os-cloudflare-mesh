//go:build !freebsd

package host

func Read() Info { return Info{} }
