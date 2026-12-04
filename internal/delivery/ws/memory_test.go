package ws

import (
	"bufio"
	"net"
	"net/http"
	"runtime"
	"strings"
	"testing"
)

// heapPerSocket is the server's heap budget per idle socket: docs/design.md's 30 MB for 1 000.
const heapPerSocket = 30 << 10

// idleSockets opens n sockets that say nothing, by hand so the client side weighs next to nothing, and returns the
// heap and stack they take in this process, which is the server's.
func idleSockets(tb testing.TB, n int) (heap, stack uint64) {
	tb.Helper()
	h, srv := testHub(tb, Options{})
	addr := strings.TrimPrefix(srv.URL, "http://")
	before := memStats()
	conns := make([]net.Conn, 0, n)
	defer func() {
		for _, c := range conns {
			_ = c.Close()
		}
	}()
	for i := range n {
		c, err := net.Dial("tcp", addr)
		if err != nil {
			tb.Fatal(err)
		}
		conns = append(conns, c)
		req := "GET /?user=u" + string(rune('a'+i%26)) + itoa(i) + " HTTP/1.1\r\nHost: " + addr + "\r\nUpgrade: websocket\r\n" +
			"Connection: Upgrade\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nSec-WebSocket-Version: 13\r\n\r\n"
		if _, err := c.Write([]byte(req)); err != nil {
			tb.Fatal(err)
		}
		res, err := http.ReadResponse(bufio.NewReaderSize(c, 512), nil)
		if err != nil {
			tb.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != http.StatusSwitchingProtocols {
			tb.Fatalf("upgrade %d: %v", i, res.Status)
		}
	}
	eventually(tb, "every socket open", func() bool { return h.Count() == n })
	after := memStats()
	return after.HeapAlloc - before.HeapAlloc, after.StackInuse - before.StackInuse
}

func memStats() runtime.MemStats {
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m
}

func itoa(i int) string {
	b := []byte{}
	for {
		b = append([]byte{byte('0' + i%10)}, b...)
		if i /= 10; i == 0 {
			return string(b)
		}
	}
}

// Idle sockets stay within the heap budget per socket: 200 in every test run, the design's 1 000 in
// BenchmarkIdleSockets.
func TestIdleSocketsHeap(t *testing.T) {
	const n = 200
	heap, stack := idleSockets(t, n)
	t.Logf("%d idle sockets: heap %.1f MB (%.1f KB each), goroutine stacks %.1f MB", n, mb(heap), float64(heap)/n/1024, mb(stack))
	if heap > n*heapPerSocket {
		t.Errorf("heap %.1f MB for %d sockets, over %d KB each", mb(heap), n, heapPerSocket>>10)
	}
}

func mb(b uint64) float64 { return float64(b) / (1 << 20) }

// The design's budget: 1 000 idle sockets under 30 MB of heap. go test -run - -bench IdleSockets ./internal/delivery/ws
func BenchmarkIdleSockets(b *testing.B) {
	const n = 1000
	for b.Loop() {
		heap, stack := idleSockets(b, n)
		b.ReportMetric(mb(heap), "MB-heap")
		b.ReportMetric(float64(heap)/n/1024, "KB-heap/socket")
		b.ReportMetric(mb(stack), "MB-stacks")
		if heap > n*heapPerSocket {
			b.Fatalf("heap %.1f MB for %d sockets", mb(heap), n)
		}
	}
}
