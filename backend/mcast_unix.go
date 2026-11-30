//go:build unix

package main

import (
	"net"
	"syscall"
)

// multicastFrom makes multicast datagrams sent on c leave through the interface that owns ip, with the
// given TTL. A socket bound to one address does not pick its multicast interface by itself on Linux.
func multicastFrom(c *net.UDPConn, ip net.IP, ttl int) error {
	raw, err := c.SyscallConn()
	if err != nil {
		return err
	}
	var a [4]byte
	copy(a[:], ip.To4())
	var serr error
	err = raw.Control(func(fd uintptr) {
		if serr = syscall.SetsockoptInet4Addr(int(fd), syscall.IPPROTO_IP, syscall.IP_MULTICAST_IF, a); serr == nil {
			serr = syscall.SetsockoptInt(int(fd), syscall.IPPROTO_IP, syscall.IP_MULTICAST_TTL, ttl)
		}
	})
	if err != nil {
		return err
	}
	return serr
}
