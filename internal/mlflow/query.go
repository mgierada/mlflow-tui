package mlflow

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// dateLayout is the date format accepted in filter queries.
const dateLayout = "2006-01-02"

// Query is a parsed runs filter: free text plus an optional start-time range.
type Query struct {
	// Text is the name / run id part, matched by nameClause.
	Text string
	// From and To bound start_time as [From, To); a zero value is unbounded.
	From, To time.Time
}

var (
	relativeRe = regexp.MustCompile(`^(\d+)([hdw])$`)
	boundRe    = regexp.MustCompile(`^(>=|<=|>|<)(\d{4}-\d{2}-\d{2})$`)
)

// ParseQuery splits user input into text and date tokens. Date tokens:
//
//	7d, 24h, 2w             started within the last N days / hours / weeks
//	today, yesterday        started on that day
//	2026-12-05              started on that day
//	>2026-12-01, >=…        started on or after that day
//	<2026-12-10             started before that day
//	<=2026-12-10            started on or before that day
//
// Several date tokens narrow the range together. Everything else is text.
func ParseQuery(input string, now time.Time) Query {
	var q Query
	var text []string
	for _, tok := range strings.Fields(input) {
		from, to, ok := parseDateToken(strings.ToLower(tok), now)
		if !ok {
			text = append(text, tok)
			continue
		}
		q.narrow(from, to)
	}
	q.Text = strings.Join(text, " ")
	return q
}

// narrow intersects the query range with [from, to).
func (q *Query) narrow(from, to time.Time) {
	if !from.IsZero() && from.After(q.From) {
		q.From = from
	}
	if !to.IsZero() && (q.To.IsZero() || to.Before(q.To)) {
		q.To = to
	}
}

func parseDateToken(tok string, now time.Time) (from, to time.Time, ok bool) {
	today := startOfDay(now)
	switch tok {
	case "today":
		return today, today.AddDate(0, 0, 1), true
	case "yesterday":
		return today.AddDate(0, 0, -1), today, true
	}
	if m := relativeRe.FindStringSubmatch(tok); m != nil {
		n, _ := strconv.Atoi(m[1])
		unit := map[string]time.Duration{"h": time.Hour, "d": 24 * time.Hour, "w": 7 * 24 * time.Hour}[m[2]]
		return now.Add(-time.Duration(n) * unit), time.Time{}, true
	}
	if m := boundRe.FindStringSubmatch(tok); m != nil {
		day, err := time.ParseInLocation(dateLayout, m[2], now.Location())
		if err != nil {
			return time.Time{}, time.Time{}, false
		}
		switch m[1] {
		case ">":
			return day.AddDate(0, 0, 1), time.Time{}, true
		case ">=":
			return day, time.Time{}, true
		case "<":
			return time.Time{}, day, true
		default: // <=
			return time.Time{}, day.AddDate(0, 0, 1), true
		}
	}
	if day, err := time.ParseInLocation(dateLayout, tok, now.Location()); err == nil {
		return day, day.AddDate(0, 0, 1), true
	}
	return time.Time{}, time.Time{}, false
}

func startOfDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// Filter builds the MLflow search filter for the query.
func (q Query) Filter() string {
	var clauses []string
	if c := nameClause(q.Text); c != "" {
		clauses = append(clauses, c)
	}
	if !q.From.IsZero() {
		clauses = append(clauses, fmt.Sprintf("attributes.start_time >= %d", q.From.UnixMilli()))
	}
	if !q.To.IsZero() {
		clauses = append(clauses, fmt.Sprintf("attributes.start_time < %d", q.To.UnixMilli()))
	}
	return strings.Join(clauses, " AND ")
}

// DateRange describes the date bounds for display, or "" when unbounded.
func (q Query) DateRange() string {
	const layout = "2006-01-02 15:04"
	switch {
	case q.From.IsZero() && q.To.IsZero():
		return ""
	case q.To.IsZero():
		return "since " + q.From.Format(layout)
	case q.From.IsZero():
		return "before " + q.To.Format(layout)
	}
	return q.From.Format(layout) + " → " + q.To.Format(layout)
}

// RunFilter parses input and returns the MLflow search filter.
func RunFilter(input string, now time.Time) string {
	return ParseQuery(input, now).Filter()
}
