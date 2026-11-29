package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"time"
)

// The relay joins the browser's WebSocket to the camera's /rtsp-over-websocket. It performs the upgrade
// on the camera with the stored account and then copies bytes in both directions. Media is never touched.

// dialUpgrade opens a WebSocket on the camera for the browser's handshake. It returns the open connection,
// positioned after the camera's "101 Switching Protocols" answer, and that answer.
func (c *camera) dialUpgrade(ctx context.Context, browser *http.Request) (net.Conn, *bufio.Reader, *http.Response, error) {
	const path = "/rtsp-over-websocket"
	for attempt := 0; ; attempt++ {
		dialer := &net.Dialer{Timeout: 5 * time.Second}
		var conn net.Conn
		var err error
		if c.local {
			conn, err = dialer.DialContext(ctx, "tcp", c.hostPort())
		} else {
			conn, err = (&tls.Dialer{NetDialer: dialer, Config: c.tlsConfig()}).DialContext(ctx, "tcp", c.hostPort())
		}
		if err != nil {
			return nil, nil, nil, classify(err)
		}
		req, _ := http.NewRequest(http.MethodGet, c.scheme()+"://"+c.hostPort()+path, nil)
		req.Header.Set("Connection", "Upgrade")
		req.Header.Set("Upgrade", "websocket")
		for _, h := range []string{"Sec-WebSocket-Key", "Sec-WebSocket-Version", "Sec-WebSocket-Protocol"} {
			if v := browser.Header.Get(h); v != "" {
				req.Header.Set(h, v)
			}
		}
		if a := c.authHeader(http.MethodGet, path); a != "" {
			req.Header.Set("Authorization", a)
		}
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		if err := req.Write(conn); err != nil {
			conn.Close()
			return nil, nil, nil, classify(err)
		}
		br := bufio.NewReader(conn)
		resp, err := http.ReadResponse(br, req)
		if err != nil {
			conn.Close()
			return nil, nil, nil, classify(err)
		}
		if resp.StatusCode == http.StatusSwitchingProtocols {
			_ = conn.SetDeadline(time.Time{})
			return conn, br, resp, nil
		}
		resp.Body.Close()
		conn.Close()
		if resp.StatusCode == http.StatusUnauthorized {
			if attempt == 0 && !c.local && c.learn(resp.Header) {
				continue
			}
			return nil, nil, nil, errAuth
		}
		return nil, nil, nil, errors.New("the camera refused the video connection: " + resp.Status)
	}
}

// relay serves one browser WebSocket.
func (s *server) relay(w http.ResponseWriter, r *http.Request) {
	cam, _, ok := s.cameraFor(r.PathValue("id"))
	if !ok {
		http.Error(w, "unknown device", http.StatusNotFound)
		return
	}
	if r.Header.Get("Sec-WebSocket-Key") == "" {
		http.Error(w, "a WebSocket handshake is expected here", http.StatusBadRequest)
		return
	}
	select {
	case s.relays <- struct{}{}:
		defer func() { <-s.relays }()
	default:
		http.Error(w, "too many streams", http.StatusServiceUnavailable)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	up, upReader, resp, err := cam.dialUpgrade(ctx, r)
	cancel()
	if err != nil {
		http.Error(w, err.Error(), problemStatus(err))
		return
	}
	defer up.Close()
	hijacker, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "cannot take over the connection", http.StatusInternalServerError)
		return
	}
	down, downBuf, err := hijacker.Hijack()
	if err != nil {
		return
	}
	defer down.Close()
	_ = down.SetDeadline(time.Time{})
	// Pass the camera's own "101" on: its Sec-WebSocket-Accept answers the browser's key.
	if err := resp.Write(down); err != nil {
		return
	}
	done := make(chan struct{}, 2)
	go func() { _, _ = io.Copy(up, downBuf); done <- struct{}{} }()
	go func() { _, _ = io.Copy(down, upReader); done <- struct{}{} }()
	<-done // either side closed: closing both (deferred) ends the other copy
}
