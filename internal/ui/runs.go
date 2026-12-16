package ui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/mgierada/mlflow-tui/internal/mlflow"
)

// loadAheadRows triggers fetching the next page when the cursor is this close
// to the end of the loaded rows.
const loadAheadRows = 10

const startTimeField = "attributes.start_time"

// sortOption is a server-side order_by target.
type sortOption struct {
	label   string
	orderBy string
}

// runsTab holds the state of one experiment tab.
type runsTab struct {
	exp mlflow.Experiment

	runs     []mlflow.Run
	versions map[string][]mlflow.ModelVersion // run id -> registered versions
	// modelNames maps run id -> logged model name. A present key means the
	// lookup finished; "" means no logged model was found.
	modelNames map[string]string
	nextToken  string
	started    bool
	loading    bool
	err        error
	// gen invalidates in-flight page requests after a filter/sort/refresh reset.
	gen int

	filter  string
	sortIdx int
	asc     bool
	// expanded widens the run name column to fit names on screen; toggled by space.
	expanded bool

	tbl table
}

func newRunsTab(exp mlflow.Experiment) *runsTab {
	return &runsTab{exp: exp, versions: map[string][]mlflow.ModelVersion{}, modelNames: map[string]string{}}
}

// sortOptions lists sortable columns; index 0 (start time) is the default.
func sortOptions(metrics []string) []sortOption {
	opts := []sortOption{
		{"Started", startTimeField},
		{"Run name", "attributes.run_name"},
	}
	for _, m := range metrics {
		opts = append(opts, sortOption{m, fmt.Sprintf("metrics.`%s`", m)})
	}
	return opts
}

func (t *runsTab) orderBy(metrics []string) []string {
	opt := sortOptions(metrics)[t.sortIdx]
	dir := " DESC"
	if t.asc {
		dir = " ASC"
	}
	order := []string{opt.orderBy + dir}
	// Tiebreak by recency, unless start time is already the sort key:
	// MLflow rejects duplicate order_by fields.
	if opt.orderBy != startTimeField {
		order = append(order, startTimeField+" DESC")
	}
	return order
}

// reset drops loaded rows and bumps gen so stale responses are ignored.
func (t *runsTab) reset() {
	t.runs = nil
	t.nextToken = ""
	t.err = nil
	t.loading = false
	t.started = false
	t.gen++
	t.tbl.cursor, t.tbl.offset = 0, 0
}

func (t *runsTab) selected() (mlflow.Run, bool) {
	if t.tbl.cursor < 0 || t.tbl.cursor >= len(t.runs) {
		return mlflow.Run{}, false
	}
	return t.runs[t.tbl.cursor], true
}

func (t *runsTab) hasMore() bool { return t.nextToken != "" }

// needsPage reports whether the next page should be requested now.
func (t *runsTab) needsPage() bool {
	if t.loading || t.err != nil {
		return false
	}
	if !t.started {
		return true
	}
	return t.hasMore() && t.tbl.cursor >= len(t.runs)-loadAheadRows
}

// modelName joins registered model names produced by a run.
func (t *runsTab) modelName(runID string) string {
	vs := t.versions[runID]
	if len(vs) == 0 {
		return "—"
	}
	names := make([]string, len(vs))
	for i, v := range vs {
		names[i] = fmt.Sprintf("%s v%s", v.Name, v.Version)
	}
	return strings.Join(names, ", ")
}

// runsMsg delivers one page of runs for a tab.
type runsMsg struct {
	tab, gen int
	page     mlflow.RunsPage
	err      error
}

// modelInfoMsg delivers registered versions and logged models for a page of runs.
type modelInfoMsg struct {
	tab      int
	runs     []mlflow.Run
	versions []mlflow.ModelVersion
	logged   []mlflow.LoggedModel
}

func (a *App) fetchPage(idx int) tea.Cmd {
	t := a.tabs[idx]
	t.started, t.loading = true, true
	req := mlflow.SearchRunsRequest{
		ExperimentIDs: []string{t.exp.ExperimentID},
		Filter:        mlflow.RunFilter(t.filter),
		MaxResults:    a.cfg.PageSize,
		OrderBy:       t.orderBy(a.cfg.Metrics),
		PageToken:     t.nextToken,
	}
	gen := t.gen
	client := a.client
	return func() tea.Msg {
		ctx, cancel := requestCtx()
		defer cancel()
		page, err := client.SearchRuns(ctx, req)
		return runsMsg{tab: idx, gen: gen, page: page, err: err}
	}
}

// fetchModelInfo looks up registered versions and logged models for a page
// of runs. Both are best effort: failures leave the fallback URI in place.
func (a *App) fetchModelInfo(idx int, runs []mlflow.Run) tea.Cmd {
	ids := make([]string, len(runs))
	for i, r := range runs {
		ids[i] = r.Info.RunID
	}
	expIDs := []string{a.tabs[idx].exp.ExperimentID}
	client := a.client
	return func() tea.Msg {
		ctx, cancel := requestCtx()
		defer cancel()
		vs, _ := client.ModelVersionsForRuns(ctx, ids)
		logged, _ := client.LoggedModelsForRuns(ctx, expIDs, ids)
		return modelInfoMsg{tab: idx, runs: runs, versions: vs, logged: logged}
	}
}

// handleRunsMsg applies a page if it is still current.
func (a *App) handleRunsMsg(msg runsMsg) tea.Cmd {
	if msg.tab >= len(a.tabs) {
		return nil
	}
	t := a.tabs[msg.tab]
	if msg.gen != t.gen {
		return nil
	}
	t.loading = false
	if msg.err != nil {
		t.err = msg.err
		return nil
	}
	t.runs = append(t.runs, msg.page.Runs...)
	t.nextToken = msg.page.NextPageToken
	t.tbl.clamp(len(t.runs))

	cmds := []tea.Cmd{}
	if len(msg.page.Runs) > 0 {
		cmds = append(cmds, a.fetchModelInfo(msg.tab, msg.page.Runs))
	}
	if msg.tab == a.active && t.needsPage() {
		cmds = append(cmds, a.fetchPage(msg.tab))
	}
	return tea.Batch(cmds...)
}

func (a *App) handleModelInfo(msg modelInfoMsg) {
	if msg.tab >= len(a.tabs) {
		return
	}
	t := a.tabs[msg.tab]
	for _, v := range msg.versions {
		t.versions[v.RunID] = append(t.versions[v.RunID], v)
	}
	for _, r := range msg.runs {
		t.modelNames[r.Info.RunID] = loggedModelName(r, msg.logged)
	}
}

// loggedModelName picks the run's logged model: one listed in the run's
// outputs if any, else any model sourced from the run, else "".
func loggedModelName(r mlflow.Run, models []mlflow.LoggedModel) string {
	name := ""
	for _, m := range models {
		if m.Info.SourceRunID != r.Info.RunID || m.Info.Name == "" {
			continue
		}
		if r.OutputsModel(m.Info.ModelID) {
			return m.Info.Name
		}
		if name == "" {
			name = m.Info.Name
		}
	}
	return name
}

// modelURI resolves a run's model URI. ok is false while lookup is pending.
func (a *App) modelURI(r mlflow.Run) (uri string, ok bool) {
	for _, t := range a.tabs {
		name, done := t.modelNames[r.Info.RunID]
		if !done {
			continue
		}
		if name != "" {
			return mlflow.ModelURI(r.Info.RunID, name), true
		}
		return r.RunModelURI(a.cfg.ModelPath), true
	}
	return "", false
}

// modelURIText is modelURI for display, with a placeholder while pending.
func (a *App) modelURIText(r mlflow.Run) string {
	if uri, ok := a.modelURI(r); ok {
		return uri
	}
	return "…"
}

// copyModelURI copies a run's model URI, or reports that it is still loading.
func (a *App) copyModelURI(r mlflow.Run) tea.Cmd {
	uri, ok := a.modelURI(r)
	if !ok {
		return a.setStatus("model uri still loading, try again")
	}
	return a.copy(uri)
}

// runNameWidth is the default width of the run name column.
const runNameWidth = 32

// uriWidth fits the longest model URI among loaded runs.
func (a *App) uriWidth(t *runsTab) int {
	w := len("Model URI")
	for _, r := range t.runs {
		w = max(w, len(a.modelURIText(r)))
	}
	return w
}

// nameWidth is runNameWidth, or while expanded the longest run name on
// screen (so the column stays stable as the cursor moves), capped to fit.
func (a *App) nameWidth(t *runsTab, others int) int {
	if !t.expanded {
		return runNameWidth
	}
	w := runNameWidth
	end := min(len(t.runs), t.tbl.offset+t.tbl.height)
	for _, r := range t.runs[t.tbl.offset:end] {
		w = max(w, lipgloss.Width(r.Info.RunName))
	}
	return min(w, max(runNameWidth, a.width-others))
}

// runColumns builds the runs table layout for the current width.
func (a *App) runColumns(t *runsTab) []column {
	metrics := []column{}
	for _, m := range a.cfg.Metrics {
		metrics = append(metrics, column{title: m, width: max(9, len(m)), right: true})
	}
	started := column{title: "Started", width: 16, min: 10}
	uri := column{title: "Model URI", width: a.uriWidth(t), min: 14}

	others := 2 + started.width + 1 + 1 + 14 // status, started, separators, min uri
	for _, m := range metrics {
		others += m.width + 1
	}
	cols := []column{{title: " ", width: 1}, {title: "Run name", width: a.nameWidth(t, others)}}
	cols = append(cols, metrics...)
	cols = append(cols, started, uri)

	// Mark the sort column in its header.
	label := sortOptions(a.cfg.Metrics)[t.sortIdx].label
	arrow := " ↓"
	if t.asc {
		arrow = " ↑"
	}
	for i := range cols {
		if cols[i].title == label {
			cols[i].title += arrow
		}
	}
	return layoutColumns(cols, a.width)
}

func (a *App) runRows(t *runsTab) [][]string {
	rows := make([][]string, len(t.runs))
	for i, r := range t.runs {
		glyph, _ := statusGlyph(r.Info.Status)
		row := []string{glyph, r.Info.RunName}
		for _, m := range a.cfg.Metrics {
			row = append(row, formatMetric(r, m))
		}
		rows[i] = append(row, formatTime(int64(r.Info.StartTime)), a.modelURIText(r))
	}
	return rows
}

func (a *App) runStyler(t *runsTab) cellStyler {
	uriCol := 2 + len(a.cfg.Metrics) + 1
	return func(row, col int) (lipgloss.Style, bool) {
		switch col {
		case 0:
			_, st := statusGlyph(t.runs[row].Info.Status)
			return st, true
		case uriCol:
			return styleMuted, true
		}
		return lipgloss.Style{}, false
	}
}

func formatMetric(r mlflow.Run, key string) string {
	v, ok := r.Metric(key)
	if !ok {
		return "—"
	}
	return fmt.Sprintf("%.4f", v)
}

func formatTime(ms int64) string {
	if ms == 0 {
		return "—"
	}
	return time.UnixMilli(ms).Format("2006-01-02 15:04")
}
