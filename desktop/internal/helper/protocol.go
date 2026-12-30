// Package helper defines the framed protocol between the unprivileged UI
// process and the privileged helper / tunnel service (the vendor's
// internal/helper.protocol + codec).
//
// Transport: a Unix socket (Linux: /run/tetherlinkutility/tunnel.sock, socket
// file owned by root, mode 0660, peer UID checked with SO_PEERCRED), a Mach
// service / XPC on macOS, or a named pipe on Windows. The framing is the same
// everywhere: 4-byte big-endian length, then a JSON Frame, max 1 MiB.
//
// TODO(agent): the authorization handshake. On Linux read SO_PEERCRED from the
// accepted connection and compare the UID with the one the daemon was started
// with (--allow-uid). On Windows, derive the SID from the pipe's client token.
// On macOS, rely on the launchd service's Mach service name + code signature.
package helper

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// MaxFrame is the largest accepted frame (a log line or a config is far smaller).
const MaxFrame = 1 << 20

// Error codes used in Frame.Error (not the UI error codes).
const (
	CodeBadRequest = "bad_request"
	CodeDenied     = "denied"
	CodeFailed     = "failed"
)

// Frame is one protocol message.
type Frame struct {
	Type  string          `json:"type"`
	ID    uint32          `json:"id,omitempty"`    // request/response correlation
	Error string          `json:"error,omitempty"` // "" on success
	Data  json.RawMessage `json:"data,omitempty"`
}

// Message types. Requests: hello, start, stop, restore, status.
// Push messages from the helper: output (one sing-box log line), traffic.
//
//	hello   -> {version, uid?}                      (client must send first)
//	start   -> StartRequest                         (helper validates + spawns sing-box)
//	stop    -> {}                                   (helper kills sing-box, restores netguard)
//	restore -> {}                                   (put back leftover network settings, admin)
//	status  -> Status                               (response)
//	output  <- OutputLine                           (one line, pushed)
//	traffic <- Traffic                              (cumulative bytes, pushed ~1/s)
type (
	StartRequest struct {
		Host string `json:"host"`
		Port int    `json:"port"`
		Mode string `json:"mode"` // tunnel | system | local
	}
	Status struct {
		Running bool   `json:"running"`
		Mode    string `json:"mode,omitempty"`
	}
	OutputLine struct {
		Line string `json:"line"`
	}
	Traffic struct {
		Down uint64 `json:"down"`
		Up   uint64 `json:"up"`
	}
)

// WriteFrame writes one length-prefixed JSON frame.
func WriteFrame(w io.Writer, f Frame) error {
	payload, err := json.Marshal(f)
	if err != nil {
		return fmt.Errorf("helper: marshal frame: %w", err)
	}
	if len(payload) == 0 || len(payload) > MaxFrame {
		return fmt.Errorf("helper: frame of %d bytes exceeds the limit", len(payload))
	}
	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(len(payload)))
	if _, err := w.Write(hdr[:]); err != nil {
		return fmt.Errorf("helper: write header: %w", err)
	}
	if _, err := w.Write(payload); err != nil {
		return fmt.Errorf("helper: write payload: %w", err)
	}
	return nil
}

// ReadFrame reads one frame. A zero length or a length above MaxFrame is a
// protocol error (the peer is broken or hostile); the caller should close.
func ReadFrame(r io.Reader) (Frame, error) {
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return Frame{}, err // io.EOF on a clean close; io.ErrUnexpectedEOF on a cut
	}
	n := binary.BigEndian.Uint32(hdr[:])
	if n == 0 || n > MaxFrame {
		return Frame{}, fmt.Errorf("helper: bad frame size %d", n)
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return Frame{}, err
	}
	var f Frame
	if err := json.Unmarshal(buf, &f); err != nil {
		return Frame{}, fmt.Errorf("helper: bad frame: %w", err)
	}
	if f.Type == "" {
		return Frame{}, errors.New("helper: frame without a type")
	}
	return f, nil
}

// EncodeData is a tiny helper for building a Frame from a typed payload.
func EncodeData(v any) (json.RawMessage, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return b, nil
}
