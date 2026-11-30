package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// A ProbeMatches answer in the form WS-Discovery (2005/04) and the ONVIF scopes define, from a camera
// that lists its LAN and its link-local address.
const probeMatches = `<?xml version="1.0" encoding="UTF-8"?>
<SOAP-ENV:Envelope xmlns:SOAP-ENV="http://www.w3.org/2003/05/soap-envelope" xmlns:wsa="http://schemas.xmlsoap.org/ws/2004/08/addressing" xmlns:d="http://schemas.xmlsoap.org/ws/2005/04/discovery" xmlns:dn="http://www.onvif.org/ver10/network/wsdl">
<SOAP-ENV:Header><wsa:Action>http://schemas.xmlsoap.org/ws/2005/04/discovery/ProbeMatches</wsa:Action><wsa:RelatesTo>uuid:x</wsa:RelatesTo></SOAP-ENV:Header>
<SOAP-ENV:Body><d:ProbeMatches><d:ProbeMatch>
<wsa:EndpointReference><wsa:Address>urn:uuid:0d8c8f30-0000-1000-8000-b8a44f000002</wsa:Address></wsa:EndpointReference>
<d:Types>dn:NetworkVideoTransmitter</d:Types>
<d:Scopes>onvif://www.onvif.org/type/video_encoder onvif://www.onvif.org/hardware/M3085-V onvif://www.onvif.org/name/AXIS%20M3085-V onvif://www.onvif.org/location/</d:Scopes>
<d:XAddrs>http://192.168.1.40/onvif/device_service http://169.254.12.7/onvif/device_service</d:XAddrs>
<d:MetadataVersion>1</d:MetadataVersion>
</d:ProbeMatch></d:ProbeMatches></SOAP-ENV:Body></SOAP-ENV:Envelope>`

func TestParseProbeMatches(t *testing.T) {
	m := parseProbeMatches([]byte(probeMatches))
	if len(m) != 1 || m[0].model != "M3085-V" || m[0].name != "AXIS M3085-V" || len(m[0].ips) != 2 || !m[0].ips[1].Equal(net.IPv4(169, 254, 12, 7)) {
		t.Fatalf("probe match: %+v", m)
	}
	if parseProbeMatches([]byte("not xml")) != nil {
		t.Fatal("garbage should give nothing")
	}
}

// dnsName writes a name; a name already written is replaced by a pointer to it.
type dnsBuilder struct {
	b     []byte
	names map[string]int
}

func (d *dnsBuilder) name(n string) {
	for n != "" {
		if off, ok := d.names[n]; ok {
			d.b = append(d.b, 0xc0|byte(off>>8), byte(off))
			return
		}
		d.names[n] = len(d.b)
		label, rest, _ := strings.Cut(n, ".")
		if n != axisService && strings.HasSuffix(n, "."+axisService) { // the instance is one label
			label, rest = strings.TrimSuffix(n, "."+axisService), axisService
		}
		d.b = append(d.b, byte(len(label)))
		d.b = append(d.b, label...)
		n = rest
	}
	d.b = append(d.b, 0)
}

func (d *dnsBuilder) record(name string, typ uint16, ttl uint32, rdata func()) {
	d.name(name)
	d.b = binary.BigEndian.AppendUint16(d.b, typ)
	d.b = binary.BigEndian.AppendUint16(d.b, 0x8001) // IN, cache flush
	d.b = binary.BigEndian.AppendUint32(d.b, ttl)
	at := len(d.b)
	d.b = append(d.b, 0, 0)
	rdata()
	binary.BigEndian.PutUint16(d.b[at:], uint16(len(d.b)-at-2))
}

// axisAnswer is what an Axis camera sends for the PTR query (OADM docs/spec/discovery.md): the instance
// "<friendly name> - <serial>", SRV to axis-<serial>.local port 80, TXT macaddress=<serial>, and an A
// record each for its LAN and its link-local address.
func axisAnswer(instance, serial string, ttl uint32, ips ...net.IP) []byte {
	d := &dnsBuilder{b: []byte{0, 0, 0x84, 0, 0, 0, 0, 1, 0, 0, 0, byte(2 + len(ips))}, names: map[string]int{}}
	full := instance + "." + axisService
	host := "axis-" + strings.ToLower(serial) + ".local"
	d.record(axisService, dnsTypePTR, ttl, func() { d.name(full) })
	d.record(full, dnsTypeSRV, 120, func() { d.b = append(d.b, 0, 0, 0, 0, 0, 80); d.name(host) })
	d.record(full, dnsTypeTXT, 4500, func() { txt := "macaddress=" + serial; d.b = append(d.b, byte(len(txt))); d.b = append(d.b, txt...) })
	for _, ip := range ips {
		d.record(host, dnsTypeA, 120, func() { d.b = append(d.b, ip.To4()...) })
	}
	return d.b
}

func TestMdnsAnswer(t *testing.T) {
	q := mdnsQuery(dnsQuestion{axisService, dnsTypePTR})
	if n, off, err := readName(q, 12); err != nil || n != axisService || off+4 != len(q) || q[off+1] != dnsTypePTR {
		t.Fatalf("query: %q %d %v", n, off, err)
	}

	m := newMdnsCollector()
	src := net.IPv4(192, 168, 1, 50)
	ask := m.add(axisAnswer("Gate north - B8A44F000003", "B8A44F000003", 4500, net.IPv4(169, 254, 3, 3), net.IPv4(192, 168, 1, 50)), src)
	if len(ask) != 0 {
		t.Fatalf("a full answer needs no follow-up, got %+v", ask)
	}
	// A goodbye (TTL 0) is not a device.
	m.add(axisAnswer("AXIS P1468-LE - B8A44F000004", "B8A44F000004", 0, net.IPv4(192, 168, 1, 51)), src)
	list := m.instances()
	if len(list) != 1 {
		t.Fatalf("instances: %+v", list)
	}
	in := list[0]
	if in.serial != "B8A44F000003" || in.name != "Gate north" || in.hostname != "axis-b8a44f000003.local" || len(in.ips) != 2 {
		t.Fatalf("instance: %+v", in)
	}

	// Only a PTR record: the search asks for SRV and TXT, and the packet's source is the address.
	d := &dnsBuilder{b: []byte{0, 0, 0x84, 0, 0, 0, 0, 1, 0, 0, 0, 0}, names: map[string]int{}}
	d.record(axisService, dnsTypePTR, 4500, func() { d.name("AXIS Q1656-LE - B8A44F000005." + axisService) })
	m2 := newMdnsCollector()
	ask = m2.add(d.b, net.IPv4(10, 1, 1, 9))
	if len(ask) != 2 || ask[0].typ != dnsTypeSRV || ask[1].typ != dnsTypeTXT {
		t.Fatalf("follow-up: %+v", ask)
	}
	if q := mdnsQuery(ask...); len(q) < 40 {
		t.Fatalf("follow-up query too short: %d", len(q))
	}
	in = m2.instances()[0]
	if in.serial != "B8A44F000005" || in.name != "AXIS Q1656-LE" || !in.ips[0].Equal(net.IPv4(10, 1, 1, 9)) {
		t.Fatalf("serial from the name: %+v", in)
	}
}

func TestMergeAndAddress(t *testing.T) {
	ws := parseProbeMatches([]byte(probeMatches))
	md := []mdnsInstance{
		{name: "Lobby", serial: "B8A44F000002", ips: []net.IP{net.IPv4(169, 254, 12, 7), net.IPv4(192, 168, 1, 40)}},
		{name: "AXIS P1468-LE", serial: "B8A44F000009", ips: []net.IP{net.IPv4(169, 254, 9, 9)}},
	}
	c := merge(ws, md)
	if len(c) != 2 {
		t.Fatalf("merge: %d", len(c))
	}
	if c[0].address() != "192.168.1.40" || c[0].model != "M3085-V" || c[0].name != "Lobby" || !c[0].via["mdns"] || !c[0].via["ws-discovery"] {
		t.Fatalf("merged: %+v", c[0])
	}
	if c[1].address() != "169.254.9.9" {
		t.Fatalf("link-local only: %s", c[1].address())
	}
	if normalSerial("b8:a4:4f:00:00:02") != "B8A44F000002" || normalSerial("xyz") != "" || macOf("B8A44F000002") != "B8:A4:4F:00:00:02" {
		t.Fatal("serial helpers")
	}
}

func TestProbeAxis(t *testing.T) {
	var mu sync.Mutex
	hits := map[string]int{}
	serve := func(answer func(w http.ResponseWriter)) string {
		ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			hits[r.Host]++
			mu.Unlock()
			if r.Header.Get("Authorization") != "" {
				t.Errorf("the probe sent a login to %s", r.Host)
			}
			answer(w)
		}))
		t.Cleanup(ts.Close)
		return strings.TrimPrefix(ts.URL, "https://")
	}
	open := serve(func(w http.ResponseWriter) {
		fmt.Fprint(w, `{"apiVersion":"1.0","data":{"propertyList":{"ProdNbr":"M3085-V","ProdShortName":"AXIS M3085-V","SerialNumber":"B8A44F000002","Version":"12.6.85"}}}`)
	})
	locked := serve(func(w http.ResponseWriter) {
		w.Header().Set("WWW-Authenticate", `Digest realm="AXIS_B8A44F000007", nonce="n", qop="auth"`)
		w.WriteHeader(401)
	})
	router := serve(func(w http.ResponseWriter) {
		w.Header().Set("WWW-Authenticate", `Basic realm="Router"`)
		w.WriteHeader(401)
	})
	other := serve(func(w http.ResponseWriter) { w.WriteHeader(404) })

	ctx := context.Background()
	if r := probeAxis(ctx, open); !r.axis || r.serial != "B8A44F000002" || r.model != "AXIS M3085-V" || r.firmware != "12.6.85" {
		t.Fatalf("anonymous answer: %+v", r)
	}
	if r := probeAxis(ctx, locked); !r.axis || r.serial != "B8A44F000007" {
		t.Fatalf("realm: %+v", r)
	}
	if r := probeAxis(ctx, router); r.axis {
		t.Fatalf("a router is not an Axis device: %+v", r)
	}
	if r := probeAxis(ctx, other); r.axis {
		t.Fatalf("404: %+v", r)
	}
	// A second search right after asks nobody again.
	probeAxis(ctx, open)
	if r := probeAxis(ctx, "127.0.0.1:1"); r.axis {
		t.Fatal("nothing listens there")
	}
	if hits[open] != 1 || hits[locked] != 1 {
		t.Fatalf("each address is asked once: %v", hits)
	}
}

// Verify sends the password only to a device that says it is an Axis one, says why a camera cannot be
// added, and Add does not ask the camera again after a Verify.
func TestVerifyBeforeAdd(t *testing.T) {
	fake := &fakeCamera{t: t}
	var mu sync.Mutex
	hits := map[string]int{}
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits[r.URL.Path]++
		mu.Unlock()
		fake.ServeHTTP(w, r)
	}))
	t.Cleanup(ts.Close)
	addr := strings.TrimPrefix(ts.URL, "https://")
	st, err := openStore(filepath.Join(t.TempDir(), "store.json"))
	if err != nil {
		t.Fatal(err)
	}
	srv := newServer(st, false, 4)
	close(srv.ready) // no host camera in tests
	h := srv.handler()
	conn := fmt.Sprintf(`{"address":%q,"user":"mvms","password":"secret"}`, addr)
	if code, body := request(t, h, "POST", "/local/nave/api/admin/devices/verify", conn); code != 200 {
		t.Fatalf("verify: %d %s", code, body)
	}
	before := hits["/axis-cgi/basicdeviceinfo.cgi"]
	if code, body := request(t, h, "POST", "/local/nave/api/admin/devices", conn); code != 200 {
		t.Fatalf("add: %d %s", code, body)
	}
	if hits["/axis-cgi/basicdeviceinfo.cgi"] != before {
		t.Fatalf("add asked the camera again after verify: %d -> %d", before, hits["/axis-cgi/basicdeviceinfo.cgi"])
	}
	if code, body := request(t, h, "POST", "/local/nave/api/admin/devices/verify", conn); code != 409 || !strings.Contains(body, "already added as P3268-LVE") {
		t.Fatalf("verify of an added camera: %d %s", code, body)
	}

	sent := false
	notAxis := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			sent = true
		}
		w.Header().Set("WWW-Authenticate", `Digest realm="Router", nonce="n", qop="auth"`)
		w.WriteHeader(401)
	}))
	t.Cleanup(notAxis.Close)
	blocked := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(403) }))
	t.Cleanup(blocked.Close)
	for _, c := range []struct{ url, want string }{
		{notAxis.URL, "did not identify itself as an Axis device. No password was sent"},
		{blocked.URL, "blocks this client for a while"},
		{"https://no-such-host.invalid", "could not be resolved"},
	} {
		body := fmt.Sprintf(`{"address":%q,"user":"mvms","password":"secret"}`, strings.TrimPrefix(c.url, "https://"))
		if code, got := request(t, h, "POST", "/local/nave/api/admin/devices/verify", body); code != 422 || !strings.Contains(got, c.want) {
			t.Errorf("%s: %d %s", c.url, code, got)
		}
	}
	if sent {
		t.Fatal("the password went to a device that is not an Axis one")
	}
}
