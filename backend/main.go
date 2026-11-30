// NAVE backend: a small HTTP server that runs on the host camera behind its reverse proxy.
// It keeps the list of cameras, talks VAPIX to them, and relays their video to the browser.
package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"time"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:2718", "address to listen on; the camera's reverse proxy forwards to it")
	data := flag.String("data", "localdata/nave.json", "file that holds devices, views and settings")
	dev := flag.Bool("dev", false, "development on a PC: no host camera, no Origin check")
	relays := flag.Int("relays", 16, "most video streams relayed at once")
	flag.Parse()
	log.SetFlags(0) // syslog adds the time

	st, err := openStore(*data)
	if err != nil {
		log.Fatalf("cannot read %s: %v", *data, err)
	}
	s := newServer(st, *dev, *relays)
	if !*dev { // on a PC the Vite dev server serves the UI
		s.ui = builtUI()
	}
	if *dev {
		close(s.ready)
	} else {
		go s.findLocal()
	}
	go s.watchClocks(context.Background())
	srv := &http.Server{Addr: *addr, Handler: s.handler(), ReadHeaderTimeout: 10 * time.Second}
	log.Printf("NAVE listening on %s", *addr)
	log.Fatal(srv.ListenAndServe())
}

// findLocal sets up the host camera as the first device. It retries, because the app can start
// before the camera's web server is ready.
func (s *server) findLocal() {
	for {
		user, pass, err := serviceAccount(context.Background())
		if err == nil {
			cam := &camera{address: localAddress, user: user, pass: pass, local: true}
			// The service account can change (an app update, a reset): a refused request asks D-Bus again,
			// at most once a minute.
			var last time.Time
			cam.relogin = func() (string, string, error) {
				if time.Since(last) < time.Minute {
					return "", "", errAuth
				}
				last = time.Now()
				return serviceAccount(context.Background())
			}
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			info, ierr := cam.info(ctx)
			var areas []viewArea
			if ierr == nil {
				areas, ierr = cam.viewAreas(ctx)
			}
			cancel()
			if ierr == nil {
				channels := channelsFrom(areas)
				d := storedDevice{ID: info.Serial, Name: info.Model, Model: info.Model, Address: "This camera", Firmware: info.Firmware, Channels: channels}
				s.mu.Lock()
				s.local, s.localCam = &d, cam
				s.mu.Unlock()
				close(s.ready)
				log.Printf("host camera: %s %s, AXIS OS %s", info.Model, info.Serial, info.Firmware)
				return
			}
			err = ierr
		}
		log.Printf("host camera not ready: %v", err)
		time.Sleep(10 * time.Second)
	}
}
