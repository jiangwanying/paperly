package editor

import (
	"context"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"paperly/locales"
)

const quickOpenLimit = 100

type quickFile struct {
	path, name, folder   string
	lowerName, lowerPath string
}

type quickIndex struct {
	files  []quickFile
	failed bool
}

type quickOpen struct {
	open                     bool
	dir, query, matched      string
	index                    <-chan quickIndex
	cancel                   context.CancelFunc
	files, results           []quickFile
	pending, failed, limited bool
	selected                 int
	reveal                   bool
}

func relativeFolder(root, path string) string {
	dir := filepath.Dir(path)
	if root != "" {
		if rel, err := filepath.Rel(root, dir); err == nil && filepath.IsLocal(rel) {
			if rel == "." {
				return ""
			}
			return filepath.ToSlash(rel)
		}
	}
	return dir
}

func (q *quickOpen) reset() {
	if q.cancel != nil {
		q.cancel()
	}
	*q = quickOpen{}
}

func (e *Editor) OpenQuick() {
	e.quick.reset()
	e.quick.open = true
}

func indexQuickFiles(ctx context.Context, dir string, recent func() []string) quickIndex {
	var index quickIndex
	seen := make(map[string]bool)
	add := func(path string) error {
		path = filepath.Clean(path)
		if seen[path] || !markdownName(path) {
			return nil
		}
		seen[path] = true
		name := filepath.Base(path)
		folder := relativeFolder(dir, path)
		index.files = append(index.files, quickFile{
			path: path, name: name, folder: folder,
			lowerName: strings.ToLower(name), lowerPath: strings.ToLower(filepath.ToSlash(filepath.Join(folder, name))),
		})
		return nil
	}
	if recent != nil && ctx.Err() == nil {
		for _, path := range recent() {
			add(path)
		}
	}
	if dir != "" {
		index.failed = walkMarkdown(ctx, dir, add) != nil
	}
	return index
}

func matchQuickFiles(files []quickFile, query string) ([]quickFile, bool) {
	terms := strings.Fields(strings.ToLower(query))
	if len(terms) == 0 {
		return files[:min(len(files), quickOpenLimit)], len(files) > quickOpenLimit
	}
	// Preserve the recent-first order among results of equal relevance.
	var groups [4][]quickFile
	count := 0
	query = strings.Join(terms, " ")
	for _, file := range files {
		if !allTerms(file.lowerPath, terms) {
			continue
		}
		count++
		rank := 3
		switch {
		case file.lowerName == query || strings.TrimSuffix(file.lowerName, filepath.Ext(file.lowerName)) == query:
			rank = 0
		case strings.HasPrefix(file.lowerName, query):
			rank = 1
		case allTerms(file.lowerName, terms):
			rank = 2
		}
		if len(groups[rank]) < quickOpenLimit {
			groups[rank] = append(groups[rank], file)
		}
	}
	var results []quickFile
	for _, group := range groups {
		results = append(results, group[:min(len(group), quickOpenLimit-len(results))]...)
	}
	return results, count > quickOpenLimit
}

func allTerms(s string, terms []string) bool {
	return !slices.ContainsFunc(terms, func(term string) bool { return !strings.Contains(s, term) })
}

func (q *quickOpen) match(query string) {
	q.matched = query
	q.results, q.limited = matchQuickFiles(q.files, query)
	q.selected, q.reveal = 0, true
}

func (e *Editor) quickOpenView(c *ui.Context, t *ui.Theme) {
	q := &e.quick
	if !q.open {
		if q.cancel != nil {
			q.reset()
		}
		return
	}
	dir := e.folder()
	if q.cancel == nil || q.dir != dir {
		query := q.query
		q.reset()
		ctx, cancel := context.WithCancel(context.Background())
		ch := make(chan quickIndex, 1)
		*q = quickOpen{open: true, dir: dir, query: query, index: ch, cancel: cancel, pending: true}
		svc, recent := c.Services(), e.sh.RecentDocuments
		go func() {
			index := indexQuickFiles(ctx, dir, recent)
			if ctx.Err() == nil {
				ch <- index
				svc.Invalidate()
			}
		}()
	}
	select {
	case index := <-q.index:
		q.files, q.pending, q.failed = index.files, false, index.failed
		q.match(q.query)
	default:
	}

	ui.Modal(c.Key("quick-open"), &q.open, func() {
		ui.Column(c).Width(520).MaxWidthPercent(100).Gap(8).Children(func() {
			ui.Text(c, locales.QuickOpen()).Bold()
			field := ui.TextInput(c.Key("quick-query"), &q.query).AutoFocus().AlignSelf(ui.Stretch)
			field.Placeholder(locales.QuickOpenHint()).Label(locales.QuickOpenHint())
			field.OnTextKey(func(k ui.TextKey) bool {
				if k.Mods != 0 || (k.Key != ui.KeyDown && k.Key != ui.KeyUp && k.Key != ui.KeyEnter) {
					return false
				}
				if text := k.Text(); q.matched != text {
					q.match(text)
				}
				if len(q.results) == 0 {
					return false
				}
				switch k.Key {
				case ui.KeyDown:
					q.selected = min(q.selected+1, len(q.results)-1)
				case ui.KeyUp:
					q.selected = max(q.selected-1, 0)
				case ui.KeyEnter:
					e.chooseQuick(q.results[q.selected].path)
					return true
				}
				q.reveal = true
				return true
			})
			if q.matched != q.query {
				q.match(q.query)
			}
			switch {
			case q.pending:
				ui.Text(c, locales.Searching()).FontSize(13).TextColor(t.TextMuted)
			case len(q.results) == 0:
				msg := locales.NoMatchingFiles()
				if q.failed {
					msg = locales.SearchUnavailable()
				}
				ui.Text(c, msg).FontSize(13).TextColor(t.TextMuted)
			default:
				e.quickResults(c, t)
			}
		})
	})
}

func (e *Editor) quickResults(c *ui.Context, t *ui.Theme) {
	q := &e.quick
	ui.Scroll(c).MaxHeight(280).MaxHeightPercent(75).Children(func() {
		for i, file := range q.results {
			row := ui.ButtonBase(c.Key(file.path)).AlignSelf(ui.Stretch).Justify(ui.Start).Padding(6, 10).Radius(5).
				OnClick(func() { e.chooseQuick(file.path) })
			switch {
			case i == q.selected:
				row.Background(t.Accent.Alpha(0.14))
				if q.reveal {
					row.ScrollIntoView()
					q.reveal = false
				}
			case row.Hovered():
				row.Background(t.SurfaceHover)
			}
			row.Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, file.name).FontSize(14).MaxLines(1).Ellipsis("…")
					if file.folder != "" {
						ui.Text(c, file.folder).FontSize(11).TextColor(t.TextMuted).MaxLines(1).Ellipsis("…")
					}
				})
			})
		}
	})
	if q.limited {
		ui.Text(c, locales.QuickOpenNarrow()).FontSize(12).TextColor(t.TextMuted)
	}
}

func (e *Editor) chooseQuick(path string) {
	e.quick.reset()
	if path != e.path() && e.sh.Open != nil {
		e.sh.Open(e.win, path)
	}
}
