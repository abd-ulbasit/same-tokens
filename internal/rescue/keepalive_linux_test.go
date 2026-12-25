package rescue

import "syscall"

var keepAliveOptions = map[string][2]int{
	"on":       {syscall.SOL_SOCKET, syscall.SO_KEEPALIVE},
	"idle":     {syscall.IPPROTO_TCP, syscall.TCP_KEEPIDLE},
	"interval": {syscall.IPPROTO_TCP, syscall.TCP_KEEPINTVL},
	"count":    {syscall.IPPROTO_TCP, syscall.TCP_KEEPCNT},
}
