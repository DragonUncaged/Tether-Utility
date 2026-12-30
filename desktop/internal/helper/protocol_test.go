package helper

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"strings"
	"testing"
)

func TestFrameRoundTrip(t *testing.T) {
	data, err := EncodeData(StartRequest{Host: "192.168.43.1", Port: 1080, Mode: "tunnel"})
	if err != nil {
		t.Fatal(err)
	}
	in := Frame{Type: "start", ID: 7, Data: data}

	var buf bytes.Buffer
	if err := WriteFrame(&buf, in); err != nil {
		t.Fatal(err)
	}

	out, err := ReadFrame(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if out.Type != "start" || out.ID != 7 {
		t.Fatalf("got %+v", out)
	}
	var sr StartRequest
	if err := json.Unmarshal(out.Data, &sr); err != nil {
		t.Fatal(err)
	}
	if sr.Host != "192.168.43.1" || sr.Port != 1080 || sr.Mode != "tunnel" {
		t.Fatalf("payload = %+v", sr)
	}
}

func TestReadFrameRejectsZeroLength(t *testing.T) {
	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], 0)
	if _, err := ReadFrame(bytes.NewReader(hdr[:])); err == nil {
		t.Fatal("zero-length frame must be rejected")
	}
}

func TestReadFrameRejectsOversize(t *testing.T) {
	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], MaxFrame+1)
	if _, err := ReadFrame(bytes.NewReader(hdr[:])); err == nil {
		t.Fatal("oversize frame must be rejected")
	}
}

func TestReadFrameRejectsMissingType(t *testing.T) {
	payload := []byte(`{"id":1}`)
	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(len(payload)))
	var buf bytes.Buffer
	buf.Write(hdr[:])
	buf.Write(payload)
	if _, err := ReadFrame(&buf); err == nil {
		t.Fatal("frame without type must be rejected")
	}
}

func TestReadFrameEOF(t *testing.T) {
	if _, err := ReadFrame(bytes.NewReader(nil)); err == nil {
		t.Fatal("empty reader must return an error")
	}
}

func TestWriteFrameTooBig(t *testing.T) {
	big := Frame{Type: "output", Data: json.RawMessage(`"` + strings.Repeat("x", MaxFrame) + `"`)}
	var buf bytes.Buffer
	if err := WriteFrame(&buf, big); err == nil {
		t.Fatal("frame above MaxFrame must not be written")
	}
}

// A push message (output/traffic) has no ID; the codec must not invent one.
func TestPushMessageHasNoID(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteFrame(&buf, Frame{Type: "output"}); err != nil {
		t.Fatal(err)
	}
	f, err := ReadFrame(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if f.ID != 0 || f.Type != "output" {
		t.Fatalf("got %+v", f)
	}
}
