package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

func basic(user, pass string) string {
	return base64.StdEncoding.EncodeToString([]byte(user + ":" + pass))
}

// ---- Types shared with the frontend (src/api/types.ts) ----

// Channel is one enabled view area of a camera (see viewareas.go).
type Channel struct {
	ID         string   `json:"id"` // <serial>/<index>
	Name       string   `json:"name"`
	Rotation   int      `json:"rotation"`
	Index      int      `json:"index"`                // VAPIX camera number: RTSP camera=, rules' camera=, recordings' source
	CameraName string   `json:"cameraName,omitempty"` // the camera's own name for it, e.g. "Camera 2", "Quad view"
	Source     int      `json:"source"`               // image sensor, 0-based
	Aspect     float64  `json:"aspect,omitempty"`     // width / height of the upright picture
	Label      string   `json:"label,omitempty"`      // the admin's own name; replaces the generated one
	Sizes      []string `json:"sizes,omitempty"`      // resolutions it can stream ("1920x1080"), largest first
}

// channelsFrom turns a camera's view areas into channels (named later by nameChannels).
func channelsFrom(areas []viewArea) []Channel {
	out := make([]Channel, len(areas))
	for i, a := range areas {
		out[i] = Channel{Index: a.Index, CameraName: a.Name, Source: a.Source, Rotation: a.Rotation, Aspect: a.Aspect, Sizes: a.Sizes}
	}
	return out
}

// keepLabels carries the admin's channel names over to a fresh list, by channel number.
func keepLabels(fresh, old []Channel) []Channel {
	byIndex := map[int]string{}
	for i, c := range old {
		n := c.Index
		if n == 0 {
			n = i + 1
		}
		byIndex[n] = c.Label
	}
	for i := range fresh {
		fresh[i].Label = byIndex[fresh[i].Index]
	}
	return fresh
}

type Disk struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	TotalBytes    int64  `json:"totalBytes"`
	FreeBytes     int64  `json:"freeBytes"`
	RetentionDays int    `json:"retentionDays"`
	Status        string `json:"status"`
	group         string // parameter group, e.g. S0
}

type StreamProfile struct {
	Name       string `json:"name"`
	Codec      string `json:"codec"`
	Resolution string `json:"resolution"`
	FPS        int    `json:"fps"`
}

type Rule struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Enabled       bool   `json:"enabled"`
	Condition     string `json:"condition"`
	Action        string `json:"action"` // record | record-while-active
	Storage       string `json:"storage"`
	Channel       string `json:"channel"`
	StreamProfile string `json:"streamProfile"`
	Prebuffer     int    `json:"prebuffer"`
	Postbuffer    int    `json:"postbuffer"`
}

type Segment struct {
	Start       int64  `json:"start"`
	End         int64  `json:"end"`
	Kind        string `json:"kind"` // continuous | event
	RecordingID string `json:"recordingId"`
	DiskID      string `json:"diskId"`
	Open        bool   `json:"open,omitempty"` // still being written; End is the time of the answer
}

// ---- Device information ----

type deviceInfo struct {
	Model, Serial, Firmware string
	Clock                   time.Time // the camera's clock, from the HTTP Date header
}

func (c *camera) info(ctx context.Context) (deviceInfo, error) {
	return c.infoMethod(ctx, "getAllProperties")
}

func (c *camera) infoMethod(ctx context.Context, method string) (deviceInfo, error) {
	body := []byte(`{"apiVersion":"1.0","context":"nave","method":"` + method + `"}`)
	data, header, err := c.call(ctx, http.MethodPost, "/axis-cgi/basicdeviceinfo.cgi", body, "application/json")
	if err != nil {
		return deviceInfo{}, err
	}
	var out struct {
		Data struct {
			PropertyList map[string]string `json:"propertyList"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return deviceInfo{}, fmt.Errorf("basicdeviceinfo: %w", err)
	}
	p := out.Data.PropertyList
	info := deviceInfo{Model: p["ProdShortName"], Serial: p["SerialNumber"], Firmware: p["Version"]}
	if info.Model == "" {
		info.Model = p["ProdNbr"]
	}
	info.Model = strings.TrimPrefix(info.Model, "AXIS ")
	if info.Serial == "" {
		return deviceInfo{}, errors.New("the device did not report a serial number; is it an Axis camera?")
	}
	if t, err := http.ParseTime(header.Get("Date")); err == nil {
		info.Clock = t
	}
	return info, nil
}

// params lists a parameter group as key/value pairs, without the leading "root.".
func (c *camera) params(ctx context.Context, group string) (map[string]string, error) {
	data, _, err := c.call(ctx, http.MethodGet, "/axis-cgi/param.cgi?action=list&group="+url.QueryEscape(group), nil, "")
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if ok {
			out[strings.TrimPrefix(k, "root.")] = v
		}
	}
	return out, nil
}

// ---- Storage ----

func diskName(id string) string {
	switch id {
	case "SD_DISK":
		return "SD card"
	case "NetworkShare":
		return "Network share"
	}
	return id
}

func (c *camera) disks(ctx context.Context) ([]Disk, error) {
	data, _, err := c.call(ctx, http.MethodGet, "/axis-cgi/disks/list.cgi?diskid=all&schemaversion=1", nil, "")
	if err != nil {
		return nil, err
	}
	var doc struct {
		Disks []struct {
			ID         string `xml:"diskid,attr"`
			Total      int64  `xml:"totalsize,attr"`
			Free       int64  `xml:"freesize,attr"`
			MaxAge     int    `xml:"cleanupmaxage,attr"`
			Policy     string `xml:"cleanuppolicy,attr"`
			Locked     string `xml:"locked,attr"`
			Full       string `xml:"full,attr"`
			ReadOnly   string `xml:"readonly,attr"`
			Status     string `xml:"status,attr"`
			Filesystem string `xml:"filesystem,attr"`
			Group      string `xml:"group,attr"`
		} `xml:"disks>disk"`
	}
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("disks/list: %w", err)
	}
	var out []Disk
	for _, d := range doc.Disks {
		disk := Disk{ID: d.ID, Name: diskName(d.ID), TotalBytes: d.Total * 1024, FreeBytes: d.Free * 1024, group: d.Group}
		if strings.EqualFold(d.Policy, "fifo") && d.MaxAge > 0 {
			disk.RetentionDays = d.MaxAge
		}
		yes := func(s string) bool { return strings.EqualFold(s, "yes") || strings.EqualFold(s, "true") }
		switch status := strings.ToLower(d.Status); {
		case status == "ok" && (yes(d.Locked) || yes(d.ReadOnly)):
			disk.Status = "locked"
		case status == "ok" && yes(d.Full):
			disk.Status = "full"
		case status == "ok":
			disk.Status = "ok"
		case status == "failed":
			disk.Status = "failed"
		case status == "disconnected" || status == "":
			disk.Status = "missing"
		case d.Filesystem == "" || strings.EqualFold(d.Filesystem, "unknown"):
			disk.Status = "unformatted"
		default: // present but not mounted ("connected")
			disk.Status = "unmounted"
		}
		// A share that was never set up is not a storage of this camera.
		if d.ID == "NetworkShare" && disk.Status == "missing" && d.Total == 0 {
			continue
		}
		out = append(out, disk)
	}
	return out, nil
}

// setRetention makes a disk keep recordings for a number of days; 0 keeps them until the disk is full.
func (c *camera) setRetention(ctx context.Context, group string, days int) error {
	if group == "" {
		return errors.New("the camera did not report this storage's parameter group")
	}
	q := url.Values{"action": {"update"}}
	q.Set("Storage."+group+".CleanupPolicyActive", "fifo")
	q.Set("Storage."+group+".CleanupMaxAge", strconv.Itoa(days))
	data, _, err := c.call(ctx, http.MethodGet, "/axis-cgi/param.cgi?"+q.Encode(), nil, "")
	if err != nil {
		return err
	}
	if !strings.Contains(string(data), "OK") {
		return fmt.Errorf("the camera did not accept the setting: %s", strings.TrimSpace(string(data)))
	}
	return nil
}

// ---- Recordings ----

type recording struct {
	ID, Disk, Source, Type, Status string
	Start, Stop                    time.Time
}

func (c *camera) recordings(ctx context.Context) ([]recording, error) {
	data, _, err := c.call(ctx, http.MethodGet, "/axis-cgi/record/list.cgi?recordingid=all&schemaversion=1", nil, "")
	if err != nil {
		return nil, err
	}
	var doc struct {
		Recs []struct {
			ID     string `xml:"recordingid,attr"`
			Disk   string `xml:"diskid,attr"`
			Source string `xml:"source,attr"`
			Type   string `xml:"recordingtype,attr"`
			Status string `xml:"recordingstatus,attr"`
			Start  string `xml:"starttime,attr"`
			Stop   string `xml:"stoptime,attr"`
		} `xml:"recordings>recording"`
	}
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("record/list: %w", err)
	}
	out := make([]recording, 0, len(doc.Recs))
	for _, r := range doc.Recs {
		start, err := time.Parse(time.RFC3339Nano, r.Start)
		if err != nil {
			continue
		}
		rec := recording{ID: r.ID, Disk: r.Disk, Source: r.Source, Type: r.Type, Status: r.Status, Start: start}
		if stop, err := time.Parse(time.RFC3339Nano, r.Stop); err == nil {
			rec.Stop = stop
		}
		out = append(out, rec)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start.Before(out[j].Start) })
	return out, nil
}

// exportPath is the camera URL that streams one recording, or a part of it, as a Matroska file.
func exportPath(recordingID, diskID string, from, to time.Time) string {
	q := url.Values{"schemaversion": {"1"}, "recordingid": {recordingID}, "diskid": {diskID}, "exportformat": {"matroska"}}
	if !from.IsZero() {
		q.Set("starttime", from.UTC().Format("2006-01-02T15:04:05Z"))
	}
	if !to.IsZero() {
		// Whole seconds only: round the end up, so the last part of the range is not cut off.
		q.Set("stoptime", to.Add(time.Second-time.Millisecond).UTC().Format("2006-01-02T15:04:05Z"))
	}
	return "/axis-cgi/record/export/exportrecording.cgi?" + q.Encode()
}

// ---- Stream profiles ----

func (c *camera) streamProfiles(ctx context.Context) ([]StreamProfile, error) {
	body := []byte(`{"apiVersion":"1.0","context":"nave","method":"list","params":{"streamProfileName":[]}}`)
	data, _, err := c.call(ctx, http.MethodPost, "/axis-cgi/streamprofile.cgi", body, "application/json")
	if err != nil {
		return nil, err
	}
	var out struct {
		Data struct {
			Profiles []struct {
				Name       string `json:"name"`
				Parameters string `json:"parameters"`
			} `json:"streamProfile"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("streamprofile: %w", err)
	}
	profiles := []StreamProfile{}
	for _, p := range out.Data.Profiles {
		q, _ := url.ParseQuery(p.Parameters)
		sp := StreamProfile{Name: p.Name, Codec: "H.264", Resolution: strings.ReplaceAll(q.Get("resolution"), "x", "×")}
		if strings.EqualFold(q.Get("videocodec"), "h265") {
			sp.Codec = "H.265"
		}
		sp.FPS, _ = strconv.Atoi(q.Get("fps"))
		profiles = append(profiles, sp)
	}
	return profiles, nil
}

func (c *camera) createStreamProfile(ctx context.Context, p StreamProfile) error {
	codec := "h264"
	if p.Codec == "H.265" {
		codec = "h265"
	}
	params := "videocodec=" + codec
	if p.Resolution != "" {
		params += "&resolution=" + strings.ReplaceAll(p.Resolution, "×", "x")
	}
	if p.FPS > 0 {
		params += "&fps=" + strconv.Itoa(p.FPS)
	}
	body, _ := json.Marshal(map[string]any{
		"apiVersion": "1.0", "context": "nave", "method": "create",
		"params": map[string]any{"streamProfile": []map[string]string{{"name": p.Name, "description": "Created by NAVE", "parameters": params}}},
	})
	data, _, err := c.call(ctx, http.MethodPost, "/axis-cgi/streamprofile.cgi", body, "application/json")
	if err != nil {
		return err
	}
	var out struct {
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(data, &out) == nil && out.Error != nil {
		return fmt.Errorf("the camera refused the stream profile: %s", out.Error.Message)
	}
	return nil
}
