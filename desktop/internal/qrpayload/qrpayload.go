// Package qrpayload parses and builds the QR payload that pairs a sharing
// phone with a joining device. The format is schemas/qr-payload.v1.json.
//
// v1 (JSON, strict):
//
//	{
//	  "v": 1,
//	  "t": "tether-utility",
//	  "name": "Alex's phone",
//	  "wifi": { "s": "AndroidShare_1234", "p": "example-pass", "sec": "WPA" },
//	  "socks": { "h": "192.168.43.1", "p": 1080,
//	             "auth": { "user": "example-user", "pass": "example-pass" } },
//	  "quota": { "devices": 5 }
//	}
//
// Without "auth" the proxy needs no login, which is the app's default.
//
// Tolerant fallbacks for the join screen: a plain "host:port" string and the
// "WIFI:T:WPA;S:..;P:..;;" format. Neither says whether the proxy needs a login.
package qrpayload

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/DragonUncaged/Tether-Utility/desktop/internal/brand"
)

// MaxSize caps the raw QR text we are willing to parse (QR version 40 byte
// mode holds 2953 bytes; a pairing payload is far smaller).
const MaxSize = 1024

// Kind distinguishes the three accepted encodings.
type Kind string

const (
	KindPair Kind = "pair" // the v1 JSON above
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

// Socks is the phone's SOCKS5 endpoint. Auth is nil when the proxy needs no
// login, and for the fallback formats, which do not tell.
type Socks struct {
	Host string `json:"h"`
	Port int    `json:"p"`
	Auth *Auth  `json:"auth,omitempty"`
}

// Auth is the RFC 1929 username and password.
type Auth struct {
	User string `json:"user"`
	Pass string `json:"pass"`
}

// Quota is an optional, advisory device limit.
type Quota struct {
	Devices int `json:"devices"`
}

// Parse decodes QR text: the strict v1 JSON, or one of the tolerant fallbacks.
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
	if _, err := dec.Token(); err != io.EOF {
		return Payload{}, errors.New("qrpayload: extra data after the payload")
	}
	if p.V != 1 {
		return Payload{}, fmt.Errorf("qrpayload: unsupported version %d", p.V)
	}
	if p.T != brand.ID {
		return Payload{}, fmt.Errorf("qrpayload: unexpected type %q", p.T)
	}
	if p.Socks == nil {
		return Payload{}, errors.New("qrpayload: missing socks")
	}
	// Only a missing login means "none". A null one is a mistake of the writer.
	var given struct {
		Socks struct{ Auth json.RawMessage }
	}
	if err := json.Unmarshal(raw, &given); err != nil {
		return Payload{}, fmt.Errorf("qrpayload: %w", err)
	}
	if p.Socks.Auth == nil && given.Socks.Auth != nil {
		return Payload{}, errors.New("qrpayload: socks auth is null")
	}
	if err := validate(p); err != nil {
		return Payload{}, err
	}
	p.Kind = KindPair
	return p, nil
}

// validate applies the rules of the v1 schema that both Parse and Encode need.
func validate(p Payload) error {
	if err := validateSocks(p.Socks); err != nil {
		return err
	}
	if p.Socks.Host == "" {
		return errors.New("qrpayload: missing socks host")
	}
	if a := p.Socks.Auth; a != nil && (len(a.User) < 1 || len(a.User) > 255 || len(a.Pass) < 1 || len(a.Pass) > 255) {
		return errors.New("qrpayload: socks username and password must each be 1 to 255 bytes")
	}
	if w := p.Wifi; w != nil {
		if w.SSID == "" || len(w.SSID) > 32 {
			return errors.New("qrpayload: wifi name must be 1 to 32 bytes")
		}
		if len(w.Password) > 63 {
			return errors.New("qrpayload: wifi password is longer than 63 bytes")
		}
		switch w.Sec {
		case "", "WPA", "WEP", "nopass":
		default:
			return fmt.Errorf("qrpayload: unknown wifi security %q", w.Sec)
		}
	}
	if utf8.RuneCountInString(p.Name) > 64 {
		return errors.New("qrpayload: name is longer than 64 characters")
	}
	if p.Quota != nil && (p.Quota.Devices < 1 || p.Quota.Devices > 64) {
		return errors.New("qrpayload: device limit must be 1 to 64")
	}
	return nil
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
		return Payload{}, fmt.Errorf("qrpayload: not pairing text, host:port, or a WIFI: string")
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

// Encode renders p as the strict v1 JSON.
func Encode(p Payload) (string, error) {
	if p.Socks == nil {
		return "", errors.New("qrpayload: cannot encode without socks")
	}
	if err := validate(p); err != nil {
		return "", err
	}
	p.V, p.T, p.Kind = 1, brand.ID, KindPair
	b, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	if len(b) > MaxSize {
		return "", fmt.Errorf("qrpayload: encoded payload of %d bytes exceeds %d", len(b), MaxSize)
	}
	return string(b), nil
}
