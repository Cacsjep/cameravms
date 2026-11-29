package main

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

// Recording rules live on the camera as an action rule plus an action configuration (VAPIX action service).
// The app keeps no copy: it reads them, and writes them when an admin saves a rule.

const (
	nsAction = "http://www.axis.com/vapix/ws/action1"
	nsEvent  = "http://www.axis.com/vapix/ws/event1"
	nsONVIF  = "http://www.onvif.org/ver10/topics"
	nsAxis   = "http://www.axis.com/2009/event/topics"
	nsWSNT   = "http://docs.oasis-open.org/wsn/b-2"

	templateFixed     = "com.axis.action.fixed.recording.storage"     // "Record video": pre and post buffer around the event
	templateUnlimited = "com.axis.action.unlimited.recording.storage" // "Record video while the rule is active"
)

func (c *camera) soap(ctx context.Context, body string) ([]byte, error) {
	envelope := `<?xml version="1.0" encoding="UTF-8"?><soap:Envelope xmlns:soap="http://www.w3.org/2003/05/soap-envelope"><soap:Body>` + body + `</soap:Body></soap:Envelope>`
	resp, err := c.do(ctx, http.MethodPost, "/vapix/services", []byte(envelope), "application/soap+xml; charset=utf-8")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, classify(err)
	}
	if resp.StatusCode != http.StatusOK {
		var fault struct {
			Text string `xml:"Body>Fault>Reason>Text"`
		}
		_ = xml.Unmarshal(data, &fault)
		if fault.Text == "" {
			fault.Text = fmt.Sprintf("status %d", resp.StatusCode)
		}
		return nil, fmt.Errorf("the camera refused the request: %s", strings.TrimSpace(fault.Text))
	}
	return data, nil
}

// condition is one thing a rule can react to: an event topic with a boolean state.
type condition struct {
	Label string // what the UI shows
	Topic string // e.g. tnsaxis:CameraApplicationPlatform/VMD/Camera1ProfileANY
	Item  string // name of the boolean data item, e.g. active
}

// conditions lists the stateful events of the camera, read from its event declarations.
func (c *camera) conditions(ctx context.Context) ([]condition, error) {
	data, err := c.soap(ctx, `<aev:GetEventInstances xmlns:aev="`+nsEvent+`"/>`)
	if err != nil {
		return nil, err
	}
	return parseEventInstances(data), nil
}

func parseEventInstances(data []byte) []condition {
	type node struct {
		name, nice string
		topic      bool
	}
	prefix := func(space string) string {
		switch space {
		case nsONVIF:
			return "tns1:"
		case nsAxis:
			return "tnsaxis:"
		}
		return ""
	}
	var (
		stack    []node
		inSet    bool
		msgDepth = -1 // depth of the MessageInstance being read
		inData   bool
		appData  bool
		out      []condition
		seen     = map[string]bool{}
	)
	dec := xml.NewDecoder(bytes.NewReader(data))
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if !inSet {
				inSet = t.Name.Local == "TopicSet"
				continue
			}
			n := node{name: t.Name.Local}
			if len(stack) == 0 || msgDepth < 0 {
				n.name = prefix(t.Name.Space) + t.Name.Local
			}
			attr := map[string]string{}
			for _, a := range t.Attr {
				attr[a.Name.Local] = a.Value
			}
			n.nice, n.topic = attr["NiceName"], attr["topic"] == "true"
			switch {
			case msgDepth < 0 && t.Name.Local == "MessageInstance":
				msgDepth, appData = len(stack), attr["isApplicationData"] == "true"
			case msgDepth >= 0 && t.Name.Local == "DataInstance":
				inData = true
			case msgDepth >= 0 && inData && t.Name.Local == "SimpleItemInstance" && strings.HasSuffix(attr["Type"], "boolean") && !appData:
				var path, nice []string
				for _, s := range stack[:msgDepth] {
					name := s.name // parts keep their own prefix: tns1:Device/tnsaxis:IO/Port
					path = append(path, name)
					if s.nice != "" {
						nice = append(nice, s.nice)
					} else {
						nice = append(nice, name[strings.Index(name, ":")+1:])
					}
				}
				if len(path) > 0 && stack[msgDepth-1].topic {
					topic := strings.Join(path, "/")
					if !seen[topic] {
						seen[topic] = true
						out = append(out, condition{Label: strings.Join(nice, " · "), Topic: topic, Item: attr["Name"]})
					}
				}
			}
			stack = append(stack, n)
		case xml.EndElement:
			if !inSet {
				continue
			}
			if len(stack) == 0 {
				inSet = false
				continue
			}
			stack = stack[:len(stack)-1]
			if t.Name.Local == "DataInstance" {
				inData = false
			}
			if len(stack) == msgDepth {
				msgDepth = -1
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Label < out[j].Label })
	// Two topics can share their nice names; the topic's last part tells them apart.
	count := map[string]int{}
	for _, c := range out {
		count[c.Label]++
	}
	for i, c := range out {
		if count[c.Label] > 1 {
			out[i].Label = c.Label + " (" + c.Topic[strings.LastIndex(c.Topic, "/")+1:] + ")"
		}
	}
	return out
}

type actionRule struct {
	ID         string `xml:"RuleID"`
	Name       string `xml:"Name"`
	Enabled    bool   `xml:"Enabled"`
	StartTopic string `xml:"StartEvent>TopicExpression"`
	Conditions []struct {
		Topic string `xml:"TopicExpression"`
	} `xml:"Conditions>Condition"`
	Action string `xml:"PrimaryAction"`
}

type actionConfig struct {
	ID       string `xml:"ConfigurationID"`
	Template string `xml:"TemplateToken"`
	Params   []struct {
		Name  string `xml:"Name,attr"`
		Value string `xml:"Value,attr"`
	} `xml:"Parameters>Parameter"`
}

func (a actionConfig) param(name string) string {
	for _, p := range a.Params {
		if p.Name == name {
			return p.Value
		}
	}
	return ""
}

func (c *camera) actionRules(ctx context.Context) ([]actionRule, map[string]actionConfig, error) {
	data, err := c.soap(ctx, `<aa:GetActionRules xmlns:aa="`+nsAction+`"/>`)
	if err != nil {
		return nil, nil, err
	}
	var rules struct {
		Rules []actionRule `xml:"Body>GetActionRulesResponse>ActionRules>ActionRule"`
	}
	if err := xml.Unmarshal(data, &rules); err != nil {
		return nil, nil, fmt.Errorf("action rules: %w", err)
	}
	data, err = c.soap(ctx, `<aa:GetActionConfigurations xmlns:aa="`+nsAction+`"/>`)
	if err != nil {
		return nil, nil, err
	}
	var configs struct {
		Configs []actionConfig `xml:"Body>GetActionConfigurationsResponse>ActionConfigurations>ActionConfiguration"`
	}
	if err := xml.Unmarshal(data, &configs); err != nil {
		return nil, nil, fmt.Errorf("action configurations: %w", err)
	}
	byID := map[string]actionConfig{}
	for _, cfg := range configs.Configs {
		byID[cfg.ID] = cfg
	}
	return rules.Rules, byID, nil
}

// recordingRules returns the camera's rules whose action records video.
func (c *camera) recordingRules(ctx context.Context, deviceID string, conds []condition) ([]Rule, error) {
	rules, configs, err := c.actionRules(ctx)
	if err != nil {
		return nil, err
	}
	label := map[string]string{}
	for _, cond := range conds {
		label[cond.Topic] = cond.Label
	}
	out := []Rule{}
	for _, r := range rules {
		cfg, ok := configs[r.Action]
		if !ok || !strings.Contains(cfg.Template, "recording") {
			continue
		}
		rule := Rule{ID: r.ID, Name: r.Name, Enabled: r.Enabled, Action: "record", Storage: diskName(cfg.param("storage_id"))}
		topic := strings.TrimSpace(r.StartTopic)
		if strings.Contains(cfg.Template, "unlimited") {
			rule.Action = "record-while-active"
		}
		if topic == "" && len(r.Conditions) > 0 {
			topic = strings.TrimSpace(r.Conditions[0].Topic)
		}
		rule.Condition = topic
		if l, ok := label[topic]; ok {
			rule.Condition = l
		}
		opts, _ := url.ParseQuery(cfg.param("stream_options"))
		rule.StreamProfile = opts.Get("streamprofile")
		camera := opts.Get("camera")
		if camera == "" {
			camera = "1"
		}
		rule.Channel = deviceID + "/" + camera
		rule.Prebuffer = msToSeconds(cfg.param("pre_duration"))
		rule.Postbuffer = msToSeconds(cfg.param("post_duration"))
		out = append(out, rule)
	}
	return out, nil
}

func msToSeconds(s string) int {
	n, _ := strconv.Atoi(s)
	return n / 1000
}

// saveRule writes a rule to the camera. An existing rule is replaced: the action service has no update call.
func (c *camera) saveRule(ctx context.Context, rule Rule, storageID string) error {
	conds, err := c.conditions(ctx)
	if err != nil {
		return err
	}
	var cond *condition
	for i := range conds {
		if conds[i].Label == rule.Condition || conds[i].Topic == rule.Condition {
			cond = &conds[i]
		}
	}
	if cond == nil {
		return fmt.Errorf("the camera no longer offers the condition %q", rule.Condition)
	}
	camera := "1"
	if _, n, ok := strings.Cut(rule.Channel, "/"); ok {
		camera = n
	}
	opts := "camera=" + url.QueryEscape(camera)
	if rule.StreamProfile != "" {
		opts += "&streamprofile=" + url.QueryEscape(rule.StreamProfile)
	} else {
		opts += "&videocodec=h264"
	}
	template, post := templateFixed, rule.Postbuffer
	if rule.Action == "record-while-active" {
		template, post = templateUnlimited, 0
	}
	esc := html.EscapeString
	param := func(name, value string) string {
		return `<aa:Parameter Name="` + name + `" Value="` + esc(value) + `"/>`
	}
	config := `<aa:AddActionConfiguration xmlns:aa="` + nsAction + `"><aa:NewActionConfiguration>` +
		`<aa:Name>` + esc(rule.Name) + `</aa:Name><aa:TemplateToken>` + template + `</aa:TemplateToken><aa:Parameters>` +
		param("stream_options", opts) + param("storage_id", storageID) +
		param("pre_duration", strconv.Itoa(rule.Prebuffer*1000)) + param("post_duration", strconv.Itoa(post*1000)) +
		`</aa:Parameters></aa:NewActionConfiguration></aa:AddActionConfiguration>`
	data, err := c.soap(ctx, config)
	if err != nil {
		return err
	}
	var added struct {
		ID string `xml:"Body>AddActionConfigurationResponse>ConfigurationID"`
	}
	if err := xml.Unmarshal(data, &added); err != nil || added.ID == "" {
		return errors.New("the camera did not return the new action's id")
	}
	event := `<wsnt:TopicExpression Dialect="http://docs.oasis-open.org/wsn/t-1/TopicExpression/Concrete">` + esc(cond.Topic) + `</wsnt:TopicExpression>` +
		`<wsnt:MessageContent Dialect="http://www.onvif.org/ver10/tev/messageContentFilter/ItemFilter">` +
		esc(`boolean(//SimpleItem[@Name="`+cond.Item+`" and @Value="1"])`) + `</wsnt:MessageContent>`
	when := `<aa:Conditions><aa:Condition>` + event + `</aa:Condition></aa:Conditions>`
	if template == templateFixed {
		when = `<aa:StartEvent>` + event + `</aa:StartEvent>`
	}
	add := `<aa:AddActionRule xmlns:aa="` + nsAction + `" xmlns:wsnt="` + nsWSNT + `" xmlns:tns1="` + nsONVIF + `" xmlns:tnsaxis="` + nsAxis + `"><aa:NewActionRule>` +
		`<aa:Name>` + esc(rule.Name) + `</aa:Name><aa:Enabled>` + strconv.FormatBool(rule.Enabled) + `</aa:Enabled>` + when +
		`<aa:PrimaryAction>` + added.ID + `</aa:PrimaryAction></aa:NewActionRule></aa:AddActionRule>`
	if _, err := c.soap(ctx, add); err != nil {
		// Do not leave an action behind that no rule uses.
		_, _ = c.soap(ctx, `<aa:RemoveActionConfiguration xmlns:aa="`+nsAction+`"><aa:ConfigurationID>`+added.ID+`</aa:ConfigurationID></aa:RemoveActionConfiguration>`)
		return err
	}
	// The new rule is in place; now the old one can go.
	if rule.ID != "" {
		return c.deleteRule(ctx, rule.ID)
	}
	return nil
}

// deleteRule removes a rule and its action configuration.
func (c *camera) deleteRule(ctx context.Context, id string) error {
	if _, err := strconv.Atoi(id); err != nil {
		return errors.New("not a rule id")
	}
	rules, _, err := c.actionRules(ctx)
	if err != nil {
		return err
	}
	action := ""
	uses := 0
	for _, r := range rules {
		if r.ID == id {
			action = r.Action
		}
	}
	for _, r := range rules {
		if r.Action == action {
			uses++
		}
	}
	if action == "" {
		return nil // already gone
	}
	if _, err := c.soap(ctx, `<aa:RemoveActionRule xmlns:aa="`+nsAction+`"><aa:RuleID>`+id+`</aa:RuleID></aa:RemoveActionRule>`); err != nil {
		return err
	}
	if uses == 1 {
		_, err = c.soap(ctx, `<aa:RemoveActionConfiguration xmlns:aa="`+nsAction+`"><aa:ConfigurationID>`+html.EscapeString(action)+`</aa:ConfigurationID></aa:RemoveActionConfiguration>`)
	}
	return err
}
