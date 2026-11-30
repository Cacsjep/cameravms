package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// Clock drift. A shared timeline is only right when every camera's clock agrees with the host's, so the
// backend compares them every 10 seconds while a UI is open (it polls api/op/clocks) and the UI shows a
// warning on a camera that is off by more than a couple of seconds.
//
// The check asks /axis-cgi/time.cgi, a URL nothing else here uses: AXIS OS blocks a client that asks the
// same URL more than about 5 times in 30 seconds, and 3 per 30 seconds stays clear of that.

const (
	clockEvery = 10 * time.Second
	clockIdle  = time.Minute // stop checking this long after the last UI poll
)

// ClockState is one camera's clock as the UI sees it.
type ClockState struct {
	// OffsetSeconds is the camera's clock minus the host's; positive means the camera is ahead.
	OffsetSeconds float64 `json:"offsetSeconds"`
	CheckedAt     int64   `json:"checkedAt"` // ms since 1970
	Error         string  `json:"error,omitempty"`
}

type clocks struct {
	mu     sync.Mutex
	state  map[string]ClockState
	lastUI time.Time
	wake   chan struct{}
}

// clockOffset is how far a camera's clock is ahead of the host's, from a check of the last few minutes;
// 0 when there is none. Recording times are moved by it, so a camera with a wrong clock still lines up
// on the shared timeline.
func (s *server) clockOffset(deviceID string) time.Duration {
	s.clk.mu.Lock()
	c, ok := s.clk.state[deviceID]
	s.clk.mu.Unlock()
	if !ok || c.Error != "" || time.Since(time.UnixMilli(c.CheckedAt)) > 5*time.Minute {
		return 0
	}
	return time.Duration(c.OffsetSeconds * float64(time.Second))
}

// cameraTime asks a camera for its clock and returns how far it is from ours. The camera's answer lies
// somewhere between sending and receiving, so it is compared with the middle of the two.
func (c *camera) cameraTime(ctx context.Context) (time.Duration, error) {
	body := []byte(`{"apiVersion":"1.0","context":"cameravms","method":"getDateTimeInfo"}`)
	sent := time.Now()
	data, header, err := c.call(ctx, http.MethodPost, "/axis-cgi/time.cgi", body, "application/json")
	got := time.Now()
	middle := sent.Add(got.Sub(sent) / 2)
	if err != nil {
		return 0, err
	}
	var out struct {
		Data struct {
			DateTime string `json:"dateTime"`
		} `json:"data"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(data, &out) == nil && out.Error == nil {
		if t, err := time.Parse(time.RFC3339, out.Data.DateTime); err == nil {
			// dateTime has whole seconds: on average the clock is half a second further.
			return t.Add(500 * time.Millisecond).Sub(middle), nil
		}
	}
	// Older firmware without the time API: the HTTP Date header says the same, as precisely.
	if t, err := http.ParseTime(header.Get("Date")); err == nil {
		return t.Add(500 * time.Millisecond).Sub(middle), nil
	}
	return 0, fmt.Errorf("the camera did not tell its time")
}

// clockStates answers the UI's poll and keeps the checks running while it polls.
func (s *server) clockStates(w http.ResponseWriter, r *http.Request) {
	s.clk.mu.Lock()
	idle := time.Since(s.clk.lastUI) > clockIdle
	s.clk.lastUI = time.Now()
	out := make(map[string]ClockState, len(s.clk.state))
	for id, c := range s.clk.state {
		out[id] = c
	}
	s.clk.mu.Unlock()
	if idle {
		select { // the first poll after a pause starts a check at once
		case s.clk.wake <- struct{}{}:
		default:
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// watchClocks checks every camera's clock every clockEvery while a UI is open.
func (s *server) watchClocks(ctx context.Context) {
	tick := time.NewTicker(clockEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-s.clk.wake:
		}
		s.clk.mu.Lock()
		active := time.Since(s.clk.lastUI) <= clockIdle
		s.clk.mu.Unlock()
		if active {
			s.checkClocks(ctx)
		}
	}
}

func (s *server) checkClocks(ctx context.Context) {
	list := s.devices()
	var wg sync.WaitGroup
	for _, d := range list {
		cam, _, _ := s.cameraFor(d.ID)
		if cam == nil || cam.local { // the host is the reference
			continue
		}
		wg.Add(1)
		go func(id string, cam *camera) {
			defer wg.Done()
			cctx, cancel := context.WithTimeout(ctx, 8*time.Second)
			defer cancel()
			off, err := cam.cameraTime(cctx)
			st := ClockState{OffsetSeconds: float64(off.Round(100*time.Millisecond)) / float64(time.Second), CheckedAt: time.Now().UnixMilli()}
			if err != nil {
				st = ClockState{CheckedAt: st.CheckedAt, Error: err.Error()}
			}
			s.clk.mu.Lock()
			s.clk.state[id] = st
			s.clk.mu.Unlock()
		}(d.ID, cam)
	}
	wg.Wait()
	// Forget devices that were removed.
	keep := map[string]bool{}
	for _, d := range list {
		keep[d.ID] = true
	}
	s.clk.mu.Lock()
	for id := range s.clk.state {
		if !keep[id] {
			delete(s.clk.state, id)
		}
	}
	s.clk.mu.Unlock()
}
