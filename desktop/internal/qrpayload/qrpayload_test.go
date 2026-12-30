package qrpayload

import (
	"strings"
	"testing"
)

const specSample = `{
  "v": 1,
  "t": "tlu",
  "name": "iPhone of Alex",
  "wifi": { "s": "TLU-AB12CD", "p": "s3cr3t-pass", "sec": "WPA" },
  "socks": { "h": "192.168.43.1", "p": 1080, "auth": null },
  "quota": { "devices": 5 }
}`

func TestParseSpecSample(t *testing.T) {
	p, err := Parse(specSample)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if p.Kind != KindTLU || p.V != 1 || p.Name != "iPhone of Alex" {
		t.Fatalf("payload = %+v", p)
	}
	if p.Wifi == nil || p.Wifi.SSID != "TLU-AB12CD" || p.Wifi.Password != "s3cr3t-pass" || p.Wifi.Sec != "WPA" {
		t.Errorf("wifi = %+v", p.Wifi)
	}
	if p.Socks == nil || p.Socks.Host != "192.168.43.1" || p.Socks.Port != 1080 || p.Socks.Auth != nil {
		t.Errorf("socks = %+v", p.Socks)
	}
	if p.Quota == nil || p.Quota.Devices != 5 {
		t.Errorf("quota = %+v", p.Quota)
	}
}

func TestParseMinimal(t *testing.T) {
	// wifi optional, host may be omitted (joiner must then discover).
	p, err := Parse(`{"v":1,"t":"tlu","socks":{"h":"","p":1080}}`)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if p.Wifi != nil {
		t.Errorf("wifi should be nil")
	}
	if p.Socks == nil || p.Socks.Port != 1080 || p.Socks.Host != "" {
		t.Errorf("socks = %+v", p.Socks)
	}
}

func TestParseRejects(t *testing.T) {
	bad := []struct {
		name string
		in   string
	}{
		{"empty", ""},
		{"bad version", `{"v":2,"t":"tlu","socks":{"h":"10.0.0.1","p":1080}}`},
		{"missing version", `{"t":"tlu","socks":{"h":"10.0.0.1","p":1080}}`},
		{"bad type", `{"v":1,"t":"other","socks":{"h":"10.0.0.1","p":1080}}`},
		{"missing socks", `{"v":1,"t":"tlu","name":"x"}`},
		{"unknown field", `{"v":1,"t":"tlu","socks":{"h":"10.0.0.1","p":1080},"extra":1}`},
		{"port zero", `{"v":1,"t":"tlu","socks":{"h":"10.0.0.1","p":0}}`},
		{"port too big", `{"v":1,"t":"tlu","socks":{"h":"10.0.0.1","p":70000}}`},
		{"bad host chars", `{"v":1,"t":"tlu","socks":{"h":"evil host!","p":1080}}`},
		{"wifi without ssid", `{"v":1,"t":"tlu","wifi":{"s":"","p":"x"},"socks":{"h":"10.0.0.1","p":1080}}`},
		{"not json at all", "hello world"},
		{"host without port", "192.168.43.1"},
		{"host port not a number", "192.168.43.1:abc"},
		{"wifi without ssid (zxing)", "WIFI:T:WPA;P:onlypass;;"},
	}
	for _, c := range bad {
		if _, err := Parse(c.in); err == nil {
			t.Errorf("%s: expected an error for %q", c.name, c.in)
		}
	}
}

func TestParseTooLarge(t *testing.T) {
	big := `{"v":1,"t":"tlu","name":"` + strings.Repeat("a", MaxSize) + `","socks":{"h":"10.0.0.1","p":1080}}`
	if _, err := Parse(big); err == nil {
		t.Fatal("payload over MaxSize must be rejected before JSON parsing")
	}
}

func TestParseHostPortFallback(t *testing.T) {
	p, err := Parse("192.168.43.1:1080")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if p.Kind != KindHost || p.Socks == nil || p.Socks.Host != "192.168.43.1" || p.Socks.Port != 1080 {
		t.Fatalf("payload = %+v", p)
	}
}

func TestParseWIFIFallback(t *testing.T) {
	p, err := Parse("WIFI:T:WPA;S:TLU-AB12CD;P:s3cr3t\\;pass;H:false;;")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if p.Kind != KindWiFi || p.Wifi == nil {
		t.Fatalf("payload = %+v", p)
	}
	if p.Wifi.SSID != "TLU-AB12CD" {
		t.Errorf("SSID = %q", p.Wifi.SSID)
	}
	if p.Wifi.Password != "s3cr3t;pass" {
		t.Errorf("password escaping not handled: %q", p.Wifi.Password)
	}
	if p.Socks != nil {
		t.Errorf("WIFI format has no socks; got %+v", p.Socks)
	}
}

func TestEncodeRoundTrip(t *testing.T) {
	in := Payload{
		Name:  "Pixel of Sam",
		Wifi:  &Wifi{SSID: "TLU-1234", Password: "pw", Sec: "WPA"},
		Socks: &Socks{Host: "192.168.43.1", Port: 1080},
		Quota: &Quota{Devices: 1},
	}
	text, err := Encode(in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, `"v":1`) || !strings.Contains(text, `"t":"tlu"`) {
		t.Errorf("encoded payload missing v/t: %s", text)
	}
	out, err := Parse(text)
	if err != nil {
		t.Fatalf("re-parse: %v", err)
	}
	if out.Name != in.Name || out.Wifi.SSID != in.Wifi.SSID || out.Socks.Port != 1080 || out.Quota.Devices != 1 {
		t.Errorf("round trip mismatch: %+v", out)
	}
}

func TestEncodeRequiresSocks(t *testing.T) {
	if _, err := Encode(Payload{Name: "x"}); err == nil {
		t.Fatal("Encode without socks must fail")
	}
	if _, err := Encode(Payload{Socks: &Socks{Host: "10.0.0.1", Port: 0}}); err == nil {
		t.Fatal("Encode with port 0 must fail")
	}
}

func TestEncodeOmitsNilWifi(t *testing.T) {
	text, err := Encode(Payload{Socks: &Socks{Host: "10.0.0.1", Port: 1080}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(text, "wifi") {
		t.Errorf("nil wifi should be omitted: %s", text)
	}
}
