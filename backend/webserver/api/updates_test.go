package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/adelylria/animenow/backend/updater"
)

type testUpdates struct {
	staged    []string
	restarted chan struct{}
}

func (*testUpdates) Current() updater.Status {
	return updater.Status{CurrentVersion: "v1.0.0", Supported: true}
}

func (*testUpdates) Check(context.Context) (updater.Status, error) {
	return updater.Status{CurrentVersion: "v1.0.0", LatestVersion: "v2.0.0", Supported: true, Available: true}, nil
}

func (u *testUpdates) Stage(_ context.Context, version string) error {
	u.staged = append(u.staged, version)
	if version != "v2.0.0" {
		return updater.ErrChanged
	}
	return nil
}

func (u *testUpdates) Restart(ctx context.Context) error {
	if ctx.Err() == nil {
		close(u.restarted)
	}
	return errors.New("test restart failure")
}

func TestInstallRequiresSameOriginAndPreservesSelectedVersion(t *testing.T) {
	const origin = "http://127.0.0.1:8081"
	mux := http.NewServeMux()
	service := &testUpdates{restarted: make(chan struct{})}
	RegisterUpdates(mux, origin, service)

	post := func(requestOrigin, body string) int {
		req := httptest.NewRequest(http.MethodPost, origin+"/api/updates/install", strings.NewReader(body))
		req.Header.Set("Origin", requestOrigin)
		req.Header.Set(contentTypeHeader, "application/json")
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, req)
		return res.Code
	}

	if got := post("", `{"version":"v2.0.0"}`); got != http.StatusForbidden {
		t.Fatalf("missing origin status = %d", got)
	}
	if got := post("https://example.com", `{"version":"v2.0.0"}`); got != http.StatusForbidden {
		t.Fatalf("foreign origin status = %d", got)
	}
	if got := post(origin, `{"version":"v2.0.0"}{}`); got != http.StatusBadRequest {
		t.Fatalf("trailing data status = %d", got)
	}
	if got := post(origin, `{"version":"v1.5.0"}`); got != http.StatusConflict {
		t.Fatalf("stale selection status = %d", got)
	}
	if got := post(origin, `{"version":"v2.0.0"}`); got != http.StatusAccepted {
		t.Fatalf("installation status = %d", got)
	}
	if len(service.staged) != 2 || service.staged[0] != "v1.5.0" || service.staged[1] != "v2.0.0" {
		t.Fatalf("staged = %v", service.staged)
	}
	select {
	case <-service.restarted:
	case <-time.After(time.Second):
		t.Fatal("restart did not run")
	}
}
