package main

import (
	"context"
	"net"
	"sort"
	"sync"
	"time"
)

type Found struct {
	Model   string `json:"model"`
	Address string `json:"address"`
	Serial  string `json:"serial"`
}

const wsDiscoveryProbe = `<?xml version="1.0" encoding="UTF-8"?>` +
	`<e:Envelope xmlns:e="http://www.w3.org/2003/05/soap-envelope" xmlns:w="http://schemas.xmlsoap.org/ws/2004/08/addressing" xmlns:d="http://schemas.xmlsoap.org/ws/2005/04/discovery" xmlns:dn="http://www.onvif.org/ver10/network/wsdl">` +
	`<e:Header><w:MessageID>uuid:2b1a7c1e-6f3d-4c58-9d0a-cameravms0001</w:MessageID><w:To>urn:schemas-xmlsoap-org:ws:2005:04:discovery</w:To>` +
	`<w:Action>http://schemas.xmlsoap.org/ws/2005/04/discovery/Probe</w:Action></e:Header>` +
	`<e:Body><d:Probe><d:Types>dn:NetworkVideoTransmitter</d:Types></d:Probe></e:Body></e:Envelope>`

// discover sends a WS-Discovery probe on the host's network and asks every answering address,
// without logging in, whether it is an Axis device. It only reaches the host's own subnet.
func discover(ctx context.Context, verify bool) []Found {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{})
	if err != nil {
		return nil
	}
	defer conn.Close()
	group := &net.UDPAddr{IP: net.IPv4(239, 255, 255, 250), Port: 3702}
	for i := 0; i < 2; i++ {
		_, _ = conn.WriteToUDP([]byte(wsDiscoveryProbe), group)
	}
	_ = conn.SetReadDeadline(time.Now().Add(2500 * time.Millisecond))
	addresses := map[string]bool{}
	buf := make([]byte, 8192)
	for {
		_, from, err := conn.ReadFromUDP(buf)
		if err != nil {
			break
		}
		addresses[from.IP.String()] = true
	}

	var (
		mu    sync.Mutex
		wg    sync.WaitGroup
		found []Found
		slots = make(chan struct{}, 12)
	)
	for addr := range addresses {
		wg.Add(1)
		go func(addr string) {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			cctx, cancel := context.WithTimeout(ctx, 4*time.Second)
			defer cancel()
			cam := &camera{address: addr, verify: verify}
			info, err := cam.infoMethod(cctx, "getAllUnrestrictedProperties")
			if err != nil {
				return
			}
			mu.Lock()
			found = append(found, Found{Model: "AXIS " + info.Model, Address: addr, Serial: info.Serial})
			mu.Unlock()
		}(addr)
	}
	wg.Wait()
	sort.Slice(found, func(i, j int) bool {
		a, b := net.ParseIP(found[i].Address).To4(), net.ParseIP(found[j].Address).To4()
		for k := 0; a != nil && b != nil && k < 4; k++ {
			if a[k] != b[k] {
				return a[k] < b[k]
			}
		}
		return found[i].Address < found[j].Address
	})
	return found
}
