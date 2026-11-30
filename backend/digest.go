package main

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Errors a camera call can end in. The API turns them into the "problem" the UI shows.
var (
	errAuth    = errors.New("the camera refused the user or password")
	errOffline = errors.New("no answer from the camera")
	errCert    = errors.New("the camera's certificate is not trusted")
	// Only for a camera checked with strict set: its login was not an Axis one, so no password was sent.
	errNotAxis = errors.New("the device did not identify itself as an Axis device")
	// Only with strict set: 403 before any password was sent. AXIS OS answers every request so while it
	// blocks a client after failed logins or a flood of requests.
	errBlocked = errors.New("the camera blocks this client for a while")
)

// statusError is an answer other than 200 from call.
type statusError struct {
	method, path string
	code         int
}

func (e *statusError) Error() string {
	return fmt.Sprintf("%s %s: status %d", e.method, e.path, e.code)
}

// axisRealm matches the login realm of an Axis device, "AXIS_" and its serial number (OADM AxisRealm.cs).
var axisRealm = regexp.MustCompile(`realm\s*=\s*"?AXIS_([0-9A-Fa-f]{12})(?:[^0-9A-Za-z]|$)`)

// cameraError is one of the errors above with the transport error behind it. Its text is only the
// plain sentence: Go's transport errors name the URL and the dialled address, and answers reach
// operators, who must not learn camera addresses. errors.Is still finds both.
type cameraError struct{ kind, cause error }

func (e *cameraError) Error() string   { return e.kind.Error() }
func (e *cameraError) Unwrap() []error { return []error{e.kind, e.cause} }

// classify maps a transport error to one of the errors above.
func classify(err error) error {
	if err == nil || errors.Is(err, errAuth) {
		return err
	}
	var certErr *tls.CertificateVerificationError
	var unknown x509.UnknownAuthorityError
	var host x509.HostnameError
	var invalid x509.CertificateInvalidError
	if errors.As(err, &certErr) || errors.As(err, &unknown) || errors.As(err, &host) || errors.As(err, &invalid) {
		return &cameraError{errCert, err}
	}
	var netErr net.Error
	if errors.As(err, &netErr) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, io.EOF) {
		return &cameraError{errOffline, err}
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return &cameraError{errOffline, err} // any other transport failure: no answer, without the URL
	}
	return err
}

// challenge is a parsed "WWW-Authenticate: Digest ..." header, reused for later requests.
type challenge struct {
	realm, nonce, opaque, qop, algorithm string
	nc                                   int
}

var challengeField = regexp.MustCompile(`(\w+)=(?:"([^"]*)"|([^,\s]+))`)

func parseChallenge(headers []string) *challenge {
	for _, h := range headers {
		if len(h) < 7 || !strings.EqualFold(h[:7], "digest ") {
			continue
		}
		c := &challenge{}
		for _, m := range challengeField.FindAllStringSubmatch(h[7:], -1) {
			v := m[2]
			if v == "" {
				v = m[3]
			}
			switch strings.ToLower(m[1]) {
			case "realm":
				c.realm = v
			case "nonce":
				c.nonce = v
			case "opaque":
				c.opaque = v
			case "qop":
				c.qop = v
			case "algorithm":
				c.algorithm = v
			}
		}
		if c.nonce != "" {
			return c
		}
	}
	return nil
}

func hasBasic(headers []string) bool {
	for _, h := range headers {
		if len(h) >= 5 && strings.EqualFold(h[:5], "basic") {
			return true
		}
	}
	return false
}

// authorize builds the Authorization header value for one request.
func (c *challenge) authorize(user, pass, method, uri string) string {
	hash := func(s string) string {
		if strings.HasPrefix(strings.ToUpper(c.algorithm), "SHA-256") {
			sum := sha256.Sum256([]byte(s))
			return hex.EncodeToString(sum[:])
		}
		sum := md5.Sum([]byte(s))
		return hex.EncodeToString(sum[:])
	}
	c.nc++
	nc := fmt.Sprintf("%08x", c.nc)
	raw := make([]byte, 8)
	_, _ = rand.Read(raw)
	cnonce := hex.EncodeToString(raw)
	ha1 := hash(user + ":" + c.realm + ":" + pass)
	if strings.HasSuffix(strings.ToLower(c.algorithm), "-sess") {
		ha1 = hash(ha1 + ":" + c.nonce + ":" + cnonce)
	}
	ha2 := hash(method + ":" + uri)
	auth := false
	for _, q := range strings.Split(c.qop, ",") {
		if strings.TrimSpace(q) == "auth" {
			auth = true
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, `Digest username="%s", realm="%s", nonce="%s", uri="%s"`, user, c.realm, c.nonce, uri)
	if auth {
		fmt.Fprintf(&b, `, qop=auth, nc=%s, cnonce="%s", response="%s"`, nc, cnonce, hash(ha1+":"+c.nonce+":"+nc+":"+cnonce+":auth:"+ha2))
	} else {
		fmt.Fprintf(&b, `, response="%s"`, hash(ha1+":"+c.nonce+":"+ha2))
	}
	if c.opaque != "" {
		fmt.Fprintf(&b, `, opaque="%s"`, c.opaque)
	}
	if c.algorithm != "" {
		fmt.Fprintf(&b, `, algorithm=%s`, c.algorithm)
	}
	return b.String()
}

// camera is one Axis device as the backend reaches it.
type camera struct {
	address string // host or host:port, as the admin typed it
	user    string
	pass    string
	local   bool // the host camera itself: plain HTTP on the loopback address with the ACAP service account
	verify  bool // check the HTTPS certificate
	// strict: a camera not added yet. The password is only sent after a 401 whose realm is an Axis one.
	strict bool
	// serial of a stored camera: a 401 must carry its realm AXIS_<serial> before the password is sent
	// again, so a device that took over the address (DHCP) never gets it.
	serial string

	mu    sync.Mutex
	ch    *challenge
	basic bool // the camera offered only Basic login (AXIS OS 12 over HTTPS can); never used over plain HTTP
	// refusedUntil: the stored account was refused. No request is sent before then (spec: no retries, so
	// the camera does not lock the account); changing the account makes a new camera and clears it.
	refusedUntil time.Time
	// relogin fetches the host camera's service account again after a refusal (it can change).
	relogin func() (user, pass string, err error)
	// guarded: System.PreventDoSAttack is on; sent holds recent requests per method and URL for pace.
	guarded bool
	sent    map[string][]time.Time
}

// refusedFor is how long a refused stored account is left alone before one more try.
const refusedFor = 10 * time.Minute

// A camera with System.PreventDoSAttack on blocks a client for minutes after about five equal requests
// in 30 seconds. For such a camera (guarded) the backend waits instead of sending a fifth.
const (
	paceWindow = 30 * time.Second
	paceBudget = 4
)

func (c *camera) setGuarded(on bool) {
	c.mu.Lock()
	c.guarded = on
	c.mu.Unlock()
}

// pace waits, if needed, until one more request for url keeps the camera under its limit, and books it.
func (c *camera) pace(ctx context.Context, url string) error {
	for {
		c.mu.Lock()
		// The host camera is not paced: its requests come over the loopback address, and bursts there
		// were never blocked on 10.0.0.48 (which has the protection on).
		if !c.guarded || c.local {
			c.mu.Unlock()
			return nil
		}
		if c.sent == nil {
			c.sent = map[string][]time.Time{}
		}
		now := time.Now()
		kept := c.sent[url][:0]
		for _, t := range c.sent[url] {
			if now.Sub(t) < paceWindow {
				kept = append(kept, t)
			}
		}
		c.sent[url] = kept
		if len(kept) < paceBudget {
			c.sent[url] = append(kept, now)
			c.mu.Unlock()
			return nil
		}
		wait := kept[0].Add(paceWindow).Sub(now) + 50*time.Millisecond
		c.mu.Unlock()
		select {
		case <-ctx.Done():
			return &cameraError{errOffline, ctx.Err()}
		case <-time.After(wait):
		}
	}
}

func (c *camera) scheme() string {
	if c.local {
		return "http"
	}
	return "https"
}

// hostPort is the address to dial.
func (c *camera) hostPort() string {
	if _, _, err := net.SplitHostPort(c.address); err == nil {
		return c.address
	}
	if c.local {
		return net.JoinHostPort(strings.Trim(c.address, "[]"), "80")
	}
	return net.JoinHostPort(strings.Trim(c.address, "[]"), "443")
}

func (c *camera) tlsConfig() *tls.Config {
	host, _, _ := net.SplitHostPort(c.hostPort())
	return &tls.Config{InsecureSkipVerify: !c.verify, ServerName: host} //nolint:gosec // off by default on purpose: cameras carry self-signed certificates
}

var transports = struct {
	sync.Mutex
	m map[bool]*http.Transport
}{m: map[bool]*http.Transport{}}

func (c *camera) client() *http.Client {
	transports.Lock()
	defer transports.Unlock()
	t := transports.m[c.verify]
	if t == nil {
		t = &http.Transport{
			Proxy:                 nil,                                        // never through a proxy: the cameras are on the local network
			TLSClientConfig:       &tls.Config{InsecureSkipVerify: !c.verify}, //nolint:gosec // see tlsConfig
			MaxIdleConnsPerHost:   2,
			IdleConnTimeout:       60 * time.Second,
			ResponseHeaderTimeout: 20 * time.Second,
			DialContext:           (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
			TLSHandshakeTimeout:   5 * time.Second,
		}
		transports.m[c.verify] = t
	}
	// Redirects are not followed: Go would carry the Authorization header along, also from https to http.
	return &http.Client{Transport: t, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// authHeader returns the Authorization value for a request, or "" when no challenge is known yet.
func (c *camera) authHeader(method, uri string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.local {
		return "Basic " + basic(c.user, c.pass)
	}
	if c.basic {
		return "Basic " + basic(c.user, c.pass)
	}
	if c.ch == nil {
		return ""
	}
	return c.ch.authorize(c.user, c.pass, method, uri)
}

// learn stores the challenge of a 401 answer. It reports whether a retry makes sense.
func (c *camera) learn(h http.Header) bool {
	headers := h.Values("WWW-Authenticate")
	if ch := parseChallenge(headers); ch != nil {
		c.mu.Lock()
		c.ch, c.basic = ch, false
		c.mu.Unlock()
		return true
	}
	// Digest is preferred; Basic is only taken over HTTPS (OADM VapixClient: "Basic or Digest over HTTPS").
	if hasBasic(headers) && c.scheme() == "https" {
		c.mu.Lock()
		c.basic = true
		c.mu.Unlock()
		return true
	}
	return false
}

// do sends one request and answers the 401 challenge once. The caller closes the body.
func (c *camera) do(ctx context.Context, method, path string, body []byte, contentType string) (*http.Response, error) {
	c.mu.Lock()
	refused := time.Now().Before(c.refusedUntil)
	c.mu.Unlock()
	if refused {
		return nil, errAuth
	}
	for attempt := 0; ; attempt++ {
		if err := c.pace(ctx, method+" "+path); err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, method, c.scheme()+"://"+c.hostPort()+path, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		if a := c.authHeader(method, path); a != "" {
			req.Header.Set("Authorization", a)
		}
		resp, err := c.client().Do(req)
		if err != nil {
			return nil, classify(err)
		}
		if c.strict && attempt == 0 && resp.StatusCode == http.StatusForbidden && req.Header.Get("Authorization") == "" {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
			resp.Body.Close()
			return nil, errBlocked
		}
		if resp.StatusCode != http.StatusUnauthorized {
			return resp, nil
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		resp.Body.Close()
		realm := axisRealm.FindStringSubmatch(strings.Join(resp.Header.Values("WWW-Authenticate"), ", "))
		if c.strict && attempt == 0 && realm == nil {
			return nil, errNotAxis
		}
		if !c.local && c.serial != "" && (realm == nil || !strings.EqualFold(realm[1], c.serial)) {
			return nil, errNotAxis // not this camera any more: its password stays here
		}
		if c.local && attempt == 0 && c.relogin != nil {
			if user, pass, err := c.relogin(); err == nil { // the service account may have changed
				c.mu.Lock()
				c.user, c.pass = user, pass
				c.mu.Unlock()
				continue
			}
		}
		if attempt > 0 || c.local || !c.learn(resp.Header) {
			if !c.strict && !c.local {
				c.mu.Lock()
				c.refusedUntil = time.Now().Add(refusedFor)
				c.mu.Unlock()
			}
			return nil, errAuth
		}
	}
}

// call is do for small answers: it returns the body and treats any status but 200 as an error.
func (c *camera) call(ctx context.Context, method, path string, body []byte, contentType string) ([]byte, http.Header, error) {
	resp, err := c.do(ctx, method, path, body, contentType)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, nil, classify(err)
	}
	if resp.StatusCode != http.StatusOK {
		return data, resp.Header, &statusError{method: method, path: strings.SplitN(path, "?", 2)[0], code: resp.StatusCode}
	}
	return data, resp.Header, nil
}
