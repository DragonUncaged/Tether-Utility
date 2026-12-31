// Package socks5test is a stand-in for the sharing phone, used by the unit
// tests and by cmd/testphone in the end-to-end scripts. It follows the same
// contract as the Android app (with or without a login, CONNECT, UDP
// ASSOCIATE) but has none of the app's target restrictions, so tests can reach
// servers on private addresses. It is never part of what users run.
package socks5test

import (
	"encoding/binary"
	"io"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
)

// Credentials every fake phone accepts unless Options says otherwise.
const (
	User = "test-user"
	Pass = "test-pass"
)

// Server modes.
const (
	ModeOK      = "ok"      // username/password, CONNECT and UDP ASSOCIATE
	ModeRefuse  = "refuse"  // username/password, then REP=0x02 to every request
	ModeOpen    = "open"    // like ok, but needs no login, and takes none
	ModeNoAuth  = "noauth"  // answers 05 FF (no acceptable method)
	ModeSilent  = "silent"  // reads the greeting and never answers
	ModeGarbage = "garbage" // answers with an HTTP error line
)

// Options configure Listen.
type Options struct {
	Mode       string // default ModeOK
	Addr       string // default 127.0.0.1:0
	User, Pass string // default User, Pass
	Full       bool   // serves as many other devices as it may, so every request gets REP=0x02
	// Dial makes the outgoing TCP connections; default net.Dial.
	Dial func(network, addr string) (net.Conn, error)
	// ListenPacket opens the outgoing UDP socket; default net.ListenPacket.
	ListenPacket func() (net.PacketConn, error)
}

// Request is one request the server saw after a successful login.
type Request struct {
	Cmd  byte
	Host string
	Port int
}

// Server is a running fake phone.
type Server struct {
	o  Options
	ln net.Listener

	Up, Down atomic.Int64 // relayed bytes

	mu    sync.Mutex
	reqs  []Request
	conns map[net.Conn]struct{}
	done  bool
	wg    sync.WaitGroup
}

// Start launches a server on 127.0.0.1 with a free port.
func Start(mode string) (*Server, error) { return Listen(Options{Mode: mode}) }

// Listen launches a server.
func Listen(o Options) (*Server, error) {
	if o.Mode == "" {
		o.Mode = ModeOK
	}
	if o.Addr == "" {
		o.Addr = "127.0.0.1:0"
	}
	if o.User == "" {
		o.User, o.Pass = User, Pass
	}
	if o.Dial == nil {
		o.Dial = net.Dial
	}
	if o.ListenPacket == nil {
		o.ListenPacket = func() (net.PacketConn, error) { return net.ListenPacket("udp4", ":0") }
	}
	ln, err := net.Listen("tcp", o.Addr)
	if err != nil {
		return nil, err
	}
	s := &Server{o: o, ln: ln, conns: map[net.Conn]struct{}{}}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			if !s.track(c) {
				c.Close()
				return
			}
			s.wg.Add(1)
			go func() {
				defer s.wg.Done()
				defer s.untrack(c)
				s.handle(c.(*net.TCPConn))
			}()
		}
	}()
	return s, nil
}

// HostPort returns the listening address.
func (s *Server) HostPort() (string, int) {
	a := s.ln.Addr().(*net.TCPAddr)
	return a.IP.String(), a.Port
}

// Requests returns a copy of the recorded requests.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Request(nil), s.reqs...)
}

// SetFull changes Options.Full while the server runs.
func (s *Server) SetFull(full bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.o.Full = full
}

// Close stops the listener, drops every connection and waits for the handlers.
func (s *Server) Close() {
	s.ln.Close()
	s.mu.Lock()
	s.done = true
	for c := range s.conns {
		c.Close()
	}
	s.mu.Unlock()
	s.wg.Wait()
}

func (s *Server) track(c net.Conn) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.done {
		return false
	}
	s.conns[c] = struct{}{}
	return true
}

func (s *Server) untrack(c net.Conn) {
	c.Close()
	s.mu.Lock()
	delete(s.conns, c)
	s.mu.Unlock()
}

func (s *Server) handle(c *net.TCPConn) {
	// Read before any answer: closing with unread data resets the connection, and
	// Windows then throws away the answer too.
	ver, methods, ok := readPrefixed(c)
	if !ok || ver != 5 {
		return
	}
	switch s.o.Mode {
	case ModeGarbage:
		c.Write([]byte("HTTP/1.1 400 Bad Request\r\n\r\n"))
		return
	case ModeSilent:
		io.Copy(io.Discard, c)
		return
	case ModeNoAuth:
		c.Write([]byte{5, 0xFF})
		return
	case ModeOpen:
		if !slices.Contains(methods, 0) {
			c.Write([]byte{5, 0xFF})
			return
		}
		c.Write([]byte{5, 0})
	default:
		if !s.login(c, methods) {
			return
		}
	}

	var req [4]byte
	if _, err := io.ReadFull(c, req[:]); err != nil {
		return
	}
	host, port, err := readAddr(c, req[3])
	if err != nil {
		return
	}
	s.mu.Lock()
	s.reqs = append(s.reqs, Request{Cmd: req[1], Host: host, Port: port})
	full := s.o.Full
	s.mu.Unlock()

	switch {
	case s.o.Mode == ModeRefuse || full:
		reply(c, 2, netip.AddrPort{})
	case req[1] == 1:
		s.connect(c, host, port)
	case req[1] == 3:
		s.associate(c)
	default:
		reply(c, 7, netip.AddrPort{})
	}
}

func (s *Server) login(c net.Conn, methods []byte) bool {
	offered := false
	for _, m := range methods {
		offered = offered || m == 2
	}
	if !offered {
		c.Write([]byte{5, 0xFF})
		return false
	}
	c.Write([]byte{5, 2})
	ver, user, ok := readPrefixed(c)
	if !ok || ver != 1 {
		return false
	}
	var n [1]byte
	if _, err := io.ReadFull(c, n[:]); err != nil {
		return false
	}
	pass := make([]byte, n[0])
	if _, err := io.ReadFull(c, pass); err != nil {
		return false
	}
	if string(user) != s.o.User || string(pass) != s.o.Pass {
		c.Write([]byte{1, 1})
		return false
	}
	_, err := c.Write([]byte{1, 0})
	return err == nil
}

func (s *Server) connect(c *net.TCPConn, host string, port int) {
	t, err := s.o.Dial("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		reply(c, 5, netip.AddrPort{})
		return
	}
	target := t.(*net.TCPConn)
	if !s.track(target) {
		target.Close()
		return
	}
	defer s.untrack(target)
	reply(c, 0, netip.AddrPort{})

	done := make(chan struct{})
	go func() {
		defer close(done)
		n, _ := io.Copy(target, c)
		s.Up.Add(n)
		target.CloseWrite()
	}()
	n, _ := io.Copy(c, target)
	s.Down.Add(n)
	c.CloseWrite()
	<-done
}

func (s *Server) associate(c *net.TCPConn) {
	local := c.LocalAddr().(*net.TCPAddr)
	inside, err := net.ListenUDP("udp", &net.UDPAddr{IP: local.IP, Zone: local.Zone})
	if err != nil {
		reply(c, 1, netip.AddrPort{})
		return
	}
	defer inside.Close()
	outside, err := s.o.ListenPacket()
	if err != nil {
		reply(c, 1, netip.AddrPort{})
		return
	}
	defer outside.Close()
	reply(c, 0, unmap(inside.LocalAddr().(*net.UDPAddr).AddrPort()))

	var client atomic.Pointer[net.UDPAddr]
	go func() {
		buf := make([]byte, 65535)
		for {
			n, from, err := inside.ReadFromUDP(buf)
			if err != nil {
				return
			}
			client.Store(from)
			if n < 5 || buf[2] != 0 {
				continue
			}
			r := &sliceReader{buf[4:n]}
			host, port, err := readAddr(r, buf[3])
			if err != nil {
				continue
			}
			to, err := net.ResolveUDPAddr("udp4", net.JoinHostPort(host, strconv.Itoa(port)))
			if err != nil {
				continue
			}
			s.Up.Add(int64(len(r.b)))
			outside.WriteTo(r.b, to)
		}
	}()
	go func() {
		buf := make([]byte, 65535)
		for {
			n, from, err := outside.ReadFrom(buf)
			if err != nil {
				return
			}
			to := client.Load()
			if to == nil {
				continue
			}
			pkt := appendAddr([]byte{0, 0, 0}, unmap(from.(*net.UDPAddr).AddrPort()))
			s.Down.Add(int64(n))
			inside.WriteToUDP(append(pkt, buf[:n]...), to)
		}
	}()
	io.Copy(io.Discard, c) // the association lives as long as the TCP connection
}

func unmap(a netip.AddrPort) netip.AddrPort { return netip.AddrPortFrom(a.Addr().Unmap(), a.Port()) }

func reply(w io.Writer, rep byte, bound netip.AddrPort) {
	if !bound.IsValid() {
		bound = netip.AddrPortFrom(netip.IPv4Unspecified(), 0)
	}
	w.Write(appendAddr([]byte{5, rep, 0}, bound))
}

func appendAddr(b []byte, a netip.AddrPort) []byte {
	if a.Addr().Is4() {
		b = append(b, 1)
	} else {
		b = append(b, 4)
	}
	b = append(b, a.Addr().AsSlice()...)
	return binary.BigEndian.AppendUint16(b, a.Port())
}

type sliceReader struct{ b []byte }

func (r *sliceReader) Read(p []byte) (int, error) {
	if len(r.b) == 0 {
		return 0, io.EOF
	}
	n := copy(p, r.b)
	r.b = r.b[n:]
	return n, nil
}

// readPrefixed reads a version byte and a length-prefixed byte string.
func readPrefixed(r io.Reader) (byte, []byte, bool) {
	var h [2]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return 0, nil, false
	}
	b := make([]byte, h[1])
	_, err := io.ReadFull(r, b)
	return h[0], b, err == nil
}

func readAddr(r io.Reader, atyp byte) (string, int, error) {
	n := 0
	switch atyp {
	case 1:
		n = 4
	case 4:
		n = 16
	case 3:
		var l [1]byte
		if _, err := io.ReadFull(r, l[:]); err != nil {
			return "", 0, err
		}
		n = int(l[0])
	default:
		return "", 0, io.ErrUnexpectedEOF
	}
	b := make([]byte, n+2)
	if _, err := io.ReadFull(r, b); err != nil {
		return "", 0, err
	}
	host := string(b[:n])
	if atyp != 3 {
		ip, _ := netip.AddrFromSlice(b[:n])
		host = ip.String()
	}
	return host, int(binary.BigEndian.Uint16(b[n:])), nil
}
