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

	filter string
	// filterAt is "now" for relative date tokens, fixed when the filter is
	// applied so every page of one query uses the same range.
	filterAt time.Time
	sortIdx  int
	asc      bool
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
		opts = append(opts, sortOption{metricTitle(m), fmt.Sprintf("metrics.`%s`", m)})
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
	t.filterAt = time.Now()
	t.tbl.cursor, t.tbl.offset = 0, 0
}

// filterNow is the reference time for relative date tokens.
func (t *runsTab) filterNow() time.Time {
	if t.filterAt.IsZero() {
		return time.Now()
	}
	return t.filterAt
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
		Filter:        mlflow.RunFilter(t.filter, t.filterNow()),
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

// Column widths of the runs table.
const (
	runNameWidth   = 32 // run name minimum; it grows into spare width
	runNameNarrow  = 16 // run name minimum on very narrow terminals
	startedWidth   = 16 // "2006-01-02 15:04"
	startedNarrow  = 10 // "2006-01-02"
	uriMinWidth    = 14
	metricMinWidth = 9
)

// runCol is one runs table column plus how to fill and style its cells.
type runCol struct {
	column
	value func(r mlflow.Run) string
	style func(r mlflow.Run) (lipgloss.Style, bool)
}

// runTable lays out the runs table for the current terminal width.
//
// Run name takes all spare width (at least runNameWidth). When the terminal is
// too narrow, columns give way in order: Model URI and Started shrink to their
// minimum (Started drops the time), metric columns are hidden from the right,
// and finally the run name minimum drops to runNameNarrow.
func (a *App) runTable(t *runsTab) ([]column, [][]string, cellStyler) {
	cols := a.fitRunCols(a.runCols(t), a.width)
	layout := make([]column, len(cols))
	for i, c := range cols {
		layout[i] = c.column
	}
	layout = layoutColumns(layout, a.width)
	for i := range cols {
		cols[i].width = layout[i].width
		if strings.HasPrefix(cols[i].title, "Started") {
			cols[i].value = startedValue(cols[i].width)
		}
	}

	rows := make([][]string, len(t.runs))
	for i, r := range t.runs {
		row := make([]string, len(cols))
		for c, col := range cols {
			row[c] = col.value(r)
		}
		rows[i] = row
	}
	styler := func(row, col int) (lipgloss.Style, bool) {
		if cols[col].style == nil {
			return lipgloss.Style{}, false
		}
		return cols[col].style(t.runs[row])
	}
	return layout, rows, styler
}

// runCols lists every column at its preferred width, sort column marked.
func (a *App) runCols(t *runsTab) []runCol {
	cols := []runCol{
		{
			column: column{title: " ", width: 1},
			value:  func(r mlflow.Run) string { g, _ := statusGlyph(r.Info.Status); return g },
			style:  func(r mlflow.Run) (lipgloss.Style, bool) { _, st := statusGlyph(r.Info.Status); return st, true },
		},
		{
			column: column{title: "Run name", flex: true, min: a.expandedNameWidth(t)},
			value:  func(r mlflow.Run) string { return r.Info.RunName },
		},
	}
	for _, m := range a.cfg.Metrics {
		cols = append(cols, runCol{
			column: column{title: metricTitle(m), width: max(metricMinWidth, len(metricTitle(m))), right: true},
			value:  func(r mlflow.Run) string { return formatMetric(r, m) },
		})
	}
	muted := func(mlflow.Run) (lipgloss.Style, bool) { return styleMuted, true }
	cols = append(cols,
		runCol{column: column{title: "Started", width: startedWidth, min: startedNarrow}, value: startedValue(startedWidth)},
		runCol{
			column: column{title: "Model URI", width: a.uriWidth(t), min: uriMinWidth},
			value:  a.modelURIText,
			style:  muted,
		},
	)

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
	return cols
}

// fitRunCols drops metric columns from the right, then lowers the run name
// minimum, until every column fits at its minimum width. An expanded run name
// is capped first so expanding never hides metrics.
func (a *App) fitRunCols(cols []runCol, width int) []runCol {
	name := &cols[1]
	others := minWidth(cols) - name.min
	name.min = max(runNameWidth, min(name.min, width-others))

	for minWidth(cols) > width {
		last := lastMetric(cols, a.cfg.Metrics)
		if last < 0 {
			break
		}
		cols = append(cols[:last:last], cols[last+1:]...)
	}
	if over := minWidth(cols) - width; over > 0 {
		cols[1].min = max(runNameNarrow, cols[1].min-over)
	}
	return cols
}

// minWidth is the narrowest the columns can get, separators included.
func minWidth(cols []runCol) int {
	w := len(cols) - 1
	for _, c := range cols {
		if c.min > 0 {
			w += c.min
		} else {
			w += c.width
		}
	}
	return w
}

// lastMetric returns the index of the right-most metric column, or -1.
func lastMetric(cols []runCol, metrics []string) int {
	for i := len(cols) - 1; i >= 0; i-- {
		for _, m := range metrics {
			if strings.TrimSuffix(strings.TrimSuffix(cols[i].title, " ↓"), " ↑") == metricTitle(m) {
				return i
			}
		}
	}
	return -1
}

// metricTitle shortens a metric key for the table header. Ultralytics logs
// box metrics as "metrics/<name>B" (from "<name>(B)"): both prefix and suffix
// are dropped, so "metrics/mAP50-95B" is shown as "mAP50-95".
func metricTitle(key string) string {
	name, ok := strings.CutPrefix(key, "metrics/")
	if !ok {
		return key
	}
	return strings.TrimSuffix(name, "B")
}

// uriWidth fits the longest model URI among loaded runs.
func (a *App) uriWidth(t *runsTab) int {
	w := len("Model URI")
	for _, r := range t.runs {
		w = max(w, len(a.modelURIText(r)))
	}
	return w
}

// expandedNameWidth is runNameWidth, or while expanded the longest run name
// on screen (stable as the cursor moves within the page).
func (a *App) expandedNameWidth(t *runsTab) int {
	w := runNameWidth
	if !t.expanded {
		return w
	}
	end := min(len(t.runs), t.tbl.offset+t.tbl.height)
	for _, r := range t.runs[t.tbl.offset:end] {
		w = max(w, lipgloss.Width(r.Info.RunName))
	}
	return w
}

// startedValue formats start time to fit the column: date only when narrow.
func startedValue(width int) func(mlflow.Run) string {
	layout := "2006-01-02 15:04"
	if width < startedWidth {
		layout = "2006-01-02"
	}
	return func(r mlflow.Run) string {
		if r.Info.StartTime == 0 {
			return "—"
		}
		return time.UnixMilli(int64(r.Info.StartTime)).Format(layout)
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
