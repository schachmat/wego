//go:build !unix && !windows

package frontends

func osTerminalWidth(_ uintptr) (int, bool) {
	return 0, false
}
