package engine

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	maxArchive = 100 << 20
	maxBinary  = 300 << 20
)

// DialFunc opens a connection for the download.
type DialFunc func(ctx context.Context, network, addr string) (net.Conn, error)

// Fetcher keeps the verified engine in Dir.
type Fetcher struct {
	Dir string
	// Dialers are tried in order, for example directly and then through the phone.
	Dialers []DialFunc
	// Log receives progress lines. May be nil.
	Log func(string)

	base     string             // tests override the download address
	releases map[string]release // tests override the pinned hashes
	platform string
}

// Ensure returns the path of an engine whose hash matches the pinned release,
// downloading it first when there is none.
func (f *Fetcher) Ensure(ctx context.Context) (string, error) {
	base, table, platform := f.base, f.releases, f.platform
	if base == "" {
		base = releaseBase
	}
	if table == nil {
		table = releases
	}
	if platform == "" {
		platform = runtime.GOOS + "/" + runtime.GOARCH
	}
	rel, ok := table[platform]
	if !ok {
		return "", fmt.Errorf("engine: sing-box %s is not pinned for %s", Version, platform)
	}
	name := "sing-box"
	if strings.HasPrefix(platform, "windows/") {
		name += ".exe"
	}
	dir := filepath.Join(f.Dir, "sing-box-"+Version)
	bin := filepath.Join(dir, name)

	if sum, err := hashFile(bin); err == nil {
		if sum == rel.binSHA256 {
			return bin, nil
		}
		f.log("The saved copy of sing-box does not match its pinned hash. Downloading it again.")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}

	tmp, err := os.CreateTemp(dir, "download-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()

	dialers := f.Dialers
	if len(dialers) == 0 {
		dialers = []DialFunc{(&net.Dialer{Timeout: 5 * time.Second}).DialContext}
	}
	var errs []error
	for _, dial := range dialers {
		if err = f.download(ctx, dial, base+rel.archive, rel.sha256, tmp); err == nil {
			break
		}
		errs = append(errs, err)
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
	}
	if err != nil {
		return "", fmt.Errorf("engine: could not download sing-box: %w", errors.Join(errs...))
	}

	out := tmp.Name() + ".bin"
	defer os.Remove(out)
	if err := extract(tmp, rel.archive, name, out, filepath.Join(dir, "LICENSE")); err != nil {
		return "", err
	}
	sum, err := hashFile(out)
	if err != nil {
		return "", err
	}
	if sum != rel.binSHA256 {
		return "", errors.New("engine: the program inside the sing-box archive does not match its pinned hash")
	}
	if err := os.Rename(out, bin); err != nil {
		return "", err
	}
	return bin, nil
}

func (f *Fetcher) log(s string) {
	if f.Log != nil {
		f.Log(s)
	}
}

// download writes url into tmp and accepts it only when the hash matches.
func (f *Fetcher) download(ctx context.Context, dial DialFunc, url, want string, tmp *os.File) error {
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if err := tmp.Truncate(0); err != nil {
		return err
	}
	tr := &http.Transport{
		DialContext:           dial,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
	}
	defer tr.CloseIdleConnections()
	// The per-step limits above catch a dead connection; this one catches a stall.
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := (&http.Client{Transport: tr}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", url, resp.Status)
	}
	if resp.ContentLength > 0 {
		f.log(fmt.Sprintf("Downloading sing-box %s (%d MB)...", Version, resp.ContentLength>>20))
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(resp.Body, maxArchive+1))
	if err != nil {
		return err
	}
	if n > maxArchive {
		return errors.New("the download is larger than expected")
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		return fmt.Errorf("the download does not match the pinned SHA-256 (got %s)", got)
	}
	return nil
}

// extract copies the engine and its licence out of the archive. Nothing else in
// the archive is written, and paths inside it are never used as output paths.
func extract(archive *os.File, archiveName, binName, binPath, licensePath string) error {
	found := false
	visit := func(name string, r io.Reader) error {
		switch path.Base(name) {
		case binName:
			found = true
			return writeFile(binPath, r, 0o755)
		case "LICENSE":
			return writeFile(licensePath, r, 0o644)
		}
		return nil
	}

	if strings.HasSuffix(archiveName, ".zip") {
		st, err := archive.Stat()
		if err != nil {
			return err
		}
		zr, err := zip.NewReader(archive, st.Size())
		if err != nil {
			return err
		}
		for _, zf := range zr.File {
			if zf.FileInfo().IsDir() {
				continue
			}
			r, err := zf.Open()
			if err != nil {
				return err
			}
			err = visit(zf.Name, r)
			r.Close()
			if err != nil {
				return err
			}
		}
	} else {
		if _, err := archive.Seek(0, io.SeekStart); err != nil {
			return err
		}
		gz, err := gzip.NewReader(archive)
		if err != nil {
			return err
		}
		tr := tar.NewReader(gz)
		for {
			h, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return err
			}
			if h.Typeflag != tar.TypeReg {
				continue
			}
			if err := visit(h.Name, tr); err != nil {
				return err
			}
		}
	}
	if !found {
		return fmt.Errorf("engine: %s has no %s in it", archiveName, binName)
	}
	return nil
}

func writeFile(name string, r io.Reader, mode os.FileMode) error {
	out, err := os.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(r, maxBinary+1))
	if err == nil && n > maxBinary {
		err = errors.New("engine: a file in the sing-box archive is larger than expected")
	}
	return errors.Join(err, out.Close())
}

func hashFile(name string) (string, error) {
	in, err := os.Open(name)
	if err != nil {
		return "", err
	}
	defer in.Close()
	h := sha256.New()
	if _, err := io.Copy(h, in); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
