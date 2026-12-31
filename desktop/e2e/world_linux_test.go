package e2e

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/DragonUncaged/Tether-Utility/desktop/internal/socks5test"
)

// On Linux the test makes a small internet out of network namespaces:
//
//	this computer --ph0--> phone --> "internet" that says "phone"
//	              --wan0-> wan   --> "internet" that says "wan"
//
// Both internets have the same addresses, so whatever answers shows which way a
// packet went. wan0 is the normal connection, with IPv4, IPv6 and DNS.
const (
	phoneIP = "10.99.0.1"
	openIP  = "10.99.0.3" // the same phone, without a login
	siteIP  = "203.0.113.80"
	siteIP6 = "2001:db8:80::80"
	wanDNS  = "198.51.100.1"
)

func sh(t *testing.T, script string) string {
	t.Helper()
	out, err := exec.Command("sh", "-ec", script).CombinedOutput()
	if err != nil {
		t.Fatalf("%s\n%v: %s", script, err, out)
	}
	return string(out)
}

func newWorld(t *testing.T) *world {
	resolv, err := os.ReadFile("/etc/resolv.conf")
	if err != nil {
		t.Fatal(err)
	}
	defaultRoute := strings.TrimSpace(sh(t, "ip route show default | head -1"))
	t.Cleanup(func() {
		os.WriteFile("/etc/resolv.conf", resolv, 0o644)
		exec.Command("sh", "-c", "ip netns del tether-phone; ip netns del tether-wan; ip link del ph0; ip link del wan0").Run()
		if defaultRoute != "" {
			exec.Command("sh", "-c", "ip route replace "+defaultRoute).Run()
		}
	})
	sh(t, `
		ip route del default || true
		ip netns add tether-phone; ip netns add tether-wan
		ip link add ph0 type veth peer name ph1 netns tether-phone
		ip link add wan0 type veth peer name wan1 netns tether-wan
		ip addr add 10.99.0.2/24 dev ph0; ip link set ph0 up
		ip addr add 198.51.100.2/24 dev wan0; ip link set wan0 up
		ip -6 addr add 2001:db8:f::2/64 dev wan0 nodad
		for n in phone:ph1 wan:wan1; do
			ip -n tether-${n%:*} link set lo up
			ip -n tether-${n%:*} link set ${n#*:} up
			ip -n tether-${n%:*} addr add `+siteIP+`/32 dev lo
			ip -n tether-${n%:*} addr add 8.8.8.8/32 dev lo
		done
		ip -n tether-phone addr add `+phoneIP+`/24 dev ph1
		ip -n tether-phone addr add `+openIP+`/24 dev ph1
		ip -n tether-wan addr add `+wanDNS+`/24 dev wan1
		ip -n tether-wan -6 addr add 2001:db8:f::1/64 dev wan1 nodad
		ip -n tether-wan -6 addr add `+siteIP6+`/128 dev lo
		ip route add default via `+wanDNS+`
		ip -6 route add default via 2001:db8:f::1 dev wan0 metric 10
		ip -6 route add 2001:db8:77::/48 via 2001:db8:f::1 dev wan0 src 2001:db8:f::2 table 100`)
	if err := os.WriteFile("/etc/resolv.conf", []byte("nameserver "+wanDNS+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	startRole(t, "wan")
	startRole(t, "phone")
	leaks := watchLeaks(t)

	client := http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	answer := func(url string) string {
		s, err := get(&client, url)
		if err != nil {
			return err.Error()
		}
		return s
	}
	if got := answer("http://" + siteIP + "/"); got != "wan" {
		t.Fatalf("before connecting, the site says %q", got)
	}
	if got := answer("http://[" + siteIP6 + "]/"); got != "wan" {
		t.Fatalf("before connecting, the site says %q over IPv6", got)
	}
	udp := func(t *testing.T, msg string) string { return udpAsk(t, siteIP+":9999", []byte(msg)) }
	leaks()
	if got := udp(t, "before"); got != "wan:before" || len(leaks()) == 0 {
		t.Fatalf("before connecting, the answer over UDP is %q, or the packet was not seen", got)
	}
	return &world{
		host: phoneIP, port: 1080,
		udp: udp,
		addRule: func(t *testing.T) func() bool {
			const rule = "pref 7270 from 192.0.2.0/24 lookup main"
			sh(t, "ip rule add "+rule)
			return func() bool { return exec.Command("sh", "-c", "ip rule del "+rule).Run() == nil }
		},
		hotspot: func(t *testing.T) func() {
			sh(t, "ip route replace default via "+openIP)
			return func() { sh(t, "ip route replace default via "+wanDNS) }
		},
		url:      "http://" + siteIP + "/",
		viaPhone: func() bool { return answer("http://"+siteIP+"/") == "phone" },
		settings: linuxSettings,
		leaks:    leaks,
		lose: map[string]func(*testing.T){
			"the phone goes silent": func(t *testing.T) { sh(t, "ip -n tether-phone link set ph1 down") },
			"the Wi-Fi goes away":   func(t *testing.T) { sh(t, "ip link set ph0 down") },
		},
		regain: map[string]func(*testing.T){
			"the phone goes silent": func(t *testing.T) { sh(t, "ip -n tether-phone link set ph1 up") },
			"the Wi-Fi goes away":   func(t *testing.T) { sh(t, "ip link set ph0 up") },
		},
		more: func(t *testing.T) {
			// libc's own lookups, which is what most programs use
			if out := sh(t, "getent ahostsv4 some.test"); !strings.Contains(out, siteIP) {
				t.Errorf("name lookup: %q", out)
			}
			if out, _ := exec.Command("getent", "ahostsv6", "some.test").Output(); strings.Contains(string(out), siteIP6) {
				t.Errorf("IPv6 lookup: %q", out)
			}
			// a program that brings its own DNS server
			if got := udpAsk(t, "9.9.9.9:53", dnsQuery("other.test")); !strings.Contains(got, string(net.ParseIP(siteIP).To4())) {
				t.Errorf("DNS to 9.9.9.9: %q", got)
			}
			if got := udp(t, "hi"); got != "phone:hi" {
				t.Errorf("UDP: %q", got)
			}
			if got := answer("http://[" + siteIP6 + "]/"); got == "wan" {
				t.Error("IPv6 goes around the phone")
			}
			if got := answer("http://8.8.8.8/"); got != "phone" {
				t.Errorf("a second address: %q", got)
			}
		},
	}
}

func udpAsk(t *testing.T, addr string, msg []byte) string {
	t.Helper()
	c, err := net.Dial("udp", addr)
	if err != nil {
		return err.Error()
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	c.Write(msg)
	buf := make([]byte, 1500)
	n, err := c.Read(buf)
	if err != nil {
		return err.Error()
	}
	return string(buf[:n])
}

var unstable = regexp.MustCompile(`valid_lft \S+ preferred_lft \S+|expires \S+|pref medium|\bnodad\b`)

// linuxSettings is all of the addresses, routes and rules, and DNS.
func linuxSettings(t *testing.T) map[string]string {
	eventually(t, "the check for duplicate addresses", 10*time.Second, func() bool {
		return !strings.Contains(sh(t, "ip -6 addr"), "tentative")
	})
	s := map[string]string{}
	for _, cmd := range []string{
		"ip addr show dev wan0", "ip addr show dev ph0",
		"ip route show table all", "ip -6 route show table all", "ip rule", "ip -6 rule",
		"cat /etc/resolv.conf", "cat /proc/sys/net/ipv6/conf/{wan0,ph0}/disable_ipv6",
		"nft list ruleset 2>/dev/null || true", "ip -br link | cut -d' ' -f1",
	} {
		lines := strings.Split(unstable.ReplaceAllString(sh(t, "exec bash -c '"+strings.ReplaceAll(cmd, "'", `'"'"'`)+"'"), ""), "\n")
		for i := range lines {
			lines[i] = strings.TrimSpace(lines[i])
		}
		slices.Sort(lines)
		s[cmd] = strings.TrimSpace(strings.Join(lines, "\n"))
	}
	return s
}

// watchLeaks records the IP packets that leave through wan0.
func watchLeaks(t *testing.T) func() []string {
	link, err := net.InterfaceByName("wan0")
	if err != nil {
		t.Fatal(err)
	}
	all := binary.BigEndian.Uint16([]byte{unix.ETH_P_ALL & 0xFF, unix.ETH_P_ALL >> 8})
	fd, err := unix.Socket(unix.AF_PACKET, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC, int(all))
	if err != nil {
		t.Fatal(err)
	}
	if err := unix.Bind(fd, &unix.SockaddrLinklayer{Protocol: all, Ifindex: link.Index}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { unix.Close(fd) })
	var mu sync.Mutex
	var seen []string
	go func() {
		buf := make([]byte, 2000)
		for {
			n, from, err := unix.Recvfrom(fd, buf, 0)
			if err != nil {
				return
			}
			ll, ok := from.(*unix.SockaddrLinklayer)
			if !ok || ll.Pkttype != unix.PACKET_OUTGOING || n < 20 {
				continue
			}
			var what string
			switch p := buf[:n]; {
			case p[0]>>4 == 4:
				what = fmt.Sprintf("%v protocol %d", net.IP(p[16:20]), p[9])
			case p[0]>>4 == 6 && n >= 40 && p[6] != 58 && p[6] != 0: // 58 and 0: housekeeping of the link
				what = fmt.Sprintf("%v protocol %d", net.IP(p[24:40]), p[6])
			default:
				continue
			}
			mu.Lock()
			seen = append(seen, what)
			mu.Unlock()
		}
	}()
	return func() []string {
		time.Sleep(200 * time.Millisecond)
		mu.Lock()
		defer mu.Unlock()
		out := seen
		seen = nil
		return out
	}
}

func startRole(t *testing.T, role string) {
	cmd := exec.Command("ip", "netns", "exec", "tether-"+role, os.Args[0])
	cmd.Env = append(os.Environ(), "TETHER_E2E_ROLE="+role)
	cmd.Stderr = os.Stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	if line, err := bufio.NewReader(out).ReadString('\n'); line != "ready\n" {
		t.Fatalf("%s: %q, %v", role, line, err)
	}
}

// playRole is the program in the other namespaces.
func playRole(role string) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	web, err := net.Listen("tcp", ":80")
	must(err)
	go http.Serve(web, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/generate_204" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		io.WriteString(w, role)
	}))
	echo, err := net.ListenPacket("udp4", siteIP+":9999")
	must(err)
	go func() {
		buf := make([]byte, 1500)
		for {
			if n, from, err := echo.ReadFrom(buf); err == nil {
				echo.WriteTo([]byte(role+":"+string(buf[:n])), from)
			}
		}
	}()
	names, err := net.Listen("tcp", ":53")
	must(err)
	go func() {
		for {
			c, err := names.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				for {
					var size [2]byte
					if _, err := io.ReadFull(c, size[:]); err != nil {
						return
					}
					q := make([]byte, binary.BigEndian.Uint16(size[:]))
					if _, err := io.ReadFull(c, q); err != nil {
						return
					}
					a := dnsAnswer(q)
					c.Write(append(binary.BigEndian.AppendUint16(nil, uint16(len(a))), a...))
				}
			}()
		}
	}()
	if role == "wan" {
		udp, err := net.ListenPacket("udp4", wanDNS+":53")
		must(err)
		go func() {
			buf := make([]byte, 1500)
			for {
				if n, from, err := udp.ReadFrom(buf); err == nil {
					udp.WriteTo(dnsAnswer(buf[:n]), from)
				}
			}
		}()
	} else {
		_, err := socks5test.Listen(socks5test.Options{Addr: phoneIP + ":1080"})
		must(err)
		_, err = socks5test.Listen(socks5test.Options{Addr: openIP + ":1080", Mode: socks5test.ModeOpen})
		must(err)
	}
	fmt.Println("ready")
	select {}
}

func dnsQuery(name string) []byte {
	q := []byte{0x12, 0x34, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0}
	for _, label := range strings.Split(name, ".") {
		q = append(append(q, byte(len(label))), label...)
	}
	return append(q, 0, 0, 1, 0, 1)
}

// dnsAnswer gives every name the address of the test site.
func dnsAnswer(q []byte) []byte {
	if len(q) < 17 {
		return nil
	}
	end := 12
	for end < len(q) && q[end] != 0 {
		end += int(q[end]) + 1
	}
	end += 5
	if end > len(q) {
		return nil
	}
	a := append([]byte{q[0], q[1], 0x81, 0x80, 0, 1, 0, 0, 0, 0, 0, 0}, q[12:end]...)
	var data []byte
	switch kind := q[end-3]; kind {
	case 1:
		data = net.ParseIP(siteIP).To4()
	case 28:
		data = net.ParseIP(siteIP6)
	default:
		return a
	}
	a[7] = 1
	a = append(a, 0xC0, 12, 0, q[end-3], 0, 1, 0, 0, 0, 1, 0, byte(len(data)))
	return append(a, data...)
}
