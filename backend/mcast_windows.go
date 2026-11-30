//go:build windows

package main

import (
	"net"
	"syscall"
	"unsafe"
)

// multicastFrom makes multicast datagrams sent on c leave through the interface that owns ip, with the
// given TTL. On Windows IP_MULTICAST_IF takes the interface's IPv4 address in network byte order.
func multicastFrom(c *net.UDPConn, ip net.IP, ttl int) error {
	raw, err := c.SyscallConn()
	if err != nil {
		return err
	}
	var a [4]byte
	copy(a[:], ip.To4())
	t := int32(ttl)
	var serr error
	err = raw.Control(func(fd uintptr) {
		h := syscall.Handle(fd)
		if serr = syscall.Setsockopt(h, syscall.IPPROTO_IP, syscall.IP_MULTICAST_IF, &a[0], 4); serr == nil {
			serr = syscall.Setsockopt(h, syscall.IPPROTO_IP, syscall.IP_MULTICAST_TTL, (*byte)(unsafe.Pointer(&t)), 4)
		}
	})
	if err != nil {
		return err
	}
	return serr
}
