package ui

import (
	"fmt"
	"path"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/dustin/go-humanize"

	"github.com/mgierada/mlflow-tui/internal/mlflow"
)

// artifactsView browses a run's artifact tree and previews text files and images.
type artifactsView struct {
	run     mlflow.Run
	runID   string
	runName string
	dir     string
	files   []mlflow.FileInfo
	loading bool
	err     error
	tbl     table

	// preview state; previewPath != "" means the preview pane is open.
	previewPath string
	previewErr  error
	previewImg  *previewImage // set when the previewed file is a decoded image
}

type artifactListMsg struct {
	runID, dir string
	files      []mlflow.FileInfo
	err        error
}

type artifactContentMsg struct {
	runID, path string
	data        []byte
	truncated   bool
	img         *previewImage // set instead of data for image artifacts
	note        string        // why an image isn't shown, e.g. too large
	err         error
}

func (a *App) listArtifacts(runID, dir string) tea.Cmd {
	client := a.client
	return func() tea.Msg {
		ctx, cancel := requestCtx()
		defer cancel()
		files, err := client.ListArtifacts(ctx, runID, dir)
		return artifactListMsg{runID: runID, dir: dir, files: files, err: err}
	}
}

func (a *App) fetchArtifact(runID, p string) tea.Cmd {
	client := a.client
	return func() tea.Msg {
		ctx, cancel := requestCtx()
		defer cancel()
		data, truncated, err := client.GetArtifact(ctx, runID, p, mlflow.MaxArtifactPreview)
		return artifactContentMsg{runID: runID, path: p, data: data, truncated: truncated, err: err}
	}
}

// fetchImage downloads and decodes an image artifact off the UI goroutine.
func (a *App) fetchImage(runID, p string) tea.Cmd {
	client := a.client
	return func() tea.Msg {
		ctx, cancel := requestCtx()
		defer cancel()
		msg := artifactContentMsg{runID: runID, path: p}
		data, truncated, err := client.GetArtifact(ctx, runID, p, maxImageBytes)
		if err != nil {
			msg.err = err
			return msg
		}
		img, err := decodePreviewImage(data, truncated)
		if err != nil {
			msg.note = err.Error()
			return msg
		}
		msg.img = &img
		return msg
	}
}

// openArtifacts switches to the artifact browser for a run.
func (a *App) openArtifacts(r mlflow.Run) tea.Cmd {
	if a.currentView() == viewDetails {
		a.detailY = a.viewport.YOffset()
	}
	a.arts = artifactsView{run: r, runID: r.Info.RunID, runName: r.Info.RunName, loading: true}
	a.arts.tbl.height = a.bodyHeight()
	a.pushView(viewArtifacts)
	return a.listArtifacts(r.Info.RunID, "")
}

func (a *App) handleArtifactList(msg artifactListMsg) {
	if msg.runID != a.arts.runID || msg.dir != a.arts.dir {
		return
	}
	a.arts.loading = false
	a.arts.err = msg.err
	a.arts.files = msg.files
	a.arts.tbl.cursor, a.arts.tbl.offset = 0, 0
}

func (a *App) handleArtifactContent(msg artifactContentMsg) {
	if msg.runID != a.arts.runID || msg.path != a.arts.previewPath {
		return
	}
	a.arts.previewErr = msg.err
	if msg.img != nil || msg.note != "" {
		a.arts.previewImg = msg.img
		a.viewport.SetContent(styleWarn.Render(msg.note))
		return
	}
	a.viewport.SetContent(previewText(msg.data, msg.truncated, a.width))
	a.viewport.GotoTop()
}

// previewText renders file bytes, refusing binary content.
func previewText(data []byte, truncated bool, width int) string {
	if !utf8.Valid(data) || strings.ContainsRune(string(data), 0) {
		return styleMuted.Render(fmt.Sprintf("binary file (%s) — no preview", humanize.Bytes(uint64(len(data)))))
	}
	text := strings.ReplaceAll(string(data), "\t", "    ")
	text = lipgloss.NewStyle().Width(width).Render(text)
	if truncated {
		text += "\n" + styleWarn.Render(fmt.Sprintf("… truncated at %s", humanize.Bytes(mlflow.MaxArtifactPreview)))
	}
	return text
}

func (a *App) updateArtifacts(msg tea.KeyPressMsg) tea.Cmd {
	v := &a.arts
	if v.previewPath != "" {
		return a.updatePreview(msg)
	}
	n := len(v.files)
	if matches(msg, keys.ParentDir) && v.dir != "" {
		return a.enterDir(parentDir(v.dir))
	}
	switch {
	case matches(msg, keys.Back):
		a.popView()
	case matches(msg, keys.Up):
		v.tbl.move(-1, n)
	case matches(msg, keys.Down):
		v.tbl.move(1, n)
	case matches(msg, keys.HalfUp):
		v.tbl.move(-v.tbl.height/2, n)
	case matches(msg, keys.HalfDown):
		v.tbl.move(v.tbl.height/2, n)
	case matches(msg, keys.Bottom):
		v.tbl.move(n, n)
	case matches(msg, keys.Top):
		v.tbl.move(-n, n)
	case matches(msg, keys.Open):
		return a.openArtifactAt(v.tbl.cursor)
	case matches(msg, keys.Copy):
		return a.copyModelURI(v.run)
	}
	return nil
}

func (a *App) updatePreview(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case matches(msg, keys.Back), matches(msg, keys.ParentDir):
		a.arts.previewPath = ""
		return nil
	case matches(msg, keys.Bottom):
		a.viewport.GotoBottom()
		return nil
	case matches(msg, keys.Top):
		a.viewport.GotoTop()
		return nil
	}
	var cmd tea.Cmd
	a.viewport, cmd = a.viewport.Update(msg)
	return cmd
}

func (a *App) openArtifactAt(i int) tea.Cmd {
	v := &a.arts
	if i < 0 || i >= len(v.files) {
		return nil
	}
	f := v.files[i]
	if f.IsDir {
		return a.enterDir(f.Path)
	}
	v.previewPath, v.previewErr, v.previewImg = f.Path, nil, nil
	a.viewport.SetContent(styleMuted.Render("loading " + f.Path + " …"))
	if !isImagePath(f.Path) {
		return a.fetchArtifact(v.runID, f.Path)
	}
	if !sharpImages(a.imageProtocol) {
		a.viewport.SetContent(styleMuted.Render(noImageSupportHint))
		return nil
	}
	return a.fetchImage(v.runID, f.Path)
}

func (a *App) enterDir(dir string) tea.Cmd {
	a.arts.dir, a.arts.loading, a.arts.files, a.arts.err = dir, true, nil, nil
	return a.listArtifacts(a.arts.runID, dir)
}

func parentDir(dir string) string {
	p := path.Dir(dir)
	if p == "." || p == "/" {
		return ""
	}
	return p
}

func (a *App) artifactsBody() string {
	v := a.arts
	if v.previewPath != "" {
		if v.previewErr != nil {
			return styleError.Render("preview failed: "+v.previewErr.Error()) + "\n" +
				styleMuted.Render("Artifacts may live in a store the server does not proxy.")
		}
		if v.previewImg != nil {
			return styleMuted.Render(v.previewImg.info)
		}
		return a.viewport.View()
	}
	switch {
	case v.err != nil:
		return styleError.Render("listing failed: " + v.err.Error())
	case v.loading:
		return a.spinner.View() + " loading artifacts…"
	case len(v.files) == 0:
		return styleMuted.Render("(empty)")
	}
	cols := layoutColumns([]column{
		{title: "Name", flex: true},
		{title: "Size", width: 10, right: true},
	}, a.width)
	rows := make([][]string, len(v.files))
	for i, f := range v.files {
		name, size := path.Base(f.Path), humanize.Bytes(uint64(f.FileSize))
		if f.IsDir {
			name, size = "▸ "+name+"/", ""
		} else {
			name = "  " + name
		}
		rows[i] = []string{name, size}
	}
	styler := func(row, col int) (lipgloss.Style, bool) {
		if col == 0 && v.files[row].IsDir {
			return styleHeader, true
		}
		return styleMuted, col == 1
	}
	return v.tbl.render(cols, rows, styler)
}

// imagePreviewRow is the screen row where a previewed image starts: below the
// title bar, the breadcrumb and the image info line.
const imagePreviewRow = 3

// previewImages returns the picture to draw over the view, if one is shown.
func (a *App) previewImages() []tea.Image {
	img := a.arts.previewImg
	if img == nil || a.help || a.currentView() != viewArtifacts || a.arts.previewPath == "" {
		return nil
	}
	// The footer takes the last row.
	height := a.height - imagePreviewRow - 1
	if height < 1 || a.width < 1 {
		return nil
	}
	return []tea.Image{{
		Image:  img.img,
		Key:    a.arts.runID + "/" + a.arts.previewPath,
		Y:      imagePreviewRow,
		Width:  a.width,
		Height: height,
	}}
}

func (a *App) artifactsTitle() string {
	where := "/" + a.arts.dir
	if a.arts.previewPath != "" {
		where = "/" + a.arts.previewPath
	}
	return fmt.Sprintf("Artifacts · %s · %s", a.arts.runName, where)
}
