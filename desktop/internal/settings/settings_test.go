package settings

import (
	"path/filepath"
	"testing"
	"time"
)

func TestRememberDedupesAndCaps(t *testing.T) {
	var s Settings
	now := time.Now()
	for i := 0; i < MaxServers+3; i++ {
		s.Remember("10.0.0."+itoa(i+1), 1080, now)
	}
	if len(s.Servers) != MaxServers {
		t.Fatalf("len = %d, want %d", len(s.Servers), MaxServers)
	}
	// Newest first.
	if s.Servers[0].Host != "10.0.0."+itoa(MaxServers+3) {
		t.Errorf("newest server not first: %+v", s.Servers[0])
	}
	// Re-remembering an old one moves it to the front without duplicating.
	old := s.Servers[len(s.Servers)-1]
	s.Remember(old.Host, old.Port, now.Add(time.Minute))
	if len(s.Servers) != MaxServers {
		t.Fatalf("len changed after re-remember: %d", len(s.Servers))
	}
	if s.Servers[0].Host != old.Host || s.Servers[0].Port != old.Port {
		t.Errorf("re-remembered server not first: %+v", s.Servers[0])
	}
	seen := map[string]int{}
	for _, srv := range s.Servers {
		seen[srv.Host+":"+itoa(srv.Port)]++
	}
	for k, c := range seen {
		if c > 1 {
			t.Errorf("duplicate server %s", k)
		}
	}
}

func TestForget(t *testing.T) {
	var s Settings
	s.Remember("10.0.0.1", 1080, time.Now())
	s.Remember("10.0.0.2", 1080, time.Now())
	s.Forget("10.0.0.1", 1080)
	if len(s.Servers) != 1 || s.Servers[0].Host != "10.0.0.2" {
		t.Fatalf("after Forget: %+v", s.Servers)
	}
	s.Forget("does-not-exist", 1080)
	if len(s.Servers) != 1 {
		t.Errorf("forgetting an unknown server changed the list")
	}
}

func TestLast(t *testing.T) {
	var s Settings
	if _, ok := s.Last(); ok {
		t.Error("empty settings must not have a Last server")
	}
	s.Remember("10.0.0.5", 1080, time.Now())
	srv, ok := s.Last()
	if !ok || srv.Host != "10.0.0.5" || srv.Port != 1080 {
		t.Fatalf("Last = %+v, %v", srv, ok)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	st := &Store{Path: filepath.Join(t.TempDir(), "tetherlinkutility", "settings.json")}

	// Missing file -> zero settings, no error.
	loaded, err := st.Load()
	if err != nil {
		t.Fatalf("Load on missing file: %v", err)
	}
	if loaded.Version != 1 || len(loaded.Servers) != 0 {
		t.Fatalf("unexpected zero settings: %+v", loaded)
	}

	loaded.Language = "tr"
	loaded.Mode = "tunnel"
	loaded.KeepRunning = true
	loaded.Remember("192.168.43.1", 1080, time.Now())
	if err := st.Save(loaded); err != nil {
		t.Fatal(err)
	}

	again, err := st.Load()
	if err != nil {
		t.Fatal(err)
	}
	if again.Language != "tr" || again.Mode != "tunnel" || !again.KeepRunning {
		t.Fatalf("round trip lost fields: %+v", again)
	}
	if len(again.Servers) != 1 || again.Servers[0].Host != "192.168.43.1" {
		t.Fatalf("servers lost: %+v", again.Servers)
	}
}

func TestCorruptFileDoesNotError(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	if err := writeFile(path, []byte("{not json")); err != nil {
		t.Fatal(err)
	}
	st := &Store{Path: path}
	loaded, err := st.Load()
	if err != nil {
		t.Fatalf("corrupt file must not return an error: %v", err)
	}
	if loaded.Version != 1 {
		t.Errorf("version = %d, want 1", loaded.Version)
	}
}

// itoa avoids importing strconv in the test just for two call sites in strings.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [8]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
