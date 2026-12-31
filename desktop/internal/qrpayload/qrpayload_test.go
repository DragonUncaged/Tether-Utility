package qrpayload

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite testdata/qr/from-desktop.json")

const fixtures = "../../../testdata/qr"

// sample is written by both codecs (the Kotlin twin is PairingPayloadTest), so
// each side's file can be read by the other side's test. The odd characters are
// where two JSON writers are most likely to disagree.
func sample() Payload {
	return Payload{
		V: 1, T: "tether-utility", Kind: KindPair,
		Name:  `Zoë's "phone" <&> 📱`,
		Wifi:  &Wifi{SSID: `Share\1234;"x"`, Password: `p/w:<&>'"\`, Sec: "WPA"},
		Socks: &Socks{Host: "192.168.43.1", Port: 1080, Auth: &Auth{User: "tu-example", Pass: `Ex4mple/+"\<&>`}},
	}
}

// open is the same without a login.
func open() Payload {
	p := sample()
	p.Socks.Auth = nil
	return p
}

func read(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(fixtures, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestEncodeMatchesFixture(t *testing.T) {
	for name, p := range map[string]Payload{"from-desktop.json": sample(), "from-desktop-no-login.json": open()} {
		text, err := Encode(p)
		if err != nil {
			t.Fatal(err)
		}
		if *update {
			if err := os.WriteFile(filepath.Join(fixtures, name), []byte(text+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if want := strings.TrimSpace(read(t, name)); text != want {
			t.Errorf("encoder output changed; run with -update if that is intended\n got %s\nwant %s", text, want)
		}
	}
}

func TestReadsBothCodecs(t *testing.T) {
	for name, want := range map[string]Payload{
		"from-desktop.json": sample(), "from-desktop-no-login.json": open(),
		"from-phone.json": sample(), "from-phone-no-login.json": open(),
	} {
		got, err := Parse(read(t, name))
		if err != nil {
			t.Errorf("%s: %v", name, err)
		} else if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %+v", name, got)
		}
	}
}

func TestSchemaExampleParses(t *testing.T) {
	b, err := os.ReadFile("../../../schemas/qr-payload.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var schema struct{ Examples []json.RawMessage }
	if err := json.Unmarshal(b, &schema); err != nil {
		t.Fatal(err)
	}
	if len(schema.Examples) == 0 {
		t.Fatal("the schema has no examples")
	}
	for _, e := range schema.Examples {
		if _, err := Parse(string(e)); err != nil {
			t.Errorf("%v\n%s", err, e)
		}
	}
}

func TestParseRejects(t *testing.T) {
	var cases []struct{ Name, Text string }
	if err := json.Unmarshal([]byte(read(t, "invalid.json")), &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) < 20 {
		t.Fatalf("only %d cases loaded", len(cases))
	}
	for _, c := range cases {
		if p, err := Parse(c.Text); err == nil {
			t.Errorf("%s: accepted as %+v", c.Name, p)
		}
	}
	if _, err := Parse(strings.Repeat("a", MaxSize) + ":1080"); err == nil {
		t.Error("a text over MaxSize was accepted")
	}
}

func TestParseFallbacks(t *testing.T) {
	p, err := Parse(" 192.168.43.1:1080\n")
	if err != nil || p.Kind != KindHost || p.Socks.Host != "192.168.43.1" || p.Socks.Port != 1080 || p.Socks.Auth != nil {
		t.Errorf("host:port gave %+v, %v", p, err)
	}
	p, err = Parse(`WIFI:T:WPA;S:Share_1234;P:example\;pass;H:false;;`)
	if err != nil || p.Kind != KindWiFi || p.Wifi.SSID != "Share_1234" || p.Wifi.Password != "example;pass" || p.Socks != nil {
		t.Errorf("WIFI: gave %+v, %v", p, err)
	}
}

func TestEncodeRefusesWhatParseWould(t *testing.T) {
	for name, change := range map[string]func(*Payload){
		"no socks":   func(p *Payload) { p.Socks = nil },
		"half auth":  func(p *Payload) { p.Socks.Auth.User = "" },
		"port zero":  func(p *Payload) { p.Socks.Port = 0 },
		"no host":    func(p *Payload) { p.Socks.Host = "" },
		"empty ssid": func(p *Payload) { p.Wifi.SSID = "" },
		"too long":   func(p *Payload) { p.Socks.Auth.Pass = strings.Repeat("x", 256) },
	} {
		p := sample()
		change(&p)
		if text, err := Encode(p); err == nil {
			t.Errorf("%s: encoded as %s", name, text)
		}
	}
}

func FuzzParse(f *testing.F) {
	text, err := Encode(sample())
	if err != nil {
		f.Fatal(err)
	}
	f.Add(text)
	f.Add("192.168.43.1:1080")
	f.Add(`WIFI:T:WPA;S:a\;b;P:c;;`)
	f.Fuzz(func(t *testing.T, in string) {
		p, err := Parse(in)
		if err != nil || p.Kind != KindPair {
			return
		}
		out, err := Encode(p)
		if err != nil {
			t.Skip() // a re-encoded text may exceed MaxSize through escaping
		}
		again, err := Parse(out)
		if err != nil || !reflect.DeepEqual(p, again) {
			t.Fatalf("round trip changed the payload: %+v, %+v, %v", p, again, err)
		}
	})
}
