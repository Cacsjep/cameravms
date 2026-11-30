package main

import (
	"encoding/binary"
	"errors"
	"net"
	"strings"
)

// mDNS (Bonjour) search for Axis devices. Every Axis device announces "_axis-video._tcp.local"; the
// instance name is the device's friendly name, by default "AXIS <model> - <serial>", and the TXT record
// carries its MAC address. The query goes out from an ordinary port to 224.0.0.251:5353, so responders
// answer it as a one-shot ("legacy unicast", RFC 6762 section 6.7) straight back to that port: the backend
// never binds 5353, which the host camera's own responder holds.

const axisService = "_axis-video._tcp.local"

const (
	dnsTypeA   = 1
	dnsTypePTR = 12
	dnsTypeTXT = 16
	dnsTypeSRV = 33
)

type dnsQuestion struct {
	name string
	typ  uint16
}

// mdnsQuery builds a standard query (id 0, QM questions, class IN), as OADM's MdnsBrowser sends it.
func mdnsQuery(questions ...dnsQuestion) []byte {
	msg := make([]byte, 12, 128)
	binary.BigEndian.PutUint16(msg[4:], uint16(len(questions)))
	for _, q := range questions {
		labels := strings.Split(strings.TrimSuffix(q.name, "."), ".")
		// An instance name is one label and may itself hold dots ("AXIS P3265-LVE - B8A44F..." usually does not).
		if inst, ok := strings.CutSuffix(q.name, "."+axisService); ok && inst != "" {
			labels = append([]string{inst}, strings.Split(axisService, ".")...)
		}
		for _, label := range labels {
			if len(label) > 63 {
				label = label[:63]
			}
			msg = append(msg, byte(len(label)))
			msg = append(msg, label...)
		}
		msg = append(msg, 0, byte(q.typ>>8), byte(q.typ), 0, 1)
	}
	return msg
}

type dnsRecord struct {
	name   string
	typ    uint16
	ttl    uint32
	target string            // PTR: the instance; SRV: the host
	port   uint16            // SRV
	txt    map[string]string // TXT, keys lower case
	ip     net.IP            // A
}

var errDNS = errors.New("malformed DNS message")

// readName reads a possibly compressed domain name at off and returns it and the offset after it.
func readName(msg []byte, off int) (string, int, error) {
	var labels []string
	end := -1
	for jumps := 0; ; {
		if off >= len(msg) {
			return "", 0, errDNS
		}
		n := int(msg[off])
		switch {
		case n == 0:
			if end < 0 {
				end = off + 1
			}
			return strings.Join(labels, "."), end, nil
		case n&0xc0 == 0xc0:
			if off+1 >= len(msg) || jumps > 32 {
				return "", 0, errDNS
			}
			if end < 0 {
				end = off + 2
			}
			off = int(binary.BigEndian.Uint16(msg[off:]) & 0x3fff)
			jumps++
		case n&0xc0 != 0:
			return "", 0, errDNS
		default:
			if off+1+n > len(msg) {
				return "", 0, errDNS
			}
			labels = append(labels, string(msg[off+1:off+1+n]))
			off += 1 + n
		}
	}
}

// parseDNS returns the answer, authority and additional records of a response.
func parseDNS(msg []byte) ([]dnsRecord, error) {
	if len(msg) < 12 || msg[2]&0x80 == 0 { // not a response
		return nil, errDNS
	}
	qd := int(binary.BigEndian.Uint16(msg[4:]))
	rr := int(binary.BigEndian.Uint16(msg[6:])) + int(binary.BigEndian.Uint16(msg[8:])) + int(binary.BigEndian.Uint16(msg[10:]))
	off := 12
	for i := 0; i < qd; i++ {
		_, next, err := readName(msg, off)
		if err != nil || next+4 > len(msg) {
			return nil, errDNS
		}
		off = next + 4
	}
	var out []dnsRecord
	for i := 0; i < rr; i++ {
		name, next, err := readName(msg, off)
		if err != nil || next+10 > len(msg) {
			return out, errDNS
		}
		r := dnsRecord{name: name, typ: binary.BigEndian.Uint16(msg[next:]), ttl: binary.BigEndian.Uint32(msg[next+4:])}
		size := int(binary.BigEndian.Uint16(msg[next+8:]))
		data := next + 10
		if data+size > len(msg) {
			return out, errDNS
		}
		rdata := msg[data : data+size]
		switch r.typ {
		case dnsTypePTR:
			r.target, _, err = readName(msg, data)
		case dnsTypeSRV:
			if size < 7 {
				err = errDNS
				break
			}
			r.port = binary.BigEndian.Uint16(rdata[4:])
			r.target, _, err = readName(msg, data+6)
		case dnsTypeTXT:
			r.txt = map[string]string{}
			for j := 0; j < len(rdata); {
				n := int(rdata[j])
				if j+1+n > len(rdata) {
					break
				}
				k, v, _ := strings.Cut(string(rdata[j+1:j+1+n]), "=")
				if k != "" {
					r.txt[strings.ToLower(k)] = v
				}
				j += 1 + n
			}
		case dnsTypeA:
			if size == 4 {
				r.ip = net.IPv4(rdata[0], rdata[1], rdata[2], rdata[3])
			}
		}
		if err == nil {
			out = append(out, r)
		}
		off = data + size
	}
	return out, nil
}
