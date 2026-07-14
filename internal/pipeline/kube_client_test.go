package pipeline

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestKubeClientListEncodesPaginationAndNormalizesSlices(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/v1/kube/namespaces/test/deployments" {
			t.Fatalf("method=%s path=%s", r.Method, r.URL.Path)
		}
		query := r.URL.Query()
		if query.Get("label_selector") != "app=api" || query.Get("limit") != "20" || query.Get("continue") != " opaque+token " {
			t.Fatalf("query=%s", r.URL.RawQuery)
		}
		if r.Header.Get("X-User-ID") != "7" || r.Header.Get("X-Request-ID") != "request-kube-list" {
			t.Fatalf("user=%q request=%q", r.Header.Get("X-User-ID"), r.Header.Get("X-Request-ID"))
		}
		_, _ = io.WriteString(w, `{"data":{"items":[{"namespace":"test","name":"api","containers":null}],"continue":"next","resource_version":"12"}}`)
	}))
	defer server.Close()
	client, err := NewClient(server.URL, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	page, err := client.ListDeployments(context.Background(), Identity{UserID: 7, RequestID: "request-kube-list"}, ListDeploymentsQuery{
		Namespace: "test", LabelSelector: "app=api", Limit: 20, Continue: " opaque+token ",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0].Containers == nil || page.Continue != "next" {
		t.Fatalf("page=%#v", page)
	}
}

func TestKubeClientUpdateSendsOnlyTypedBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/api/v1/kube/namespaces/test/deployments/api/image" {
			t.Fatalf("method=%s path=%s", r.Method, r.URL.Path)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if len(body) != 2 || body["container"] != "api" || body["image"] != "example/api:v2" {
			t.Fatalf("body=%#v", body)
		}
		_, _ = io.WriteString(w, `{"data":{"namespace":"test","name":"api","container":"api","previous_image":"example/api:v1","image":"example/api:v2","changed":true,"generation":4,"resource_version":"13"}}`)
	}))
	defer server.Close()
	client, _ := NewClient(server.URL, time.Second)
	result, err := client.UpdateDeploymentImage(context.Background(), Identity{UserID: 7, RequestID: "request-kube-update"}, UpdateDeploymentImageInput{
		Namespace: "test", Name: "api", Container: "api", Image: "example/api:v2",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Changed || result.PreviousImage != "example/api:v1" || result.ResourceVersion != "13" {
		t.Fatalf("result=%#v", result)
	}
}

func TestKubeClientRejectsUnsafePathBeforeNetwork(t *testing.T) {
	client, _ := NewClient("http://127.0.0.1:1", time.Second)
	_, err := client.ListDeployments(context.Background(), Identity{UserID: 7, RequestID: "request-kube-path"}, ListDeploymentsQuery{
		Namespace: "test/../../secrets", Limit: 20,
	})
	if err == nil {
		t.Fatal("expected invalid namespace")
	}
}
