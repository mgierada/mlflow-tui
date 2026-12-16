// Package mlflow is a minimal read-only client for the MLflow REST API.
package mlflow

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// MaxArtifactPreview caps how many bytes of an artifact are downloaded for preview.
const MaxArtifactPreview = 256 * 1024

// TokenSource yields a bearer token for each request.
type TokenSource interface {
	Token(ctx context.Context) (string, error)
}

// Client talks to an MLflow tracking server.
type Client struct {
	baseURL string
	tokens  TokenSource
	http    *http.Client
}

// NewClient builds a client for the given tracking URI.
func NewClient(baseURL string, tokens TokenSource) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		tokens:  tokens,
		http:    &http.Client{Timeout: 30 * time.Second},
	}
}

// SearchExperiments returns all active experiments, most recently updated first.
func (c *Client) SearchExperiments(ctx context.Context) ([]Experiment, error) {
	var all []Experiment
	token := ""
	for {
		req := map[string]any{
			"max_results": 500,
			"view_type":   "ACTIVE_ONLY",
			"order_by":    []string{"last_update_time DESC"},
		}
		if token != "" {
			req["page_token"] = token
		}
		var resp struct {
			Experiments   []Experiment `json:"experiments"`
			NextPageToken string       `json:"next_page_token"`
		}
		if err := c.do(ctx, http.MethodPost, "/api/2.0/mlflow/experiments/search", nil, req, &resp); err != nil {
			return nil, err
		}
		all = append(all, resp.Experiments...)
		if resp.NextPageToken == "" {
			return all, nil
		}
		token = resp.NextPageToken
	}
}

// SearchRunsRequest is one page query for runs.
type SearchRunsRequest struct {
	ExperimentIDs []string `json:"experiment_ids"`
	Filter        string   `json:"filter,omitempty"`
	MaxResults    int      `json:"max_results"`
	OrderBy       []string `json:"order_by,omitempty"`
	PageToken     string   `json:"page_token,omitempty"`
	RunViewType   string   `json:"run_view_type"`
}

// RunsPage is one page of runs plus the token for the next one ("" when done).
type RunsPage struct {
	Runs          []Run  `json:"runs"`
	NextPageToken string `json:"next_page_token"`
}

// SearchRuns fetches one page of runs.
func (c *Client) SearchRuns(ctx context.Context, req SearchRunsRequest) (RunsPage, error) {
	if req.RunViewType == "" {
		req.RunViewType = "ACTIVE_ONLY"
	}
	var page RunsPage
	err := c.do(ctx, http.MethodPost, "/api/2.0/mlflow/runs/search", nil, req, &page)
	return page, err
}

// GetRun fetches a single run with all its data.
func (c *Client) GetRun(ctx context.Context, runID string) (Run, error) {
	var resp struct {
		Run Run `json:"run"`
	}
	q := url.Values{"run_id": {runID}}
	err := c.do(ctx, http.MethodGet, "/api/2.0/mlflow/runs/get", q, nil, &resp)
	return resp.Run, err
}

// ModelVersionsForRuns returns registered model versions produced by the given runs.
func (c *Client) ModelVersionsForRuns(ctx context.Context, runIDs []string) ([]ModelVersion, error) {
	if len(runIDs) == 0 {
		return nil, nil
	}
	quoted := make([]string, len(runIDs))
	for i, id := range runIDs {
		quoted[i] = "'" + escapeQuotes(id) + "'"
	}
	q := url.Values{
		"filter":      {fmt.Sprintf("run_id IN (%s)", strings.Join(quoted, ","))},
		"max_results": {"1000"},
	}
	var resp struct {
		ModelVersions []ModelVersion `json:"model_versions"`
	}
	err := c.do(ctx, http.MethodGet, "/api/2.0/mlflow/model-versions/search", q, nil, &resp)
	return resp.ModelVersions, err
}

// LoggedModelsForRuns returns MLflow 3 logged models whose source run is one of
// runIDs, within the given experiments. Servers without the endpoint (MLflow 2)
// return an error, which callers may treat as "none".
func (c *Client) LoggedModelsForRuns(ctx context.Context, experimentIDs, runIDs []string) ([]LoggedModel, error) {
	if len(runIDs) == 0 {
		return nil, nil
	}
	quoted := make([]string, len(runIDs))
	for i, id := range runIDs {
		quoted[i] = "'" + escapeQuotes(id) + "'"
	}
	req := map[string]any{
		"experiment_ids": experimentIDs,
		"filter":         fmt.Sprintf("source_run_id IN (%s)", strings.Join(quoted, ", ")),
		"max_results":    100,
	}
	var all []LoggedModel
	for {
		var resp struct {
			Models        []LoggedModel `json:"models"`
			NextPageToken string        `json:"next_page_token"`
		}
		if err := c.do(ctx, http.MethodPost, "/api/2.0/mlflow/logged-models/search", nil, req, &resp); err != nil {
			return nil, err
		}
		all = append(all, resp.Models...)
		if resp.NextPageToken == "" {
			return all, nil
		}
		req["page_token"] = resp.NextPageToken
	}
}

// ListArtifacts lists artifacts of a run under path ("" for root).
func (c *Client) ListArtifacts(ctx context.Context, runID, path string) ([]FileInfo, error) {
	q := url.Values{"run_id": {runID}}
	if path != "" {
		q.Set("path", path)
	}
	var resp struct {
		Files []FileInfo `json:"files"`
	}
	err := c.do(ctx, http.MethodGet, "/api/2.0/mlflow/artifacts/list", q, nil, &resp)
	return resp.Files, err
}

// GetArtifact downloads up to MaxArtifactPreview bytes of an artifact. truncated
// reports whether the artifact was larger than that.
func (c *Client) GetArtifact(ctx context.Context, runID, path string) (data []byte, truncated bool, err error) {
	q := url.Values{"run_id": {runID}, "path": {path}}
	resp, err := c.send(ctx, http.MethodGet, "/get-artifact", q, nil)
	if err != nil {
		return nil, false, err
	}
	defer resp.Body.Close()
	data, err = io.ReadAll(io.LimitReader(resp.Body, MaxArtifactPreview+1))
	if err != nil {
		return nil, false, err
	}
	if len(data) > MaxArtifactPreview {
		return data[:MaxArtifactPreview], true, nil
	}
	return data, false, nil
}

func (c *Client) do(ctx context.Context, method, path string, q url.Values, body, out any) error {
	resp, err := c.send(ctx, method, path, q, body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("%s: decode: %w", path, err)
	}
	return nil
}

// send performs an authenticated request and returns the response when it is 2xx.
func (c *Client) send(ctx context.Context, method, path string, q url.Values, body any) (*http.Response, error) {
	token, err := c.tokens.Token(ctx)
	if err != nil {
		return nil, fmt.Errorf("auth: %w", err)
	}

	var reader io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(buf)
	}

	u := c.baseURL + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode/100 != 2 {
		defer resp.Body.Close()
		return nil, apiError(path, resp)
	}
	return resp, nil
}

func apiError(path string, resp *http.Response) error {
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	var e struct {
		ErrorCode string `json:"error_code"`
		Message   string `json:"message"`
	}
	if json.Unmarshal(raw, &e) == nil && e.Message != "" {
		return fmt.Errorf("%s: %s %s: %s", path, resp.Status, e.ErrorCode, e.Message)
	}
	return fmt.Errorf("%s: %s: %s", path, resp.Status, strings.TrimSpace(string(raw)))
}

func escapeQuotes(s string) string {
	return strings.ReplaceAll(s, "'", "\\'")
}
