// Package discovery searches the local network for a sharing phone: it builds a
// short list of IPv4 candidates (default gateway first, then the /24 this
// computer is on), probes them concurrently, and the first one that speaks SOCKS5
// wins.
//
// On a phone hotspot the phone is the default gateway, so AtGateway usually finds
// it and the sweep is the fallback.
package discovery

import (
	"context"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/DragonUncaged/Tether-Utility/desktop/internal/probe"
)

// Found is a discovered sharing device.
type Found struct {
	Host    string        `json:"host"`
	Port    int           `json:"port"`
	Login   bool          `json:"login"` // it wants a username and password
	Latency time.Duration `json:"latency"`
}

// Ports are the ones the app tries, in this order. It takes the first free one.
func Ports() []int {
	ports := make([]int, 10)
	for i := range ports {
		ports[i] = 1080 + i
	}
	return ports
}

// AtGateway looks for the phone on ports of gateway, all at once, and returns the
// first of them that answers.
func AtGateway(ctx context.Context, gateway net.IP, ports []int, timeout time.Duration) (Found, bool) {
	if gateway == nil {
		return Found{}, false
	}
	answers := make([]probe.Result, len(ports))
	var wg sync.WaitGroup
	for i, port := range ports {
		wg.Add(1)
		go func() {
			defer wg.Done()
			answers[i] = probe.Probe(ctx, gateway.String(), port, timeout)
		}()
	}
	wg.Wait()
	for i, a := range answers {
		if a.OK {
			return Found{Host: gateway.String(), Port: ports[i], Login: a.AuthRequired, Latency: a.Latency}, true
		}
	}
	return Found{}, false
}

// CandidatesFrom expands IPv4 networks into candidate hosts.
//   - gateway (if non-nil) is always the first candidate;
//   - networks wider than /24 are narrowed to the /24 that contains their own
//     address, so a /16 never turns into a 65k-host sweep;
//   - network/broadcast addresses are skipped;
//   - duplicates are removed;
//   - the total is capped at limit (0 => 1024).
func CandidatesFrom(nets []*net.IPNet, gateway net.IP, limit int) []net.IP {
	if limit <= 0 {
		limit = 1024
	}
	seen := map[string]bool{}
	out := make([]net.IP, 0, 256)
	add := func(ip net.IP) bool {
		if ip == nil || ip.To4() == nil {
			return true
		}
		k := ip.String()
		if seen[k] {
			return true
		}
		seen[k] = true
		out = append(out, ip.To4())
		return len(out) < limit
	}
	if gateway != nil {
		if !add(gateway) {
			return out
		}
	}
	for _, n := range nets {
		if n == nil || n.IP.To4() == nil {
			continue
		}
		ones, bits := n.Mask.Size()
		if bits != 32 {
			continue
		}
		base := ipToUint(n.IP.To4())
		var size uint32
		if ones < 24 {
			// Narrow to the /24 containing the network's own address.
			base = base & 0xFFFFFF00
			size = 256
		} else {
			size = uint32(1) << uint(32-ones)
		}
		if size <= 2 {
			continue
		}
		for i := uint32(1); i < size-1; i++ {
			if !add(uintToIP(base + i)) {
				return out
			}
		}
	}
	return out
}

func ipToUint(ip net.IP) uint32 {
	v := ip.To4()
	return uint32(v[0])<<24 | uint32(v[1])<<16 | uint32(v[2])<<8 | uint32(v[3])
}

func uintToIP(v uint32) net.IP {
	return net.IPv4(byte(v>>24), byte(v>>16), byte(v>>8), byte(v)).To4()
}

// LocalCandidates gathers this machine's candidates.
func LocalCandidates() []net.IP {
	var nets []*net.IPNet
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	self := map[string]bool{}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok || ipn.IP.To4() == nil {
				continue
			}
			// Skip link-local 169.254/16.
			if ipn.IP.To4()[0] == 169 && ipn.IP.To4()[1] == 254 {
				continue
			}
			nets = append(nets, ipn)
			self[ipn.IP.String()] = true
		}
	}
	cands := CandidatesFrom(nets, GuessGateway(), 1024)
	out := cands[:0]
	for _, ip := range cands {
		if !self[ip.String()] { // never probe ourselves
			out = append(out, ip)
		}
	}
	return out
}

// GuessGateway returns the default gateway, or nil when there is none.
func GuessGateway() net.IP {
	switch runtime.GOOS {
	case "linux":
		data, err := os.ReadFile("/proc/net/route")
		if err != nil {
			return nil
		}
		return parseProcNetRoute(data)
	case "darwin":
		out, err := exec.Command("/sbin/route", "-n", "get", "default").Output()
		if err != nil {
			return nil
		}
		return parseRouteGet(string(out))
	case "windows":
		out, err := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
			"(Get-NetRoute -DestinationPrefix 0.0.0.0/0 | Sort-Object {$_.RouteMetric + $_.InterfaceMetric} | Select-Object -First 1).NextHop").Output()
		if err != nil {
			return nil
		}
		return usableGateway(strings.TrimSpace(string(out)))
	}
	return nil
}

// parseRouteGet reads the "gateway:" line of `route -n get default`.
func parseRouteGet(out string) net.IP {
	for _, line := range strings.Split(out, "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "gateway:"); ok {
			return usableGateway(strings.TrimSpace(v))
		}
	}
	return nil
}

func usableGateway(s string) net.IP {
	ip := net.ParseIP(s)
	if ip == nil || ip.To4() == nil || ip.IsUnspecified() {
		return nil
	}
	return ip.To4()
}

// parseProcNetRoute finds the default route (Destination 00000000) and decodes
// its little-endian Gateway field. Kept pure for testability.
func parseProcNetRoute(data []byte) net.IP {
	for _, line := range strings.Split(string(data), "\n")[1:] {
		f := strings.Fields(line)
		if len(f) < 4 {
			continue
		}
		if f[1] != "00000000" { // destination 0.0.0.0 = default route
			continue
		}
		gw := f[2]
		if len(gw) != 8 {
			continue
		}
		var b [4]byte
		for i := 0; i < 4; i++ {
			hi := hexVal(gw[6-2*i]) // little-endian: lowest byte first
			lo := hexVal(gw[7-2*i])
			if hi < 0 || lo < 0 {
				b = [4]byte{}
				break
			}
			b[i] = byte(hi<<4 | lo)
		}
		if b != ([4]byte{}) {
			return net.IPv4(b[0], b[1], b[2], b[3])
		}
	}
	return nil
}

func hexVal(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}

// Scan probes targets on port concurrently and returns the first host that
// answers like a sharing phone. perTimeout is the per-host budget (default
// 400ms); concurrency is capped at len(targets) (default 64).
func Scan(ctx context.Context, targets []net.IP, port int, perTimeout time.Duration, concurrency int) (Found, bool) {
	if perTimeout <= 0 {
		perTimeout = 400 * time.Millisecond
	}
	if concurrency <= 0 {
		concurrency = 64
	}
	if concurrency > len(targets) && len(targets) > 0 {
		concurrency = len(targets)
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	jobs := make(chan net.IP)
	var (
		once  sync.Once
		found Found
		wg    sync.WaitGroup
	)

	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ip := range jobs {
				if ctx.Err() != nil {
					return
				}
				r := probe.Probe(ctx, ip.String(), port, perTimeout)
				if r.OK {
					once.Do(func() {
						found = Found{Host: ip.String(), Port: port, Login: r.AuthRequired, Latency: r.Latency}
						cancel()
					})
					return
				}
			}
		}()
	}

	go func() {
		defer close(jobs)
		for _, ip := range targets {
			select {
			case jobs <- ip:
			case <-ctx.Done():
				return
			}
		}
	}()

	wg.Wait()
	return found, found.Host != ""
}
