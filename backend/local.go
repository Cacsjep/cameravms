package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

// The host camera is reached like any other camera, but over the loopback address VAPIX offers to ACAPs
// and with a service account the camera creates for this app. No credential is entered for it.
// Service-account credentials are only honoured on 127.0.0.12, not on 127.0.0.1.
const localAddress = "127.0.0.12"

// serviceAccount asks the camera for the "default" VAPIX service account over D-Bus. "default", not the
// app name: param.cgi answers 401 to an account asked for under an arbitrary id (seen in the sibling apps).
// It needs "com.axis.HTTPConf1.VAPIXServiceAccounts1.GetCredentials" in the manifest's required D-Bus
// methods. Pure Go, so the build needs no cgo and the camera no gdbus binary.
func serviceAccount(ctx context.Context) (user, pass string, err error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	// A private connection, closed here. The shared dbus.SystemBus() must never be closed: two callers
	// closing it under each other fail with "use of closed network connection".
	conn, err := dbus.ConnectSystemBus(dbus.WithContext(ctx))
	if err != nil {
		return "", "", fmt.Errorf("D-Bus: %w", err)
	}
	defer conn.Close()
	var creds string
	obj := conn.Object("com.axis.HTTPConf1", "/com/axis/HTTPConf1/VAPIXServiceAccounts1")
	if err := obj.CallWithContext(ctx, "com.axis.HTTPConf1.VAPIXServiceAccounts1.GetCredentials", 0, "default").Store(&creds); err != nil {
		return "", "", fmt.Errorf("VAPIX service account: %w", err)
	}
	return parseCredentials(creds)
}

func parseCredentials(s string) (user, pass string, err error) {
	user, pass, ok := strings.Cut(strings.TrimSpace(s), ":")
	if !ok || user == "" || pass == "" {
		return "", "", errors.New("unexpected answer from the VAPIX service account call")
	}
	return user, pass, nil
}
