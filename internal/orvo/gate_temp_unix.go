//go:build !windows

package orvo

// macOS's user temp directory often exceeds AF_UNIX's path limit.
func gateSocketBase(string) (string, error) { return "/tmp", nil }
