// Package socks5test is a fake SOCKS5 server used by the unit tests (probe,
// socks5, discovery). It speaks just enough of RFC 1928 to exercise the client
// and the probe, in four modes:
//
//	"ok"      greet no-auth, accept CONNECT, relay bytes both ways
//	"refuse"  greet no-auth, reply REP=0x02 to any request
//	"auth"    reply 05 FF (no acceptable methods) to the greeting
//	"silent"  accept the TCP connection, read the greeting, never answer
//	"garbage" answer with an HTTP error line (not a SOCKS server)
package socks5test

import (
	"encoding/binary"
	"io"
	"net"
	"strconv"
	"sync"
)

// Request is a CONNECT/BIND/UDP ASSOCIATE the fake server saw.
type Request struct {
	Cmd  byte
	Host string
	Port int
}

// Server is a running fake.
type Server struct {
	mode string
	ln   net.Listener

	mu   sync.Mutex
	reqs []Request
	wg   sync.WaitGroup
}

// Start launches a server on 127.0.0.1:0.
func Start(mode string) (*Server, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	s := &Server{mode: mode, ln: ln}
	go s.serve()
	return s, nil
}

// HostPort returns the listening address split for convenience.
func (s *Server) HostPort() (string, int) {
	host, portStr, _ := net.SplitHostPort(s.ln.Addr().String())
	port, _ := strconv.Atoi(portStr)
	return host, port
}

// Requests returns a copy of the recorded requests.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Request, len(s.reqs))
	copy(out, s.reqs)
	return out
}

// Close stops the listener and waits for the handlers.
func (s *Server) Close() {
	s.ln.Close()
	s.wg.Wait()
}

func (s *Server) serve() {
	for {
		c, err := s.ln.Accept()
		if err != nil {
			return
		}
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			s.handle(c)
		}()
	}
}

func (s *Server) handle(c net.Conn) {
	defer c.Close()

	switch s.mode {
	case "garbage":
		c.Write([]byte("HTTP/1.1 400 Bad Request\r\n\r\n"))
		return
	case "auth":
		c.Write([]byte{5, 0xFF})
		return
	}

	var hdr [2]byte
	if _, err := io.ReadFull(c, hdr[:]); err != nil {
		return
	}
	if hdr[0] != 5 {
		return
	}
	methods := make([]byte, int(hdr[1]))
	if _, err := io.ReadFull(c, methods); err != nil {
		return
	}
	if s.mode == "silent" {
		io.Copy(io.Discard, c)
		return
	}
	if _, err := c.Write([]byte{5, 0}); err != nil {
		return
	}

	var req [4]byte
	if _, err := io.ReadFull(c, req[:]); err != nil {
		return
	}
	host := readAddr(c, req[3])
	var pb [2]byte
	if _, err := io.ReadFull(c, pb[:]); err != nil {
		return
	}
	port := int(binary.BigEndian.Uint16(pb[:]))
	s.mu.Lock()
	s.reqs = append(s.reqs, Request{Cmd: req[1], Host: host, Port: port})
	s.mu.Unlock()

	if req[1] != 1 { // only CONNECT is supported here
		c.Write([]byte{5, 7, 0, 1, 0, 0, 0, 0, 0, 0})
		return
	}
	if s.mode == "refuse" {
		c.Write([]byte{5, 2, 0, 1, 0, 0, 0, 0, 0, 0})
		return
	}

	target, err := net.Dial("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		c.Write([]byte{5, 5, 0, 1, 0, 0, 0, 0, 0, 0})
		return
	}
	defer target.Close()
	if _, err := c.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0}); err != nil {
		return
	}
	// Relay both directions. When the client side finishes, close the target so
	// the other copy unblocks; otherwise Close() would wait forever.
	done := make(chan struct{}, 1)
	go func() {
		io.Copy(target, c)
		target.Close()
		done <- struct{}{}
	}()
	io.Copy(c, target)
	<-done
}

func readAddr(c net.Conn, atyp byte) string {
	switch atyp {
	case 1:
		var b [4]byte
		io.ReadFull(c, b[:])
		return net.IP(b[:]).String()
	case 4:
		var b [16]byte
		io.ReadFull(c, b[:])
		return net.IP(b[:]).String()
	case 3:
		var n [1]byte
		io.ReadFull(c, n[:])
		b := make([]byte, int(n[0]))
		io.ReadFull(c, b)
		return string(b)
	}
	return ""
}
