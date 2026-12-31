//go:build linux

// Command androidprobe runs on an Android device during the emulator tests. It
// makes the connections other apps would make, tries to get around the VPN, and
// lists the packets that leave through the real network interfaces.
//
//	androidprobe http  URL [ADDRESS:PORT]   fetch, optionally from this address
//	androidprobe dns   NAME SERVER          ask over UDP
//	androidprobe send  NETWORK ADDRESS [INTERFACE]   send one packet, or fail
//	androidprobe sniff SECONDS              print each new flow; needs root
package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: androidprobe http|dns|send|sniff ...")
		os.Exit(2)
	}
	args := append(os.Args[2:], "", "")
	var err error
	switch os.Args[1] {
	case "http":
		err = fetch(args[0], args[1])
	case "dns":
		err = ask(args[0], args[1])
	case "send":
		err = send(args[0], args[1], args[2])
	case "sniff":
		err = sniff(args[0])
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if err != nil {
		fmt.Println("FAILED", err)
		os.Exit(1)
	}
}

// Go's own resolver finds no settings on Android, so it is told what to ask.
var resolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
	return (&net.Dialer{}).DialContext(ctx, "udp", "8.8.8.8:53")
}}

func fetch(url, fixed string) error {
	d := &net.Dialer{Timeout: 8 * time.Second, Resolver: resolver}
	client := http.Client{Timeout: 12 * time.Second, Transport: &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			if fixed != "" {
				address = fixed
			}
			return d.DialContext(ctx, "tcp4", address)
		},
		TLSClientConfig: tlsConfig(),
	}}
	r, err := client.Get(url)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	n, err := io.Copy(io.Discard, r.Body)
	fmt.Println("OK", r.StatusCode, n)
	return err
}

func ask(name, server string) error {
	c, err := net.DialTimeout("udp4", net.JoinHostPort(server, "53"), 5*time.Second)
	if err != nil {
		return err
	}
	defer c.Close()
	q := []byte{0x12, 0x34, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0}
	for _, label := range strings.Split(name, ".") {
		q = append(append(q, byte(len(label))), label...)
	}
	q = append(q, 0, 0, 1, 0, 1)
	buf := make([]byte, 1500)
	for range 3 {
		if _, err = c.Write(q); err != nil {
			return err
		}
		c.SetReadDeadline(time.Now().Add(3 * time.Second))
		var n int
		if n, err = c.Read(buf); err == nil && n > 12 {
			fmt.Printf("OK rcode=%d answers=%d\n", buf[3]&15, binary.BigEndian.Uint16(buf[6:]))
			return nil
		}
	}
	return fmt.Errorf("no answer: %v", err)
}

// send reports whether the system lets a packet out at all.
func send(network, address, link string) error {
	d := net.Dialer{Timeout: 4 * time.Second}
	if link != "" {
		d.Control = func(_, _ string, c syscall.RawConn) error {
			var err error
			if e := c.Control(func(fd uintptr) { err = syscall.BindToDevice(int(fd), link) }); e != nil {
				return e
			}
			return err
		}
	}
	c, err := d.Dial(network, address)
	if err != nil {
		return err
	}
	defer c.Close()
	if _, err := c.Write([]byte("tether-utility-leak-test")); err != nil {
		return err
	}
	fmt.Println("OK sent from", c.LocalAddr())
	return nil
}

// sniff watches all real network interfaces. It prints "INTERFACE PROTOCOL SOURCE DESTINATION" once per flow that leaves,
// for DNS with the name and for TCP with the user ID of the program behind it.
// Of TCP it only counts packets that open a connection or carry data: Android
// closes the connections from before a VPN, which sends one more packet for each.
// It prints "READY" once it listens.
func sniff(seconds string) error {
	n, err := strconv.Atoi(seconds)
	if err != nil {
		return err
	}
	var mu sync.Mutex
	seen := map[string]bool{}
	owners := map[uint16]string{}
	look := func() {
		mu.Lock()
		defer mu.Unlock()
		for port, s := range sockets() {
			if s.uid != "0" { // which it is too once the program has closed it
				owners[port] = s.uid
			}
		}
	}
	look()
	go func() {
		for range time.Tick(100 * time.Millisecond) {
			look()
		}
	}()
	links, err := net.Interfaces()
	if err != nil {
		return err
	}
	for _, link := range links {
		name := link.Name
		if name == "lo" || strings.HasPrefix(name, "tun") || strings.HasPrefix(name, "dummy") {
			continue
		}
		const all = 0x0300 // ETH_P_ALL in network byte order
		fd, err := syscall.Socket(syscall.AF_PACKET, syscall.SOCK_DGRAM, all)
		if err != nil {
			return err
		}
		if err := syscall.Bind(fd, &syscall.SockaddrLinklayer{Protocol: all, Ifindex: link.Index}); err != nil {
			return err
		}
		go func() {
			buf := make([]byte, 65536)
			for {
				n, from, err := syscall.Recvfrom(fd, buf, 0)
				if err != nil {
					return
				}
				if ll, ok := from.(*syscall.SockaddrLinklayer); !ok || ll.Pkttype != syscall.PACKET_OUTGOING {
					continue
				}
				if flow, port := describe(buf[:n]); flow != "" {
					mu.Lock()
					if !seen[flow] {
						seen[flow] = true
						if port != 0 {
							s := sockets()[port]
							if s.uid == "" || s.uid == "0" {
								if uid := owners[port]; uid != "" {
									s.uid = uid
								} else {
									s.uid += fmt.Sprintf("?state=%s,opens=%t", s.state, opens(buf[:n]))
								}
							}
							flow += " uid=" + s.uid
						}
						fmt.Println(name, flow)
					}
					mu.Unlock()
				}
			}
		}()
	}
	fmt.Println("READY")
	time.Sleep(time.Duration(n) * time.Second)
	fmt.Println("DONE")
	return nil
}

type tcpSocket struct{ uid, state string }

// sockets returns the TCP sockets there are, by local port.
func sockets() map[uint16]tcpSocket {
	all := map[uint16]tcpSocket{}
	for _, table := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		b, _ := os.ReadFile(table)
		for _, line := range strings.Split(string(b), "\n") {
			f := strings.Fields(line)
			if len(f) < 8 {
				continue
			}
			_, port, _ := strings.Cut(f[1], ":")
			if p, err := strconv.ParseUint(port, 16, 16); err == nil {
				all[uint16(p)] = tcpSocket{uid: f[7], state: f[3]}
			}
		}
	}
	return all
}

// opens is true for the first packet of a TCP connection over IPv4.
func opens(p []byte) bool {
	at := int(p[0]&15)*4 + 13
	return p[0]>>4 == 4 && len(p) > at && p[at]&2 != 0
}

// describe returns the flow a packet belongs to, and for TCP the local port.
func describe(p []byte) (string, uint16) {
	if len(p) < 20 {
		return "", 0
	}
	var src, dst netip.Addr
	var proto byte
	switch p[0] >> 4 {
	case 4:
		src, dst = netip.AddrFrom4([4]byte(p[12:16])), netip.AddrFrom4([4]byte(p[16:20]))
		proto, p = p[9], p[min(len(p), int(p[0]&15)*4):]
	case 6:
		if len(p) < 40 {
			return "", 0
		}
		src, dst = netip.AddrFrom16([16]byte(p[8:24])), netip.AddrFrom16([16]byte(p[24:40]))
		proto, p = p[6], p[40:]
	default:
		return "", 0 // ARP
	}
	name := map[byte]string{1: "icmp", 6: "tcp", 17: "udp", 58: "icmp6"}[proto]
	if (proto != 6 && proto != 17) || len(p) < 8 {
		return fmt.Sprintf("%s%d %v %v", name, proto, src, dst), 0
	}
	to := binary.BigEndian.Uint16(p[2:])
	flow := fmt.Sprintf("%s %v %v", name, src, netip.AddrPortFrom(dst, to))
	if proto == 6 {
		if len(p) < 20 || p[13]&2 == 0 && len(p) <= int(p[12]>>4)*4 {
			return "", 0
		}
		return flow, binary.BigEndian.Uint16(p)
	}
	if proto == 17 && to == 53 && len(p) > 20 {
		var labels []string
		for q := p[20:]; len(q) > 0 && q[0] > 0 && int(q[0]) < len(q); q = q[q[0]+1:] {
			labels = append(labels, string(q[1:q[0]+1]))
		}
		flow += " " + strings.Join(labels, ".")
	}
	return flow, 0
}
