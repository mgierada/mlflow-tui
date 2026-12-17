package mlflow

import (
	"encoding/json"
	"regexp"
	"strings"
)

// Experiment is an MLflow experiment.
type Experiment struct {
	ExperimentID   string `json:"experiment_id"`
	Name           string `json:"name"`
	LifecycleStage string `json:"lifecycle_stage"`
	LastUpdateTime Int64  `json:"last_update_time"`
}

// Run is an MLflow run.
type Run struct {
	Info    RunInfo    `json:"info"`
	Data    RunData    `json:"data"`
	Outputs RunOutputs `json:"outputs"`
}

// RunOutputs lists MLflow 3 logged models produced by a run.
type RunOutputs struct {
	ModelOutputs []struct {
		ModelID string `json:"model_id"`
	} `json:"model_outputs"`
}

// LoggedModel is an MLflow 3 logged model.
type LoggedModel struct {
	Info struct {
		ModelID      string `json:"model_id"`
		Name         string `json:"name"`
		SourceRunID  string `json:"source_run_id"`
		ExperimentID string `json:"experiment_id"`
	} `json:"info"`
}

// OutputsModel reports whether the run lists modelID among its outputs.
func (r Run) OutputsModel(modelID string) bool {
	for _, o := range r.Outputs.ModelOutputs {
		if o.ModelID == modelID {
			return true
		}
	}
	return false
}

// RunInfo holds run metadata.
type RunInfo struct {
	RunID        string `json:"run_id"`
	RunName      string `json:"run_name"`
	ExperimentID string `json:"experiment_id"`
	UserID       string `json:"user_id"`
	Status       string `json:"status"`
	StartTime    Int64  `json:"start_time"`
	EndTime      Int64  `json:"end_time"`
	ArtifactURI  string `json:"artifact_uri"`
}

// RunData holds metrics, params and tags of a run.
type RunData struct {
	Metrics []Metric `json:"metrics"`
	Params  []KV     `json:"params"`
	Tags    []KV     `json:"tags"`
}

// Metric is the latest value of a metric.
type Metric struct {
	Key   string  `json:"key"`
	Value float64 `json:"value"`
	Step  Int64   `json:"step"`
}

// KV is a param or tag.
type KV struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// ModelVersion is a registered model version.
type ModelVersion struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	RunID   string `json:"run_id"`
	Status  string `json:"status"`
}

// FileInfo is one artifact entry.
type FileInfo struct {
	Path     string `json:"path"`
	IsDir    bool   `json:"is_dir"`
	FileSize Int64  `json:"file_size"`
}

// Metric returns a metric value by key.
func (r Run) Metric(key string) (float64, bool) {
	for _, m := range r.Data.Metrics {
		if m.Key == key {
			return m.Value, true
		}
	}
	return 0, false
}

// Tag returns a tag value by key.
func (r Run) Tag(key string) string {
	for _, t := range r.Data.Tags {
		if t.Key == key {
			return t.Value
		}
	}
	return ""
}

// LogModelHistoryTag lists models logged by a run as JSON.
const LogModelHistoryTag = "mlflow.log-model.history"

// ModelPath returns the artifact path of the run's most recently logged model,
// read from the mlflow.log-model.history tag, or fallback when unavailable.
func (r Run) ModelPath(fallback string) string {
	var history []struct {
		ArtifactPath string `json:"artifact_path"`
	}
	if json.Unmarshal([]byte(r.Tag(LogModelHistoryTag)), &history) != nil {
		return fallback
	}
	for i := len(history) - 1; i >= 0; i-- {
		if p := history[i].ArtifactPath; p != "" {
			return p
		}
	}
	return fallback
}

// RunModelURI returns the runs:/ URI of the run's logged model.
func (r Run) RunModelURI(fallback string) string {
	return ModelURI(r.Info.RunID, r.ModelPath(fallback))
}

// ModelURI builds the runs:/ URI of the model logged under modelPath.
func ModelURI(runID, modelPath string) string {
	return "runs:/" + runID + "/" + modelPath
}

var (
	runURIRe = regexp.MustCompile(`^runs:/([0-9a-fA-F]{32})(?:/.*)?$`)
	runIDRe  = regexp.MustCompile(`^[0-9a-fA-F]{32}$`)
)

// nameClause turns the text part of a query into a filter clause.
//
// A runs:/ URI or bare run id becomes an exact run_id match. Anything else is a
// fuzzy subsequence match on run name: "mdl" -> run_name ILIKE '%m%d%l%'.
func nameClause(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	if m := runURIRe.FindStringSubmatch(text); m != nil {
		return "attributes.run_id = '" + strings.ToLower(m[1]) + "'"
	}
	if runIDRe.MatchString(text) {
		return "attributes.run_id = '" + strings.ToLower(text) + "'"
	}
	var b strings.Builder
	b.WriteString("%")
	for _, r := range text {
		if r == ' ' {
			continue
		}
		b.WriteString(escapeLike(string(r)))
		b.WriteString("%")
	}
	return "attributes.run_name ILIKE '" + b.String() + "'"
}

// escapeLike escapes quotes. MLflow's ILIKE has no escape clause, so % and _
// are left as wildcards; they only broaden the match.
func escapeLike(s string) string {
	return escapeQuotes(s)
}
