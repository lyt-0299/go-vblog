package pipeline

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestClientStartsReleaseRunWithStableContract(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/release-runs" {
			t.Fatalf("method=%s path=%s", r.Method, r.URL.Path)
		}
		if r.Header.Get("X-User-ID") != "7" || r.Header.Get("X-Request-ID") != "release-request" {
			t.Fatalf("headers=%v", r.Header)
		}
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), `"external_key":"vblog-release:9"`) ||
			!strings.Contains(string(body), `"deployment":"api"`) {
			t.Fatalf("body=%s", body)
		}
		w.WriteHeader(http.StatusAccepted)
		_, _ = io.WriteString(w, `{"data":{"id":42,"external_key":"vblog-release:9",`+
			`"environment":"test","status":"queued","steps":null}}`)
	}))
	defer server.Close()
	client, err := NewClient(server.URL, time.Second)
	if err != nil {
		t.Fatal(err)
	}

	run, err := client.StartReleaseRun(context.Background(), Identity{
		UserID: 7, RequestID: "release-request",
	}, StartReleaseRunInput{
		ExternalKey: "vblog-release:9", Environment: "test", Namespace: "demo",
		Deployment: "api", Container: "app", Image: "registry/api@sha256:" + strings.Repeat("a", 64),
	})
	if err != nil {
		t.Fatal(err)
	}
	if run.ID != 42 || run.ExternalKey != "vblog-release:9" || run.Steps == nil {
		t.Fatalf("run=%#v", run)
	}
}

func TestClientGetsPipelineRunByID(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/v1/pipeline-runs/42" {
			t.Fatalf("method=%s path=%s", r.Method, r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"data":{"id":42,"environment":"test","status":"succeeded",`+
			`"steps":[{"id":5,"position":1,"kind":"kube.deployment.image","status":"succeeded"}]}}`)
	}))
	defer server.Close()
	client, _ := NewClient(server.URL, time.Second)
	run, err := client.GetPipelineRun(context.Background(), Identity{UserID: 7, RequestID: "get-run"}, 42)
	if err != nil {
		t.Fatal(err)
	}
	if run.Status != StatusSucceeded || len(run.Steps) != 1 || run.Steps[0].Position != 1 {
		t.Fatalf("run=%#v", run)
	}
}

func TestClientRejectsSemanticallyMismatchedReleaseRun(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"data":{"id":42,"external_key":"another-release",`+
			`"environment":"test","status":"queued","steps":[]}}`)
	}))
	defer server.Close()
	client, _ := NewClient(server.URL, time.Second)
	_, err := client.StartReleaseRun(context.Background(), Identity{
		UserID: 7, RequestID: "release-request",
	}, StartReleaseRunInput{
		ExternalKey: "vblog-release:9", Environment: "test", Namespace: "demo",
		Deployment: "api", Container: "app", Image: "registry/api@sha256:" + strings.Repeat("a", 64),
	})
	if !errors.Is(err, ErrBadResponse) {
		t.Fatalf("error = %v, want ErrBadResponse", err)
	}
}
