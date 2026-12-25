package rescue

import "syscall"

// The level and the name of each option. Package syscall has not all of them
// on this system: the numbers are those of netinet/tcp.h.
var keepAliveOptions = map[string][2]int{
	"on":       {syscall.SOL_SOCKET, syscall.SO_KEEPALIVE},
	"idle":     {syscall.IPPROTO_TCP, 0x10},  // TCP_KEEPALIVE
	"interval": {syscall.IPPROTO_TCP, 0x101}, // TCP_KEEPINTVL
	"count":    {syscall.IPPROTO_TCP, 0x102}, // TCP_KEEPCNT
}
