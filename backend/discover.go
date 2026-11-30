package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Network search for Axis devices, as the spec asks: a WS-Discovery probe and an mDNS query from the
// host, on every network the host is attached to. Both only reach the host's own subnets. What answers
// is then asked once, without a password, whether it is an Axis device (OADM VapixDeviceProbe: an
// anonymous basicdeviceinfo call, or the AXIS_<serial> realm of its 401).

// Found is one device in the search result (src/api/types.ts).
type Found struct {
	Model    string   `json:"model"`
	Address  string   `json:"address"`
	Serial   string   `json:"serial"`
	Name     string   `json:"name,omitempty"`
	Hostname string   `json:"hostname,omitempty"`
	MAC      string   `json:"mac,omitempty"`
	Firmware string   `json:"firmware,omitempty"`
	Via      []string `json:"via,omitempty"`
	// Added is the name of the registered device with this serial; the UI counts these and hides them.
	Added string `json:"added,omitempty"`
}

var (
	wsGroup   = &net.UDPAddr{IP: net.IPv4(239, 255, 255, 250), Port: 3702}
	mdnsGroup = &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353}
)

// How long the search listens, and when it asks again (OADM's mDNS burst: 0, 1 and 2 seconds).
var (
	searchListen  = 3500 * time.Millisecond
	searchRepeat  = []time.Duration{0, time.Second, 2 * time.Second}
	probeTimeout  = 3 * time.Second
	probeCacheFor = 30 * time.Second
)

func wsProbe(messageID string) []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>` +
		`<e:Envelope xmlns:e="http://www.w3.org/2003/05/soap-envelope" xmlns:w="http://schemas.xmlsoap.org/ws/2004/08/addressing" xmlns:d="http://schemas.xmlsoap.org/ws/2005/04/discovery" xmlns:dn="http://www.onvif.org/ver10/network/wsdl">` +
		`<e:Header><w:MessageID>uuid:` + messageID + `</w:MessageID><w:To>urn:schemas-xmlsoap-org:ws:2005:04:discovery</w:To>` +
		`<w:Action>http://schemas.xmlsoap.org/ws/2005/04/discovery/Probe</w:Action></e:Header>` +
		`<e:Body><d:Probe><d:Types>dn:NetworkVideoTransmitter</d:Types></d:Probe></e:Body></e:Envelope>`)
}

func newUUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b)
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

// ---- WS-Discovery answers ----

type wsMatch struct {
	endpoint string
	ips      []net.IP
	model    string // ONVIF scope onvif://www.onvif.org/hardware/<model>
	name     string // ONVIF scope onvif://www.onvif.org/name/<name>
}

// parseProbeMatches reads a ProbeMatches message. Element names are matched without their namespace.
func parseProbeMatches(data []byte) []wsMatch {
	var env struct {
		Matches []struct {
			Address string `xml:"EndpointReference>Address"`
			Scopes  string `xml:"Scopes"`
			XAddrs  string `xml:"XAddrs"`
		} `xml:"Body>ProbeMatches>ProbeMatch"`
	}
	if xml.Unmarshal(data, &env) != nil {
		return nil
	}
	var out []wsMatch
	for _, m := range env.Matches {
		w := wsMatch{endpoint: strings.TrimSpace(m.Address)}
		for _, x := range strings.Fields(m.XAddrs) {
			if u, err := url.Parse(x); err == nil {
				if ip := net.ParseIP(u.Hostname()).To4(); ip != nil {
					w.ips = append(w.ips, ip)
				}
			}
		}
		for _, sc := range strings.Fields(m.Scopes) {
			const base = "onvif://www.onvif.org/"
			if len(sc) < len(base) || !strings.EqualFold(sc[:len(base)], base) {
				continue
			}
			kind, value, _ := strings.Cut(sc[len(base):], "/")
			if v, err := url.PathUnescape(value); err == nil {
				value = v
			}
			switch strings.ToLower(kind) {
			case "hardware":
				w.model = value
			case "name":
				w.name = value
			}
		}
		out = append(out, w)
	}
	return out
}

// ---- mDNS answers ----

type mdnsInstance struct {
	name     string // friendly name: the instance without " - <serial>"
	serial   string
	hostname string
	ips      []net.IP
	from     net.IP // where the PTR answer came from, used when no A record names an address
}

var trailingSerial = regexp.MustCompile(`(?:^|[^0-9A-Fa-f])([0-9A-Fa-f]{12})$`)

// normalSerial strips separators and returns upper case, or "" when it is not 12 hex digits.
func normalSerial(s string) string {
	s = strings.ToUpper(strings.NewReplacer(":", "", "-", "", ".", "").Replace(strings.TrimSpace(s)))
	if len(s) != 12 {
		return ""
	}
	if _, err := hex.DecodeString(s); err != nil {
		return ""
	}
	return s
}

func macOf(serial string) string {
	if len(serial) != 12 {
		return ""
	}
	parts := make([]string, 6)
	for i := range parts {
		parts[i] = serial[2*i : 2*i+2]
	}
	return strings.Join(parts, ":")
}

// mdnsCollector joins PTR, SRV, TXT and A records that may come in separate packets.
type mdnsCollector struct {
	ptr  map[string]net.IP            // instance (lower case) -> packet source
	full map[string]string            // instance (lower case) -> instance as sent
	srv  map[string]string            // instance -> host
	txt  map[string]map[string]string // instance -> TXT
	a    map[string][]net.IP          // host (lower case) -> addresses
}

func newMdnsCollector() *mdnsCollector {
	return &mdnsCollector{ptr: map[string]net.IP{}, full: map[string]string{}, srv: map[string]string{}, txt: map[string]map[string]string{}, a: map[string][]net.IP{}}
}

// add takes one response. It returns the instances that are still missing their SRV record or address,
// so the search can ask for them.
func (m *mdnsCollector) add(msg []byte, from net.IP) []dnsQuestion {
	records, _ := parseDNS(msg)
	suffix := "." + axisService
	for _, r := range records {
		key := strings.ToLower(r.name)
		switch r.typ {
		case dnsTypePTR:
			// A goodbye (TTL 0) says the instance is leaving.
			if strings.EqualFold(r.name, axisService) && r.ttl > 0 && strings.HasSuffix(strings.ToLower(r.target), suffix) {
				t := strings.ToLower(r.target)
				if _, ok := m.ptr[t]; !ok {
					m.ptr[t] = from
				}
				m.full[t] = r.target
			}
		case dnsTypeSRV:
			if strings.HasSuffix(key, suffix) {
				m.srv[key] = r.target
			}
		case dnsTypeTXT:
			if strings.HasSuffix(key, suffix) {
				m.txt[key] = r.txt
			}
		case dnsTypeA:
			if r.ip != nil && !containsIP(m.a[key], r.ip) {
				m.a[key] = append(m.a[key], r.ip)
			}
		}
	}
	var ask []dnsQuestion
	for inst := range m.ptr {
		host, ok := m.srv[inst]
		switch {
		case !ok:
			ask = append(ask, dnsQuestion{m.full[inst], dnsTypeSRV}, dnsQuestion{m.full[inst], dnsTypeTXT})
		case len(m.a[strings.ToLower(host)]) == 0:
			ask = append(ask, dnsQuestion{host, dnsTypeA})
		}
	}
	return ask
}

func (m *mdnsCollector) instances() []mdnsInstance {
	var out []mdnsInstance
	for inst, from := range m.ptr {
		full := m.full[inst][:len(m.full[inst])-len(axisService)-1] // add kept only names that end in the service
		in := mdnsInstance{from: from}
		host := m.srv[inst]
		in.hostname = strings.TrimSuffix(host, ".")
		in.ips = append(in.ips, m.a[strings.ToLower(host)]...)
		if len(in.ips) == 0 && from != nil {
			in.ips = []net.IP{from}
		}
		// The serial: TXT macaddress, else a 12-hex tail of the instance name, else of the host name.
		in.serial = normalSerial(m.txt[inst]["macaddress"])
		if in.serial == "" {
			if s := trailingSerial.FindStringSubmatch(full); s != nil {
				in.serial = strings.ToUpper(s[1])
			}
		}
		if in.serial == "" {
			if s := trailingSerial.FindStringSubmatch(strings.TrimSuffix(in.hostname, ".local")); s != nil {
				in.serial = strings.ToUpper(s[1])
			}
		}
		in.name = full
		if in.serial != "" {
			if i := strings.LastIndex(strings.ToUpper(full), in.serial); i > 0 {
				in.name = strings.TrimRight(strings.TrimSpace(full[:i]), " -")
			}
		}
		out = append(out, in)
	}
	return out
}

func containsIP(list []net.IP, ip net.IP) bool {
	for _, x := range list {
		if x.Equal(ip) {
			return true
		}
	}
	return false
}

// ---- Merging, choosing the address ----

type candidate struct {
	ips                           []net.IP
	serial, model, name, host, fw string
	via                           map[string]bool
}

// merge joins WS-Discovery and mDNS answers that share an address, or a serial.
func merge(ws []wsMatch, md []mdnsInstance) []*candidate {
	var out []*candidate
	find := func(ips []net.IP, serial string) *candidate {
		for _, c := range out {
			if serial != "" && c.serial == serial {
				return c
			}
			for _, ip := range ips {
				if containsIP(c.ips, ip) {
					return c
				}
			}
		}
		return nil
	}
	for _, m := range md {
		c := find(m.ips, m.serial)
		if c == nil {
			c = &candidate{via: map[string]bool{}}
			out = append(out, c)
		}
		for _, ip := range m.ips {
			if !containsIP(c.ips, ip) {
				c.ips = append(c.ips, ip)
			}
		}
		c.via["mdns"] = true
		c.serial = first(c.serial, m.serial)
		c.name = first(c.name, m.name)
		c.host = first(c.host, m.hostname)
	}
	for _, w := range ws {
		if len(w.ips) == 0 {
			continue
		}
		c := find(w.ips, "")
		if c == nil {
			c = &candidate{via: map[string]bool{}}
			out = append(out, c)
		}
		for _, ip := range w.ips {
			if !containsIP(c.ips, ip) {
				c.ips = append(c.ips, ip)
			}
		}
		c.via["ws-discovery"] = true
		c.model = first(c.model, w.model)
		c.name = first(c.name, w.name)
	}
	return out
}

func first(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// address picks the address to use: a routable one before a link-local 169.254 one, because an Axis
// device announces both in the same answer (OADM MdnsResponseAggregator).
func (c *candidate) address() string {
	for _, ip := range c.ips {
		if !ip.IsLinkLocalUnicast() {
			return ip.String()
		}
	}
	if len(c.ips) > 0 {
		return c.ips[0].String()
	}
	return ""
}

// ---- Anonymous Axis check ----

type probeResult struct {
	axis                    bool
	serial, model, firmware string
}

var probes = struct {
	sync.Mutex
	m map[string]struct {
		res probeResult
		at  time.Time
	}
}{m: map[string]struct {
	res probeResult
	at  time.Time
}{}}

// probeAxis asks an address once, without a password, whether it is an Axis device. No password is
// sent and any certificate is accepted, as OADM does. A second search within 30 seconds reuses the
// answer, so pressing Search again does not count against the camera's limit on repeated requests.
func probeAxis(ctx context.Context, address string) probeResult {
	probes.Lock()
	hit, ok := probes.m[address]
	probes.Unlock()
	if ok && time.Since(hit.at) < probeCacheFor {
		return hit.res
	}
	res := probeOnce(ctx, address)
	if ctx.Err() == nil {
		probes.Lock()
		probes.m[address] = struct {
			res probeResult
			at  time.Time
		}{res, time.Now()}
		for k, v := range probes.m {
			if time.Since(v.at) > probeCacheFor {
				delete(probes.m, k)
			}
		}
		probes.Unlock()
	}
	return res
}

func probeOnce(ctx context.Context, address string) probeResult {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	cam := &camera{address: address}
	body := []byte(`{"apiVersion":"1.0","context":"cameravms","method":"getAllUnrestrictedProperties"}`)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+cam.hostPort()+"/axis-cgi/basicdeviceinfo.cgi", bytes.NewReader(body))
	if err != nil {
		return probeResult{}
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := cam.client().Do(req)
	if err != nil {
		return probeResult{}
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return judgeProbe(resp.StatusCode, resp.Header, data)
}

// judgeProbe reads the answer to the anonymous basicdeviceinfo call. A 200 must carry a 12-hex serial
// and a product number; a 401 must carry the AXIS_<serial> realm (AXIS OS that does not answer
// anonymously). Anything else is not an Axis device this app can add.
func judgeProbe(status int, h http.Header, data []byte) probeResult {
	switch status {
	case http.StatusOK:
		var out struct {
			Data struct {
				PropertyList map[string]string `json:"propertyList"`
			} `json:"data"`
		}
		if json.Unmarshal(data, &out) != nil {
			return probeResult{}
		}
		p := out.Data.PropertyList
		serial := normalSerial(p["SerialNumber"])
		if serial == "" || p["ProdNbr"] == "" {
			return probeResult{}
		}
		model := first(p["ProdShortName"], "AXIS "+p["ProdNbr"])
		if !strings.HasPrefix(model, "AXIS ") {
			model = "AXIS " + model
		}
		return probeResult{axis: true, serial: serial, model: model, firmware: p["Version"]}
	case http.StatusUnauthorized:
		if m := axisRealm.FindStringSubmatch(strings.Join(h.Values("WWW-Authenticate"), ", ")); m != nil {
			return probeResult{axis: true, serial: strings.ToUpper(m[1])}
		}
	}
	return probeResult{}
}

// ---- The search ----

type searchSocket struct {
	conn  *net.UDPConn
	mdns  bool
	local net.IP
}

// openSockets opens one WS-Discovery and one mDNS socket per IPv4 address of every network interface
// that is up and can multicast, link-local addresses included (OADM MdnsBrowser). Each is bound to that
// address and sends its multicast through that interface, so a host on several networks searches all.
// When no interface can be listed, one socket each on the system's default route is used.
func openSockets() []searchSocket {
	var out []searchSocket
	ifaces, _ := net.Interfaces()
	for _, ifi := range ifaces {
		if ifi.Flags&net.FlagUp == 0 || ifi.Flags&net.FlagMulticast == 0 || ifi.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ifi.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok || ipn.IP.To4() == nil {
				continue
			}
			ip := ipn.IP.To4()
			for _, mdns := range []bool{false, true} {
				conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: ip})
				if err != nil {
					continue
				}
				ttl := 1
				if mdns {
					ttl = 255 // RFC 6762; 224.0.0.251 is never routed
				}
				_ = multicastFrom(conn, ip, ttl)
				out = append(out, searchSocket{conn: conn, mdns: mdns, local: ip})
			}
		}
	}
	if len(out) == 0 {
		for _, mdns := range []bool{false, true} {
			if conn, err := net.ListenUDP("udp4", &net.UDPAddr{}); err == nil {
				out = append(out, searchSocket{conn: conn, mdns: mdns})
			}
		}
	}
	return out
}

type packet struct {
	sock *searchSocket
	from net.IP
	data []byte
}

// discover runs both searches and returns the Axis devices that answered, sorted by address.
func discover(ctx context.Context) []Found {
	sockets := openSockets()
	if len(sockets) == 0 {
		return nil
	}
	defer func() {
		for _, s := range sockets {
			s.conn.Close()
		}
	}()

	deadline := time.Now().Add(searchListen)
	packets := make(chan packet, 256)
	var readers sync.WaitGroup
	for i := range sockets {
		s := &sockets[i]
		_ = s.conn.SetReadDeadline(deadline)
		readers.Add(1)
		go func() {
			defer readers.Done()
			buf := make([]byte, 9000)
			for {
				n, from, err := s.conn.ReadFromUDP(buf)
				if err != nil {
					// Windows reports an ICMP port-unreachable as a read error on UDP; keep listening.
					if ne, ok := err.(net.Error); ok && ne.Timeout() || errors.Is(err, net.ErrClosed) || time.Now().After(deadline) {
						return
					}
					continue
				}
				select {
				case packets <- packet{sock: s, from: from.IP, data: append([]byte(nil), buf[:n]...)}:
				case <-ctx.Done():
					return
				}
			}
		}()
	}
	go func() { readers.Wait(); close(packets) }()

	messageID := newUUID()
	probe := wsProbe(messageID)
	ptrQuery := mdnsQuery(dnsQuestion{axisService, dnsTypePTR})
	send := func() {
		for _, s := range sockets {
			if s.mdns {
				_, _ = s.conn.WriteToUDP(ptrQuery, mdnsGroup)
			} else {
				_, _ = s.conn.WriteToUDP(probe, wsGroup)
			}
		}
	}
	start := time.Now()
	repeats := append([]time.Duration(nil), searchRepeat...)
	var ws []wsMatch
	md := newMdnsCollector()
	asked := map[string]bool{}
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		for len(repeats) > 0 && time.Since(start) >= repeats[0] {
			repeats = repeats[1:]
			send()
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
			continue
		case p, ok := <-packets:
			if !ok {
				return identify(ctx, ws, md.instances())
			}
			if !p.sock.mdns {
				ws = append(ws, parseProbeMatches(p.data)...)
				continue
			}
			// Ask once for what an answer left out, on the network it came from.
			var qs []dnsQuestion
			for _, q := range md.add(p.data, p.from) {
				k := fmt.Sprintf("%s/%d", strings.ToLower(q.name), q.typ)
				if !asked[k] {
					asked[k] = true
					qs = append(qs, q)
				}
			}
			if len(qs) > 0 {
				_, _ = p.sock.conn.WriteToUDP(mdnsQuery(qs...), mdnsGroup)
			}
		}
	}
}

// identify checks every candidate anonymously, 12 at a time, keeps the Axis devices and drops doubles.
func identify(ctx context.Context, ws []wsMatch, md []mdnsInstance) []Found {
	candidates := merge(ws, md)
	var (
		mu       sync.Mutex
		wg       sync.WaitGroup
		slots    = make(chan struct{}, 12)
		bySerial = map[string]Found{}
	)
	for _, c := range candidates {
		addr := c.address()
		if addr == "" {
			continue
		}
		wg.Add(1)
		go func(c *candidate, addr string) {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			res := probeAxis(ctx, addr)
			if !res.axis {
				return
			}
			f := Found{Address: addr, Serial: res.serial, Model: first(res.model, c.model), Name: c.name, Hostname: c.host, Firmware: res.firmware}
			if f.Model != "" && !strings.HasPrefix(f.Model, "AXIS ") {
				f.Model = "AXIS " + f.Model
			}
			if f.Name == f.Model {
				f.Name = ""
			}
			f.MAC = macOf(f.Serial)
			for _, v := range []string{"ws-discovery", "mdns"} {
				if c.via[v] {
					f.Via = append(f.Via, v)
				}
			}
			mu.Lock()
			defer mu.Unlock()
			// One device seen at two addresses: keep the routable one.
			if old, ok := bySerial[f.Serial]; ok && !net.ParseIP(old.Address).IsLinkLocalUnicast() {
				return
			}
			bySerial[f.Serial] = f
		}(c, addr)
	}
	wg.Wait()
	found := make([]Found, 0, len(bySerial))
	for _, f := range bySerial {
		found = append(found, f)
	}
	sortFound(found)
	return found
}

func sortFound(found []Found) {
	sort.Slice(found, func(i, j int) bool {
		a, b := net.ParseIP(found[i].Address).To4(), net.ParseIP(found[j].Address).To4()
		if a != nil && b != nil {
			return bytes.Compare(a, b) < 0
		}
		return found[i].Address < found[j].Address
	})
}
