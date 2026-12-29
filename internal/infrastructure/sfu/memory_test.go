package sfu

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/infrastructure/sfu/sfutest"
)

// op is a line between the benchmark and the SFU it runs in a process of its own, so that the server's heap, memory
// and CPU are its own, not its clients'.
type op struct {
	Op, Peer, SDP string
	// Screen is the screen to open, Of the one it watches.
	Screen, Of string
	Muted      bool
	Heap       uint64
	Goroutines int
}

// TestSFUProcess is the SFU of BenchmarkVoiceRoom, in the process the benchmark starts: it takes ops on stdin and
// answers on stdout.
func TestSFUProcess(t *testing.T) {
	if os.Getenv("KIPITCHAT_SFU_PROCESS") == "" {
		t.Skip("run by BenchmarkVoiceRoom")
	}
	s, err := New(Config{PublicIP: "127.0.0.1", NoMedia: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	out := json.NewEncoder(os.Stdout)
	write := func(o op) { mu.Lock(); _ = out.Encode(o); mu.Unlock() }
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 1<<20), 1<<20)
	for in.Scan() {
		var o op
		if err := json.Unmarshal(in.Bytes(), &o); err != nil {
			t.Fatal(err)
		}
		switch o.Op {
		case "join":
			peer := o.Peer
			err = s.Join("room", peer, peer, domain.PeerEvents{
				Offer: func(sdp string) { write(op{Op: "offer", Peer: peer, SDP: sdp}) }, Talking: func(bool) {}, Ended: func(error) {}})
		case "answer":
			err = s.Answer(o.Peer, o.SDP)
		case "mute":
			err = s.Mute(o.Peer, o.Muted, false)
		case "screen":
			id := o.Screen
			ev := domain.ScreenEvents{Offer: func(sdp string) { write(op{Op: "offer", Screen: id, SDP: sdp}) }, Ended: func(error) {}}
			if o.Of == "" {
				err = s.Share(id, ev)
			} else {
				err = s.Watch(id, o.Of, ev)
			}
		case "answer screen":
			err = s.AnswerScreen(o.Screen, o.SDP)
		case "stats":
			runtime.GC()
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			write(op{Op: "stats", Heap: m.HeapAlloc, Goroutines: runtime.NumGoroutine()})
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

// BenchmarkVoiceRoom has 25 people in a voice channel, each sending 50 packets a second, of whom talking aren't
// muted: the SFU forwards their audio to the 24 others. It reports the SFU process's heap, RSS and CPU, per person.
func BenchmarkVoiceRoom(b *testing.B) {
	for _, talking := range []int{0, 1, 3, 25} {
		b.Run(fmt.Sprintf("25 people, %d talking", talking), func(b *testing.B) { voiceRoom(b, 25, talking, false) })
	}
	b.Run("25 people, 3 talking, 24 watching a screen", func(b *testing.B) { voiceRoom(b, 25, 3, true) })
}

func voiceRoom(b *testing.B, people, talking int, screen bool) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestSFUProcess$")
	cmd.Env = append(os.Environ(), "KIPITCHAT_SFU_PROCESS=1")
	stdin, _ := cmd.StdinPipe()
	stdout, _ := cmd.StdoutPipe()
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		b.Fatal(err)
	}
	defer func() { _ = stdin.Close(); _ = cmd.Wait() }()
	var mu sync.Mutex
	enc := json.NewEncoder(stdin)
	send := func(o op) { mu.Lock(); _ = enc.Encode(o); mu.Unlock() }

	clients := map[string]*sfutest.Client{}
	offers := map[string]chan string{}
	screens := map[string]*sfutest.Screen{}
	stats := make(chan op)
	for i := range people {
		peer := fmt.Sprintf("p%02d", i)
		c, err := sfutest.New()
		if err != nil {
			b.Fatal(err)
		}
		defer c.Close()
		clients[peer], offers[peer] = c, make(chan string, 64)
		go func() {
			for sdp := range offers[peer] {
				if a, err := c.Answer(sdp); err == nil {
					send(op{Op: "answer", Peer: peer, SDP: a})
				}
			}
		}()
	}
	go func() {
		sc := bufio.NewScanner(stdout)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			var o op
			_ = json.Unmarshal(sc.Bytes(), &o)
			switch {
			case o.Screen != "":
				mu.Lock()
				sc := screens[o.Screen]
				mu.Unlock()
				if a, err := sc.Answer(o.SDP); err == nil {
					send(op{Op: "answer screen", Screen: o.Screen, SDP: a})
				}
			case o.Op == "offer":
				offers[o.Peer] <- o.SDP
			default:
				stats <- o
			}
		}
	}()
	send(op{Op: "stats"})
	before := <-stats
	for i := range people { // p00 to p(talking-1) talk
		peer := fmt.Sprintf("p%02d", i)
		send(op{Op: "join", Peer: peer})
		send(op{Op: "mute", Peer: peer, Muted: i >= talking})
		clients[peer].Talk(true)
	}
	// Everyone hears the talkers (or, none talking, is connected and sending).
	deadline := time.Now().Add(60 * time.Second)
	for peer, c := range clients {
		for {
			heard := 0
			for from := range clients {
				if from != peer && c.HeardFrom(from) > 0 {
					heard++
				}
			}
			want := talking
			if peer < fmt.Sprintf("p%02d", talking) {
				want = talking - 1
			}
			if heard >= want && c.PC.ConnectionState().String() == "connected" {
				break
			}
			if time.Now().After(deadline) {
				b.Fatalf("%s heard %d of %d talking", peer, heard, want)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	if screen { // 2.5 Mbit/s, the most a screen sends by default
		open := func(id, of string) *sfutest.Screen {
			sc, err := sfutest.NewScreen(of == "")
			if err != nil {
				b.Fatal(err)
			}
			mu.Lock()
			screens[id] = sc
			mu.Unlock()
			send(op{Op: "screen", Screen: id, Of: of})
			return sc
		}
		shared := open("screen", "")
		defer shared.Close()
		shared.Play(2500)
		for i := range people - 1 {
			w := open(fmt.Sprintf("w%02d", i), "screen")
			defer w.Close()
			for n := 0; n < 50; n, _ = w.Seen() {
				if time.Now().After(deadline) {
					b.Fatalf("watcher %d got %d packets", i, n)
				}
				time.Sleep(20 * time.Millisecond)
			}
		}
	}
	cpu0, at := cpuTime(b, cmd.Process.Pid), time.Now()
	time.Sleep(5 * time.Second) // CPU over a window: the measure is the point
	cpu := float64(cpuTime(b, cmd.Process.Pid)-cpu0) / float64(time.Since(at))
	send(op{Op: "stats"})
	after := <-stats
	heap := float64(after.Heap-before.Heap) / float64(people)
	b.ReportMetric(heap/1024, "heap-KB/person")
	b.ReportMetric(float64(after.Heap)/(1<<20), "heap-MB")
	b.ReportMetric(rss(b, cmd.Process.Pid)/(1<<20), "rss-MB")
	b.ReportMetric(cpu*100, "cpu-%")
	b.ReportMetric(cpu*100/float64(people), "cpu-%/person")
	b.ReportMetric(float64(after.Goroutines-before.Goroutines)/float64(people), "goroutines/person")
}

// cpuTime is the user and system CPU time pid used.
func cpuTime(b *testing.B, pid int) time.Duration {
	d, err := sfutest.CPUTime(pid)
	if err != nil {
		b.Skip("no /proc: ", err)
	}
	return d
}

// rss is pid's resident memory, in bytes.
func rss(b *testing.B, pid int) float64 {
	v, err := sfutest.RSS(pid)
	if err != nil {
		b.Skip("no /proc: ", err)
	}
	return v
}
