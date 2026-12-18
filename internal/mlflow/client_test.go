package mlflow

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type staticToken string

func (s staticToken) Token(context.Context) (string, error) { return string(s), nil }

func TestRunFilter(t *testing.T) {
	id := "0123456789abcdef0123456789ABCDEF"
	cases := map[string]string{
		"":                         "",
		"  ":                       "",
		"mdl":                      "attributes.run_name ILIKE '%m%d%l%'",
		"a b":                      "attributes.run_name ILIKE '%a%b%'",
		"o'k":                      `attributes.run_name ILIKE '%o%\'%k%'`,
		id:                         "attributes.run_id = '" + strings.ToLower(id) + "'",
		"runs:/" + id + "/a_model": "attributes.run_id = '" + strings.ToLower(id) + "'",
	}
	for in, want := range cases {
		if got := RunFilter(in, time.Now()); got != want {
			t.Errorf("RunFilter(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSearchRunsSendsRequestAndDecodes(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/2.0/mlflow/runs/search" {
			t.Fatalf("path %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("auth header %q", r.Header.Get("Authorization"))
		}
		var req SearchRunsRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.MaxResults != 50 || req.PageToken != "p1" || req.RunViewType != "ACTIVE_ONLY" {
			t.Errorf("unexpected request %+v", req)
		}
		// start_time as number, end_time as string: both must decode.
		_, _ = w.Write([]byte(`{"runs":[{"info":{"run_id":"r1","run_name":"n","start_time":1700000000000,
			"end_time":"1700000001000"},"data":{"metrics":[{"key":"mAP","value":0.5}]}}],
			"next_page_token":"p2"}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL+"/", staticToken("tok"))
	page, err := c.SearchRuns(context.Background(), SearchRunsRequest{
		ExperimentIDs: []string{"1"}, MaxResults: 50, PageToken: "p1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if page.NextPageToken != "p2" || len(page.Runs) != 1 {
		t.Fatalf("page %+v", page)
	}
	r := page.Runs[0]
	if r.Info.StartTime != 1700000000000 || r.Info.EndTime != 1700000001000 {
		t.Errorf("times %+v", r.Info)
	}
	if v, ok := r.Metric("mAP"); !ok || v != 0.5 {
		t.Errorf("metric %v %v", v, ok)
	}
}

func TestAPIErrorIncludesMessage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error_code":"INVALID_PARAMETER_VALUE","message":"bad filter"}`))
	}))
	defer srv.Close()

	_, err := NewClient(srv.URL, staticToken("t")).GetRun(context.Background(), "x")
	if err == nil || !strings.Contains(err.Error(), "bad filter") {
		t.Fatalf("err = %v", err)
	}
}

func TestGetArtifactTruncates(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/get-artifact" || r.URL.Query().Get("path") != "big.txt" {
			t.Errorf("unexpected %s", r.URL)
		}
		_, _ = w.Write([]byte(strings.Repeat("x", MaxArtifactPreview+10)))
	}))
	defer srv.Close()

	data, truncated, err := NewClient(srv.URL, staticToken("t")).
		GetArtifact(context.Background(), "r", "big.txt", MaxArtifactPreview)
	if err != nil || !truncated || len(data) != MaxArtifactPreview {
		t.Fatalf("len=%d truncated=%v err=%v", len(data), truncated, err)
	}
}

func TestModelPathFromLogModelHistory(t *testing.T) {
	run := Run{Info: RunInfo{RunID: "abc"}, Data: RunData{Tags: []KV{{
		Key:   LogModelHistoryTag,
		Value: `[{"artifact_path":"old"},{"artifact_path":"multimodel_with_mods_hf_yolov8_model"}]`,
	}}}}
	if got := run.RunModelURI("a_model"); got != "runs:/abc/multimodel_with_mods_hf_yolov8_model" {
		t.Fatalf("uri = %q", got)
	}
	if got := (Run{Info: RunInfo{RunID: "abc"}}).RunModelURI("a_model"); got != "runs:/abc/a_model" {
		t.Fatalf("fallback uri = %q", got)
	}
}
