//go:build !unix && !windows

package main

import "net"

// multicastFrom is not available here; the system picks the interface.
func multicastFrom(*net.UDPConn, net.IP, int) error { return nil }
