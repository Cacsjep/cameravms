package main

import (
	"context"
	"errors"
	"os/exec"
	"regexp"
	"time"
)

// The host camera is reached like any other camera, but over the loopback address VAPIX offers to ACAPs
// and with a service account the camera creates for this app. No credential is entered for it.

const localAddress = "127.0.0.12"

var credentialPattern = regexp.MustCompile(`'([^':]+):([^']+)'`)

// serviceAccount asks the camera for this app's VAPIX service account over D-Bus.
// It needs "com.axis.HTTPConf1.VAPIXServiceAccounts1.GetCredentials" in the manifest's required D-Bus methods.
func serviceAccount(ctx context.Context) (user, pass string, err error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "gdbus", "call", "--system",
		"--dest", "com.axis.HTTPConf1",
		"--object-path", "/com/axis/HTTPConf1/VAPIXServiceAccounts1",
		"--method", "com.axis.HTTPConf1.VAPIXServiceAccounts1.GetCredentials", "cameravms").Output()
	if err != nil {
		return "", "", err
	}
	m := credentialPattern.FindSubmatch(out)
	if m == nil {
		return "", "", errors.New("unexpected answer from the VAPIX service account call")
	}
	return string(m[1]), string(m[2]), nil
}
