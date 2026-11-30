package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// A stand-in camera: digest login, the VAPIX answers the backend reads, and a WebSocket-style upgrade that echoes.
const eventInstances = `<SOAP-ENV:Envelope xmlns:SOAP-ENV="http://www.w3.org/2003/05/soap-envelope" xmlns:aev="http://www.axis.com/vapix/ws/event1" xmlns:wstop="http://docs.oasis-open.org/wsn/t-1" xmlns:tns1="http://www.onvif.org/ver10/topics" xmlns:tnsaxis="http://www.axis.com/2009/event/topics"><SOAP-ENV:Body><aev:GetEventInstancesResponse><wstop:TopicSet>
<tnsaxis:CameraApplicationPlatform><VMD aev:NiceName="Video Motion Detection"><Camera1ProfileANY wstop:topic="true" aev:NiceName="VMD 4: Any Profile"><aev:MessageInstance aev:isProperty="true"><aev:DataInstance><aev:SimpleItemInstance Type="xsd:boolean" Name="active" isPropertyState="true"/></aev:DataInstance></aev:MessageInstance></Camera1ProfileANY></VMD></tnsaxis:CameraApplicationPlatform>
<tns1:Device aev:NiceName="Device"><tnsaxis:IO aev:NiceName="I/O"><Port wstop:topic="true" aev:NiceName="Digital input port"><aev:MessageInstance aev:isProperty="true"><aev:SourceInstance><aev:SimpleItemInstance Type="xsd:int" Name="port"/></aev:SourceInstance><aev:DataInstance><aev:SimpleItemInstance Type="xsd:boolean" Name="state"/></aev:DataInstance></aev:MessageInstance></Port></tnsaxis:IO></tns1:Device>
<tns1:RuleEngine><tnsaxis:Counter wstop:topic="true"><aev:MessageInstance><aev:DataInstance><aev:SimpleItemInstance Type="xsd:int" Name="count"/></aev:DataInstance></aev:MessageInstance></tnsaxis:Counter></tns1:RuleEngine>
</wstop:TopicSet></aev:GetEventInstancesResponse></SOAP-ENV:Body></SOAP-ENV:Envelope>`

type fakeCamera struct {
	t    *testing.T
	soap []string
	// PTZ: ptzModes is Properties.PTZ.DriverModeList ("" = no PTZ); ptz collects the ptz.cgi queries.
	ptzModes string
	ptz      []string
}

// Answers of an AXIS Q6411-LE (AXIS OS 13.0.88), recorded by OADM.
const ptzInfo = `Available commands
:
{camera=[n]}
whoami=yes
center=[x],[y]
   imagewidth=[n]
   imageheight=[n]
move={ home | up | down | left | right | upleft | upright | downleft | downright | stop }
zoom=[n]
rzoom=[offset]
continuouspantiltmove=[x-speed],[y-speed]
   proportionalspeed={ disabled }
   timeout=[seconds]
continuouszoommove=[speed]
gotoserverpresetname=[name]
query={ speed | position | presetposall }
   format={ json }
`
const ptzPresets = `{"Camera 1": {"presets": ["presetposno1=Home", "presetposno2=Gate"]}, "Camera 2": {"presets": ["presetposno1=Home"]}}`

func (f *fakeCamera) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	auth := r.Header.Get("Authorization")
	if !f.validDigest(auth, r.Method, r.URL.RequestURI()) {
		w.Header().Set("WWW-Authenticate", `Digest realm="AXIS_B8A44F000001", nonce="abc123", algorithm=MD5, qop="auth"`)
		w.WriteHeader(401)
		return
	}
	switch {
	case r.URL.Path == "/axis-cgi/basicdeviceinfo.cgi":
		fmt.Fprint(w, `{"apiVersion":"1.0","data":{"propertyList":{"ProdShortName":"AXIS P3268-LVE","SerialNumber":"B8A44F000001","Version":"12.6.85"}}}`)
	case r.URL.Path == "/axis-cgi/param.cgi" && r.URL.Query().Get("action") == "update":
		f.soap = append(f.soap, r.URL.RawQuery)
		fmt.Fprint(w, "OK")
	case r.URL.Path == "/axis-cgi/param.cgi" && strings.Contains(r.URL.Query().Get("group"), "Properties.PTZ"):
		// One call for several groups, as the backend asks: param.cgi takes a comma-separated list.
		for _, g := range strings.Split(r.URL.Query().Get("group"), ",") {
			switch {
			case g == "Properties.PTZ" && f.ptzModes == "":
				fmt.Fprint(w, "root.Properties.PTZ.PTZ=no\n")
			case g == "Properties.PTZ":
				fmt.Fprintf(w, "root.Properties.PTZ.PTZ=yes\nroot.Properties.PTZ.DriverModeList=%s\n", f.ptzModes)
			case g == "PTZ.ImageSource":
				fmt.Fprint(w, "root.PTZ.ImageSource.I0.PTZEnabled=true\nroot.PTZ.ImageSource.I1.PTZEnabled=false\n")
			case g == "Properties.Audio.Audio":
				fmt.Fprint(w, "root.Properties.Audio.Audio=yes\n")
			case g == "System.PreventDoSAttack": // off: the stand-in does not limit requests
				fmt.Fprint(w, "root.System.PreventDoSAttack=no\n")
			}
		}
	case r.URL.Path == "/axis-cgi/com/ptz.cgi":
		f.ptz = append(f.ptz, r.URL.RawQuery)
		q := r.URL.Query()
		switch {
		case q.Get("info") == "1":
			fmt.Fprint(w, ptzInfo)
		case q.Get("query") == "presetposall":
			fmt.Fprint(w, ptzPresets)
		case q.Has("gotoserverpresetname") && q.Get("gotoserverpresetname") != "Gate":
			fmt.Fprint(w, "Error:\ngoto preset: No such preset position found\n")
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	case r.URL.Path == "/axis-cgi/param.cgi" && r.URL.Query().Get("group") == "ImageSource.NbrOfSources":
		fmt.Fprint(w, "root.ImageSource.NbrOfSources=2\n")
	case r.URL.Path == "/axis-cgi/param.cgi":
		fmt.Fprint(w, "root.Image.I0.Appearance.Rotation=0\nroot.Image.I1.Appearance.Rotation=90\n")
	case r.URL.Path == "/axis-cgi/time.cgi": // the camera's clock runs 7 seconds ahead
		fmt.Fprintf(w, `{"apiVersion":"1.0","data":{"dateTime":%q}}`, time.Now().Add(7*time.Second).UTC().Format(time.RFC3339))
	case r.URL.Path == "/axis-cgi/disks/list.cgi":
		fmt.Fprint(w, `<?xml version="1.0"?><root><disks numberofdisks="2"><disk diskid="SD_DISK" name="" totalsize="124868608" freesize="62434304" cleanuplevel="99" cleanupmaxage="14" cleanuppolicy="fifo" locked="no" full="no" readonly="no" status="OK" filesystem="ext4" group="S0"/><disk diskid="NetworkShare" name="" totalsize="0" freesize="0" cleanuplevel="90" cleanupmaxage="7" cleanuppolicy="fifo" locked="no" full="no" readonly="no" status="disconnected" filesystem="cifs" group="S1"/></disks></root>`)
	case r.URL.Path == "/axis-cgi/record/list.cgi":
		fmt.Fprint(w, `<root><recordings totalnumberofrecordings="2" numberofrecordings="2"><recording diskid="SD_DISK" recordingid="20261129_100000_AAAA_B8A44F000001" starttime="2026-11-29T10:00:00.123456Z" stoptime="2026-11-29T10:05:00.000000Z" recordingstatus="completed" recordingtype="triggered" source="1"><video/></recording><recording diskid="SD_DISK" recordingid="20261129_110000_BBBB_B8A44F000001" starttime="2026-11-29T11:00:00.000000Z" stoptime="" recordingstatus="recording" recordingtype="continuous" source="1"/></recordings></root>`)
	case r.URL.Path == "/axis-cgi/streamprofile.cgi":
		fmt.Fprint(w, `{"apiVersion":"1.0","method":"list","data":{"streamProfile":[{"name":"Recording","description":"","parameters":"videocodec=h264&resolution=1920x1080&fps=15"}],"maxProfiles":26}}`)
	case r.URL.Path == "/vapix/services":
		body, _ := io.ReadAll(r.Body)
		f.soap = append(f.soap, string(body))
		switch s := string(body); {
		case strings.Contains(s, "GetEventInstances"):
			fmt.Fprint(w, eventInstances)
		case strings.Contains(s, "GetActionRules"):
			fmt.Fprint(w, `<SOAP-ENV:Envelope xmlns:SOAP-ENV="http://www.w3.org/2003/05/soap-envelope" xmlns:aa="http://www.axis.com/vapix/ws/action1" xmlns:wsnt="http://docs.oasis-open.org/wsn/b-2"><SOAP-ENV:Body><aa:GetActionRulesResponse><aa:ActionRules><aa:ActionRule><aa:RuleID>3</aa:RuleID><aa:Name>Motion</aa:Name><aa:Enabled>true</aa:Enabled><aa:StartEvent><wsnt:TopicExpression Dialect="x">tnsaxis:CameraApplicationPlatform/VMD/Camera1ProfileANY</wsnt:TopicExpression><wsnt:MessageContent Dialect="y">boolean(//SimpleItem[@Name="active" and @Value="1"]) and boolean(//SimpleItem[@Name="zone" and @Value="2"])</wsnt:MessageContent></aa:StartEvent><aa:Conditions><aa:Condition><wsnt:TopicExpression Dialect="x">tns1:Device/tnsaxis:IO/Port</wsnt:TopicExpression><wsnt:MessageContent Dialect="y">boolean(//SimpleItem[@Name="port" and @Value="1"])</wsnt:MessageContent></aa:Condition></aa:Conditions><aa:PrimaryAction>7</aa:PrimaryAction></aa:ActionRule><aa:ActionRule><aa:RuleID>4</aa:RuleID><aa:Name>Mail</aa:Name><aa:Enabled>true</aa:Enabled><aa:PrimaryAction>8</aa:PrimaryAction></aa:ActionRule></aa:ActionRules></aa:GetActionRulesResponse></SOAP-ENV:Body></SOAP-ENV:Envelope>`)
		case strings.Contains(s, "GetActionConfigurations"):
			fmt.Fprint(w, `<SOAP-ENV:Envelope xmlns:SOAP-ENV="http://www.w3.org/2003/05/soap-envelope" xmlns:aa="http://www.axis.com/vapix/ws/action1"><SOAP-ENV:Body><aa:GetActionConfigurationsResponse><aa:ActionConfigurations><aa:ActionConfiguration><aa:ConfigurationID>7</aa:ConfigurationID><aa:Name>Motion</aa:Name><aa:TemplateToken>com.axis.action.fixed.recording.storage</aa:TemplateToken><aa:Parameters><aa:Parameter Name="stream_options" Value="camera=2&amp;streamprofile=Recording"/><aa:Parameter Name="storage_id" Value="SD_DISK"/><aa:Parameter Name="pre_duration" Value="5000"/><aa:Parameter Name="post_duration" Value="10000"/></aa:Parameters></aa:ActionConfiguration><aa:ActionConfiguration><aa:ConfigurationID>8</aa:ConfigurationID><aa:TemplateToken>com.axis.action.fixed.notification.smtp</aa:TemplateToken></aa:ActionConfiguration></aa:ActionConfigurations></aa:GetActionConfigurationsResponse></SOAP-ENV:Body></SOAP-ENV:Envelope>`)
		case strings.Contains(s, "AddActionConfiguration"):
			fmt.Fprint(w, `<e:Envelope xmlns:e="http://www.w3.org/2003/05/soap-envelope" xmlns:aa="http://www.axis.com/vapix/ws/action1"><e:Body><aa:AddActionConfigurationResponse><aa:ConfigurationID>9</aa:ConfigurationID></aa:AddActionConfigurationResponse></e:Body></e:Envelope>`)
		default:
			fmt.Fprint(w, `<e:Envelope xmlns:e="http://www.w3.org/2003/05/soap-envelope"><e:Body/></e:Envelope>`)
		}
	case r.URL.Path == "/rtsp-over-websocket":
		conn, buf, _ := w.(http.Hijacker).Hijack()
		defer conn.Close()
		fmt.Fprintf(conn, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: for-%s\r\n\r\n", r.Header.Get("Sec-WebSocket-Key"))
		line, _ := buf.ReadString('\n')
		fmt.Fprint(conn, "echo:"+line)
	default:
		http.NotFound(w, r)
	}
}

func (f *fakeCamera) validDigest(auth, method, uri string) bool {
	ch := &challenge{}
	fields := map[string]string{}
	for _, m := range challengeField.FindAllStringSubmatch(strings.TrimPrefix(auth, "Digest "), -1) {
		fields[m[1]] = m[2] + m[3]
	}
	_ = ch
	h := func(s string) string { sum := md5.Sum([]byte(s)); return hex.EncodeToString(sum[:]) }
	want := h(h("mvms:AXIS_B8A44F000001:secret") + ":abc123:" + fields["nc"] + ":" + fields["cnonce"] + ":auth:" + h(method+":"+uri))
	return fields["response"] == want && fields["uri"] == uri
}

func setup(t *testing.T) (*server, *fakeCamera, string) {
	fake := &fakeCamera{t: t}
	ts := httptest.NewTLSServer(fake)
	t.Cleanup(ts.Close)
	st, err := openStore(filepath.Join(t.TempDir(), "store.json"))
	if err != nil {
		t.Fatal(err)
	}
	return newServer(st, false, 4), fake, strings.TrimPrefix(ts.URL, "https://")
}

func request(t *testing.T, h http.Handler, method, path, body string) (int, string) {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func TestAddListAndRules(t *testing.T) {
	s, fake, addr := setup(t)
	h := s.handler()
	conn := fmt.Sprintf(`{"address":%q,"user":"mvms","password":"secret"}`, addr)

	if code, body := request(t, h, "POST", "/local/cameravms/api/admin/devices/verify", fmt.Sprintf(`{"address":%q,"user":"mvms","password":"wrong"}`, addr)); code != 422 || !strings.Contains(body, "Wrong user or password") {
		t.Fatalf("wrong password: %d %s", code, body)
	}
	if code, body := request(t, h, "POST", "/local/cameravms/api/admin/devices/verify", conn); code != 200 || !strings.Contains(body, `"channels":2`) || !strings.Contains(body, "SD card, 127 GB") {
		t.Fatalf("verify: %d %s", code, body)
	}
	if code, body := request(t, h, "POST", "/local/cameravms/api/admin/devices", conn); code != 200 {
		t.Fatalf("add: %d %s", code, body)
	}
	if code, _ := request(t, h, "POST", "/local/cameravms/api/admin/devices", conn); code != 409 {
		t.Fatalf("second add should be refused, got %d", code)
	}

	code, body := request(t, h, "GET", "/local/cameravms/api/admin/devices", "")
	var devices []Device
	if err := json.Unmarshal([]byte(body), &devices); err != nil || code != 200 || len(devices) != 1 {
		t.Fatalf("devices: %d %s", code, body)
	}
	d := devices[0]
	if !d.Reachable || d.ID != "B8A44F000001" || len(d.Channels) != 2 || d.Channels[1].Rotation != 90 || d.Channels[1].Name != "P3268-LVE · View 2" {
		t.Fatalf("device: %+v", d)
	}
	if len(d.Disks) != 1 || d.Disks[0].Status != "ok" || d.Disks[0].RetentionDays != 14 || d.Disks[0].Name != "SD card" {
		t.Fatalf("disks: %+v", d.Disks)
	}
	wantConds := []Condition{
		{ID: "tnsaxis:CameraApplicationPlatform/VMD/Camera1ProfileANY", Label: "Video Motion Detection · VMD 4: Any Profile", Group: "CameraApplicationPlatform", Stateful: true},
		{ID: "tns1:Device/tnsaxis:IO/Port", Label: "I/O · Digital input port", Group: "Device", Stateful: true},
		{ID: "tns1:RuleEngine/tnsaxis:Counter", Label: "Counter", Group: "RuleEngine", Stateful: false}, // no state: can start a recording only
	}
	if fmt.Sprint(d.Conditions) != fmt.Sprint(wantConds) {
		t.Fatalf("conditions:\n got %+v\nwant %+v", d.Conditions, wantConds)
	}
	if len(d.Rules) != 1 {
		t.Fatalf("rules: %+v", d.Rules)
	}
	want := Rule{ID: "3", Name: "Motion", Enabled: true, Condition: "tnsaxis:CameraApplicationPlatform/VMD/Camera1ProfileANY", Action: "record", Storage: "SD card", Channel: "B8A44F000001/2", StreamProfile: "Recording", Prebuffer: 5, Postbuffer: 10}
	if d.Rules[0] != want {
		t.Fatalf("rule:\n got %+v\nwant %+v", d.Rules[0], want)
	}
	if len(d.StreamProfiles) != 1 || d.StreamProfiles[0] != (StreamProfile{Name: "Recording", Codec: "H.264", Resolution: "1920×1080", FPS: 15}) {
		t.Fatalf("profiles: %+v", d.StreamProfiles)
	}

	// Operators get neither the address nor the account.
	_, body = request(t, h, "GET", "/local/cameravms/api/op/devices", "")
	if strings.Contains(body, addr) || strings.Contains(body, "mvms") || strings.Contains(body, "secret") {
		t.Fatalf("operator list leaks connection details: %s", body)
	}

	// Recordings of channel 1: one finished event clip, one continuous recording still running.
	_, body = request(t, h, "GET", "/local/cameravms/api/op/recordings?channel=B8A44F000001/1", "")
	var segs []Segment
	_ = json.Unmarshal([]byte(body), &segs)
	if len(segs) != 2 || segs[0].Kind != "event" || segs[1].Kind != "continuous" || segs[1].End <= segs[1].Start || segs[0].End-segs[0].Start != 299877 {
		t.Fatalf("recordings: %s", body)
	}
	_, body = request(t, h, "GET", "/local/cameravms/api/op/export/list?channel=B8A44F000001/1&from=1795946460000&to=1795946520000", "")
	if !strings.Contains(body, "p3268-lve-view-1_") || strings.Count(body, `"name"`) != 1 {
		t.Fatalf("export list: %s", body)
	}

	// A new "record while active" rule on the digital input.
	fake.soap = nil
	rule := `{"id":"","name":"Door <open>","enabled":true,"condition":"tns1:Device/tnsaxis:IO/Port","action":"record-while-active","storage":"SD card","channel":"B8A44F000001/1","streamProfile":"","prebuffer":3,"postbuffer":8}`
	if code, body := request(t, h, "POST", "/local/cameravms/api/admin/devices/B8A44F000001/rules", rule); code != 200 {
		t.Fatalf("save rule: %d %s", code, body)
	}
	all := strings.Join(fake.soap, "\n")
	for _, part := range []string{
		"com.axis.action.unlimited.recording.storage", `Name="storage_id" Value="SD_DISK"`, `Name="pre_duration" Value="3000"`, `Name="post_duration" Value="0"`,
		"<aa:Name>Door &lt;open&gt;</aa:Name>", "<aa:Conditions><aa:Condition>", ">tns1:Device/tnsaxis:IO/Port<", "@Name=&#34;state&#34; and @Value=&#34;1&#34;", "<aa:PrimaryAction>9</aa:PrimaryAction>",
	} {
		if !strings.Contains(all, part) {
			t.Errorf("rule request lacks %q\n%s", part, all)
		}
	}

	// A trigger without a state cannot hold a recording.
	stateless := `{"id":"","name":"Count","enabled":true,"condition":"tns1:RuleEngine/tnsaxis:Counter","action":"record-while-active","storage":"SD card","channel":"B8A44F000001/1","streamProfile":"","prebuffer":3,"postbuffer":0}`
	if code, body := request(t, h, "POST", "/local/cameravms/api/admin/devices/B8A44F000001/rules", stateless); code != 422 || !strings.Contains(body, "no state") {
		t.Fatalf("stateless while active: %d %s", code, body)
	}
	// It can start one; then no "is active" filter is written.
	fake.soap = nil
	stateless = strings.Replace(stateless, "record-while-active", "record", 1)
	if code, body := request(t, h, "POST", "/local/cameravms/api/admin/devices/B8A44F000001/rules", stateless); code != 200 {
		t.Fatalf("stateless record: %d %s", code, body)
	}
	if all := strings.Join(fake.soap, "\n"); !strings.Contains(all, "<aa:StartEvent>") || strings.Contains(all, "MessageContent") {
		t.Errorf("stateless rule request:\n%s", all)
	}

	// Saving an existing rule with the same trigger keeps the rule's own filter.
	fake.soap = nil
	motion := `{"id":"3","name":"Motion","enabled":true,"condition":"tnsaxis:CameraApplicationPlatform/VMD/Camera1ProfileANY","action":"record","storage":"SD card","channel":"B8A44F000001/2","streamProfile":"Recording","prebuffer":5,"postbuffer":10}`
	if code, body := request(t, h, "POST", "/local/cameravms/api/admin/devices/B8A44F000001/rules", motion); code != 200 {
		t.Fatalf("resave rule: %d %s", code, body)
	}
	if all := strings.Join(fake.soap, "\n"); !strings.Contains(all, "@Name=&#34;zone&#34; and @Value=&#34;2&#34;") {
		t.Errorf("resaved rule lost its filter:\n%s", all)
	}
	// ... its second condition, and its own stream options while the profile is the same.
	if all := strings.Join(fake.soap, "\n"); !strings.Contains(all, ">tns1:Device/tnsaxis:IO/Port<") || !strings.Contains(all, "@Name=&#34;port&#34;") || !strings.Contains(all, "streamprofile=Recording") {
		t.Errorf("resaved rule lost a condition or its stream options:\n%s", all)
	}

	// Retention and a cross-site request.
	fake.soap = nil
	if code, body := request(t, h, "PUT", "/local/cameravms/api/admin/devices/B8A44F000001/disks/SD_DISK/retention", `{"days":30}`); code != 200 || !strings.Contains(strings.Join(fake.soap, ""), "Storage.S0.CleanupMaxAge=30") {
		t.Fatalf("retention: %d %s %v", code, body, fake.soap)
	}
	req := httptest.NewRequest("DELETE", "/local/cameravms/api/admin/devices/B8A44F000001", nil)
	req.Header.Set("Origin", "https://evil.example")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Fatalf("cross-site delete: %d", rec.Code)
	}
}

func TestRelay(t *testing.T) {
	s, _, addr := setup(t)
	h := s.handler()
	if code, body := request(t, h, "POST", "/local/cameravms/api/admin/devices", fmt.Sprintf(`{"address":%q,"user":"mvms","password":"secret"}`, addr)); code != 200 {
		t.Fatalf("add: %d %s", code, body)
	}
	front := httptest.NewServer(h)
	defer front.Close()
	conn, err := net.Dial("tcp", strings.TrimPrefix(front.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	fmt.Fprint(conn, "GET /local/cameravms/ws/op/stream/B8A44F000001 HTTP/1.1\r\nHost: x\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Key: KEY123\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Protocol: binary\r\n\r\n")
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, nil)
	if err != nil || resp.StatusCode != 101 || resp.Header.Get("Sec-WebSocket-Accept") != "for-KEY123" {
		t.Fatalf("upgrade: %v %+v", err, resp)
	}
	fmt.Fprint(conn, "hello\n")
	line, _ := br.ReadString('\n')
	if line != "echo:hello\n" {
		t.Fatalf("relay: %q", line)
	}
}

func TestOffline(t *testing.T) {
	s, _, _ := setup(t)
	code, body := request(t, s.handler(), "POST", "/local/cameravms/api/admin/devices/verify", `{"address":"127.0.0.1:1","user":"a","password":"b"}`)
	if code != 422 || !bytes.Contains([]byte(body), []byte("No answer from this address")) {
		t.Fatalf("offline: %d %s", code, body)
	}
	_ = context.Background()
}

func TestCrossSiteRefused(t *testing.T) {
	s, _, _ := setup(t)
	h := s.handler()
	for _, ws := range []bool{false, true} {
		method := "POST"
		if ws {
			method = "GET"
		}
		req := httptest.NewRequest(method, "/local/cameravms/ws/op/stream/x", nil)
		req.Host = "camera"
		req.Header.Set("Origin", "https://evil.example")
		if ws {
			req.Header.Set("Upgrade", "websocket")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("websocket=%v: got %d, want 403", ws, rec.Code)
		}
	}
}

// Each proxy path has its own access level on the camera, so a route reached through another one is refused.
func TestMounts(t *testing.T) {
	s, _, _ := setup(t)
	s.ui = fstest.MapFS{"index.html": {Data: []byte("<p>ui</p>")}, "assets/a.js": {Data: []byte("x")}}
	h := s.handler()
	for _, c := range []struct {
		path string
		code int
	}{
		{"/local/cameravms/api/admin/ping", 200},
		{"/local/cameravms/ui/api/admin/ping", 403},       // came through "ui", an operator path
		{"/local/cameravms/api/op/x/api/admin/ping", 403}, // came through "api/op"
		{"/local/cameravms/ws/op/api/admin/ping", 403},
		{"/api/admin/ping", 403}, // not through the proxy at all
		{"/local/cameravms/api/op/views", 200},
		{"/local/cameravms/ui/ws/op/stream/x", 403},
		{"/local/cameravms/ui/", 200},
		{"/local/cameravms/ui/assets/a.js", 200},
		{"/local/cameravms/ui", 302},
		{"/local/cameravms/ui/missing.js", 404},
		{"/local/cameravms/other/", 404},
	} {
		req := httptest.NewRequest("GET", c.path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.code {
			t.Errorf("%s: got %d, want %d (%s)", c.path, rec.Code, c.code, rec.Body.String())
		}
		if rec.Code == 200 && (rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Last-Modified") != "" || rec.Header().Get("ETag") != "") {
			t.Errorf("%s: cache headers %v", c.path, rec.Header())
		}
	}
}

func TestParseCredentials(t *testing.T) {
	if u, p, err := parseCredentials("acap-cameravms:pa:ss\n"); err != nil || u != "acap-cameravms" || p != "pa:ss" {
		t.Errorf("got %q %q %v", u, p, err)
	}
	if _, _, err := parseCredentials("nonsense"); err == nil {
		t.Error("accepted an answer without a colon")
	}
}

// The clock check measures a camera that runs ahead, and its recordings are moved onto host time.
func TestClockDrift(t *testing.T) {
	s, _, addr := setup(t)
	h := s.handler()
	if code, body := request(t, h, "POST", "/local/cameravms/api/admin/devices", fmt.Sprintf(`{"address":%q,"user":"mvms","password":"secret"}`, addr)); code != 200 {
		t.Fatalf("add: %d %s", code, body)
	}
	_, before := request(t, h, "GET", "/local/cameravms/api/op/recordings?channel=B8A44F000001/1", "")
	s.checkClocks(context.Background())
	code, body := request(t, h, "GET", "/local/cameravms/api/op/clocks", "")
	var clocks map[string]ClockState
	if err := json.Unmarshal([]byte(body), &clocks); err != nil || code != 200 {
		t.Fatalf("clocks: %d %s", code, body)
	}
	if c := clocks["B8A44F000001"]; c.Error != "" || c.OffsetSeconds < 6 || c.OffsetSeconds > 8.5 {
		t.Fatalf("offset: %+v", c)
	}
	_, after := request(t, h, "GET", "/local/cameravms/api/op/recordings?channel=B8A44F000001/1", "")
	var a, b []Segment
	_ = json.Unmarshal([]byte(before), &a)
	_ = json.Unmarshal([]byte(after), &b)
	if len(a) == 0 || len(a) != len(b) {
		t.Fatalf("recordings: %s / %s", before, after)
	}
	if d := a[0].Start - b[0].Start; d < 6000 || d > 8500 {
		t.Fatalf("recording start moved by %d ms, want about 7000", d)
	}
}

func TestPTZ(t *testing.T) {
	s, fake, addr := setup(t)
	h := s.handler()
	if code, body := request(t, h, "POST", "/local/cameravms/api/admin/devices", fmt.Sprintf(`{"address":%q,"user":"mvms","password":"secret"}`, addr)); code != 200 {
		t.Fatalf("add: %d %s", code, body)
	}
	devicePTZ := func() string {
		s.invalidate("B8A44F000001")
		_, body := request(t, h, "GET", "/local/cameravms/api/op/devices", "")
		var devices []Device
		if err := json.Unmarshal([]byte(body), &devices); err != nil || len(devices) != 1 {
			t.Fatalf("devices: %s", body)
		}
		return fmt.Sprint(devices[0].PTZ)
	}
	// Without PTZ, and a multisensor that only forwards to a paired PTZ camera: none. Never a null.
	if got := devicePTZ(); got != "[]" {
		t.Fatalf("no PTZ: %s", got)
	}
	fake.ptzModes = "disabled,remote"
	if got := devicePTZ(); got != "[]" {
		t.Fatalf("remote PTZ only: %s", got)
	}
	// A PTZ camera whose second source has PTZ turned off.
	fake.ptzModes = "none"
	if got := devicePTZ(); got != "[1]" {
		t.Fatalf("PTZ channels: %s", got)
	}
	if len(fake.ptz) != 0 {
		t.Fatalf("detection sent PTZ commands: %v", fake.ptz)
	}

	// What channel 1 offers; asked again, it comes from the cache.
	for range 2 {
		code, body := request(t, h, "GET", "/local/cameravms/api/op/devices/B8A44F000001/ptz/presets?channel=1", "")
		if code != 200 || body != `{"move":true,"zoom":true,"home":true,"presets":["Home","Gate"]}`+"\n" {
			t.Fatalf("info: %d %s", code, body)
		}
	}
	if fmt.Sprint(fake.ptz) != "[info=1&camera=1 query=presetposall&format=json]" {
		t.Fatalf("info requests: %v", fake.ptz)
	}

	post := func(body string) (int, string) {
		return request(t, h, "POST", "/local/cameravms/api/op/devices/B8A44F000001/ptz", body)
	}
	sent := func(want ...string) {
		t.Helper()
		if fmt.Sprint(fake.ptz) != fmt.Sprint(want) {
			t.Fatalf("sent %v, want %v", fake.ptz, want)
		}
		fake.ptz = nil
	}
	fake.ptz = nil

	// A held button: one move with a safety timeout, one stop. A second stop has nothing to stop.
	if code, body := post(`{"channel":1,"action":"move","pan":40,"tilt":-150}`); code != 200 {
		t.Fatalf("move: %d %s", code, body)
	}
	if code, body := post(`{"channel":1,"action":"stop"}`); code != 200 {
		t.Fatalf("stop: %d %s", code, body)
	}
	post(`{"channel":1,"action":"stop"}`)
	sent("camera=1&continuouspantiltmove=40,-100&timeout=15", "camera=1&continuouspantiltmove=0,0")

	post(`{"channel":1,"action":"zoom","zoom":-1000}`)
	post(`{"channel":1,"action":"home"}`)
	if code, body := post(`{"channel":1,"action":"preset","preset":"Gate"}`); code != 200 {
		t.Fatalf("preset: %d %s", code, body)
	}
	sent("camera=1&rzoom=-1000", "camera=1&move=home", "camera=1&gotoserverpresetname=Gate")

	// The camera's refusal reaches the operator; a name is escaped, never passed as arguments.
	if code, body := post(`{"channel":1,"action":"preset","preset":"Gate & Door"}`); code != 422 || !strings.Contains(body, "No such preset position found") {
		t.Fatalf("unknown preset: %d %s", code, body)
	}
	sent("camera=1&gotoserverpresetname=Gate%20%26%20Door")

	// Only the fixed actions, only the camera's channels.
	for _, bad := range []string{`{"channel":3,"action":"home"}`, `{"channel":0,"action":"home"}`, `{"channel":1,"action":"query=position"}`, `{"channel":1,"action":"preset","preset":"a\nb"}`, `{"channel":1,"action":"zoom","zoom":0}`} {
		if code, _ := post(bad); code != 400 {
			t.Errorf("%s: got %d, want 400", bad, code)
		}
	}
	if code, _ := request(t, h, "POST", "/local/cameravms/api/op/devices/nope/ptz", `{"channel":1,"action":"home"}`); code != 404 {
		t.Errorf("unknown device: %d", code)
	}
	sent()

	// A camera with System.PreventDoSAttack on blocks more than about five equal requests in 30 seconds:
	// four moves with their stops fit (the stop is the same request each time), the fifth move is
	// refused before it reaches the camera.
	s.ptz.setGuarded("B8A44F000001", true)
	fake.ptz = nil
	for i := range 4 {
		if code, body := post(`{"channel":1,"action":"move","pan":0,"tilt":50}`); code != 200 {
			t.Fatalf("move %d: %d %s", i, code, body)
		}
		if code, body := post(`{"channel":1,"action":"stop"}`); code != 200 {
			t.Fatalf("stop %d: %d %s", i, code, body)
		}
	}
	if code, body := post(`{"channel":1,"action":"move","pan":0,"tilt":50}`); code != 429 {
		t.Fatalf("move over the limit: %d %s", code, body)
	}
	if n := len(fake.ptz); n != 8 {
		t.Fatalf("sent %d requests, want 8: %v", n, fake.ptz)
	}
	// Without the protection nothing is counted.
	s.ptz.setGuarded("B8A44F000001", false)
	if code, body := post(`{"channel":1,"action":"move","pan":-50,"tilt":0}`); code != 200 {
		t.Fatalf("unprotected move: %d %s", code, body)
	}
	post(`{"channel":1,"action":"stop"}`)
}

// An admin can name a channel; an empty name goes back to "<device> · <camera's name>".
func TestChannelLabels(t *testing.T) {
	s, _, addr := setup(t)
	h := s.handler()
	if code, body := request(t, h, "POST", "/local/cameravms/api/admin/devices", fmt.Sprintf(`{"address":%q,"user":"mvms","password":"secret"}`, addr)); code != 200 {
		t.Fatalf("add: %d %s", code, body)
	}
	names := func() []string {
		var out []string
		for _, c := range s.devices()[0].Channels {
			out = append(out, c.ID+"="+c.Name)
		}
		return out
	}
	put := func(labels string) {
		body := fmt.Sprintf(`{"name":"Yard","address":%q,"user":"mvms","password":"","labels":%s}`, addr, labels)
		if code, resp := request(t, h, "PUT", "/local/cameravms/api/admin/devices/B8A44F000001", body); code != 200 {
			t.Fatalf("update: %d %s", code, resp)
		}
	}
	put(`{"B8A44F000001/2":"  Gate  "}`)
	if got := strings.Join(names(), "|"); got != "B8A44F000001/1=Yard · View 1|B8A44F000001/2=Gate" {
		t.Fatalf("after naming: %s", got)
	}
	put(`{}`) // labels not sent are kept
	if got := strings.Join(names(), "|"); got != "B8A44F000001/1=Yard · View 1|B8A44F000001/2=Gate" {
		t.Fatalf("kept: %s", got)
	}
	put(`{"B8A44F000001/2":""}`)
	if got := strings.Join(names(), "|"); got != "B8A44F000001/1=Yard · View 1|B8A44F000001/2=Yard · View 2" {
		t.Fatalf("cleared: %s", got)
	}
}
