package rescue

import (
	"runtime"
	"syscall"
)

// keepAliveOptions gives the level and the number of each option. The three of
// TCP have other numbers on each system, and package syscall does not name them
// all on every one. They stand here as numbers, so that this is one file that
// is compiled everywhere: scripts/check-go.sh wants no file left out.
var keepAliveOptions = func() map[string][2]int {
	idle, interval, count := 4, 5, 6 // linux: TCP_KEEPIDLE, TCP_KEEPINTVL, TCP_KEEPCNT
	if runtime.GOOS == "darwin" {
		idle, interval, count = 0x10, 0x101, 0x102 // TCP_KEEPALIVE, TCP_KEEPINTVL, TCP_KEEPCNT
	}
	return map[string][2]int{
		"on":       {syscall.SOL_SOCKET, syscall.SO_KEEPALIVE},
		"idle":     {syscall.IPPROTO_TCP, idle},
		"interval": {syscall.IPPROTO_TCP, interval},
		"count":    {syscall.IPPROTO_TCP, count},
	}
}()
