package main

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func paramsOf(text string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if ok {
			out[strings.TrimPrefix(k, "root.")] = v
		}
	}
	return out
}

func TestViewAreas(t *testing.T) {
	// OADM's recorded AXIS P3265-V: one sensor, eight view areas, two enabled, all rotated 180.
	if data, err := os.ReadFile(`G:\odam\tests\Oadm.Core.Tests\Fixtures\Vapix\param-list-image-sources.txt`); err == nil {
		got := parseViewAreas(paramsOf(string(data)))
		if len(got) != 2 || got[0].Index != 1 || got[1].Index != 2 || got[0].Name != "View Area 1" || got[0].Source != 0 {
			t.Fatalf("P3265-V: %+v", got)
		}
	}
	cases := []struct {
		name string
		text string
		want []viewArea
	}{
		{"no view area parameters", "Properties.Image.Resolution=1280x720", []viewArea{{Index: 1, Aspect: 1.778, Sizes: []string{"1280x720"}}}},
		{"four sensors, quad view, a disabled area, rotation", `
Image.I0.Enabled=yes
Image.I0.Name=Camera 1
Image.I0.Source=0
Image.I1.Enabled=yes
Image.I1.Name=Camera 2
Image.I1.Source=1
Image.I1.Appearance.Rotation=90
Image.I2.Enabled=no
Image.I2.Name=Camera 3
Image.I4.Enabled=yes
Image.I4.Name=Quad view
Image.I4.Source=1,0
Properties.Image.I0.Resolution=1920x1080,2592x1944,1920x1080
Properties.Image.I1.Resolution=2592x1944
Properties.Image.Resolution=3840x2160`, []viewArea{
			{Index: 1, Name: "Camera 1", Source: 0, Aspect: 1.333, Sizes: []string{"2592x1944", "1920x1080"}},
			{Index: 2, Name: "Camera 2", Source: 1, Rotation: 90, Aspect: 0.75, Sizes: []string{"2592x1944"}},
			{Index: 5, Name: "Quad view", Source: 0, Aspect: 1.778, Sizes: []string{"3840x2160"}},
		}},
		{"every area disabled", "Image.I0.Enabled=no", []viewArea{{Index: 1, Aspect: 1.778, Sizes: []string{}}}},
	}
	for _, c := range cases {
		got := parseViewAreas(paramsOf(c.text))
		if len(got) != len(c.want) {
			t.Fatalf("%s: got %+v", c.name, got)
		}
		for i := range got {
			if !reflect.DeepEqual(got[i], c.want[i]) {
				t.Errorf("%s: area %d = %+v, want %+v", c.name, i, got[i], c.want[i])
			}
		}
	}
}
