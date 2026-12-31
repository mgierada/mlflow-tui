package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mgierada/mlflow-tui/internal/config"
	"github.com/mgierada/mlflow-tui/internal/mlflow"
)

type staticTokens struct{}

func (staticTokens) Token(context.Context) (string, error) { return "t", nil }

// fakeServer serves totalRuns runs per experiment in pages and records filters.
type fakeServer struct {
	mu        sync.Mutex
	totalRuns int
	filters   []string
	orderBys  [][]string
	// artifacts maps an artifact path to its bytes; all are listed at the root.
	artifacts  map[string][]byte
	downloaded []string
}

func (f *fakeServer) handler(t *testing.T) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/2.0/mlflow/experiments/search", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"experiments":[{"experiment_id":"1","name":"detector"},
			{"experiment_id":"2","name":"classifier"}]}`))
	})
	mux.HandleFunc("/api/2.0/mlflow/runs/search", func(w http.ResponseWriter, r *http.Request) {
		var req mlflow.SearchRunsRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		f.mu.Lock()
		f.filters = append(f.filters, req.Filter)
		f.orderBys = append(f.orderBys, req.OrderBy)
		f.mu.Unlock()

		start, _ := strconv.Atoi(req.PageToken)
		end := min(start+req.MaxResults, f.totalRuns)
		page := mlflow.RunsPage{}
		for i := start; i < end; i++ {
			run := mlflow.Run{
				Info: mlflow.RunInfo{RunID: fmt.Sprintf("%032d", i), RunName: fmt.Sprintf("run-%d", i), Status: "FINISHED"},
				Data: mlflow.RunData{Metrics: []mlflow.Metric{{Key: "mAP", Value: 0.5}}},
			}
			if i == 0 {
				_ = json.Unmarshal([]byte(`{"model_outputs":[{"model_id":"m-1"}]}`), &run.Outputs)
			}
			page.Runs = append(page.Runs, run)
		}
		if end < f.totalRuns {
			page.NextPageToken = strconv.Itoa(end)
		}
		_ = json.NewEncoder(w).Encode(page)
	})
	mux.HandleFunc("/api/2.0/mlflow/model-versions/search", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"model_versions":[{"name":"det","version":"3","run_id":"` +
			fmt.Sprintf("%032d", 0) + `"}]}`))
	})
	mux.HandleFunc("/api/2.0/mlflow/logged-models/search", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Filter string `json:"filter"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if !strings.HasPrefix(req.Filter, "source_run_id IN (") {
			t.Errorf("logged-models filter %q", req.Filter)
		}
		run0 := fmt.Sprintf("%032d", 0)
		_, _ = w.Write([]byte(`{"models":[
			{"info":{"model_id":"m-other","name":"stale_model","source_run_id":"` + run0 + `"}},
			{"info":{"model_id":"m-1","name":"multimodel_with_mods_hf_yolov8_model","source_run_id":"` + run0 + `"}}]}`))
	})
	mux.HandleFunc("/api/2.0/mlflow/artifacts/list", func(w http.ResponseWriter, _ *http.Request) {
		var resp struct {
			Files []mlflow.FileInfo `json:"files"`
		}
		for p, data := range f.artifacts {
			resp.Files = append(resp.Files, mlflow.FileInfo{Path: p, FileSize: mlflow.Int64(len(data))})
		}
		_ = json.NewEncoder(w).Encode(resp)
	})
	mux.HandleFunc("/get-artifact", func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Query().Get("path")
		f.mu.Lock()
		f.downloaded = append(f.downloaded, p)
		f.mu.Unlock()
		_, _ = w.Write(f.artifacts[p])
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request %s", r.URL)
		http.NotFound(w, r)
	})
	return mux
}

// newTestApp boots an App against a fake server and drives it to the ready state.
func newTestApp(t *testing.T, total int) (*App, *fakeServer) {
	t.Helper()
	fs := &fakeServer{totalRuns: total}
	srv := httptest.NewServer(fs.handler(t))
	t.Cleanup(srv.Close)

	cfg := config.Config{TrackingURI: srv.URL, Metrics: []string{"mAP"}, ModelPath: "a_model", PageSize: 20}
	tokens := staticTokens{}
	app := New(cfg, mlflow.NewClient(srv.URL, tokens), tokens, "0.2.1")
	app.Update(tea.WindowSizeMsg{Width: 160, Height: 30})
	run(app, app.authenticate())
	if app.phase != phaseReady {
		t.Fatalf("phase = %v, err = %v", app.phase, app.err)
	}
	return app, fs
}

// run executes a command tree synchronously, feeding messages back into the
// app. Ticks (debounce, spinner, status) are skipped.
func run(app *App, cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	msg := cmd()
	switch m := msg.(type) {
	case nil:
	case tea.BatchMsg:
		for _, c := range m {
			run(app, c)
		}
	default:
		if isTick(msg) {
			return
		}
		_, next := app.Update(msg)
		run(app, next)
	}
}

func isTick(msg tea.Msg) bool {
	switch msg.(type) {
	case filterTickMsg, clearStatusMsg:
		return true
	}
	return strings.Contains(fmt.Sprintf("%T", msg), "spinner")
}

func press(app *App, k string) {
	var msg tea.KeyPressMsg
	switch k {
	case "enter":
		msg = tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		msg = tea.KeyPressMsg{Code: tea.KeyEscape}
	default:
		r := []rune(k)[0]
		msg = tea.KeyPressMsg{Code: r, Text: k}
	}
	_, cmd := app.Update(msg)
	run(app, cmd)
}

// paste delivers text the way a terminal does with bracketed paste.
func paste(app *App, text string) {
	_, cmd := app.Update(tea.PasteMsg{Content: text})
	run(app, cmd)
}

func TestStartupLoadsTabsAndFirstPageOnly(t *testing.T) {
	app, fs := newTestApp(t, 100)
	if len(app.tabs) != 2 {
		t.Fatalf("tabs = %d", len(app.tabs))
	}
	if got := len(app.tabs[0].runs); got != 20 {
		t.Fatalf("first page should load 20 runs, got %d", got)
	}
	if app.tabs[1].started {
		t.Fatal("second tab must load lazily")
	}
	if app.tabs[0].modelName(fmt.Sprintf("%032d", 0)) != "det v3" {
		t.Fatalf("model name = %q", app.tabs[0].modelName(fmt.Sprintf("%032d", 0)))
	}
	if want := "attributes.start_time DESC"; fs.orderBys[0][0] != want {
		t.Fatalf("default order = %v", fs.orderBys[0])
	}
}

func TestScrollingNearEndLoadsNextPage(t *testing.T) {
	app, _ := newTestApp(t, 100)
	for range 12 {
		press(app, "j")
	}
	if got := len(app.tabs[0].runs); got != 40 {
		t.Fatalf("expected second page after scrolling, got %d runs", got)
	}
	press(app, "G")
	press(app, "G")
	press(app, "G")
	press(app, "G")
	if got := len(app.tabs[0].runs); got != 100 {
		t.Fatalf("expected all runs after G presses, got %d", got)
	}
	if app.tabs[0].hasMore() {
		t.Fatal("should be exhausted")
	}
}

func TestFilterResetsAndSendsFuzzyQuery(t *testing.T) {
	app, fs := newTestApp(t, 100)
	press(app, "/")
	for _, r := range "r9" {
		press(app, string(r))
	}
	press(app, "enter")
	last := fs.filters[len(fs.filters)-1]
	if last != "attributes.run_name ILIKE '%r%9%'" {
		t.Fatalf("filter = %q", last)
	}
	if app.tabs[0].filter != "r9" || app.filtering {
		t.Fatalf("filter state %q filtering=%v", app.tabs[0].filter, app.filtering)
	}
	press(app, "esc")
	if app.tabs[0].filter != "" || fs.filters[len(fs.filters)-1] != "" {
		t.Fatal("esc should clear filter and reload")
	}
}

func TestSortCyclesServerOrderBy(t *testing.T) {
	app, fs := newTestApp(t, 10)
	press(app, "s") // -> run name
	press(app, "s") // -> mAP
	press(app, "S") // flip to ascending
	got := fs.orderBys[len(fs.orderBys)-1][0]
	if got != "metrics.`mAP` ASC" {
		t.Fatalf("order_by = %q", got)
	}
}

func TestStaleResponsesAreDropped(t *testing.T) {
	app, _ := newTestApp(t, 100)
	tab := app.tabs[0]
	stale := runsMsg{tab: 0, gen: tab.gen - 1, page: mlflow.RunsPage{Runs: make([]mlflow.Run, 5)}}
	before := len(tab.runs)
	app.Update(stale)
	if len(tab.runs) != before {
		t.Fatal("stale page was applied")
	}
}

func TestEnterOpensDetailsAndEscReturns(t *testing.T) {
	app, _ := newTestApp(t, 10)
	press(app, "j")
	press(app, "enter")
	if app.currentView() != viewDetails || app.detail.Info.RunName != "run-1" {
		t.Fatalf("view=%v detail=%q", app.currentView(), app.detail.Info.RunName)
	}
	if !strings.Contains(app.render(), "runs:/"+fmt.Sprintf("%032d", 1)+"/a_model") {
		t.Fatal("details should show model uri")
	}
	press(app, "esc")
	if app.currentView() != viewRuns {
		t.Fatal("esc should go back")
	}
}

func TestClickOnRowOpensDetails(t *testing.T) {
	app, _ := newTestApp(t, 10)
	_, cmd := app.Update(tea.MouseClickMsg{X: 5, Y: runsBodyTop + 3, Button: tea.MouseLeft})
	run(app, cmd)
	if app.currentView() != viewDetails || app.detail.Info.RunName != "run-3" {
		t.Fatalf("click opened %q", app.detail.Info.RunName)
	}
}

func TestTabSwitchLazyLoads(t *testing.T) {
	app, _ := newTestApp(t, 10)
	press(app, "L")
	if app.active != 1 || !app.tabs[1].started || len(app.tabs[1].runs) != 10 {
		t.Fatalf("active=%d runs=%d", app.active, len(app.tabs[1].runs))
	}
}

func TestHelpOverlayToggles(t *testing.T) {
	app, _ := newTestApp(t, 10)
	press(app, "?")
	if !app.help || !strings.Contains(app.render(), "Keybindings") {
		t.Fatal("help should render")
	}
	press(app, "j") // swallowed by help
	if app.tabs[0].tbl.cursor != 0 {
		t.Fatal("keys must not leak through help")
	}
	press(app, "?")
	if app.help {
		t.Fatal("help should close")
	}
}

func TestLayoutColumnsShrinksToFit(t *testing.T) {
	cols := layoutColumns([]column{
		{title: "a", flex: true},
		{title: "b", width: 40, min: 10},
		{title: "c", width: 10},
	}, 50)
	total := len(cols) - 1
	for _, c := range cols {
		total += c.width
	}
	if total != 50 || cols[0].width < flexMin {
		t.Fatalf("widths %+v total %d", cols, total)
	}
}

func TestOrderByHasNoDuplicateFields(t *testing.T) {
	metrics := []string{"mAP"}
	for i := range sortOptions(metrics) {
		for _, asc := range []bool{false, true} {
			tab := &runsTab{sortIdx: i, asc: asc}
			seen := map[string]bool{}
			for _, o := range tab.orderBy(metrics) {
				field := strings.Fields(o)[0]
				if seen[field] {
					t.Fatalf("duplicate order_by field %q in %v", field, tab.orderBy(metrics))
				}
				seen[field] = true
			}
		}
	}
}

func TestFuzzyMatch(t *testing.T) {
	cases := []struct {
		q, s string
		want bool
	}{
		{"prc", "precision  0.42", true},
		{"PREC", "precision", true},
		{"lr 1", "lr  0.001", true},
		{"zz", "precision", false},
		{"cp", "precision", false}, // order matters
	}
	for _, c := range cases {
		if got := fuzzyMatch(c.q, c.s); got != c.want {
			t.Errorf("fuzzyMatch(%q, %q) = %v", c.q, c.s, got)
		}
	}
}

func TestDetailsSearchAndBackKeys(t *testing.T) {
	app, _ := newTestApp(t, 10)
	press(app, "enter")
	press(app, "/")
	for _, r := range "mAP" {
		press(app, string(r))
	}
	if !app.search.active || len(app.search.matches) == 0 {
		t.Fatalf("expected matches for mAP, got %v", app.search.matches)
	}
	press(app, "enter")
	press(app, "esc") // clears search, stays in details
	if app.search.query != "" || app.currentView() != viewDetails {
		t.Fatal("first esc should clear search only")
	}
	for _, k := range []string{"esc", "q", "-"} {
		press(app, "enter")
		press(app, k)
		if app.currentView() != viewRuns {
			t.Fatalf("%q should go back from details", k)
		}
	}
}

func TestPasteRunIDIntoFilter(t *testing.T) {
	const runID = "e9b51b614b8b41f4b23e896951cee94a"
	for _, text := range []string{runID, runID + "\n", "runs:/" + runID + "/a_model"} {
		app, fs := newTestApp(t, 10)
		press(app, "/")
		paste(app, text)
		press(app, "enter")
		want := "attributes.run_id = '" + runID + "'"
		if last := fs.filters[len(fs.filters)-1]; last != want {
			t.Fatalf("paste %q: filter = %q, want %q", text, last, want)
		}
	}
}

func TestPasteIntoDetailsSearch(t *testing.T) {
	app, _ := newTestApp(t, 10)
	press(app, "enter")
	press(app, "/")
	paste(app, "mAP")
	if app.search.query != "mAP" || len(app.search.matches) == 0 {
		t.Fatalf("query = %q, matches = %v", app.search.query, app.search.matches)
	}
}

func TestPasteIgnoredWithoutActiveInput(t *testing.T) {
	app, fs := newTestApp(t, 10)
	before := len(fs.filters)
	paste(app, "abc")
	if app.input.Value() != "" || app.tabs[0].filter != "" || len(fs.filters) != before {
		t.Fatal("paste outside an input should do nothing")
	}
}

func TestFooterShowsVersionBottomRight(t *testing.T) {
	app, _ := newTestApp(t, 1)
	for _, width := range []int{160, 80, 40, 3} {
		app.Update(tea.WindowSizeMsg{Width: width, Height: 30})
		lines := strings.Split(ansi.Strip(app.render()), "\n")
		last := lines[len(lines)-1]
		if got := ansi.StringWidth(last); got != width {
			t.Fatalf("width %d: footer is %d cells: %q", width, got, last)
		}
		if width >= 40 && !strings.HasSuffix(last, " v0.2.1") {
			t.Fatalf("width %d: footer = %q", width, last)
		}
	}
}

func TestVersionLabel(t *testing.T) {
	for in, want := range map[string]string{"0.2.1": "v0.2.1", "v0.2.1": "v0.2.1", "dev": "dev", "": ""} {
		if got := versionLabel(in); got != want {
			t.Errorf("versionLabel(%q) = %q, want %q", in, got, want)
		}
	}
}

// nameWidth returns the laid-out run name column width at the given terminal width.
func nameWidth(app *App, width int) int {
	app.Update(tea.WindowSizeMsg{Width: width, Height: 30})
	cols, _, _ := app.runTable(app.tabs[0])
	return cols[1].width
}

func titles(cols []column) string {
	var out []string
	for _, c := range cols {
		out = append(out, c.title)
	}
	return strings.Join(out, "|")
}

func TestRunNameFillsSpareWidth(t *testing.T) {
	app, _ := newTestApp(t, 10)
	narrow, wide := nameWidth(app, 160), nameWidth(app, 240)
	if wide-narrow != 80 {
		t.Fatalf("run name should take all extra width: %d at 160, %d at 240", narrow, wide)
	}
	cols, rows, _ := app.runTable(app.tabs[0])
	total := len(cols) - 1
	for _, c := range cols {
		total += c.width
	}
	if total != 240 || len(rows[0]) != len(cols) {
		t.Fatalf("table width %d, row cells %d, cols %d", total, len(rows[0]), len(cols))
	}
}

func TestNarrowTerminalHidesMetricsFromRight(t *testing.T) {
	app, _ := newTestApp(t, 10)
	app.cfg.Metrics = []string{"mAP", "precision", "recall"}
	app.tabs[0].runs[0].Info.StartTime = 1797344075624
	app.Update(tea.WindowSizeMsg{Width: 80, Height: 30})
	cols, rows, _ := app.runTable(app.tabs[0])
	got := titles(cols)
	if strings.Contains(got, "recall") || !strings.Contains(got, "precision") {
		t.Fatalf("expected recall hidden first, got %s", got)
	}
	if len(rows[0]) != len(cols) {
		t.Fatal("rows must match visible columns")
	}
	started := cols[len(cols)-2]
	if started.width != startedNarrow || len(rows[0][len(cols)-2]) != len("2006-01-02") {
		t.Fatalf("started should be date-only when narrow: %+v %q", started, rows[0][len(cols)-2])
	}
}

func TestSpaceTogglesWideRunName(t *testing.T) {
	app, _ := newTestApp(t, 10)
	tab := app.tabs[0]
	tab.runs[0].Info.RunName = strings.Repeat("long-name-", 8)
	base := nameWidth(app, 120)
	space := func() {
		_, cmd := app.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
		run(app, cmd)
	}
	space()
	if w := nameWidth(app, 120); w != 80 {
		t.Fatalf("expanded width %d, want 80 (base %d)", w, base)
	}
	press(app, "j")
	if w := nameWidth(app, 120); w != 80 {
		t.Fatalf("width should stay expanded after moving, got %d", w)
	}
	space()
	if w := nameWidth(app, 120); w != base {
		t.Fatalf("second space should collapse to %d, got %d", base, w)
	}
}

func TestDateTokenFilterSentToServer(t *testing.T) {
	app, fs := newTestApp(t, 10)
	press(app, "/")
	for _, r := range "r 7d" {
		press(app, string(r))
	}
	press(app, "enter")
	last := fs.filters[len(fs.filters)-1]
	if !strings.HasPrefix(last, "attributes.run_name ILIKE '%r%' AND attributes.start_time >= ") {
		t.Fatalf("filter = %q", last)
	}
	if line := app.filterLine(); !strings.Contains(line, "started since") {
		t.Fatalf("filter line should show date range: %q", line)
	}
}

func TestModelURIUsesLoggedModelName(t *testing.T) {
	app, _ := newTestApp(t, 10)
	r0, r1 := app.tabs[0].runs[0], app.tabs[0].runs[1]
	if uri, _ := app.modelURI(r0); uri != "runs:/"+r0.Info.RunID+"/multimodel_with_mods_hf_yolov8_model" {
		t.Fatalf("uri = %q (should prefer model listed in run outputs)", uri)
	}
	if uri, _ := app.modelURI(r1); uri != "runs:/"+r1.Info.RunID+"/a_model" {
		t.Fatalf("fallback uri = %q", uri)
	}
}

func TestCopyWhileModelURIPendingDoesNotCopyFallback(t *testing.T) {
	app, _ := newTestApp(t, 10)
	tab := app.tabs[0]
	delete(tab.modelNames, tab.runs[0].Info.RunID)
	if _, ok := app.modelURI(tab.runs[0]); ok {
		t.Fatal("expected pending")
	}
	if app.modelURIText(tab.runs[0]) != "…" {
		t.Fatal("pending uri should render as placeholder")
	}
	app.copyModelURI(tab.runs[0])
	if !strings.Contains(app.status, "still loading") {
		t.Fatalf("status = %q", app.status)
	}
}

func TestMetricTitle(t *testing.T) {
	cases := map[string]string{
		"metrics/mAP50-95B":  "mAP50-95",
		"metrics/mAP50B":     "mAP50",
		"metrics/precisionB": "precision",
		"mAP":                "mAP",
		"val/box_loss":       "val/box_loss",
	}
	for in, want := range cases {
		if got := metricTitle(in); got != want {
			t.Errorf("metricTitle(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSortByUltralyticsMetricUsesFullKey(t *testing.T) {
	app, fs := newTestApp(t, 10)
	app.cfg.Metrics = []string{"metrics/mAP50-95B"}
	press(app, "s") // run name
	press(app, "s") // mAP50-95
	if got := fs.orderBys[len(fs.orderBys)-1][0]; got != "metrics.`metrics/mAP50-95B` DESC" {
		t.Fatalf("order_by = %q", got)
	}
	cols, _, _ := app.runTable(app.tabs[0])
	if !strings.Contains(titles(cols), "mAP50-95 ↓") {
		t.Fatalf("header should show short sorted title: %s", titles(cols))
	}
}
