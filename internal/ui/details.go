package ui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/mgierada/mlflow-tui/internal/mlflow"
)

// hiddenTags are noisy system tags omitted from the details view.
var hiddenTags = map[string]bool{
	"mlflow.log-model.history": true,
	"mlflow.source.git.diff":   true,
}

// renderDetails builds the full details document for a run.
func renderDetails(r mlflow.Run, versions []mlflow.ModelVersion, modelURI string, width int) string {
	var b strings.Builder

	glyph, glyphStyle := statusGlyph(r.Info.Status)
	b.WriteString(lipgloss.NewStyle().Bold(true).Render(r.Info.RunName))
	b.WriteString("  " + glyphStyle.Render(glyph+" "+r.Info.Status) + "\n")

	b.WriteString(section("Overview"))
	start, end := int64(r.Info.StartTime), int64(r.Info.EndTime)
	b.WriteString(kvTable([][2]string{
		{"Run ID", r.Info.RunID},
		{"Model URI", modelURI},
		{"Experiment", r.Info.ExperimentID},
		{"User", r.Info.UserID},
		{"Started", formatTime(start)},
		{"Duration", formatDuration(start, end)},
		{"Artifacts", r.Info.ArtifactURI},
	}, width))

	if len(versions) > 0 {
		b.WriteString(section("Registered models"))
		rows := make([][2]string, len(versions))
		for i, v := range versions {
			rows[i] = [2]string{v.Name, "v" + v.Version + "  " + styleMuted.Render(v.Status)}
		}
		b.WriteString(kvTable(rows, width))
	}

	b.WriteString(section(fmt.Sprintf("Metrics (%d)", len(r.Data.Metrics))))
	metrics := slices.Clone(r.Data.Metrics)
	slices.SortFunc(metrics, func(x, y mlflow.Metric) int { return strings.Compare(x.Key, y.Key) })
	mrows := make([][2]string, len(metrics))
	for i, m := range metrics {
		mrows[i] = [2]string{m.Key, fmt.Sprintf("%.6g", m.Value) + styleMuted.Render(fmt.Sprintf("  step %d", m.Step))}
	}
	b.WriteString(kvTable(mrows, width))

	b.WriteString(section(fmt.Sprintf("Params (%d)", len(r.Data.Params))))
	b.WriteString(kvTable(sortedKV(r.Data.Params, nil), width))

	b.WriteString(section("Tags"))
	b.WriteString(kvTable(sortedKV(r.Data.Tags, hiddenTags), width))
	return b.String()
}

func section(title string) string {
	return styleSection.Render(title) + "\n"
}

func sortedKV(kvs []mlflow.KV, skip map[string]bool) [][2]string {
	var rows [][2]string
	for _, kv := range kvs {
		if !skip[kv.Key] {
			rows = append(rows, [2]string{kv.Key, kv.Value})
		}
	}
	slices.SortFunc(rows, func(x, y [2]string) int { return strings.Compare(x[0], y[0]) })
	return rows
}

// kvTable renders aligned key/value rows; long values wrap under the value column.
func kvTable(rows [][2]string, width int) string {
	if len(rows) == 0 {
		return styleMuted.Render("  (none)") + "\n"
	}
	keyW := 0
	for _, r := range rows {
		keyW = max(keyW, lipgloss.Width(r[0]))
	}
	keyW = min(keyW, max(12, width/3))
	valW := max(10, width-keyW-4)

	var b strings.Builder
	for _, r := range rows {
		k := styleKey.Render(fit(r[0], keyW, false))
		v := lipgloss.NewStyle().Width(valW).Render(r[1])
		b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, "  ", k, "  ", v) + "\n")
	}
	return b.String()
}

func formatDuration(startMs, endMs int64) string {
	if startMs == 0 {
		return "—"
	}
	if endMs == 0 {
		return "running for " + time.Since(time.UnixMilli(startMs)).Round(time.Second).String()
	}
	return (time.Duration(endMs-startMs) * time.Millisecond).Round(time.Second).String()
}
