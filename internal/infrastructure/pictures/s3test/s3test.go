// Package s3test is a fake S3 bucket, for tests.
package s3test

import (
	"bufio"
	"bytes"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Bucket is a bucket "pics" for the key "id": PUT, GET, HEAD and DELETE of an object, signed requests only.
type Bucket struct {
	URL  string
	mu   sync.Mutex
	objs map[string][]byte
	down bool
}

func New(t *testing.T) *Bucket {
	b := &Bucket{objs: map[string][]byte{}}
	srv := httptest.NewServer(b)
	t.Cleanup(srv.Close)
	b.URL = srv.URL
	return b
}

// Down has every call refused from now on, or no longer.
func (b *Bucket) Down(down bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.down = down
}

// Keys are the objects' keys, sorted.
func (b *Bucket) Keys() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Sorted(maps.Keys(b.objs))
}

func (b *Bucket) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	refuse := func(status int, code string) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, "<Error><Code>"+code+"</Code></Error>")
	}
	body, _ := io.ReadAll(r.Body)
	b.mu.Lock()
	defer b.mu.Unlock()
	key, ours := strings.CutPrefix(r.URL.Path, "/pics/")
	data, ok := b.objs[key]
	switch {
	case b.down || !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 Credential=id/"):
		refuse(http.StatusForbidden, "AccessDenied")
	case !ours:
		refuse(http.StatusNotFound, "NoSuchBucket")
	case r.Method == http.MethodPut:
		if strings.HasPrefix(r.Header.Get("X-Amz-Content-Sha256"), "STREAMING") {
			body = unchunked(body)
		}
		b.objs[key] = body
		w.Header().Set("ETag", `"x"`)
	case r.Method == http.MethodDelete:
		delete(b.objs, key)
		w.WriteHeader(http.StatusNoContent)
	case !ok:
		refuse(http.StatusNotFound, "NoSuchKey")
	default:
		w.Header().Set("ETag", `"x"`)
		http.ServeContent(w, r, "", time.Unix(1e9, 0), bytes.NewReader(data))
	}
}

// unchunked is the body of a streaming signature: chunks of size;chunk-signature=…\r\n<size bytes>\r\n, the last empty.
func unchunked(body []byte) (out []byte) {
	in := bufio.NewReader(bytes.NewReader(body))
	for {
		line, err := in.ReadString('\n')
		size, _ := strconv.ParseInt(strings.SplitN(line, ";", 2)[0], 16, 64)
		if err != nil || size == 0 {
			return out
		}
		chunk, _ := io.ReadAll(io.LimitReader(in, size))
		out = append(out, chunk...)
		_, _ = in.Discard(2)
	}
}
