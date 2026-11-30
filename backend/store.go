package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// What the app keeps itself. Everything about recording (rules, stream profiles, storage, retention)
// stays on the cameras and is read from them when needed.

type storedDevice struct {
	ID       string    `json:"id"` // serial number
	Name     string    `json:"name"`
	Model    string    `json:"model"`
	Address  string    `json:"address"`
	User     string    `json:"user"`
	Secret   string    `json:"secret"`
	Firmware string    `json:"firmware"`
	Channels []Channel `json:"channels"`
}

type Placed struct {
	Channel string `json:"channel"`
	X       int    `json:"x"`
	Y       int    `json:"y"`
	W       int    `json:"w"`
	H       int    `json:"h"`
}

type View struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Tiles []Placed `json:"tiles"`
}

type AppSettings struct {
	VerifyHTTPS bool `json:"verifyHttps"`
}

type state struct {
	Version   int            `json:"version"`
	Devices   []storedDevice `json:"devices"`
	Views     []View         `json:"views"`
	Settings  AppSettings    `json:"settings"`
	LocalName string         `json:"localName,omitempty"` // the admin's name for the host camera
	// The admin's names for the host camera's channels, by channel number.
	LocalLabels map[string]string `json:"localLabels,omitempty"`
}

type store struct {
	mu   sync.Mutex
	path string
	s    state
}

func openStore(path string) (*store, error) {
	st := &store{path: path, s: state{Version: 1}}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &st.s); err != nil {
		return nil, err
	}
	return st, nil
}

// read gives a copy of the state, safe to use without the lock.
func (st *store) read() state {
	st.mu.Lock()
	defer st.mu.Unlock()
	var out state
	data, _ := json.Marshal(st.s)
	_ = json.Unmarshal(data, &out)
	return out
}

// update changes the state and writes it to disk atomically (temporary file, then rename).
func (st *store) update(change func(*state) error) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	var next state
	data, _ := json.Marshal(st.s)
	_ = json.Unmarshal(data, &next)
	if err := change(&next); err != nil {
		return err
	}
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	tmp := st.path + ".tmp"
	if err := os.MkdirAll(filepath.Dir(st.path), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, st.path); err != nil {
		return err
	}
	st.s = next
	return nil
}
