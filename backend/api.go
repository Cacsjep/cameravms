package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Device is one camera as the UI sees it: what the app stores plus what the camera reports right now.
type Device struct {
	ID             string          `json:"id"`
	Name           string          `json:"name"`
	Model          string          `json:"model"`
	Address        string          `json:"address"`
	User           string          `json:"user"`
	Local          bool            `json:"local"`
	Reachable      bool            `json:"reachable"`
	Problem        string          `json:"problem,omitempty"`
	Error          string          `json:"error,omitempty"`
	Firmware       string          `json:"firmware"`
	Disks          []Disk          `json:"disks"`
	Conditions     []Condition     `json:"conditions"`
	StreamProfiles []StreamProfile `json:"streamProfiles"`
	Audio          bool            `json:"audio"` // the camera can send sound
	Rules          []Rule          `json:"rules"`
	Channels       []Channel       `json:"channels"`
	PTZ            []int           `json:"ptz"` // channels (1-based) the operator can pan, tilt and zoom
}

type cached struct {
	dev Device
	at  time.Time
}

type server struct {
	st     *store
	dev    bool          // development mode: no Origin or mount check
	ui     fs.FS         // the built UI, served under uiMount; nil serves none
	relays chan struct{} // limits concurrent video relays

	mu       sync.Mutex
	local    *storedDevice // the host camera, once it has answered
	localCam *camera
	ready    chan struct{}      // closed once the host camera is known (at once in dev mode)
	cams     map[string]*camera // by device id, kept so the digest challenge is reused
	clk      clocks
	cache    map[string]cached
	recs     map[string]cachedRecs
	ptz      ptzState
	upgraded map[string]bool // devices whose channels were read again this run
}

type cachedRecs struct {
	list []recording
	at   time.Time
}

func newServer(st *store, dev bool, maxRelays int) *server {
	return &server{st: st, dev: dev, relays: make(chan struct{}, maxRelays), cams: map[string]*camera{}, cache: map[string]cached{}, recs: map[string]cachedRecs{},
		clk: clocks{state: map[string]ClockState{}, wake: make(chan struct{}, 1)}, ready: make(chan struct{})}
}

// localWait is how long a request waits for the host camera right after the app started, so a page
// opened in that moment does not get a device list without it.
const localWait = 15 * time.Second

// devices lists the host camera first, then the added ones.
func (s *server) devices() []storedDevice {
	select {
	case <-s.ready:
	case <-time.After(localWait):
	}
	state := s.st.read()
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []storedDevice
	if s.local != nil {
		local := *s.local
		if state.LocalName != "" {
			local.Name = state.LocalName
		}
		local.Channels = append([]Channel(nil), local.Channels...)
		for i := range local.Channels {
			local.Channels[i].Label = state.LocalLabels[strconv.Itoa(local.Channels[i].Index)]
		}
		local.Channels = nameChannels(local.ID, local.Name, local.Channels)
		out = append(out, local)
	}
	return append(out, state.Devices...)
}

// cameraFor returns the connection settings for a device id.
func (s *server) cameraFor(id string) (*camera, storedDevice, bool) {
	verify := s.st.read().Settings.VerifyHTTPS
	for _, d := range s.devices() {
		if d.ID != id {
			continue
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.local != nil && s.local.ID == id {
			return s.localCam, d, true
		}
		cam := s.cams[id]
		if cam == nil || cam.address != d.Address || cam.user != d.User || cam.pass != d.Secret || cam.verify != verify {
			cam = &camera{address: d.Address, user: d.User, pass: d.Secret, verify: verify, serial: d.ID}
			s.cams[id] = cam
		}
		return cam, d, true
	}
	return nil, storedDevice{}, false
}

func (s *server) invalidate(id string) {
	s.mu.Lock()
	delete(s.cache, id)
	delete(s.recs, id)
	s.mu.Unlock()
}

// nameChannels gives each channel its id and name: the admin's own name if there is one, otherwise the
// device's name, followed by the camera's name for the view area when the device has several.
func nameChannels(id, name string, channels []Channel) []Channel {
	out := make([]Channel, len(channels))
	for i, c := range channels {
		if c.Index <= 0 { // stored before channels were view areas
			c.Index = i + 1
		}
		c.ID = id + "/" + strconv.Itoa(c.Index)
		switch {
		case strings.TrimSpace(c.Label) != "":
			c.Name = strings.TrimSpace(c.Label)
		case len(channels) == 1:
			c.Name = name
		case c.CameraName != "":
			c.Name = name + " · " + c.CameraName
		default:
			c.Name = fmt.Sprintf("%s · View %d", name, c.Index)
		}
		out[i] = c
	}
	return out
}

func problemOf(err error) (problem, text string) {
	switch {
	case errors.Is(err, errAuth):
		return "auth", "The camera refused the stored user or password. Enter the current ones and save"
	case errors.Is(err, errCert):
		return "certificate", "The camera's certificate is not trusted. Install a trusted certificate on it, or turn Verify HTTPS off"
	default:
		return "offline", "No answer from the camera. Check that it is powered and on the network"
	}
}

func problemStatus(err error) int {
	if errors.Is(err, errAuth) || errors.Is(err, errCert) || errors.Is(err, errOffline) {
		return http.StatusBadGateway
	}
	return http.StatusInternalServerError
}

func isProblem(err error) bool {
	return errors.Is(err, errAuth) || errors.Is(err, errCert) || errors.Is(err, errOffline)
}

// load reads everything the UI shows about one camera. Answers are kept for a few seconds.
func (s *server) load(ctx context.Context, d storedDevice) Device {
	s.mu.Lock()
	hit, ok := s.cache[d.ID]
	s.mu.Unlock()
	if ok && time.Since(hit.at) < 15*time.Second {
		dev := hit.dev
		dev.Name, dev.Channels = d.Name, d.Channels
		return dev
	}
	cam, _, _ := s.cameraFor(d.ID)
	dev := Device{
		ID: d.ID, Name: d.Name, Model: d.Model, Address: d.Address, User: d.User, Firmware: d.Firmware, Channels: d.Channels,
		Local: cam != nil && cam.local, Disks: []Disk{}, Conditions: []Condition{}, StreamProfiles: []StreamProfile{}, Rules: []Rule{}, PTZ: []int{},
	}
	if cam == nil {
		return dev
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	s.mu.Lock()
	stale := !cam.local && len(d.Channels) > 0 && (d.Channels[0].Index == 0 || d.Channels[0].Sizes == nil) && !s.upgraded[d.ID]
	if stale {
		if s.upgraded == nil {
			s.upgraded = map[string]bool{}
		}
		s.upgraded[d.ID] = true
	}
	s.mu.Unlock()
	if stale {
		if !s.upgradeChannels(ctx, cam, d) { // stored before channels were view areas or had sizes: read them once
			s.mu.Lock()
			delete(s.upgraded, d.ID) // the camera did not answer: try again on the next poll
			s.mu.Unlock()
		}
	}
	disks, err := cam.disks(ctx)
	if isProblem(err) {
		dev.Problem, dev.Error = problemOf(err)
		return dev // not cached: the next request tries again
	}
	dev.Reachable = true
	if err != nil {
		log.Printf("%s: disks: %v", d.Name, err)
	} else if disks != nil {
		dev.Disks = disks
	}
	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		// One param.cgi call for everything read from parameters: AXIS OS blocks a client that asks the
		// same path about 5 times in 30 seconds, and it does not count the query as part of the path.
		defer wg.Done()
		dev.PTZ = []int{}
		if p, err := cam.params(ctx, "Properties.Audio.Audio,Properties.PTZ,PTZ.ImageSource,System.PreventDoSAttack"); err == nil {
			dev.Audio = p["Properties.Audio.Audio"] == "yes"
			dev.PTZ = ptzSources(p, d.Channels)
			cam.setGuarded(!strings.EqualFold(p["System.PreventDoSAttack"], "no"))
			s.ptz.setGuarded(d.ID, !strings.EqualFold(p["System.PreventDoSAttack"], "no"))
		}
	}()
	go func() {
		defer wg.Done()
		if profiles, err := cam.streamProfiles(ctx); err == nil {
			dev.StreamProfiles = profiles
		} else {
			log.Printf("%s: stream profiles: %v", d.Name, err)
		}
	}()
	go func() {
		defer wg.Done()
		conds, err := cam.conditions(ctx)
		if err != nil {
			log.Printf("%s: conditions: %v", d.Name, err)
		}
		for _, c := range conds {
			dev.Conditions = append(dev.Conditions, c.public())
		}
		if rules, err := cam.recordingRules(ctx, d.ID); err == nil {
			dev.Rules = rules
		} else {
			log.Printf("%s: rules: %v", d.Name, err)
		}
	}()
	wg.Wait()
	s.mu.Lock()
	s.cache[d.ID] = cached{dev: dev, at: time.Now()}
	s.mu.Unlock()
	return dev
}

// upgradeChannels replaces a device's channels stored before channels were view areas (no index) with
// the camera's view areas, keeping the admin's names. Channel ids stay "<serial>/<n>", so views keep
// their tiles.
func (s *server) upgradeChannels(ctx context.Context, cam *camera, d storedDevice) bool {
	areas, err := cam.viewAreas(ctx)
	if err != nil {
		return false
	}
	channels := nameChannels(d.ID, d.Name, keepLabels(channelsFrom(areas), d.Channels))
	_ = s.st.update(func(st *state) error {
		for i := range st.Devices {
			if st.Devices[i].ID == d.ID {
				st.Devices[i].Channels = channels
			}
		}
		return nil
	})
	log.Printf("%s: %d channel(s) from the camera's view areas", d.Name, len(channels))
	return true
}

func (s *server) loadAll(ctx context.Context, admin bool) []Device {
	list := s.devices()
	out := make([]Device, len(list))
	var wg sync.WaitGroup
	for i, d := range list {
		wg.Add(1)
		go func(i int, d storedDevice) {
			defer wg.Done()
			dev := s.load(ctx, d)
			if !admin { // operators see neither addresses nor accounts
				dev.Address, dev.User = "", ""
			}
			out[i] = dev
		}(i, d)
	}
	wg.Wait()
	return out
}

// ---- HTTP plumbing ----

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func readJSON(r *http.Request, v any) error {
	return json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(v)
}

var apiPrefixes = []string{"/api/op/", "/api/admin/", "/ws/op/"}

// The camera's reverse proxy forwards the whole path, /local/nave/<apiPath>/..., to the backend.
// Each apiPath in the manifest has its own access level ("ui", "api/op" and "ws/op" for operators,
// "api/admin" for admins), so an API route is only served when it sits directly under the app's home:
// then the proxy path it came through is the route's own. /local/nave/ui/api/admin/... came through
// "ui" with operator access and is refused.
const (
	appHome = "/local/nave"
	uiMount = appHome + "/ui"
)

// handler wraps the routes: it finds the API part of the path behind the mount the camera's reverse proxy
// leaves in front of it, checks that the mount grants that route, serves the UI, and refuses
// state-changing requests that come from another site.
func (s *server) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/op/devices", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, s.loadAll(r.Context(), false)) })
	mux.HandleFunc("GET /api/op/views", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, nonNil(s.st.read().Views)) })
	mux.HandleFunc("GET /api/op/settings", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, s.st.read().Settings) })
	mux.HandleFunc("GET /api/op/recordings", s.recordings)
	mux.HandleFunc("GET /api/op/export/list", s.exportList)
	mux.HandleFunc("GET /api/op/export/file", s.exportFile)
	mux.HandleFunc("GET /ws/op/stream/{id}", s.relay)
	mux.HandleFunc("GET /api/op/clocks", s.clockStates)
	mux.HandleFunc("POST /api/op/devices/{id}/ptz", s.ptzCommand)
	mux.HandleFunc("GET /api/op/devices/{id}/ptz/presets", s.ptzInfo)

	mux.HandleFunc("GET /api/admin/ping", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, map[string]bool{"admin": true}) })
	mux.HandleFunc("GET /api/admin/devices", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, s.loadAll(r.Context(), true)) })
	mux.HandleFunc("POST /api/admin/discovery", s.discovery)
	mux.HandleFunc("POST /api/admin/devices/verify", s.verify)
	mux.HandleFunc("POST /api/admin/devices", s.addDevice)
	mux.HandleFunc("PUT /api/admin/devices/{id}", s.updateDevice)
	mux.HandleFunc("DELETE /api/admin/devices/{id}", s.removeDevice)
	mux.HandleFunc("PUT /api/admin/devices/{id}/disks/{disk}/retention", s.setRetention)
	mux.HandleFunc("GET /api/admin/devices/{id}/conditions", s.freshConditions)
	mux.HandleFunc("POST /api/admin/devices/{id}/rules", s.saveRule)
	mux.HandleFunc("DELETE /api/admin/devices/{id}/rules/{rule}", s.deleteRule)
	mux.HandleFunc("POST /api/admin/devices/{id}/streamprofiles", s.createStreamProfile)
	mux.HandleFunc("PUT /api/admin/views/{id}", s.saveView)
	mux.HandleFunc("DELETE /api/admin/views/{id}", s.deleteView)
	mux.HandleFunc("PUT /api/admin/settings", s.saveSettings)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		at := -1
		for _, p := range apiPrefixes {
			if i := strings.LastIndex(r.URL.Path, p); i > at {
				at = i
			}
		}
		if at < 0 {
			s.serveUI(w, r)
			return
		}
		mount, route := r.URL.Path[:at], r.URL.Path[at:]
		w.Header().Set("Cache-Control", "no-store")
		if !s.dev && mount != appHome {
			fail(w, http.StatusForbidden, errors.New("this path does not lead to "+route))
			return
		}
		r.URL.Path = route
		// WebSocket handshakes are GETs but carry the viewer's login, so they are checked too.
		changes := r.Method != http.MethodGet || strings.EqualFold(r.Header.Get("Upgrade"), "websocket")
		if changes && !s.dev && !sameOrigin(r) {
			fail(w, http.StatusForbidden, errors.New("request from another site refused"))
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// serveUI serves the UI embedded in the binary under uiMount. Nothing is cached, and no ETag or
// Last-Modified is sent, so the browser always runs the UI of the installed version.
func (s *server) serveUI(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	if s.ui == nil || r.Method != http.MethodGet && r.Method != http.MethodHead || !strings.HasPrefix(p, uiMount) {
		http.NotFound(w, r)
		return
	}
	if p == uiMount {
		http.Redirect(w, r, uiMount+"/", http.StatusFound)
		return
	}
	name, ok := strings.CutPrefix(p, uiMount+"/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	if name == "" {
		name = "index.html"
	}
	data, err := fs.ReadFile(s.ui, name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	ctype := mime.TypeByExtension(path.Ext(name))
	if ctype == "" {
		ctype = http.DetectContentType(data)
	}
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	if r.Method == http.MethodGet {
		_, _ = w.Write(data)
	}
}

func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true // not a browser cross-site request
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	return u.Host == r.Host || u.Host == r.Header.Get("X-Forwarded-Host")
}

func nonNil[T any](v []T) []T {
	if v == nil {
		return []T{}
	}
	return v
}

// ---- Recordings and export ----

func splitChannel(id string) (device string, source string) {
	device, source, ok := strings.Cut(id, "/")
	if !ok {
		source = "1"
	}
	return device, source
}

// recLocks makes the tiles of one camera share one record/list.cgi read: they all ask at once.
var recLocks sync.Map // device id -> *sync.Mutex

func (s *server) deviceRecordings(ctx context.Context, deviceID string) ([]recording, error) {
	l, _ := recLocks.LoadOrStore(deviceID, &sync.Mutex{})
	l.(*sync.Mutex).Lock()
	defer l.(*sync.Mutex).Unlock()
	s.mu.Lock()
	hit, ok := s.recs[deviceID]
	s.mu.Unlock()
	// Longer than the UI's 30 s reload, so one browser causes one read per camera and reload.
	if ok && time.Since(hit.at) < 35*time.Second {
		return hit.list, nil
	}
	cam, _, ok := s.cameraFor(deviceID)
	if !ok {
		return nil, errors.New("unknown device")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	list, err := cam.recordings(ctx)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.recs[deviceID] = cachedRecs{list: list, at: time.Now()}
	s.mu.Unlock()
	return list, nil
}

func (s *server) recordings(w http.ResponseWriter, r *http.Request) {
	deviceID, source := splitChannel(r.URL.Query().Get("channel"))
	list, err := s.deviceRecordings(r.Context(), deviceID)
	if err != nil {
		fail(w, problemStatus(err), err)
		return
	}
	now := time.Now()
	off := s.clockOffset(deviceID) // camera times to host times
	out := []Segment{}
	for _, rec := range list {
		if recSource(rec) != source {
			continue
		}
		seg := Segment{Start: rec.Start.Add(-off).UnixMilli(), End: rec.Stop.Add(-off).UnixMilli(), Kind: "event", RecordingID: rec.ID, DiskID: rec.Disk}
		if rec.Stop.IsZero() {
			seg.End, seg.Open = now.UnixMilli(), true // still being written: the UI lets it grow to now
		}
		if strings.EqualFold(rec.Type, "continuous") {
			seg.Kind = "continuous"
		}
		out = append(out, seg)
	}
	writeJSON(w, 200, out)
}

// recSource is the channel a recording belongs to: its source (the VAPIX camera number); one without a
// source belongs to channel 1, not to every channel.
func recSource(rec recording) string {
	if rec.Source == "" {
		return "1"
	}
	return rec.Source
}

var unsafeName = regexp.MustCompile(`[^a-z0-9]+`)

type exportItem struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// exportList answers which files a marked range gives: one per recording that overlaps it.
func (s *server) exportList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	from, _ := strconv.ParseInt(q.Get("from"), 10, 64)
	to, _ := strconv.ParseInt(q.Get("to"), 10, 64)
	names := map[string]string{}
	for _, d := range s.devices() {
		for _, c := range d.Channels {
			names[c.ID] = c.Name
		}
	}
	out := []exportItem{}
	for _, channel := range q["channel"] {
		deviceID, source := splitChannel(channel)
		list, err := s.deviceRecordings(r.Context(), deviceID)
		if err != nil {
			continue // an unreachable camera does not stop the others
		}
		off := s.clockOffset(deviceID) // the range is in host time; the camera's file in its own
		for _, rec := range list {
			start, stop := rec.Start.Add(-off).UnixMilli(), rec.Stop.Add(-off).UnixMilli()
			if rec.Stop.IsZero() {
				stop = time.Now().UnixMilli()
			}
			if recSource(rec) != source || stop <= from || start >= to {
				continue
			}
			a, b := max(start, from), min(stop, to)
			stamp := func(ms int64) string { return time.UnixMilli(ms).Format("20060102-150405") }
			name := strings.Trim(unsafeName.ReplaceAllString(strings.ToLower(names[channel]), "-"), "-")
			if name == "" {
				name = "camera"
			}
			file := fmt.Sprintf("%s_%s_%s.mkv", name, stamp(a), stamp(b))
			v := url.Values{"channel": {channel}, "recordingid": {rec.ID}, "diskid": {rec.Disk}, "from": {strconv.FormatInt(a+off.Milliseconds(), 10)}, "to": {strconv.FormatInt(b+off.Milliseconds(), 10)}, "name": {file}}
			out = append(out, exportItem{Name: file, URL: "api/op/export/file?" + v.Encode()})
		}
	}
	writeJSON(w, 200, out)
}

// exportFile streams one recording from the camera to the browser. Nothing is stored on the host.
func (s *server) exportFile(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	deviceID, _ := splitChannel(q.Get("channel"))
	cam, d, ok := s.cameraFor(deviceID)
	if !ok {
		fail(w, 404, errors.New("unknown device"))
		return
	}
	from, _ := strconv.ParseInt(q.Get("from"), 10, 64)
	to, _ := strconv.ParseInt(q.Get("to"), 10, 64)
	resp, err := cam.do(r.Context(), http.MethodGet, exportPath(q.Get("recordingid"), q.Get("diskid"), time.UnixMilli(from), time.UnixMilli(to)), nil, "")
	if err != nil {
		fail(w, problemStatus(err), err)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fail(w, http.StatusBadGateway, fmt.Errorf("the camera answered %s", resp.Status))
		return
	}
	name := unsafeFile.ReplaceAllString(q.Get("name"), "")
	if name == "" {
		name = "export.mkv"
	}
	log.Printf("export: %s %s %s", d.Name, q.Get("recordingid"), name)
	w.Header().Set("Content-Type", "video/x-matroska")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.Copy(w, resp.Body)
}

var unsafeFile = regexp.MustCompile(`[^A-Za-z0-9._-]`)

// ---- Devices ----

// discovery searches the host's networks. Devices already registered (the host camera too, which
// answers its own search) come back with the name they are registered under, so the UI can count them.
func (s *server) discovery(w http.ResponseWriter, r *http.Request) {
	known := map[string]string{}
	for _, d := range s.devices() {
		known[d.ID] = d.Name
	}
	out := []Found{}
	for _, f := range discover(r.Context()) {
		f.Added = known[f.Serial]
		out = append(out, f)
	}
	writeJSON(w, 200, out)
}

type connection struct {
	Name     string `json:"name"`
	Address  string `json:"address"`
	User     string `json:"user"`
	Password string `json:"password"`
	// The admin's channel names by channel id; "" goes back to the generated name. Absent = unchanged.
	Labels map[string]string `json:"labels,omitempty"`
}

type verifyResult struct {
	Model              string `json:"model"`
	Serial             string `json:"serial"`
	Firmware           string `json:"firmware"`
	Channels           int    `json:"channels"`
	Storage            string `json:"storage"`
	ClockOffsetSeconds int    `json:"clockOffsetSeconds"`
	areas              []viewArea
}

// check logs in to a camera and reads what is needed to add it.
func (s *server) check(ctx context.Context, c connection) (verifyResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	// strict: the password goes only to a device whose login says it is an Axis one.
	cam := &camera{address: strings.TrimSpace(c.Address), user: c.User, pass: c.Password, verify: s.st.read().Settings.VerifyHTTPS, strict: true}
	info, err := cam.info(ctx)
	if err != nil {
		return verifyResult{}, err
	}
	areas, err := cam.viewAreas(ctx)
	if err != nil {
		return verifyResult{}, err
	}
	out := verifyResult{Model: info.Model, Serial: info.Serial, Firmware: info.Firmware, Channels: len(areas), areas: areas, Storage: "None"}
	if !info.Clock.IsZero() {
		out.ClockOffsetSeconds = int(time.Until(info.Clock).Round(time.Second).Seconds())
	}
	if disks, err := cam.disks(ctx); err == nil {
		var parts []string
		for _, d := range disks {
			if d.Status == "ok" || d.Status == "full" {
				parts = append(parts, fmt.Sprintf("%s, %d GB", d.Name, d.TotalBytes/1e9))
			}
		}
		if len(parts) > 0 {
			out.Storage = strings.Join(parts, "; ")
		}
	}
	return out, nil
}

func verifyMessage(err error) string { return addMessage(err) }

// verify checks one address with the given account. The UI calls it once per camera, six at a time;
// a camera already registered (by address or serial) is refused here, before Add.
func (s *server) verify(w http.ResponseWriter, r *http.Request) {
	var c connection
	if err := readJSON(r, &c); err != nil {
		fail(w, 400, err)
		return
	}
	if name := s.addedAs("", strings.TrimSpace(c.Address)); name != "" {
		fail(w, http.StatusConflict, fmt.Errorf("This camera is already added as %s", name))
		return
	}
	res, err := s.check(r.Context(), c)
	if err != nil {
		fail(w, http.StatusUnprocessableEntity, errors.New(verifyMessage(err)))
		return
	}
	if name := s.addedAs(res.Serial, ""); name != "" {
		fail(w, http.StatusConflict, fmt.Errorf("This camera is already added as %s", name))
		return
	}
	rememberVerified(c, res)
	writeJSON(w, 200, res)
}

// addDevice saves a camera. A Verify of the same address and account in the last minutes is used as it
// is, so the camera is not asked again; otherwise it is checked now.
func (s *server) addDevice(w http.ResponseWriter, r *http.Request) {
	var c connection
	if err := readJSON(r, &c); err != nil {
		fail(w, 400, err)
		return
	}
	res, ok := takeVerified(c)
	if !ok {
		var err error
		if res, err = s.check(r.Context(), c); err != nil {
			fail(w, http.StatusUnprocessableEntity, errors.New(verifyMessage(err)))
			return
		}
	}
	if name := s.addedAs(res.Serial, strings.TrimSpace(c.Address)); name != "" {
		fail(w, http.StatusConflict, fmt.Errorf("This camera is already added as %s", name))
		return
	}
	channels := channelsFrom(res.areas)
	d := storedDevice{ID: res.Serial, Name: res.Model, Model: res.Model, Address: strings.TrimSpace(c.Address), User: c.User, Secret: c.Password, Firmware: res.Firmware}
	d.Channels = nameChannels(d.ID, d.Name, channels)
	err := s.st.update(func(st *state) error {
		// Cameras are added six at a time; the same camera typed by hostname and by IP is caught here.
		for _, o := range st.Devices {
			if o.ID == d.ID {
				return fmt.Errorf("%w%s", errDuplicate, o.Name)
			}
		}
		st.Devices = append(st.Devices, d)
		return nil
	})
	if errors.Is(err, errDuplicate) {
		fail(w, http.StatusConflict, errors.New(err.Error()))
		return
	} else if err != nil {
		fail(w, 500, err)
		return
	}
	log.Printf("device added: %s (%s)", d.Name, d.ID)
	writeJSON(w, 200, map[string]string{"id": d.ID})
}

func (s *server) updateDevice(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var c connection
	if err := readJSON(r, &c); err != nil {
		fail(w, 400, err)
		return
	}
	c.Name = strings.TrimSpace(c.Name)
	if c.Name == "" {
		fail(w, 400, errors.New("a name is required"))
		return
	}
	s.mu.Lock()
	isLocal := s.local != nil && s.local.ID == id
	s.mu.Unlock()
	if isLocal {
		if err := s.st.update(func(st *state) error {
			st.LocalName = c.Name
			for chID, label := range c.Labels {
				if _, n, ok := strings.Cut(chID, "/"); ok {
					if st.LocalLabels == nil {
						st.LocalLabels = map[string]string{}
					}
					if label = strings.TrimSpace(label); label == "" {
						delete(st.LocalLabels, n)
					} else {
						st.LocalLabels[n] = label
					}
				}
			}
			return nil
		}); err != nil {
			fail(w, 500, err)
		} else {
			writeJSON(w, 200, map[string]bool{"ok": true})
		}
		return
	}
	_, old, ok := s.cameraFor(id)
	if !ok {
		fail(w, 404, errors.New("unknown device"))
		return
	}
	if c.Password == "" {
		c.Password = old.Secret
	}
	next := old
	next.Name = c.Name
	channels := append([]Channel(nil), old.Channels...)
	if strings.TrimSpace(c.Address) == old.Address && c.User == old.User && c.Password == old.Secret {
		// Saving reads the view areas again: one enabled or renamed on the camera since shows up.
		if cam, _, ok := s.cameraFor(id); ok && cam != nil {
			ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
			if areas, err := cam.viewAreas(ctx); err == nil {
				channels = keepLabels(channelsFrom(areas), old.Channels)
			}
			cancel()
		}
	}
	if strings.TrimSpace(c.Address) != old.Address || c.User != old.User || c.Password != old.Secret {
		res, err := s.check(r.Context(), c)
		if err != nil {
			fail(w, http.StatusUnprocessableEntity, errors.New(verifyMessage(err)))
			return
		}
		if res.Serial != id {
			fail(w, http.StatusUnprocessableEntity, errors.New("this address belongs to another camera. Add it as a new device instead"))
			return
		}
		next.Address, next.User, next.Secret, next.Firmware = strings.TrimSpace(c.Address), c.User, c.Password, res.Firmware
		channels = keepLabels(channelsFrom(res.areas), old.Channels)
	}
	for i := range channels {
		if label, ok := c.Labels[id+"/"+strconv.Itoa(channels[i].Index)]; ok {
			channels[i].Label = strings.TrimSpace(label)
		}
	}
	next.Channels = nameChannels(id, c.Name, channels)
	err := s.st.update(func(st *state) error {
		for i := range st.Devices {
			if st.Devices[i].ID == id {
				st.Devices[i] = next
			}
		}
		return nil
	})
	if err != nil {
		fail(w, 500, err)
		return
	}
	s.invalidate(id)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *server) removeDevice(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := s.st.update(func(st *state) error {
		kept := st.Devices[:0]
		for _, d := range st.Devices {
			if d.ID != id {
				kept = append(kept, d)
			}
		}
		st.Devices = kept
		// A view loses the removed camera's tiles.
		for i := range st.Views {
			tiles := []Placed{}
			for _, t := range st.Views[i].Tiles {
				if !strings.HasPrefix(t.Channel, id+"/") {
					tiles = append(tiles, t)
				}
			}
			st.Views[i].Tiles = tiles
		}
		return nil
	})
	if err != nil {
		fail(w, 500, err)
		return
	}
	s.invalidate(id)
	s.mu.Lock()
	delete(s.cams, id)
	s.mu.Unlock()
	log.Printf("device removed: %s", id)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// onCamera runs one change on a camera and answers the request.
func (s *server) onCamera(w http.ResponseWriter, r *http.Request, change func(ctx context.Context, cam *camera, dev Device) error) {
	id := r.PathValue("id")
	cam, d, ok := s.cameraFor(id)
	if !ok {
		fail(w, 404, errors.New("unknown device"))
		return
	}
	// A change is several requests to one camera URL (a rule save about seven): on a camera with flood
	// protection they are paced and can take a minute. It finishes even if the browser stops waiting,
	// so a rule is never left half replaced.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 2*time.Minute)
	defer cancel()
	if err := change(ctx, cam, s.load(ctx, d)); err != nil {
		status := http.StatusUnprocessableEntity
		if isProblem(err) {
			status = http.StatusBadGateway
		}
		fail(w, status, err)
		return
	}
	s.invalidate(id)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *server) setRetention(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Days int `json:"days"`
	}
	if err := readJSON(r, &body); err != nil || body.Days < 0 || body.Days > 7000 {
		fail(w, 400, errors.New("days must be between 0 and 7000"))
		return
	}
	s.onCamera(w, r, func(ctx context.Context, cam *camera, dev Device) error {
		for _, d := range dev.Disks {
			if d.ID == r.PathValue("disk") {
				return cam.setRetention(ctx, d.group, body.Days)
			}
		}
		return errors.New("the camera does not have this storage")
	})
}

// freshConditions reads the events the camera offers right now, for the rule editor's trigger dialog:
// an app started or installed since the device list was read brings its own events.
func (s *server) freshConditions(w http.ResponseWriter, r *http.Request) {
	cam, _, ok := s.cameraFor(r.PathValue("id"))
	if !ok {
		fail(w, http.StatusNotFound, errors.New("no such device"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	conds, err := cam.conditions(ctx)
	if err != nil {
		status := http.StatusUnprocessableEntity
		if isProblem(err) {
			status = http.StatusBadGateway
		}
		fail(w, status, err)
		return
	}
	out := make([]Condition, len(conds))
	for i, c := range conds {
		out[i] = c.public()
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) saveRule(w http.ResponseWriter, r *http.Request) {
	var rule Rule
	if err := readJSON(r, &rule); err != nil {
		fail(w, 400, err)
		return
	}
	rule.Name = strings.TrimSpace(rule.Name)
	if rule.Name == "" || rule.Prebuffer < 0 || rule.Prebuffer > 30 || rule.Postbuffer < 0 || rule.Postbuffer > 600 {
		fail(w, 400, errors.New("the rule is not valid"))
		return
	}
	s.onCamera(w, r, func(ctx context.Context, cam *camera, dev Device) error {
		for _, d := range dev.Disks {
			if d.Name == rule.Storage {
				if d.Status != "ok" && d.Status != "full" {
					return errors.New("this storage cannot be used right now")
				}
				return cam.saveRule(ctx, rule, d.ID)
			}
		}
		return errors.New("the camera does not have this storage")
	})
}

func (s *server) deleteRule(w http.ResponseWriter, r *http.Request) {
	s.onCamera(w, r, func(ctx context.Context, cam *camera, _ Device) error {
		return cam.deleteRule(ctx, r.PathValue("rule"))
	})
}

var profileName = regexp.MustCompile(`^[A-Za-z0-9 _-]{1,32}$`)

func (s *server) createStreamProfile(w http.ResponseWriter, r *http.Request) {
	var p StreamProfile
	if err := readJSON(r, &p); err != nil || !profileName.MatchString(p.Name) {
		fail(w, 400, errors.New("a profile name may contain letters, digits, spaces, hyphens and underscores"))
		return
	}
	s.onCamera(w, r, func(ctx context.Context, cam *camera, _ Device) error {
		return cam.createStreamProfile(ctx, p)
	})
}

// ---- Views and settings ----

func (s *server) saveView(w http.ResponseWriter, r *http.Request) {
	var v View
	if err := readJSON(r, &v); err != nil {
		fail(w, 400, err)
		return
	}
	v.ID, v.Name, v.Tiles = r.PathValue("id"), strings.TrimSpace(v.Name), nonNil(v.Tiles)
	if v.Name == "" || len(v.Tiles) > 6 {
		fail(w, 400, errors.New("a view needs a name and at most 6 cameras"))
		return
	}
	err := s.st.update(func(st *state) error {
		for i := range st.Views {
			if st.Views[i].ID == v.ID {
				st.Views[i] = v
				return nil
			}
		}
		st.Views = append(st.Views, v)
		return nil
	})
	if err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *server) deleteView(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := s.st.update(func(st *state) error {
		kept := st.Views[:0]
		for _, v := range st.Views {
			if v.ID != id {
				kept = append(kept, v)
			}
		}
		st.Views = kept
		return nil
	})
	if err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *server) saveSettings(w http.ResponseWriter, r *http.Request) {
	var next AppSettings
	if err := readJSON(r, &next); err != nil {
		fail(w, 400, err)
		return
	}
	if err := s.st.update(func(st *state) error { st.Settings = next; return nil }); err != nil {
		fail(w, 500, err)
		return
	}
	s.mu.Lock()
	s.cache = map[string]cached{}
	s.mu.Unlock()
	writeJSON(w, 200, map[string]bool{"ok": true})
}
