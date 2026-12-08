package orvo

import "github.com/wuyongheng2001-lab/Orvo/internal/host"

// gateSocketRoom is what each run adds below the base: `\orvo-gate-` and up
// to ten random digits, then `\control.sock` or a node's `\n-` and 24 hex.
const gateSocketRoom = len(`\orvo-gate-`) + 10 + len(`\n-`) + 24

// Windows AF_UNIX sockets live in a private ASCII directory of the profile,
// outside AppData and Temp where they could not be used or removed (#484).
func gateSocketBase(profile string) (string, error) {
	return host.PrivateSocketDir(profile, gateSocketRoom, true)
}
