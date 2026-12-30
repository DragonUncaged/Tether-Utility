// Package qrpayload parses and builds the QR payload that pairs a sharing
// phone with a joining device (plan §8.4 item 2, docs/protocols/qr.md).
//
// v1 (JSON, strict):
//
//	{
//	  "v": 1,
//	  "t": "tlu",
//	  "name": "iPhone of Alex",
//	  "wifi": { "s": "TLU-AB12CD", "p": "s3cr3t-pass", "sec": "WPA" },
//	  "socks": { "h": "192.168.43.1", "p": 1080, "auth": null },
//	  "quota": { "devices": 5 }
//	}
//
// Tolerant fallbacks for the join screen: a plain "host:port" string and the
// ZXing "WIFI:T:WPA;S:..;P:..;;" format (no proxy in it -> the joiner must then
// run discovery).
package qrpayload

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
)

// MaxSize caps the raw QR text we are willing to parse (QR version 40 byte
// mode holds 2953 bytes; a pairing payload is far smaller).
const MaxSize = 1024

// Kind distinguishes the three accepted encodings.
type Kind string

const (
	KindTLU  Kind = "tlu"  // the v1 JSON above
	KindHost Kind = "host" // host:port text
	KindWiFi Kind = "wifi" // WIFI:T:WPA;S:..;P:..;;
)

// Payload is the decoded pairing information.
type Payload struct {
	V     int    `json:"v,omitempty"`
	T     string `json:"t,omitempty"`
	Name  string `json:"name,omitempty"`
	Wifi  *Wifi  `json:"wifi,omitempty"`
	Socks *Socks `json:"socks,omitempty"`
	Quota *Quota `json:"quota,omitempty"`

	Kind Kind `json:"-"` // how it was encoded
}

// Wifi carries the hotspot credentials (optional in the payload).
type Wifi struct {
	SSID     string `json:"s"`
	Password string `json:"p"`
	Sec      string `json:"sec,omitempty"` // WPA | WEP | nopass ; default WPA
}

// Socks is the phone's SOCKS5 endpoint. Host may be empty in v1 (meaning "the
// address you reached this QR from"), but producers should always fill it.
type Socks struct {
	Host string `json:"h"`
	Port int    `json:"p"`
	Auth *Auth  `json:"auth"`
}

// Auth is the optional RFC 1929 user/password (the per-session token).
type Auth struct {
	User string `json:"user"`
	Pass string `json:"pass"`
}

// Quota is the plan's device limit (advisory; the phone enforces it).
type Quota struct {
	Devices int `json:"devices"`
}

// Parse decodes QR text: strict TLU JSON first, then the tolerant fallbacks.
func Parse(text string) (Payload, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return Payload{}, errors.New("qrpayload: empty payload")
	}
	if len(text) > MaxSize {
		return Payload{}, fmt.Errorf("qrpayload: payload of %d bytes exceeds %d", len(text), MaxSize)
	}

	if strings.HasPrefix(text, "{") {
		return parseStrict([]byte(text))
	}
	if strings.HasPrefix(strings.ToUpper(text), "WIFI:") {
		return parseWIFI(text)
	}
	return parseHostPort(text)
}

func parseStrict(raw []byte) (Payload, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var p Payload
	if err := dec.Decode(&p); err != nil {
		return Payload{}, fmt.Errorf("qrpayload: %w", err)
	}
	if p.V != 1 {
		return Payload{}, fmt.Errorf("qrpayload: unsupported version %d", p.V)
	}
	if p.T != "tlu" {
		return Payload{}, fmt.Errorf("qrpayload: unexpected type %q", p.T)
	}
	if p.Socks == nil {
		return Payload{}, errors.New("qrpayload: missing socks")
	}
	if err := validateSocks(p.Socks); err != nil {
		return Payload{}, err
	}
	if p.Wifi != nil && p.Wifi.SSID == "" {
		return Payload{}, errors.New("qrpayload: wifi without ssid")
	}
	p.Kind = KindTLU
	return p, nil
}

func validateSocks(s *Socks) error {
	if s.Port < 1 || s.Port > 65535 {
		return fmt.Errorf("qrpayload: socks port %d out of range", s.Port)
	}
	if s.Host != "" {
		if ip := net.ParseIP(s.Host); ip == nil && !validHostname(s.Host) {
			return fmt.Errorf("qrpayload: bad socks host %q", s.Host)
		}
	}
	return nil
}

func validHostname(h string) bool {
	if len(h) == 0 || len(h) > 253 {
		return false
	}
	for _, label := range strings.Split(h, ".") {
		if len(label) == 0 || len(label) > 63 {
			return false
		}
		for i := 0; i < len(label); i++ {
			c := label[i]
			ok := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-'
			if !ok {
				return false
			}
		}
	}
	return true
}

func parseHostPort(text string) (Payload, error) {
	host, portStr, err := net.SplitHostPort(text)
	if err != nil {
		return Payload{}, fmt.Errorf("qrpayload: not a TLU QR, host:port, or WIFI: string (%v)", err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		return Payload{}, fmt.Errorf("qrpayload: bad port %q", portStr)
	}
	p := Payload{Kind: KindHost, Socks: &Socks{Host: host, Port: port}}
	if err := validateSocks(p.Socks); err != nil {
		return Payload{}, err
	}
	return p, nil
}

func parseWIFI(text string) (Payload, error) {
	// WIFI:T:WPA;S:ssid;P:password;H:false;;  (values may escape ; : , \ with \)
	body := text[len("WIFI:"):]
	p := Payload{Kind: KindWiFi, Wifi: &Wifi{Sec: "WPA"}}
	var cur strings.Builder
	field := make([]string, 0, 2)
	flush := func() {
		field = append(field, cur.String())
		cur.Reset()
		if len(field) == 2 {
			k := strings.ToUpper(field[0])
			v := field[1]
			switch k {
			case "S":
				p.Wifi.SSID = v
			case "P":
				p.Wifi.Password = v
			case "T":
				if v != "" {
					p.Wifi.Sec = v
				}
			}
			field = field[:0]
		}
	}
	escaped := false
	for i := 0; i < len(body); i++ {
		c := body[i]
		switch {
		case escaped:
			cur.WriteByte(c)
			escaped = false
		case c == '\\':
			escaped = true
		case c == ';':
			flush()
		case c == ':' && len(field) == 0:
			flush()
		default:
			cur.WriteByte(c)
		}
	}
	if p.Wifi.SSID == "" {
		return Payload{}, errors.New("qrpayload: WIFI string without an SSID")
	}
	return p, nil
}

// Encode renders p as the strict v1 TLU JSON.
func Encode(p Payload) (string, error) {
	if p.Socks == nil {
		return "", errors.New("qrpayload: cannot encode without socks")
	}
	if err := validateSocks(p.Socks); err != nil {
		return "", err
	}
	if p.Wifi != nil && p.Wifi.SSID == "" {
		return "", errors.New("qrpayload: wifi without ssid")
	}
	p.V, p.T, p.Kind = 1, "tlu", KindTLU
	b, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	if len(b) > MaxSize {
		return "", fmt.Errorf("qrpayload: encoded payload of %d bytes exceeds %d", len(b), MaxSize)
	}
	return string(b), nil
}
