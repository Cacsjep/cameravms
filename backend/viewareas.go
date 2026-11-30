package main

import (
	"context"
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// View areas. A channel of this app is one enabled view area of a camera (VAPIX Image.I<n>), as in OADM:
// RTSP camera=, rules' camera= and record/list.cgi's source all count view areas, numbered n+1. A camera
// with one sensor can have several view areas; a multi-sensor camera has one per sensor plus, on some
// models, a quad or group view. Every enabled one is a channel (decided with the user on 2026-11-30); a
// disabled one is left out.

// viewArea is what one channel is on the camera.
type viewArea struct {
	Index    int      // VAPIX camera number, n+1 of Image.I<n>
	Name     string   // the camera's own name, e.g. "View Area 1", "Camera 2", "Quad view"
	Source   int      // the image sensor, 0-based; a group view's lowest
	Rotation int      // 0, 90, 180 or 270
	Aspect   float64  // width / height of the upright picture
	Sizes    []string // the resolutions it can stream ("1920x1080"), largest first
}

var viewAreaKey = regexp.MustCompile(`^Image\.I(\d+)\.`)

// parseViewAreas reads the view areas from the parameter groups Image and Properties.Image.
func parseViewAreas(p map[string]string) []viewArea {
	seen := map[int]bool{}
	for k := range p {
		if m := viewAreaKey.FindStringSubmatch(k); m != nil {
			if n, err := strconv.Atoi(m[1]); err == nil && n < 64 {
				seen[n] = true
			}
		}
	}
	if len(seen) == 0 { // no view area parameters: one picture, camera 1
		return []viewArea{{Index: 1, Name: "", Aspect: aspectOf(p, -1, 0), Sizes: sizesOf(p, -1)}}
	}
	var ns []int
	for n := range seen {
		ns = append(ns, n)
	}
	sort.Ints(ns)
	out := []viewArea{}
	for _, n := range ns {
		pre := "Image.I" + strconv.Itoa(n) + "."
		if strings.EqualFold(p[pre+"Enabled"], "no") {
			continue
		}
		v := viewArea{Index: n + 1, Name: strings.TrimSpace(p[pre+"Name"])}
		first := true // a group view lists several sensors: it counts as the lowest, as in OADM
		for _, src := range strings.Split(p[pre+"Source"], ",") {
			if x, err := strconv.Atoi(strings.TrimSpace(src)); err == nil && (first || x < v.Source) {
				v.Source, first = x, false
			}
		}
		if r, err := strconv.Atoi(p[pre+"Appearance.Rotation"]); err == nil {
			v.Rotation = ((r % 360) + 360) % 360
		}
		v.Aspect = aspectOf(p, n, v.Rotation)
		v.Sizes = sizesOf(p, n)
		out = append(out, v)
	}
	if len(out) == 0 { // every view area disabled: the camera still streams camera 1
		return []viewArea{{Index: 1, Aspect: aspectOf(p, 0, 0), Sizes: sizesOf(p, 0)}}
	}
	return out
}

// sizesOf lists the resolutions a view area can stream, largest first, from the same parameters as
// aspectOf. The UI asks each live pane for the smallest one that still fills it.
func sizesOf(p map[string]string, n int) []string {
	list := ""
	if n >= 0 {
		list = p["Properties.Image.I"+strconv.Itoa(n)+".Resolution"]
	}
	if list == "" {
		list = p["Properties.Image.Resolution"]
	}
	type size struct {
		s    string
		w, h int
	}
	var out []size
	seen := map[string]bool{}
	for _, r := range strings.Split(list, ",") {
		r = strings.TrimSpace(r)
		a, b, ok := strings.Cut(r, "x")
		x, err1 := strconv.Atoi(a)
		y, err2 := strconv.Atoi(b)
		if ok && err1 == nil && err2 == nil && x > 0 && y > 0 && !seen[r] {
			seen[r] = true
			out = append(out, size{r, x, y})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].w*out[i].h > out[j].w*out[j].h })
	sizes := make([]string, len(out))
	for i, s := range out {
		sizes[i] = s.s
	}
	return sizes
}

// aspectOf is the picture's width / height: from the largest resolution the view area offers (or the
// camera's list), turned for a rotation of 90 or 270 degrees. 16:9 when nothing is known.
func aspectOf(p map[string]string, n, rotation int) float64 {
	list := ""
	if n >= 0 {
		list = p["Properties.Image.I"+strconv.Itoa(n)+".Resolution"]
	}
	if list == "" {
		list = p["Properties.Image.Resolution"]
	}
	w, h := 0, 0
	for _, r := range strings.Split(list, ",") {
		a, b, ok := strings.Cut(strings.TrimSpace(r), "x")
		x, err1 := strconv.Atoi(a)
		y, err2 := strconv.Atoi(b)
		if ok && err1 == nil && err2 == nil && x*y > w*h {
			w, h = x, y
		}
	}
	if w == 0 || h == 0 {
		w, h = 16, 9
	}
	if rotation == 90 || rotation == 270 {
		w, h = h, w
	}
	return float64(int(float64(w)/float64(h)*1000+0.5)) / 1000
}

// viewAreas reads a camera's view areas in one param.cgi call.
func (c *camera) viewAreas(ctx context.Context) ([]viewArea, error) {
	p, err := c.params(ctx, "Image,Properties.Image")
	if err != nil {
		if errors.Is(err, errAuth) || errors.Is(err, errOffline) || errors.Is(err, errCert) {
			return nil, err
		}
		p = map[string]string{} // an answer without these groups: one picture
	}
	return parseViewAreas(p), nil
}
