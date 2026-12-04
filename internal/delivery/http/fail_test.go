package http

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
)

// A request the client gave up on is no server error: it isn't logged as one.
func TestFailCanceled(t *testing.T) {
	var buf bytes.Buffer
	a := &API{log: slog.New(slog.NewTextHandler(&buf, nil))}
	a.fail(httptest.NewRecorder(), fmt.Errorf("list channels: %w", context.Canceled))
	if strings.Contains(buf.String(), "level=ERROR") {
		t.Errorf("canceled request logged as an error: %s", buf.String())
	}
	a.fail(httptest.NewRecorder(), errors.New("disk full"))
	if !strings.Contains(buf.String(), "level=ERROR") {
		t.Error("a real failure isn't logged")
	}
}
