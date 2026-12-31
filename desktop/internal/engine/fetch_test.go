package engine

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
)

func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func tarball(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		tw.Write([]byte(body))
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

func zipball(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(body))
	}
	zw.Close()
	return buf.Bytes()
}

// fetcher serves body as the only release and counts the downloads.
func fetcher(t *testing.T, platform, archive string, body []byte, rel release) (*Fetcher, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path != "/"+archive {
			http.NotFound(w, r)
			return
		}
		w.Write(body)
	}))
	t.Cleanup(srv.Close)
	rel.archive = archive
	return &Fetcher{
		Dir: t.TempDir(), base: srv.URL + "/", platform: platform,
		releases: map[string]release{platform: rel},
	}, &hits
}

func TestEnsureDownloadsOnceAndRepairs(t *testing.T) {
	const engine = "the engine"
	for _, c := range []struct {
		platform, archive, name string
		body                    []byte
	}{
		{"linux/arm64", "sb.tar.gz", "sing-box", tarball(t, map[string]string{"sb/sing-box": engine, "sb/LICENSE": "GPL", "../../evil": "x"})},
		{"windows/amd64", "sb.zip", "sing-box.exe", zipball(t, map[string]string{"sb/sing-box.exe": engine, "sb/LICENSE": "GPL", "../../evil": "x"})},
	} {
		f, hits := fetcher(t, c.platform, c.archive, c.body, release{sha256: sum(c.body), binSHA256: sum([]byte(engine))})
		for range 2 {
			bin, err := f.Ensure(context.Background())
			if err != nil {
				t.Fatalf("%s: %v", c.platform, err)
			}
			if got, _ := os.ReadFile(bin); string(got) != engine || filepath.Base(bin) != c.name {
				t.Fatalf("%s: %s holds %q", c.platform, bin, got)
			}
		}
		if n := hits.Load(); n != 1 {
			t.Errorf("%s: downloaded %d times", c.platform, n)
		}
		dir := filepath.Join(f.Dir, "sing-box-"+Version)
		if err := os.WriteFile(filepath.Join(dir, c.name), []byte("tampered"), 0o755); err != nil {
			t.Fatal(err)
		}
		bin, err := f.Ensure(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := os.ReadFile(bin); string(got) != engine {
			t.Errorf("%s: a changed engine was used", c.platform)
		}
		left, _ := os.ReadDir(dir)
		if len(left) != 2 {
			t.Errorf("%s: left behind %v", c.platform, left)
		}
	}
}

func TestEnsureRefusesWrongHashes(t *testing.T) {
	body := tarball(t, map[string]string{"sing-box": "the engine"})
	good := release{sha256: sum(body), binSHA256: sum([]byte("the engine"))}
	for name, rel := range map[string]release{
		"archive": {sha256: sum([]byte("other")), binSHA256: good.binSHA256},
		"binary":  {sha256: good.sha256, binSHA256: sum([]byte("other"))},
	} {
		f, _ := fetcher(t, "linux/amd64", "sb.tar.gz", body, rel)
		if bin, err := f.Ensure(context.Background()); err == nil {
			t.Errorf("%s: a wrong hash was accepted: %s", name, bin)
		}
		if _, err := os.Stat(filepath.Join(f.Dir, "sing-box-"+Version, "sing-box")); err == nil {
			t.Errorf("%s: the refused engine was kept", name)
		}
	}
	f, _ := fetcher(t, "plan9/mips", "sb.tar.gz", body, good)
	f.releases = map[string]release{}
	if _, err := f.Ensure(context.Background()); err == nil {
		t.Error("an unknown platform was accepted")
	}
}

func TestEnsureTriesTheNextWayOut(t *testing.T) {
	body := tarball(t, map[string]string{"sing-box": "the engine"})
	f, _ := fetcher(t, "linux/amd64", "sb.tar.gz", body, release{sha256: sum(body), binSHA256: sum([]byte("the engine"))})
	blocked := errors.New("no route")
	f.Dialers = []DialFunc{
		func(context.Context, string, string) (net.Conn, error) { return nil, blocked },
		(&net.Dialer{}).DialContext,
	}
	if _, err := f.Ensure(context.Background()); err != nil {
		t.Fatal(err)
	}
	f.Dir, f.Dialers = t.TempDir(), f.Dialers[:1]
	if _, err := f.Ensure(context.Background()); !errors.Is(err, blocked) {
		t.Fatalf("err = %v", err)
	}
}

func TestPinnedReleases(t *testing.T) {
	hash := regexp.MustCompile("^[0-9a-f]{64}$")
	seen := map[string]bool{}
	for _, platform := range []string{"darwin/amd64", "darwin/arm64", "linux/amd64", "linux/arm64", "windows/amd64", "windows/arm64"} {
		r, ok := releases[platform]
		if !ok {
			t.Errorf("%s is missing", platform)
			continue
		}
		if !strings.Contains(r.archive, strings.ReplaceAll(platform, "/", "-")) || !strings.Contains(r.archive, Version) {
			t.Errorf("%s points at %s", platform, r.archive)
		}
		for _, h := range []string{r.sha256, r.binSHA256} {
			if !hash.MatchString(h) || seen[h] {
				t.Errorf("%s: bad or repeated hash %q", platform, h)
			}
			seen[h] = true
		}
	}
}
