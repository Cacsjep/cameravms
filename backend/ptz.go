package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

// PTZ of the live view, the way OADM drives Axis PTZ cameras (axis-cgi/com/ptz.cgi, verified there on an
// AXIS Q6411-LE): a camera has PTZ when Properties.PTZ.PTZ=yes and Properties.PTZ.DriverModeList has no
// "remote" (a multisensor paired with a PTZ camera only forwards to it); every command names its channel
// with camera=<n>; commands answer 204 (or 200), refusals answer 200 with a body "Error: ...".
//
// A camera with System.PreventDoSAttack on (mod_evasive) blocks a client for minutes that asks for the
// same URL more than about five times in 30 seconds. On the host camera six requests to one path with
// different queries within a second were not blocked, so the whole URL with its query is what counts. So a held button is one continuouspantiltmove (with timeout= as a safety stop should
// the stop never come) and one stop, never a stream, and for such a camera the backend counts what it
// sent: a command that would go over the limit is refused before it reaches the camera. A move also needs
// room for its stop. A camera without the protection is not limited.

const (
	ptzPath = "/axis-cgi/com/ptz.cgi"
	// ptzMoveTimeout is the timeout= of a move: the camera stops by itself after it, should the stop not
	// come (a closed browser). A button held longer stops there too and is pressed again.
	ptzMoveTimeout = 15
	ptzWindow      = 30 * time.Second
	ptzBudget      = 4 // equal ptz.cgi requests per ptzWindow to a protected camera
	ptzInfoTTL     = time.Minute
)

// errPtzRefused wraps a ptz.cgi "Error:" answer, e.g. "PTZ disabled" on a camera whose digital PTZ is off.
var errPtzRefused = errors.New("the camera refused")

var errPtzBusy = errors.New("this camera takes only a few PTZ commands in 30 seconds (its protection against request floods is on). Wait a moment and try again")

// PtzInfo is what one channel offers, from ptz.cgi?info=1 and the preset list.
type PtzInfo struct {
	Move    bool     `json:"move"`
	Zoom    bool     `json:"zoom"`
	Home    bool     `json:"home"`
	Presets []string `json:"presets"`
}

type ptzCached struct {
	text string
	at   time.Time
}

// ptzState is the backend's memory of PTZ: what was sent when (for the camera's limit), which channels
// are moving, cached capability answers, and one lock per channel so a stop never overtakes its move.
type ptzState struct {
	mu      sync.Mutex
	sent    map[string][]time.Time // device id + "?" + query, to a protected camera
	moving  map[string]time.Time   // device/channel -> until when the camera moves at most
	cache   map[string]ptzCached   // device id + "?" + query
	locks   map[string]*sync.Mutex // device/channel
	guarded map[string]bool        // device id -> System.PreventDoSAttack, as last read
}

// setGuarded records whether a camera limits requests per path. Until it is known, it is assumed.
func (p *ptzState) setGuarded(id string, on bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.init()
	p.guarded[id] = on
}

// budgetKey is what a ptz.cgi request is counted under, or "" when the camera does not limit requests.
func (p *ptzState) budgetKey(id, query string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.init()
	if on, known := p.guarded[id]; known && !on {
		return ""
	}
	return id + "?" + query
}

func (p *ptzState) init() {
	if p.sent == nil {
		p.sent, p.moving, p.cache, p.locks = map[string][]time.Time{}, map[string]time.Time{}, map[string]ptzCached{}, map[string]*sync.Mutex{}
		p.guarded = map[string]bool{}
	}
}

func (p *ptzState) lock(key string) *sync.Mutex {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.init()
	l := p.locks[key]
	if l == nil {
		l = &sync.Mutex{}
		p.locks[key] = l
	}
	return l
}

// recent counts the requests for key in the last ptzWindow. Callers hold p.mu.
func (p *ptzState) recent(key string, now time.Time) int {
	kept := p.sent[key][:0]
	for _, t := range p.sent[key] {
		if now.Sub(t) < ptzWindow {
			kept = append(kept, t)
		}
	}
	p.sent[key] = kept
	return len(kept)
}

// take books one request for each key, or none when one of them has no room left. extra keys must keep
// room for one more request each (a move's stop) without being booked. An empty key is not limited.
func (p *ptzState) take(keys []string, extra ...string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.init()
	now := time.Now()
	need := map[string]int{}
	for _, k := range append(append([]string{}, keys...), extra...) {
		if k != "" {
			need[k]++
		}
	}
	for k, n := range need {
		if p.recent(k, now)+n > ptzBudget {
			return false
		}
	}
	for _, k := range keys {
		if k != "" {
			p.sent[k] = append(p.sent[k], now)
		}
	}
	return true
}

func (p *ptzState) setMoving(key string, until time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.init()
	if until.IsZero() {
		delete(p.moving, key)
	} else {
		p.moving[key] = until
	}
}

func (p *ptzState) isMoving(key string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return time.Now().Before(p.moving[key])
}

// ---- Camera calls ----

// ptzError is the text of a ptz.cgi "Error:" answer, or "".
func ptzError(text string) string {
	t := strings.TrimSpace(text)
	if len(t) < 5 || !strings.EqualFold(t[:5], "error") {
		return ""
	}
	msg := strings.TrimLeft(t[5:], ": \r\n")
	msg = strings.ReplaceAll(strings.ReplaceAll(msg, "\r", ""), "\n", " ")
	if msg == "" {
		return "error"
	}
	return msg
}

// ptz sends one fixed ptz.cgi request. 200 and 204 are answers; an "Error:" body is the camera's refusal.
func (c *camera) ptz(ctx context.Context, query string) (string, error) {
	resp, err := c.do(ctx, http.MethodGet, ptzPath+"?"+query, nil, "")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", classify(err)
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		return "", fmt.Errorf("the camera answered %d to a PTZ command", resp.StatusCode)
	}
	if msg := ptzError(string(data)); msg != "" {
		return "", fmt.Errorf("%w: %s", errPtzRefused, msg)
	}
	return string(data), nil
}

// ptzSources lists the channels (1-based) with PTZ of a camera with n channels, from its Properties.PTZ
// and PTZ.ImageSource parameters (read by the caller in one param.cgi call: AXIS OS counts requests per
// path, whatever the query). A video source whose PTZ.ImageSource.I#.PTZEnabled is false has none.
func ptzSources(p map[string]string, channels []Channel) []int {
	out := []int{}
	if !strings.EqualFold(p["Properties.PTZ.PTZ"], "yes") || isRemotePtzOnly(p["Properties.PTZ.DriverModeList"]) {
		return out
	}
	if len(channels) == 0 {
		channels = []Channel{{Index: 1}}
	}
	for i, c := range channels {
		n := c.Index
		if n <= 0 {
			n = i + 1
		}
		if v, ok := p[fmt.Sprintf("PTZ.ImageSource.I%d.PTZEnabled", n-1)]; ok && strings.EqualFold(v, "false") {
			continue
		}
		out = append(out, n)
	}
	return out
}

// isRemotePtzOnly: an AXIS Q6300-E with One-click PTZ control has DriverModeList=disabled,remote; its own
// pictures never move. A PTZ camera has "none".
func isRemotePtzOnly(list string) bool {
	for _, m := range strings.Split(list, ",") {
		if strings.EqualFold(strings.TrimSpace(m), "remote") {
			return true
		}
	}
	return false
}

// parsePtzCommands lists the command names of ptz.cgi?info=1 ("center=[x],[y]" -> center; indented lines
// are arguments).
func parsePtzCommands(info string) map[string]bool {
	out := map[string]bool{}
	for _, line := range strings.Split(info, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" || line[0] == ' ' || line[0] == '\t' || line[0] == '{' {
			continue
		}
		if k, _, ok := strings.Cut(line, "="); ok && k != "" {
			out[strings.ToLower(strings.TrimSpace(k))] = true
		}
	}
	return out
}

// parsePtzPresets reads the preset names of one channel from query=presetposall&format=json:
// {"Camera 1": {"presets": ["presetposno1=Home", "presetposno2=Gate"]}}.
func parsePtzPresets(text string, channel int) []string {
	var doc map[string]struct {
		Presets []string `json:"presets"`
	}
	out := []string{}
	if json.Unmarshal([]byte(text), &doc) != nil {
		return out
	}
	for _, e := range doc["Camera "+strconv.Itoa(channel)].Presets {
		name := e
		if _, v, ok := strings.Cut(e, "="); ok {
			name = v
		}
		if name != "" {
			out = append(out, name)
		}
	}
	return out
}

// ptzCachedText asks the camera a PTZ question at most once a minute.
func (s *server) ptzCachedText(ctx context.Context, cam *camera, id, query string) (string, error) {
	key := id + "?" + query
	s.ptz.mu.Lock()
	s.ptz.init()
	hit, ok := s.ptz.cache[key]
	s.ptz.mu.Unlock()
	if ok && time.Since(hit.at) < ptzInfoTTL {
		return hit.text, nil
	}
	if !s.ptz.take([]string{s.ptz.budgetKey(id, query)}) {
		return "", errPtzBusy
	}
	text, err := cam.ptz(ctx, query)
	if err != nil {
		return "", err
	}
	s.ptz.mu.Lock()
	s.ptz.cache[key] = ptzCached{text: text, at: time.Now()}
	s.ptz.mu.Unlock()
	return text, nil
}

// ---- Commands ----

// ptzRequest is what the UI asks for. Only these actions exist; each becomes one fixed ptz.cgi query.
type ptzRequest struct {
	Channel int    `json:"channel"`
	Action  string `json:"action"` // move | stop | zoom | home | preset
	Pan     int    `json:"pan"`    // -100..100, right is positive
	Tilt    int    `json:"tilt"`   // -100..100, up is positive
	Zoom    int    `json:"zoom"`   // relative zoom steps, -9999..9999, in is positive
	Preset  string `json:"preset"`
}

func ptzStopQuery(channel int) string {
	return "camera=" + strconv.Itoa(channel) + "&continuouspantiltmove=0,0"
}

// query builds the ptz.cgi arguments of a request: values clamped, the preset name escaped. A move at
// speed 0, 0 is a stop.
func (r ptzRequest) query() (string, error) {
	cam := "camera=" + strconv.Itoa(r.Channel) + "&"
	clamp := func(v, lo, hi int) int { return min(max(v, lo), hi) }
	switch r.Action {
	case "move":
		x, y := clamp(r.Pan, -100, 100), clamp(r.Tilt, -100, 100)
		if x == 0 && y == 0 {
			return ptzStopQuery(r.Channel), nil
		}
		return fmt.Sprintf("%scontinuouspantiltmove=%d,%d&timeout=%d", cam, x, y, ptzMoveTimeout), nil
	case "stop":
		return ptzStopQuery(r.Channel), nil
	case "zoom":
		z := clamp(r.Zoom, -9999, 9999)
		if z == 0 {
			return "", errors.New("a zoom needs a direction")
		}
		return cam + "rzoom=" + strconv.Itoa(z), nil
	case "home":
		return cam + "move=home", nil
	case "preset":
		name := r.Preset
		if strings.TrimSpace(name) == "" || len(name) > 64 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
			return "", errors.New("choose a preset")
		}
		return cam + "gotoserverpresetname=" + strings.ReplaceAll(url.QueryEscape(name), "+", "%20"), nil
	}
	return "", errors.New("unknown PTZ action")
}

// ptzChannel reads the channel of a request and checks the device has it.
func ptzChannel(d storedDevice, ch int) error {
	if ch == 1 && len(d.Channels) == 0 {
		return nil
	}
	for i, c := range d.Channels {
		if c.Index == ch || (c.Index <= 0 && i+1 == ch) {
			return nil
		}
	}
	return errors.New("the camera has no such view")
}

func ptzFail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errPtzBusy):
		fail(w, http.StatusTooManyRequests, err)
	case isProblem(err):
		fail(w, http.StatusBadGateway, err)
	default:
		fail(w, http.StatusUnprocessableEntity, err)
	}
}

// ptzCommand handles POST /api/op/devices/{id}/ptz.
func (s *server) ptzCommand(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	cam, d, ok := s.cameraFor(id)
	if !ok {
		fail(w, http.StatusNotFound, errors.New("unknown device"))
		return
	}
	var req ptzRequest
	if err := readJSON(r, &req); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	if err := ptzChannel(d, req.Channel); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	query, err := req.query()
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	key := id + "/" + strconv.Itoa(req.Channel)
	l := s.ptz.lock(key)
	l.Lock()
	defer l.Unlock()

	stop := query == ptzStopQuery(req.Channel)
	sentKey, stopKey := s.ptz.budgetKey(id, query), s.ptz.budgetKey(id, ptzStopQuery(req.Channel))
	switch {
	case stop && !s.ptz.isMoving(key):
		// Nothing of ours is moving (the move was refused, failed, or ran into its timeout): no request.
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	case req.Action == "move" && !stop:
		if !s.ptz.take([]string{sentKey}, stopKey) {
			ptzFail(w, errPtzBusy)
			return
		}
	default:
		if !s.ptz.take([]string{sentKey}) {
			ptzFail(w, errPtzBusy)
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	_, err = cam.ptz(ctx, query)
	switch {
	case err != nil:
		ptzFail(w, err) // a failed stop: the camera still stops at the move's timeout
		return
	case req.Action == "move" && !stop:
		s.ptz.setMoving(key, time.Now().Add(ptzMoveTimeout*time.Second))
	default:
		s.ptz.setMoving(key, time.Time{}) // a stop, or a preset or home that ends a move
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ptzInfo handles GET /api/op/devices/{id}/ptz/presets?channel=N: what the channel offers and its presets.
func (s *server) ptzInfo(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	cam, d, ok := s.cameraFor(id)
	if !ok {
		fail(w, http.StatusNotFound, errors.New("unknown device"))
		return
	}
	ch, err := strconv.Atoi(r.URL.Query().Get("channel"))
	if err != nil {
		ch = 1
	}
	if err := ptzChannel(d, ch); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	info, err := s.ptzCachedText(ctx, cam, id, "info=1&camera="+strconv.Itoa(ch))
	if errors.Is(err, errPtzRefused) {
		// The camera says it has PTZ but refuses it here ("PTZ disabled": digital PTZ switched off on a
		// fixed camera). Nothing to offer: the live tile shows no PTZ controls and no error.
		writeJSON(w, http.StatusOK, PtzInfo{Presets: []string{}})
		return
	}
	if err != nil {
		ptzFail(w, err)
		return
	}
	cmds := parsePtzCommands(info)
	out := PtzInfo{Move: cmds["continuouspantiltmove"], Zoom: cmds["rzoom"] && cmds["zoom"], Home: cmds["move"], Presets: []string{}}
	if cmds["gotoserverpresetname"] {
		if text, err := s.ptzCachedText(ctx, cam, id, "query=presetposall&format=json"); err == nil {
			out.Presets = parsePtzPresets(text, ch)
		}
	}
	writeJSON(w, http.StatusOK, out)
}
