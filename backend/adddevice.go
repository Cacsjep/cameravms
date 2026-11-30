package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"strings"
	"sync"
	"time"
)

// Adding devices: what Verify found is kept for a while, so Add saves it without asking the camera
// again. AXIS OS blocks a client that requests the same URL more than a few times in 30 seconds, and
// Verify followed by Add would otherwise read basicdeviceinfo.cgi twice in a row.

const verifiedFor = 10 * time.Minute

var verified = struct {
	sync.Mutex
	m map[string]verifiedEntry
}{m: map[string]verifiedEntry{}}

type verifiedEntry struct {
	res verifyResult
	at  time.Time
}

// verifiedKey ties a result to the address and the exact account it was checked with.
func verifiedKey(c connection) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(c.Address) + "\x00" + c.User + "\x00" + c.Password))
	return hex.EncodeToString(sum[:])
}

func rememberVerified(c connection, res verifyResult) {
	verified.Lock()
	defer verified.Unlock()
	for k, v := range verified.m {
		if time.Since(v.at) > verifiedFor {
			delete(verified.m, k)
		}
	}
	verified.m[verifiedKey(c)] = verifiedEntry{res, time.Now()}
}

// takeVerified returns and forgets a recent result for this address and account.
func takeVerified(c connection) (verifyResult, bool) {
	verified.Lock()
	defer verified.Unlock()
	k := verifiedKey(c)
	e, ok := verified.m[k]
	delete(verified.m, k)
	return e.res, ok && time.Since(e.at) < verifiedFor
}

// addMessage says in plain words why a camera could not be verified or added. The texts follow OADM's
// (DiscoveryAuthenticator, DeviceMessages): say what happened and whether a password was sent.
func addMessage(err error) string {
	var dns *net.DNSError
	var status *statusError
	switch {
	case errors.Is(err, errAuth):
		return "Wrong user or password"
	case errors.Is(err, errNotAxis):
		return "This device did not identify itself as an Axis device. No password was sent"
	case errors.Is(err, errBlocked):
		return "The camera blocks this client for a while after failed logins or too many requests. Wait a few minutes, then verify again"
	case errors.Is(err, errCert):
		return "The camera's certificate is not trusted. Install a trusted certificate on it, or turn Verify HTTPS off under General"
	case errors.As(err, &dns):
		return "This hostname could not be resolved. Check it, or use the IP address"
	case errors.Is(err, errOffline):
		return "No answer from this address. Check the address and that the camera is on, and that it answers HTTPS"
	case errors.As(err, &status) && status.code == 404 && strings.HasSuffix(status.path, "basicdeviceinfo.cgi"):
		// AXIS OS before 8.x and some older devices do not have basicdeviceinfo.cgi (OADM VapixDeviceProbe).
		return "AXIS OS too old: this device does not offer basicdeviceinfo.cgi. Update it in its own interface"
	case errors.As(err, &status) && status.code == 403:
		return "The camera refused this account access. Use an administrator account, or wait a few minutes if it blocks this client after failed logins"
	case errors.As(err, &status):
		return "The camera answered with an error (" + err.Error() + ")"
	}
	msg := err.Error()
	if msg != "" {
		msg = strings.ToUpper(msg[:1]) + msg[1:]
	}
	return msg
}

// addedAs returns the name of the registered device with this serial or address, or "".
func (s *server) addedAs(serial, address string) string {
	for _, d := range s.devices() {
		if d.ID == serial || (address != "" && strings.EqualFold(d.Address, address)) {
			return d.Name
		}
	}
	return ""
}

var errDuplicate = errors.New("This camera is already added as ")
