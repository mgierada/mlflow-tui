// Package ui implements the Bubble Tea application.
package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/atotto/clipboard"

	"github.com/mgierada/mlflow-tui/internal/config"
	"github.com/mgierada/mlflow-tui/internal/mlflow"
)

const (
	requestTimeout = 30 * time.Second
	filterDebounce = 250 * time.Millisecond
	statusTTL      = 3 * time.Second

	// Screen rows above the runs table body: title, tabs, filter line, header.
	runsBodyTop = 4
	// Screen rows above the artifacts table body: title, breadcrumb, header.
	artifactsBodyTop = 3
)

type phase int

const (
	phaseAuth phase = iota
	phaseExperiments
	phaseReady
	phaseError
)

type viewID int

const (
	viewRuns viewID = iota
	viewDetails
	viewArtifacts
)

// App is the root model.
type App struct {
	cfg    config.Config
	client *mlflow.Client
	tokens mlflow.TokenSource

	phase phase
	err   error

	tabs   []*runsTab
	active int
	views  []viewID

	detail mlflow.Run
	arts   artifactsView

	spinner   spinner.Model
	viewport  viewport.Model
	input     textinput.Model
	search    detailSearch
	detailRaw string
	detailY   int // details scroll position, restored after artifacts
	filtering bool
	filterSeq int

	help     bool
	pendingG bool

	// imageProtocol is how the terminal draws pictures; Auto until detected.
	imageProtocol tea.ImageProtocol
	status        string
	statusID      int

	version       string
	width, height int
}

type authMsg struct{ err error }

type experimentsMsg struct {
	exps []mlflow.Experiment
	err  error
}

type filterTickMsg struct {
	tab, seq int
}

type statusMsg struct{ text string }

type clearStatusMsg struct{ id int }

// New builds the app; version is shown in the footer. Authentication starts in Init.
func New(cfg config.Config, client *mlflow.Client, tokens mlflow.TokenSource, version string) *App {
	in := textinput.New()
	in.Prompt = "/ "
	in.Placeholder = "fuzzy run name or runs:/<id>, plus dates: 7d 24h today 2026-12-05 >2026-12-01 <2026-12-10"

	return &App{
		cfg:      cfg,
		client:   client,
		tokens:   tokens,
		version:  versionLabel(version),
		views:    []viewID{viewRuns},
		spinner:  spinner.New(spinner.WithSpinner(spinner.Dot)),
		viewport: viewport.New(),
		input:    in,
		search:   newDetailSearch(),
	}
}

// Init starts the spinner, authenticates immediately and asks the terminal
// whether it can draw images.
func (a *App) Init() tea.Cmd {
	return tea.Batch(a.spinner.Tick, a.authenticate(), tea.RequestImageSupport)
}

func (a *App) authenticate() tea.Cmd {
	a.phase, a.err = phaseAuth, nil
	tokens := a.tokens
	return func() tea.Msg {
		ctx, cancel := requestCtx()
		defer cancel()
		_, err := tokens.Token(ctx)
		return authMsg{err: err}
	}
}

func (a *App) loadExperiments() tea.Cmd {
	a.phase = phaseExperiments
	client := a.client
	return func() tea.Msg {
		ctx, cancel := requestCtx()
		defer cancel()
		exps, err := client.SearchExperiments(ctx)
		return experimentsMsg{exps: exps, err: err}
	}
}

// Update routes messages.
func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.resize(msg.Width, msg.Height)
		return a, nil

	case tea.ImageSupportMsg:
		a.imageProtocol = msg.Protocol
		return a, nil

	case spinner.TickMsg:
		var cmd tea.Cmd
		a.spinner, cmd = a.spinner.Update(msg)
		return a, cmd

	case authMsg:
		if msg.err != nil {
			a.phase, a.err = phaseError, msg.err
			return a, nil
		}
		return a, a.loadExperiments()

	case experimentsMsg:
		return a, a.handleExperiments(msg)

	case runsMsg:
		return a, a.handleRunsMsg(msg)

	case modelInfoMsg:
		a.handleModelInfo(msg)
		if a.currentView() == viewDetails {
			a.setDetail()
		}
		return a, nil

	case artifactListMsg:
		a.handleArtifactList(msg)
		return a, nil

	case artifactContentMsg:
		a.handleArtifactContent(msg)
		return a, nil

	case filterTickMsg:
		return a, a.handleFilterTick(msg)

	case statusMsg:
		return a, a.setStatus(msg.text)

	case clearStatusMsg:
		if msg.id == a.statusID {
			a.status = ""
		}
		return a, nil

	case tea.MouseClickMsg:
		return a, a.handleClick(msg.Mouse())

	case tea.MouseWheelMsg:
		return a, a.handleWheel(msg.Mouse())

	case tea.KeyPressMsg:
		return a, a.handleKey(msg)

	case tea.PasteMsg:
		return a, a.handlePaste(msg)
	}
	return a, nil
}

func (a *App) handleExperiments(msg experimentsMsg) tea.Cmd {
	if msg.err != nil {
		a.phase, a.err = phaseError, msg.err
		return nil
	}
	a.phase = phaseReady
	a.tabs = make([]*runsTab, len(msg.exps))
	for i, e := range msg.exps {
		a.tabs[i] = newRunsTab(e)
		a.tabs[i].tbl.height = a.runsBodyHeight()
	}
	if len(a.tabs) == 0 {
		return nil
	}
	return a.activate(0)
}

// activate switches to a tab and lazily loads its first page.
func (a *App) activate(i int) tea.Cmd {
	if len(a.tabs) == 0 {
		return nil
	}
	a.active = (i + len(a.tabs)) % len(a.tabs)
	t := a.tabs[a.active]
	a.input.SetValue(t.filter)
	if t.needsPage() {
		return a.fetchPage(a.active)
	}
	return nil
}

func (a *App) currentTab() *runsTab {
	if a.active < len(a.tabs) {
		return a.tabs[a.active]
	}
	return nil
}

func (a *App) currentView() viewID { return a.views[len(a.views)-1] }

func (a *App) pushView(v viewID) { a.views = append(a.views, v) }

func (a *App) popView() {
	if len(a.views) > 1 {
		a.views = a.views[:len(a.views)-1]
	}
	// Details and artifact preview share the viewport; restore details content.
	if a.currentView() == viewDetails {
		a.refreshDetail()
		a.viewport.SetYOffset(a.detailY)
	}
}

func (a *App) resize(w, h int) {
	a.width, a.height = w, h
	for _, t := range a.tabs {
		t.tbl.height = a.runsBodyHeight()
		t.tbl.clamp(len(t.runs))
	}
	a.arts.tbl.height = a.artifactsBodyHeight()
	a.arts.tbl.clamp(len(a.arts.files))
	a.viewport.SetWidth(w)
	a.viewport.SetHeight(max(1, h-3))
	a.input.SetWidth(max(10, w-4))
	a.search.input.SetWidth(max(10, w-4))
	if a.currentView() == viewDetails {
		a.setDetail()
	}
}

func (a *App) runsBodyHeight() int      { return max(1, a.height-runsBodyTop-1) }
func (a *App) artifactsBodyHeight() int { return max(1, a.height-artifactsBodyTop-1) }

// bodyHeight is used when (re)opening the artifact browser.
func (a *App) bodyHeight() int { return a.artifactsBodyHeight() }

// handleKey dispatches key presses by mode and view.
func (a *App) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	if msg.String() == "ctrl+c" {
		return tea.Quit
	}
	if a.help {
		if matches(msg, keys.Help) || msg.String() == "esc" || msg.String() == "q" {
			a.help = false
		}
		return nil
	}
	if a.phase != phaseReady {
		return a.handleStartupKey(msg)
	}
	if a.filtering {
		return a.updateFilter(msg)
	}
	if a.search.active {
		return a.updateSearch(msg)
	}
	if matches(msg, keys.Help) {
		a.help = true
		return nil
	}
	// "gg": swallow the first g and act on the second.
	if msg.String() == "g" && !a.pendingG {
		a.pendingG = true
		return nil
	}
	a.pendingG = false

	switch a.currentView() {
	case viewDetails:
		return a.updateDetails(msg)
	case viewArtifacts:
		return a.updateArtifacts(msg)
	default:
		return a.updateRuns(msg)
	}
}

// handlePaste feeds pasted text to the active input, if any.
func (a *App) handlePaste(msg tea.PasteMsg) tea.Cmd {
	switch {
	case a.filtering:
		return a.feedFilter(msg)
	case a.search.active:
		return a.feedSearch(msg)
	}
	return nil
}

func (a *App) handleStartupKey(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case matches(msg, keys.Quit):
		return tea.Quit
	case a.phase == phaseError && matches(msg, keys.Refresh):
		return a.authenticate()
	}
	return nil
}

func (a *App) updateRuns(msg tea.KeyPressMsg) tea.Cmd {
	t := a.currentTab()
	if t == nil {
		if matches(msg, keys.Quit) {
			return tea.Quit
		}
		return nil
	}
	n := len(t.runs)
	if matches(msg, keys.Expand) {
		t.expanded = !t.expanded
		return nil
	}
	switch {
	case matches(msg, keys.Quit):
		return tea.Quit
	case matches(msg, keys.ClearFilter):
		if t.filter != "" {
			a.input.SetValue("")
			return a.applyFilter(t, "")
		}
		return nil
	case matches(msg, keys.Filter):
		a.filtering = true
		return a.input.Focus()
	case matches(msg, keys.NextTab):
		return a.activate(a.active + 1)
	case matches(msg, keys.PrevTab):
		return a.activate(a.active - 1)
	case matches(msg, keys.Up):
		t.tbl.move(-1, n)
	case matches(msg, keys.Down):
		t.tbl.move(1, n)
	case matches(msg, keys.HalfUp):
		t.tbl.move(-t.tbl.height/2, n)
	case matches(msg, keys.HalfDown):
		t.tbl.move(t.tbl.height/2, n)
	case matches(msg, keys.Top):
		t.tbl.move(-n, n)
	case matches(msg, keys.Bottom):
		t.tbl.move(n, n)
	case matches(msg, keys.Sort):
		t.sortIdx = (t.sortIdx + 1) % len(sortOptions(a.cfg.Metrics))
		return a.reload(t)
	case matches(msg, keys.SortDir):
		t.asc = !t.asc
		return a.reload(t)
	case matches(msg, keys.Refresh):
		return a.reload(t)
	case matches(msg, keys.Open):
		return a.openDetails()
	case matches(msg, keys.Artifacts):
		if r, ok := t.selected(); ok {
			return a.openArtifacts(r)
		}
	case matches(msg, keys.Copy):
		if r, ok := t.selected(); ok {
			return a.copyModelURI(r)
		}
	}
	return a.loadMoreIfNeeded()
}

func (a *App) loadMoreIfNeeded() tea.Cmd {
	if t := a.currentTab(); t != nil && t.needsPage() {
		return a.fetchPage(a.active)
	}
	return nil
}

func (a *App) reload(t *runsTab) tea.Cmd {
	t.reset()
	return a.fetchPage(a.active)
}

func (a *App) applyFilter(t *runsTab, value string) tea.Cmd {
	value = strings.TrimSpace(value)
	if value == t.filter {
		return nil
	}
	t.filter = value
	return a.reload(t)
}

// updateFilter handles keys while the filter input is active.
func (a *App) updateFilter(msg tea.KeyPressMsg) tea.Cmd {
	t := a.currentTab()
	switch msg.String() {
	case "enter":
		a.filtering = false
		a.input.Blur()
		return a.applyFilter(t, a.input.Value())
	case "esc":
		a.filtering = false
		a.input.Blur()
		return nil
	}
	return a.feedFilter(msg)
}

// feedFilter passes a key or paste to the filter input and schedules a
// debounced search.
func (a *App) feedFilter(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	a.input, cmd = a.input.Update(msg)
	a.filterSeq++
	tick := filterTickMsg{tab: a.active, seq: a.filterSeq}
	return tea.Batch(cmd, tea.Tick(filterDebounce, func(time.Time) tea.Msg { return tick }))
}

func (a *App) handleFilterTick(msg filterTickMsg) tea.Cmd {
	if msg.seq != a.filterSeq || msg.tab != a.active || !a.filtering {
		return nil
	}
	return a.applyFilter(a.currentTab(), a.input.Value())
}

func (a *App) openDetails() tea.Cmd {
	t := a.currentTab()
	r, ok := t.selected()
	if !ok {
		return nil
	}
	a.detail = r
	a.pushView(viewDetails)
	a.search.query, a.search.current = "", 0
	a.setDetail()
	a.viewport.GotoTop()
	return nil
}

func (a *App) detailContent() string {
	var versions []mlflow.ModelVersion
	if t := a.currentTab(); t != nil {
		versions = t.versions[a.detail.Info.RunID]
	}
	return renderDetails(a.detail, versions, a.modelURIText(a.detail), a.width-2)
}

func (a *App) updateDetails(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case msg.String() == "/":
		return a.startSearch()
	case msg.String() == "esc" && a.search.query != "":
		a.clearSearch()
		return nil
	case matches(msg, keys.NextMatch):
		a.stepMatch(1)
		return nil
	case matches(msg, keys.PrevMatch):
		a.stepMatch(-1)
		return nil
	case matches(msg, keys.Back):
		a.popView()
		return nil
	case matches(msg, keys.Artifacts):
		return a.openArtifacts(a.detail)
	case matches(msg, keys.Copy):
		return a.copyModelURI(a.detail)
	case matches(msg, keys.Top):
		a.viewport.GotoTop()
		return nil
	case matches(msg, keys.Bottom):
		a.viewport.GotoBottom()
		return nil
	}
	var cmd tea.Cmd
	a.viewport, cmd = a.viewport.Update(msg)
	return cmd
}

// copy writes text to the clipboard via OSC52 and the system clipboard.
func (a *App) copy(text string) tea.Cmd {
	return tea.Batch(
		tea.SetClipboard(text),
		func() tea.Msg {
			_ = clipboard.WriteAll(text) // best effort; OSC52 covers remote sessions
			return statusMsg{text: "copied " + text}
		},
	)
}

func (a *App) setStatus(text string) tea.Cmd {
	a.statusID++
	a.status = text
	id := a.statusID
	return tea.Tick(statusTTL, func(time.Time) tea.Msg { return clearStatusMsg{id: id} })
}

func (a *App) handleClick(m tea.Mouse) tea.Cmd {
	if a.help || a.phase != phaseReady || m.Button != tea.MouseLeft {
		return nil
	}
	switch a.currentView() {
	case viewRuns:
		if m.Y == 1 {
			if i := a.tabAt(m.X); i >= 0 {
				return a.activate(i)
			}
			return nil
		}
		t := a.currentTab()
		if t == nil {
			return nil
		}
		if row := t.tbl.rowAt(m.Y-runsBodyTop, len(t.runs)); row >= 0 {
			t.tbl.cursor = row
			return a.openDetails()
		}
	case viewArtifacts:
		if a.arts.previewPath != "" {
			return nil
		}
		if row := a.arts.tbl.rowAt(m.Y-artifactsBodyTop, len(a.arts.files)); row >= 0 {
			a.arts.tbl.cursor = row
			return a.openArtifactAt(row)
		}
	}
	return nil
}

func (a *App) handleWheel(m tea.Mouse) tea.Cmd {
	if a.help || a.phase != phaseReady {
		return nil
	}
	delta := 3
	if m.Button == tea.MouseWheelUp {
		delta = -3
	}
	switch a.currentView() {
	case viewRuns:
		if t := a.currentTab(); t != nil {
			t.tbl.move(delta, len(t.runs))
			return a.loadMoreIfNeeded()
		}
	case viewArtifacts:
		if a.arts.previewPath == "" {
			a.arts.tbl.move(delta, len(a.arts.files))
			return nil
		}
		fallthrough
	default:
		var cmd tea.Cmd
		a.viewport, cmd = a.viewport.Update(tea.MouseWheelMsg(m))
		return cmd
	}
	return nil
}

// View renders the full-screen UI.
func (a *App) View() tea.View {
	v := tea.NewView(a.render())
	v.Images = a.previewImages()
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	v.WindowTitle = "mlflow-tui"
	return v
}

func (a *App) render() string {
	if a.width == 0 {
		return ""
	}
	if a.phase != phaseReady {
		return a.renderStartup()
	}
	var body string
	switch a.currentView() {
	case viewDetails:
		body = lipgloss.JoinVertical(lipgloss.Left,
			a.titleBar(), a.searchLine(), a.viewport.View())
	case viewArtifacts:
		body = lipgloss.JoinVertical(lipgloss.Left,
			a.titleBar(), styleMuted.Render(a.artifactsTitle()), a.artifactsBody())
	default:
		body = lipgloss.JoinVertical(lipgloss.Left, a.titleBar(), a.tabBar(), a.filterLine(), a.runsBody())
	}
	screen := placeTop(body, a.width, a.height-1) + "\n" + a.footer()
	if a.help {
		return a.overlayHelp(screen)
	}
	return screen
}

// placeTop pads or clips s to exactly h lines.
func placeTop(s string, w, h int) string {
	lines := strings.Split(s, "\n")
	if len(lines) > h {
		lines = lines[:h]
	}
	for len(lines) < h {
		lines = append(lines, "")
	}
	return lipgloss.NewStyle().MaxWidth(w).Render(strings.Join(lines, "\n"))
}

func (a *App) renderStartup() string {
	var msg string
	switch a.phase {
	case phaseAuth:
		msg = a.spinner.View() + " Authenticating with Cognito as " + a.cfg.Username + " …"
	case phaseExperiments:
		msg = a.spinner.View() + " Authenticated. Loading experiments …"
	case phaseError:
		msg = styleError.Render("Error: "+a.err.Error()) + "\n\n" + styleMuted.Render("r retry · q quit")
	}
	box := lipgloss.NewStyle().Width(min(80, a.width-4)).Render(msg)
	return lipgloss.Place(a.width, a.height, lipgloss.Center, lipgloss.Center, box)
}

func (a *App) titleBar() string {
	left := styleTitle.Render("mlflow") + " " + styleMuted.Render(a.cfg.TrackingURI)
	right := ""
	if a.status != "" {
		right = styleOK.Render(a.status)
	}
	gap := max(1, a.width-lipgloss.Width(left)-lipgloss.Width(right))
	return left + strings.Repeat(" ", gap) + right
}

func (a *App) filterLine() string {
	if a.filtering {
		return a.input.View()
	}
	t := a.currentTab()
	if t == nil {
		return ""
	}
	parts := []string{}
	if t.filter != "" {
		q := mlflow.ParseQuery(t.filter, t.filterNow())
		if q.Text != "" {
			parts = append(parts, styleWarn.Render("filter: "+q.Text))
		}
		if r := q.DateRange(); r != "" {
			parts = append(parts, styleWarn.Render("started "+r))
		}
	} else {
		parts = append(parts, styleMuted.Render("no filter (/ to search)"))
	}
	count := fmt.Sprintf("%d runs", len(t.runs))
	if t.hasMore() {
		count += "+"
	}
	parts = append(parts, styleMuted.Render(count))
	if t.loading {
		parts = append(parts, a.spinner.View()+" loading")
	}
	return strings.Join(parts, styleMuted.Render("  ·  "))
}

func (a *App) runsBody() string {
	t := a.currentTab()
	switch {
	case t == nil:
		return styleMuted.Render("No experiments found.")
	case t.err != nil:
		return styleError.Render("Error: "+t.err.Error()) + "\n" + styleMuted.Render("r to retry")
	case len(t.runs) == 0 && t.loading:
		return a.spinner.View() + " loading runs …"
	case len(t.runs) == 0:
		return styleMuted.Render("No runs match.")
	}
	return t.tbl.render(a.runTable(t))
}

func (a *App) footer() string {
	var hints string
	switch a.currentView() {
	case viewDetails:
		hints = "j/k scroll · / search · n/N match · a artifacts · y copy uri · esc/q/- back · ? help"
	case viewArtifacts:
		hints = "enter open · h up · y copy uri · esc back · ? help"
	default:
		hints = "enter details · / filter · s sort · space expand · H/L tabs · y copy uri · a artifacts · ? help · q quit"
	}
	hintsWidth := a.width - lipgloss.Width(a.version) - 1
	if a.version == "" || hintsWidth < 1 {
		return styleMuted.Render(fit(hints, a.width, false))
	}
	return styleMuted.Render(fit(hints, hintsWidth, false) + " " + a.version)
}

// versionLabel adds the "v" that release builds leave out ("0.2.1" -> "v0.2.1").
func versionLabel(version string) string {
	if version != "" && version[0] >= '0' && version[0] <= '9' {
		return "v" + version
	}
	return version
}

func matches(msg tea.KeyPressMsg, b key.Binding) bool { return key.Matches(msg, b) }

func requestCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), requestTimeout)
}
