package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kipit-labs/kipitchat/internal/config"
	"github.com/kipit-labs/kipitchat/internal/ids"
	"github.com/kipit-labs/kipitchat/internal/infrastructure/sfu/sfutest"
	"github.com/kipit-labs/kipitchat/internal/infrastructure/sqlite"
)

// The server's memory as it runs: TestServerMemory starts the whole server (wire() on SQLite, voice on) in a process
// of its own and measures its heap, RSS and CPU idle, holding 1 000 signed-in sockets, and fanning messages out to
// them. `make bench-memory` runs it, with the hub's and the SFU's benchmarks; the numbers are in docs/design.md.

const (
	benchUsers    = 125 // with 8 tabs each, the hub's limit a person: 1 000 sockets
	benchTabs     = 8
	benchSenders  = 10
	benchRounds   = 10
	benchSockets  = benchUsers * benchTabs
	socketsBudget = 30 << 20 // docs/design.md: 1 000 sockets under 30 MB of heap
)

// serverLine is a line from the server's process: its URL first, then its heap and goroutines when asked.
type serverLine struct {
	URL        string
	Heap       uint64
	Goroutines int
}

// TestServerProcess is the server of TestServerMemory, in the process it starts: each line on stdin asks for stats.
func TestServerProcess(t *testing.T) {
	if os.Getenv("KIPITCHAT_SERVER_PROCESS") == "" {
		t.Skip("run by TestServerMemory")
	}
	st, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "kipitchat.db"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{SetupToken: setupToken, AppURL: "http://kipitchat.test", SecretKey: "memory secret key", RegistrationEnabled: true,
		PublicIP: "127.0.0.1", RealIPHeader: "X-Real-IP", TrustedProxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}}
	w, err := wire(t.Context(), cfg, st, &fakePush{gone: map[string]bool{}}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = http.Serve(ln, w.handler) }()
	out := json.NewEncoder(os.Stdout)
	_ = out.Encode(serverLine{URL: "http://" + ln.Addr().String()})
	for in := bufio.NewScanner(os.Stdin); in.Scan(); {
		runtime.GC()
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		_ = out.Encode(serverLine{Heap: m.HeapAlloc, Goroutines: runtime.NumGoroutine()})
	}
}

// server is the process TestServerProcess runs in.
type server struct {
	url   string
	pid   int
	ask   io.Writer
	lines chan serverLine
}

func startServer(t *testing.T) *server {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestServerProcess$")
	cmd.Env = append(os.Environ(), "KIPITCHAT_SERVER_PROCESS=1")
	stdin, _ := cmd.StdinPipe()
	stdout, _ := cmd.StdoutPipe()
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stdin.Close(); _ = cmd.Wait() })
	s := &server{pid: cmd.Process.Pid, ask: stdin, lines: make(chan serverLine)}
	go func() {
		for sc := bufio.NewScanner(stdout); sc.Scan(); {
			var l serverLine
			if json.Unmarshal(sc.Bytes(), &l) == nil { // the test binary's own lines (PASS) aren't JSON
				s.lines <- l
			}
		}
	}()
	s.url = (<-s.lines).URL
	return s
}

// fromIP sends requests as from ip, behind a proxy the server trusts.
type fromIP struct {
	ip   string
	next http.RoundTripper
}

func (f fromIP) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("X-Real-IP", f.ip)
	return f.next.RoundTrip(r)
}

// measure is the server's heap and goroutines after a GC, and its RSS.
type measure struct {
	heap, rss  float64
	goroutines int
}

func (s *server) measure(t *testing.T) measure {
	t.Helper()
	_, _ = io.WriteString(s.ask, "stats\n")
	l := <-s.lines
	rss, err := sfutest.RSS(s.pid)
	if err != nil {
		t.Skip("no /proc: ", err)
	}
	return measure{heap: float64(l.Heap), rss: rss, goroutines: l.Goroutines}
}

func (s *server) cpu(t *testing.T) time.Duration {
	t.Helper()
	d, err := sfutest.CPUTime(s.pid)
	if err != nil {
		t.Skip("no /proc: ", err)
	}
	return d
}

func mib(b float64) float64 { return b / (1 << 20) }

// The server idle, then holding 1 000 sockets of 125 people in one community, then 10 of them sending a message each
// to its channel every 1.25 s, 10 times (12.5 s), every message reaching every socket (100 000 frames).
func TestServerMemory(t *testing.T) {
	if os.Getenv("KIPITCHAT_BENCH_MEMORY") == "" {
		t.Skip("make bench-memory")
	}
	srv := startServer(t)
	report := func(what string, m measure) {
		t.Logf("%-34s heap %6.1f MB   RSS %6.1f MB   goroutines %5d", what, mib(m.heap), mib(m.rss), m.goroutines)
	}
	idle := srv.measure(t)
	report("idle", idle)

	app := &testApp{url: srv.url}
	admin := app.setUp(t)
	var c community
	want(t, "community", admin.do("POST", "/api/communities", map[string]string{"name": "Bench"}, &c), http.StatusCreated)
	code := newInvite(t, admin, c.ID, map[string]int{}).Code
	channel := general(t, admin, c.ID)
	people := make([]*client, benchUsers)
	for i := range people {
		people[i] = app.client(t)
		// Sign-ups count per address: each person comes from one of their own.
		people[i].http.Transport = fromIP{fmt.Sprintf("10.0.%d.%d", i/250, i%250+1), people[i].http.Transport}
		want(t, "register", people[i].do("POST", "/api/auth/register",
			map[string]string{"email": fmt.Sprintf("p%03d@kipitchat.test", i), "name": fmt.Sprintf("P%03d", i), "password": password}, nil),
			http.StatusCreated)
		joins(t, people[i], code)
	}
	signedUp := srv.measure(t)
	report(fmt.Sprintf("%d people signed up", benchUsers), signedUp)

	all := int64(benchSenders * benchRounds * benchSockets)
	var got atomic.Int64
	reached := make(chan struct{})
	for _, p := range people {
		for range benchTabs {
			conn, _, err := p.dialSocket(p.base)
			if err != nil {
				t.Fatalf("socket: %v", err)
			}
			t.Cleanup(func() { _ = conn.CloseNow() })
			go func() {
				for {
					_, b, err := conn.Read(context.Background())
					if err != nil {
						return
					}
					if strings.HasPrefix(string(b), `{"t":"message.new"`) {
						if got.Add(1) == all {
							close(reached)
						}
					}
				}
			}()
		}
	}
	sockets := srv.measure(t)
	report(fmt.Sprintf("%d sockets", benchSockets), sockets)
	perSocket := (sockets.heap - signedUp.heap) / benchSockets
	t.Logf("%-34s heap %6.1f KB   RSS %6.1f KB", "a socket", perSocket/1024, (sockets.rss-signedUp.rss)/benchSockets/1024)

	cpu0, at := srv.cpu(t), time.Now()
	tick := time.NewTicker(1250 * time.Millisecond) // within the 5 sends per 5 s a person and channel
	defer tick.Stop()
	for round := range benchRounds {
		for _, p := range people[:benchSenders] {
			want(t, "send", p.do("POST", "/api/channels/"+channel+"/messages",
				map[string]string{"nonce": ids.New(), "body": fmt.Sprintf("round %d, the fan-out benchmark's message", round)}, nil),
				http.StatusCreated)
		}
		<-tick.C
	}
	select {
	case <-reached:
	case <-time.After(30 * time.Second):
		t.Fatalf("%d of %d messages reached the sockets", got.Load(), all)
	}
	busy := float64(srv.cpu(t)-cpu0) / float64(time.Since(at))
	fanOut := srv.measure(t)
	report(fmt.Sprintf("after %d messages to them", benchSenders*benchRounds), fanOut)
	t.Logf("%-34s %.1f %% of a core over %.1f s (%d frames)", "fan-out CPU", busy*100, time.Since(at).Seconds(), all)

	if held := sockets.heap - signedUp.heap; held > socketsBudget {
		t.Errorf("%d sockets hold %.1f MB of heap, over the %d MB budget", benchSockets, mib(held), socketsBudget>>20)
	}
}
