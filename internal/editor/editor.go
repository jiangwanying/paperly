// Package editor shows a document and edits it a block at a time: the block
// the caret is in shows its source, and the others show what they become.
package editor

import (
	"paperly/locales"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"

	"paperly/internal/doc"
)

// Editor is one window's view of a document. Its fields are read and
// changed on the main thread, by the view and by the commands.
type Editor struct {
	doc          *doc.Doc
	sh           *Shared
	md           markdown.Options
	previewDoc   *parser.Document
	footnoteJump int
	mdBase       *markdown.Theme // the document's own theme, before the find color
	mdMark       *markdown.Theme // and with it, while the find bar is open
	ui           *ui.Theme
	style        int // the Shared.Style the themes were built for
	win          *mygo.Window
	file         *mygo.Document[string] // nil when the editor shows a document of its own

	svc         ui.Services    // the window's clipboard and files, from the last frame
	findOpen    bool           // the find bar shows
	findReplace bool           // and its replacement field
	findText    string         // what it looks for
	replaceText string         // and what it writes in place
	findCase    bool           // matches the case of the text
	findWord    bool           // matches whole words
	hits        []doc.Hit      // where the text is found
	hitAt       int            // the match the bar stands on
	marked      map[int]string // blocks with their matches wrapped, by block
	markedRev   uint64         // the document revision they were written for
	markCol     ui.Color       // the color <mark> was painted in

	source         bool   // the whole document shows as its source
	sourceText     string // that source, while it is written
	mdDir          string // the folder the image loader was made for
	active         int    // the block being edited, -1 when none
	pending        bool   // writing a block the document does not have yet
	at             int    // where that block goes, a byte offset in the source
	draft          string
	draftSpan      doc.Span // exact bytes written, including trailing markers the parser omits
	draftRev       uint64
	selA           int // the selection of the text input, in runes, as of the last frame
	selB           int
	wrote          int // where the text just committed ends, in bytes
	selectionAfter *textSelection
	caret          int    // the rune to put the input's caret at once, -1 for none
	itemLine       int    // the item of a list being written, -1 for whole-block mode
	lineDraft      string // that item's source, which its input holds
	itemCaret      int    // the rune to put that input's caret at once, -1 for none

	desc      []histEntry // what the document was, for undo
	redoStack []snapshot  // and what undo took away, for redo

	scroll   ui.ScrollState
	pageH    float32         // the room the page has, from the last frame
	pageW    float32         // and its width
	tops     map[int]float32 // where each block starts, in the page, from the last frame
	scrollTo int             // the block to bring into view, -1 for none

	filesDir   string     // the folder the file list shows
	files      []fileItem // the Markdown files in it
	filesOrder FileSort
	filesAt    time.Time       // when they were read
	collapsed  map[string]bool // the folders of the tree that are closed
	folded     map[int]bool    // the headings of the outline that are closed
	filtering  bool            // the panel's search field shows
	filter     string          // what the panel is filtered by

	tedit      TreeEdit
	search     folderSearch
	quick      quickOpen
	headings   []documentHeading
	headingRev uint64

	testAsk   func(string) bool // a test's answer to the delete dialog
	testAlert func(error)       // a test's taking of the error dialog
	dbg       string            // a test's window on the merge's stages

	zoomAddr  string // the picture the veil over the page shows
	zoomCache map[string]ui.ImageSource

	tbl              table           // the table being written, when the block is one
	heights          map[int]float32 // how tall each block was, from the frame it was laid out
	cullN            int             // the block count those heights belong to
	cullW            float32         // the text measure they were taken at
	cullSize         float32         // the font size they were taken at
	laid             int             // blocks laid out, for the tests to watch
	lastBlock        int             // the block the pointer last stood on, -1 for none
	canvasY          float32         // where the pointer last was over the page, in its own coordinates
	testMod          ui.Modifiers    // a modifier a test holds, the pointer's presses carrying none
	pageEdit         pageEditing
	selectionMap     []mdSeg
	selectionMapRev  uint64
	selectionMapMath bool
	followedPageLink bool
	pageSel          int                 // the parts of the page's selection, from the last frame
	selMode          bool                // the page is selecting, as of this frame
	mathCache        map[mathKey]mathPic // the formulas drawn, by their TeX
	mathText         ui.Color            // the color the page's text has, for its formulas
	dbgPress         bool
	dbgSel           string

	focusMode, typewriterMode          bool
	followedCaret                      caretPosition
	taskEdit                           *taskChange
	mermaidCharts                      map[string]mermaidPreview
	mermaidBase                        int // beginning of the Markdown slice being rendered
	sourceHead                         int // caret in source mode, in runes
	pendingImageDrop                   imageDrop
	remoteImages                       remoteImageCache
	printImages                        map[string]ui.ImageSource
	codeLanguage, codeLanguageSource   string
	draftPairs, itemPairs, sourcePairs pairInput
	sourceA                            int
	inputAnchor, inputHead             int
	inputHistory                       *savedInputSelection
	sourceSelection                    *textSelection
	printWidth                         float32 // page width when rendering a PDF
}

// New shows d in the look sh describes.
func New(d *doc.Doc, sh *Shared) *Editor {
	e := &Editor{doc: d, sh: sh, active: -1, scrollTo: -1, pageH: 600, caret: -1,
		itemLine: -1, itemCaret: -1, lastBlock: -1,
		tops: map[int]float32{}, marked: map[int]string{}, heights: map[int]float32{},
		tbl: table{focusR: -1, focusC: -1}}
	d.OnChange(e.documentChanged)
	return e
}

// Attach gives the editor the window that shows it and the document it
// saves to, for the status of the file. A document of its own leaves file
// nil.
func (e *Editor) Attach(win *mygo.Window, file *mygo.Document[string]) {
	e.win, e.file = win, file
	if win != nil {
		win.OnClosed(func() {
			e.search.reset()
			e.quick.reset()
		})
	}
}

// documentChanged is the common path for typing, structural edits and
// history. MyGo saves and backs up the content passed to Set, including
// changes in a block that has not been committed yet.
func (e *Editor) documentChanged(src string) {
	e.inputHistory = nil
	if e.pageSel != 0 {
		e.clearPageRange()
	}
	if e.file != nil && e.file.Content() != src {
		e.file.Set(src)
	}
	if e.source {
		e.sourceText = src
	}
	e.refind()
}

// Reload follows a revert or a disk change accepted by MyGo. A dirty
// document is handled by MyGo's conflict resolution before this callback.
func (e *Editor) Reload(src string) {
	e.clearPageRange()
	e.Cancel()
	e.desc, e.redoStack = nil, nil
	e.caret, e.selA, e.selB = -1, 0, 0
	e.scrollTo, e.lastBlock = -1, -1
	clear(e.heights)
	clear(e.tops)
	e.doc.SetSource(src)
	if e.source {
		e.sourceText = src
	}
}

// Path is the file the editor shows, or empty when it has none.
func (e *Editor) Path() string { return e.path() }

// Doc is the document the editor shows.
func (e *Editor) Doc() *doc.Doc { return e.doc }

// Shared is the look and the settings every window of the app draws with.
func (e *Editor) Shared() *Shared { return e.sh }

// Active is the block being edited, or -1.
func (e *Editor) Active() int { return e.active }

// Editing reports whether a block is being written, a new one included.
func (e *Editor) Editing() bool { return e.editing() }

func (e *Editor) editing() bool { return e.active >= 0 || e.pending }

// Draft is the source of the block being written.
func (e *Editor) Draft() string { return e.draft }

// Pending reports whether the block being written is new.
func (e *Editor) Pending() bool { return e.pending }

// Activate turns a rendered block into its source, in place.
func (e *Editor) Activate(i int) {
	if _, ok := e.doc.Block(i); !ok {
		return
	}
	if e.editing() {
		e.Commit()
	}
	b, ok := e.doc.Block(i)
	if !ok {
		return
	}
	e.active, e.pending = i, false
	e.lastBlock = i
	e.loadDraft(b)
	e.itemLine, e.lineDraft, e.itemCaret = -1, "", -1
	e.resetTable()
	if b.Kind == parser.Table {
		e.startTable(e.draft)
	}
	if e.itemsMode() {
		e.itemLine, e.lineDraft, e.itemCaret = 0, linesOf(e.draft)[0], 0
	}
}

// loadDraft keeps line endings that belong to the file outside the input.
func (e *Editor) loadDraft(b doc.Block) {
	e.draft = strings.TrimRight(e.doc.Source()[b.Start:b.End], "\r\n")
	e.trackDraft(b.Start)
}

func (e *Editor) trackDraft(start int) {
	e.draftSpan = doc.Span{Start: start, End: start + len(e.draft)}
	e.draftRev = e.doc.Revision()
}

func (e *Editor) editSpan(b doc.Block) doc.Span {
	// Leading indentation can move the parsed start inside the draft.
	if e.draftRev == e.doc.Revision() && e.draftSpan.Start <= b.Start && b.Start < e.draftSpan.End {
		return e.draftSpan
	}
	return b.Span
}

// StartParagraph writes a new block after the last one, as a click in the
// empty room below the text does. The block joins the document when what was
// written is kept: an empty one leaves no trace.
func (e *Editor) StartParagraph() {
	e.startAt(len(e.doc.Source()))
}

// InsertAfter writes a new block below block i. What is being written is
// committed first, so that the room the commit leaves is counted in the
// offset the new block goes to.
func (e *Editor) InsertAfter(i int) {
	e.startAfter(i)
}

// startAfter is where the block below block i goes, once what is being
// written has joined the document: the commit can move the room the block
// has, by a trailing break it trims or a span it rewrites.
func (e *Editor) startAfter(i int) {
	if e.editing() {
		e.Commit()
	}
	b, ok := e.doc.Block(i)
	if !ok {
		e.StartParagraph()
		return
	}
	e.startAt(b.End)
}

// insertAt writes text in a block of its own at the byte offset at: the
// end of the room a click or a menu was opened on. Empty text just leaves
// the caret there, for a paragraph to be written.
func (e *Editor) insertAt(at int, text string) {
	e.startAt(at)
	if text == "" {
		return
	}
	e.draft = text
	e.Commit()
}

// insertAtY is where a block put in the empty room at y goes: below the
// block the room is beside, above the first one, and at the end below the
// last.
func (e *Editor) insertAtY(y float32) int {
	i := e.blockNear(y)
	if i < 0 {
		return 0
	}
	if i == e.doc.Len()-1 {
		return len(e.doc.Source())
	}
	if b, ok := e.doc.Block(i); ok {
		return b.End
	}
	return len(e.doc.Source())
}

// blockNear is the block whose room holds the page's y, or the one nearest
// to it. It is -1 above the first block, and for a document with none.
func (e *Editor) blockNear(y float32) int {
	if e.doc.Len() == 0 {
		return -1
	}
	if top, ok := e.tops[0]; ok {
		if h, ok := e.heights[0]; ok && h > 0 && y < top {
			return -1
		}
	}
	best, bestD := -1, float32(0)
	for i := range e.doc.Blocks() {
		top, ok := e.tops[i]
		h := e.heights[i]
		if !ok || h <= 0 {
			continue
		}
		if y >= top && y < top+h {
			return i
		}
		d := top - y
		if y >= top+h {
			d = y - top - h
		}
		if best < 0 || d < bestD {
			best, bestD = i, d
		}
	}
	return best
}

func (e *Editor) startAt(at int) {
	if e.pending && e.at == at {
		return
	}
	if e.editing() {
		e.Commit()
	}
	if at < 0 {
		at = 0
	}
	if n := len(e.doc.Source()); at > n {
		at = n
	}
	e.active, e.pending, e.at, e.draft = -1, true, at, ""
	e.resetItem()
}

// Cancel drops the block being written.
func (e *Editor) Cancel() {
	e.inputHistory = nil
	e.inputAnchor, e.inputHead = 0, 0
	e.followedCaret = caretPosition{}
	e.selectionAfter = nil
	e.draftSpan = doc.Span{}
	e.active, e.pending, e.draft = -1, false, ""
	e.resetItem()
	e.resetTable()
}

// sync writes the draft into the document as it is typed, without leaving
// the block being written, so that the file is never behind the screen: a
// save while writing keeps what was written.
func (e *Editor) sync() {
	if e.pending {
		if strings.TrimSpace(e.draft) == "" {
			return
		}
		e.record()
		out, start := insertBlock(e.doc.Source(), e.at, e.draft)
		e.doc.SetSource(out)
		e.trackDraft(start)
		e.wrote = start + len(e.draft)
		e.pending = false
		e.active = e.doc.BlockAt(start)
		if e.active < 0 {
			// The first bytes can be indentation outside the parsed block.
			e.active = e.doc.BlockAt(e.wrote - 1)
		}
		return
	}
	if e.active < 0 {
		return
	}
	b, ok := e.doc.Block(e.active)
	if !ok {
		return
	}
	span := e.editSpan(b)
	if e.doc.Source()[span.Start:span.End] == e.draft {
		return
	}
	e.record()
	// An empty block is one the parser holds as nothing — a heading whose #
	// was deleted again. Its room in the source goes with it, and writing
	// goes on in a fresh paragraph here.
	if e.draft == "" && b.Start == b.End {
		src := e.doc.Source()
		prevEnd, nextStart := 0, len(src)
		if e.active > 0 {
			if pb, ok := e.doc.Block(e.active - 1); ok {
				prevEnd = pb.End
			}
		}
		if nb2, ok := e.doc.Block(e.active + 1); ok {
			nextStart = nb2.Start
		}
		sep := ""
		if prevEnd > 0 && nextStart < len(src) {
			sep = "\n\n"
		}
		e.doc.SetSource(src[:prevEnd] + sep + src[nextStart:])
		e.active, e.pending, e.at = -1, true, prevEnd
		e.resetItem()
		return
	}
	e.doc.Replace(span, e.draft)
	e.trackDraft(span.Start)
	if e.draft == "" {
		e.active, e.pending, e.at = -1, true, span.Start
		e.resetItem()
		return
	}
	nb, ok := e.doc.Block(e.active)
	if !ok {
		// The block went away with its text: keep writing where it was, as
		// a block the document will take again with the next character.
		e.active, e.pending, e.at = -1, true, b.Start
		e.resetItem()
		return
	}
	// The parser cuts the trailing spaces of a last line off its block, so
	// a "- " just typed ends the span before the draft ends: what counts is
	// the text without that trailing room.
	if strings.TrimRight(e.doc.Source()[nb.Start:nb.End], " \t\n") != strings.TrimRight(e.draft, " \t\n") {
		// The parser holds less than the draft when a line it has no room
		// for is still being written — an empty "2. " or "> " under a list
		// or a quote: keep writing, and the text that follows makes the
		// line a real one.
		end := e.draftSpan.End
		if nb.End <= end {
			return
		}
		// The text became more than one block, or joined its neighbour: the
		// block the caret is in now is the one holding the end of it, and
		// that is where writing goes on.
		if idx := e.doc.BlockAt(end - 1); idx >= 0 && end > span.Start {
			last, _ := e.doc.Block(idx)
			if idx != e.active {
				e.active = idx
				e.loadDraft(last)
				e.resyncItem()
				return
			}
			// If the parser joined adjacent text, leave the neighbour
			// untouched. Future edits replace only the bytes we wrote.
			return
		}
		// The text ended in blank lines, as two Returns at the end do: the
		// next character starts a paragraph right there.
		e.active, e.pending, e.at, e.draft = -1, true, end, ""
		e.wrote = e.at
		e.resetItem()
	}
}

// Commit writes the edited source back into the document, which parses
// again from the block before the change. A new block with nothing in it is
// dropped rather than added.
func (e *Editor) Commit() {
	defer e.endTyping()
	if e.pending {
		text := strings.TrimSpace(e.draft)
		if text != "" {
			e.record()
			out, start := insertBlock(e.doc.Source(), e.at, text)
			e.doc.SetSource(out)
			e.wrote = start + len(text)
		}
		e.Cancel()
		return
	}
	if b, ok := e.doc.Block(e.active); ok {
		span := e.editSpan(b)
		text := e.draft
		if e.doc.Source()[span.Start:span.End] != text {
			e.record()
			e.doc.Replace(span, text)
		}
		e.wrote = span.Start + len(text)
	}
	e.Cancel()
}

// insertBlock puts text into src as a paragraph of its own at the byte at,
// set apart from its neighbours by a blank line, and keeping the blank
// lines the writer left around it: Return on an empty paragraph makes
// another, and what is written under them stays under them. It returns the
// source and where the text starts.
func insertBlock(src string, at int, text string) (string, int) {
	at = min(max(at, 0), len(src))
	before, after := src[:at], src[at:]
	if t := strings.TrimRight(before, "\n"); before != "" && len(before)-len(t) < 2 {
		before = t + "\n\n"
	}
	if t := strings.TrimLeft(after, "\n"); after != "" && len(after)-len(t) < 2 {
		after = "\n\n" + t
	}
	return before + text + after, len(before)
}

// splitAtCaret ends the block where the caret is and starts the next one
// there, as Return does in Typora: the paragraph appears under the caret,
// not at the end of the document. Return on an empty paragraph leaves a
// blank line under it, and another for each Return after that. Return at
// the end of a list item or a quote continues it with its marker, and an
// ordered one counts up; on a marker with nothing after it, it leaves the
// list; in the middle of an item, it splits it in two, both of them items.
// Return after ``` or ```lang opens the body of a code block, and inside
// one it adds a line to the code.
func (e *Editor) splitAtCaret() {
	if e.pending && strings.TrimSpace(e.draft) == "" {
		e.blankLine()
		return
	}
	// The selection of the input counts runes of what it holds: the whole
	// draft in whole-block writing, one item of it in item writing.
	sel := e.selInDraftA()
	at := doc.ByteOffset(e.draft, sel)
	// Return inside a code block adds a line to it: the fence is part of
	// the draft, so the line stays in the code.
	fenced := strings.TrimLeft(e.draft, " \t")
	if strings.Contains(e.draft, "\n") && (strings.HasPrefix(fenced, "```") || strings.HasPrefix(fenced, "~~~")) {
		end := doc.ByteOffset(e.draft, e.selInDraftB())
		e.draft = e.draft[:at] + "\n" + e.draft[end:]
		e.sync()
		e.caret = doc.RuneOffset(e.draft, at+1)
		return
	}
	// Return inside a formula adds a line to its TeX, as it does in a code
	// block: the fences go with the draft.
	if strings.Contains(e.draft, "\n") && strings.HasPrefix(strings.TrimLeft(e.draft, " \t"), "$$") {
		e.draft = e.draft[:at] + "\n" + e.draft[at:]
		e.sync()
		e.caret = doc.RuneOffset(e.draft, at+1)
		return
	}
	// Return after $$ on a line of its own opens a formula, with the caret
	// inside it.
	if strings.TrimSpace(e.draft) == "$$" {
		e.record()
		e.draft = "$$\n\n$$"
		e.sync()
		e.caret = doc.RuneOffset(e.draft, 3)
		return
	}
	// Return after ``` or ```lang on a line of its own opens the body of a
	// code block, with the caret inside it.
	if m := reFence.FindStringSubmatch(strings.TrimSpace(e.draft)); m != nil {
		e.record()
		e.draft = "```" + m[1] + "\n\n```"
		e.sync()
		e.caret = doc.RuneOffset(e.draft, len("```"+m[1])+1)
		return
	}
	// The line the caret is on, and the marker it opens with, if any.
	ls := strings.LastIndexByte(e.draft[:at], '\n') + 1
	le := len(e.draft)
	if i := strings.IndexByte(e.draft[ls:], '\n'); i >= 0 {
		le = ls + i
	}
	line := e.draft[ls:le]
	kind, quote, mark, num, marked := listMark(line)
	if marked {
		// Return on a bare marker leaves the list or quote. The line
		// offsets are relative to the draft, not the whole document.
		if strings.TrimSpace(line[len(mark):]) == "" && at >= ls+len(mark) {
			b, ok := e.doc.Block(e.active)
			if !ok {
				return
			}
			e.record()
			cut := b.Start + ls
			if ls > 0 {
				cut-- // the break before the line goes with it
			}
			e.doc.Replace(doc.Span{Start: cut, End: b.Start + le}, "")
			e.active, e.pending, e.at, e.draft = -1, true, cut, ""
			e.resetItem()

			return
		}
		next := nextMark(kind, quote, mark, num)
		// Return at the end of an item continues it: the marker opens the
		// next one, where the caret waits.
		if at == le {
			e.record()
			e.draft = e.draft[:le] + "\n" + next + e.draft[le:]
			e.sync()
			e.caret = doc.RuneOffset(e.draft, le) + 1 + doc.RuneLen(next)
			e.refocusItem()
			return
		}
		// Return in the middle of an item splits it in two, both of them
		// items.
		if at >= ls+len(mark) {
			e.record()
			e.draft = e.draft[:at] + "\n" + next + e.draft[at:]
			e.sync()
			e.caret = doc.RuneOffset(e.draft, at) + 1 + doc.RuneLen(next)
			e.refocusItem()
			return
		}
	}
	start := sel
	mid := doc.ByteOffset(e.draft, start)
	before, after := e.draft[:mid], e.draft[mid:]
	e.draft = before
	e.Commit()
	e.startAt(e.wrote)
	e.draft = strings.TrimLeft(after, "\n")
	if strings.TrimSpace(e.draft) != "" {
		e.sync()
	}
}

// blankLine writes a blank line where the new paragraph is, so that Return
// on an empty one makes another, as Typora does: the caret moves down a
// line and the line stays in the file.
func (e *Editor) blankLine() {
	src := e.doc.Source()
	at := min(max(e.at, 0), len(src))
	from := 0
	if i := e.pendingAfter(); i >= 0 {
		if b, ok := e.doc.Block(i); ok {
			from = b.End
		}
	}
	// A paragraph is set apart by a blank line already: the first Return
	// writes both its breaks, and each Return after that writes one more.
	add := 3 - strings.Count(src[from:at], "\n")
	if add < 1 {
		add = 1
	}
	e.record()
	e.doc.SetSource(src[:at] + strings.Repeat("\n", add) + src[at:])
	e.at = at + add
}

// snapshot is the editor as it was before a change: the document, and where
// writing was.
type snapshot struct {
	src     string
	active  int
	pending bool
	at      int
	input   *savedInputSelection
	page    *savedPageSelection
}

// histEntry is a snapshot with what the step after it is joined to: the steps
// of one block, in a row, undo together as a word typed does.
type histEntry struct {
	snapshot
	block int
	when  time.Time
}

// snapshot is the editor as it stands.
func (e *Editor) snapshot() snapshot {
	s := snapshot{src: e.doc.Source(), active: e.active, pending: e.pending, at: e.at}
	s.input = e.savedInput()
	s.page = e.savedPage()
	return s
}

// endTyping separates a command or a mode switch from a run of typing.
func (e *Editor) endTyping() {
	if n := len(e.desc); n > 0 {
		e.desc[n-1].when = time.Time{}
	}
}

// record keeps the state before a change, so that undo can put it back. Steps
// of the same block in a row are one step, so that a word typed is undone at
// once rather than a letter at a time.
func (e *Editor) record() {
	n := e.snapshot()
	if prior := e.inputHistory; prior != nil && n.input != nil && prior.revision == e.doc.Revision() &&
		prior.active == n.input.active && prior.item == n.input.item && prior.source == n.input.source {
		n.input = prior
	}
	e.inputHistory = nil
	if k := len(e.desc); k > 0 {
		last := &e.desc[k-1]
		// Saving ends a typing group, even when the writer immediately
		// continues in the same field. Undo can then return to disk.
		if last.block == n.active && time.Since(last.when) < 900*time.Millisecond &&
			(e.file == nil || e.file.IsEdited() || last.src == n.src) {
			last.when = time.Now()
			e.redoStack = e.redoStack[:0]
			return
		}
	}
	e.desc = append(e.desc, histEntry{snapshot: n, block: n.active, when: time.Now()})
	if len(e.desc) > 200 {
		e.desc = e.desc[1:]
	}
	e.redoStack = e.redoStack[:0]
}

// Undo puts the document back as it was before the last change.
func (e *Editor) Undo() {
	for len(e.desc) > 0 {
		last := e.desc[len(e.desc)-1]
		e.desc = e.desc[:len(e.desc)-1]
		if last.src == e.doc.Source() {
			continue
		}
		e.redoStack = append(e.redoStack, e.snapshot())
		e.restore(last.snapshot)
		return
	}
}

// Redo puts back what Undo took away.
func (e *Editor) Redo() {
	for len(e.redoStack) > 0 {
		n := len(e.redoStack) - 1
		last := e.redoStack[n]
		e.redoStack = e.redoStack[:n]
		if last.src == e.doc.Source() {
			continue
		}
		e.desc = append(e.desc, histEntry{snapshot: e.snapshot(), block: e.active, when: time.Now()})
		e.restore(last)
		return
	}
}

// restore puts the document and the writing back as s has them: the block
// being written shows its text again, from the restored source.
func (e *Editor) restore(s snapshot) {
	e.clearPageRange()
	e.endTyping()
	e.Cancel()
	e.caret, e.selA, e.selB = -1, 0, 0
	e.doc.SetSource(s.src)
	e.draftPairs, e.itemPairs, e.sourcePairs = pairInput{}, pairInput{}, pairInput{}
	if e.source {
		if s.input != nil && s.input.source {
			e.sourceSelection = &textSelection{s.input.anchor, s.input.head}
		} else if s.page != nil {
			r := s.page.rangeAt.span
			e.sourceSelection = &textSelection{doc.RuneOffset(s.src, r.Start), doc.RuneOffset(s.src, r.End)}
		}
		return
	}
	if s.page != nil {
		e.restorePage(s.page)
		return
	}
	if s.pending {
		e.startAt(s.at)
	} else if s.active >= 0 {
		e.Activate(s.active)
	}
	e.restoreInput(s.input)
}

// DeleteBlock takes a block out of the document, and the blank lines around
// it, so that it leaves no empty paragraph behind.
func (e *Editor) DeleteBlock(i int) {
	// A paragraph that is not in the document yet — the one a click in the
	// empty room opened — goes by being dropped, not by being cut out.
	if i < 0 {
		if e.pending {
			e.Cancel()
		}
		return
	}
	b, ok := e.doc.Block(i)
	if !ok {
		return
	}
	if e.active >= i || e.pending {
		e.Cancel()
	}
	src := e.doc.Source()
	s := b.Span
	if s.End < len(src) {
		for s.End < len(src) && src[s.End] == '\n' {
			s.End++
		}
	} else {
		for s.Start > 0 && src[s.Start-1] == '\n' {
			s.Start--
		}
	}
	e.endTyping()
	e.record()
	e.doc.Replace(s, "")
	e.endTyping()
}

// The commands of the menu bar and the context menu. Those that rewrite a
// block need one being written; the ones the context menu runs take the
// block they were opened on.

// SetHeading makes the block being written a heading of level 1 to 6, or a
// paragraph for 0.
func (e *Editor) SetHeading(level int) {
	e.apply(func(src string) string { return doc.SetHeading(src, level) })
}

// ToggleQuote quotes the block being written, or unquotes it.
func (e *Editor) ToggleQuote() { e.apply(doc.ToggleQuote) }

// ToggleList makes the block being written a list, or takes the list off it.
func (e *Editor) ToggleList(kind doc.ListKind) {
	e.apply(func(src string) string { return doc.ToggleList(src, kind) })
}

// ToggleCode puts the block being written in a code fence, or takes it out.
func (e *Editor) ToggleCode() { e.apply(doc.ToggleCode) }

// Bold, Italic, InlineCode, Strike and Highlight put their marks around the
// selection, or take them off when it already has them.
func (e *Editor) Bold()       { e.mark("**") }
func (e *Editor) Italic()     { e.mark("*") }
func (e *Editor) InlineCode() { e.mark("`") }
func (e *Editor) Strike()     { e.mark("~~") }
func (e *Editor) Highlight()  { e.mark("==") }

// Underline and Link wrap the selection in marks of two halves, as HTML's
// and a link's are.
func (e *Editor) Underline() { e.markPair("<u>", "</u>") }
func (e *Editor) Link()      { e.markPair("[", "](url)") }

func (e *Editor) markPair(open, close string) {
	if !e.editing() || e.tbl.on {
		return
	}
	nt, a, b := doc.WrapPair(e.draft, e.selInDraftA(), e.selInDraftB(), open, close)
	e.draft = nt
	e.afterItemEdit(b)
	_ = a
}

// ClearStyle takes the inline marks off the block being written.
func (e *Editor) ClearStyle() { e.apply(doc.StripInline) }

// PromoteHeading raises the heading being written a level, DemoteHeading
// lowers it.
func (e *Editor) PromoteHeading() { e.apply(doc.PromoteHeading) }
func (e *Editor) DemoteHeading()  { e.apply(doc.DemoteHeading) }

func (e *Editor) mark(m string) {
	if !e.editing() || e.tbl.on {
		return
	}
	nt, _, b := doc.Wrap(e.draft, e.selInDraftA(), e.selInDraftB(), m)
	e.draft = nt
	e.afterItemEdit(b)
}

// apply rewrites the block being written.
func (e *Editor) apply(fn func(string) string) {
	if e.editing() && !e.tbl.on {
		e.endTyping()
		e.draft = fn(e.draft)
		e.sync()
		e.resyncItem()
		e.endTyping()
	}
}

// selInDraftA and selInDraftB are the selection the input holds, counted
// from the start of the draft: item writing counts them from its own item.
func (e *Editor) selInDraftA() int {
	if e.itemLine >= 0 {
		return e.selA + e.lineStartRune(e.itemLine)
	}
	return e.selA
}

func (e *Editor) selInDraftB() int {
	if e.itemLine >= 0 {
		return e.selB + e.lineStartRune(e.itemLine)
	}
	return e.selB
}

// afterItemEdit follows a change made to the draft from outside the input:
// the caret it names moves into the item that now holds it, and the
// document takes the draft at once.
func (e *Editor) afterItemEdit(endRune int) {
	e.endTyping()
	e.caret = endRune
	e.refocusItem()
	e.sync()
	e.resyncItem()
	e.endTyping()
}

// applyTo rewrites block i, whether it is being written or not.
func (e *Editor) applyTo(i int, fn func(string) string) {
	if i < 0 || e.active == i {
		e.apply(fn)
		return
	}
	b, ok := e.doc.Block(i)
	if !ok {
		return
	}
	src := e.doc.Source()[b.Start:b.End]
	if text := fn(src); text != src {
		e.endTyping()
		e.record()
		e.doc.Replace(b.Span, text)
		e.endTyping()
	}
}

// ToggleSidebar shows the panel at the left, or hides it.
func (e *Editor) ToggleSidebar() { e.sh.Toggle() }

// ShowSide opens one of the panels at the left.
func (e *Editor) ShowSide(m SideMode) { e.sh.Show(m) }

// ensureTheme builds the page's look and the view's options—the theme, the
// formula renderers, the syntax the text is read with—once for each style,
// and answers the theme of the frame. The export draws pages without a
// window, and asks for the same look here.
func (e *Editor) ensureTheme(c *ui.Context) *ui.Theme {
	t := e.sh.Look(c.Theme())
	e.mathText = t.Text
	if e.ui == nil || e.style != e.sh.Style {
		md, ut := documentTheme(t, e.sh)
		e.style = e.sh.Style
		// The view leaves the pointer alone: a click on a paragraph enters
		// editing rather than starting a selection of its own.
		e.md = markdown.Options{
			Theme: md, ShareSelection: true, WrapCode: e.sh.WrapCode,
			Code: map[string]func(*ui.Context, *markdown.CodeBlockView){"mermaid": e.mermaidBlock},
		}
		clear(e.mermaidCharts)
		if e.sh.Math {
			// A formula is drawn as a picture by internal/math, at the
			// size and color the page has it in. $x$ within a line of
			// text is an object of the text, set at the size of the words
			// around it.
			e.md.Math = func(c *ui.Context, tex string) { e.mathBlock(c, tex) }
			e.md.InlineMath = func(tex string, size float32) (markdown.InlineObject, bool) {
				return e.inlineMath(tex, size)
			}
			// TeX between single dollars, as $x^2$, is math: without the
			// extension the dollars read as ordinary characters.
			e.md.Extensions = parser.Default | parser.ExtDollarMath
		} else {
			// The formulas show as their TeX, and the dollars stay dollars.
			e.md.Extensions = parser.Default
		}
		e.md.EnableFrontmatter()
		e.md.Extensions &^= parser.ExtFrontmatter // enabled only for the actual metadata block
		e.mdBase, e.mdMark = md, nil
		e.ui = ut
	}
	return t
}

// View builds the window: the panel at the left if one shows, the page, and
// the bar under it.
func (e *Editor) View(c *ui.Context) {
	if e.footnoteJump != 0 {
		if i, ok := e.doc.FootnoteBlock(e.footnoteJump); ok {
			e.scrollTo = i
		}
		e.footnoteJump = 0
	}
	defer e.applyTask(c)
	defer e.applyImageDrop(c)
	t := e.ensureTheme(c)
	e.markTheme()
	e.svc = c.Services()
	if (e.sh.Side != SideTree && e.sh.Side != SideList) || !e.filtering || strings.TrimSpace(e.filter) == "" {
		e.search.reset()
	}
	e.loadImages()
	// The reading view answers the pointer: links open what they name,
	// a picture of its own opens large over the page.
	e.followedPageLink = false
	e.md.OnLink = func(dest string) {
		e.followedPageLink = true
		e.openLink(c, dest)
	}
	e.md.Block = func(c *ui.Context, d *parser.Document, i int) bool {
		return e.zoomableBlock(c, d, i)
	}
	ui.Row(c).Fill().AlignItems(ui.Stretch).Background(t.Background).Children(func() {
		if e.sh.Side == SideNone {
			e.page(c, t)
			e.zoomOverlay(c)
			return
		}
		// The panel and the page share the window, with a divider the
		// pointer drags: the split takes SideWidth as the panel's width and
		// writes it back as the divider moves. A double click puts the
		// panel back at the width it opens with. The line is the theme's
		// own until the pointer takes it; the split draws the line it is
		// dragged by in the accent, which is black here rather than blue.
		// It is drawn with the theme around the split, and the panes take
		// the window's own inside.
		line := *t
		line.Accent = ui.RGBA(0, 0, 0, 1)
		if t.Dark {
			line.Accent = t.Text
		}
		ui.Themed(c, &line).Fill().Children(func() {
			sp := ui.Split(c, &e.sh.SideWidth,
				func() {
					ui.Themed(c, t).Fill().Children(func() { e.sidebar(c, t) })
				},
				func() {
					ui.Themed(c, t).Fill().Children(func() { e.page(c, t) })
				},
			).Fill().SplitReset(270)
			if sp.Changed() {
				e.sh.SideMoved()
			}
			e.zoomOverlay(c)
		})
	})
	e.quickOpenView(c, t)
}

// page is the document and the bar under it, with the button that opens the
// panel at the top right.
func (e *Editor) page(c *ui.Context, t *ui.Theme) {
	var page ui.Element
	ui.Column(c).Grow(1).Children(func() {
		ui.Column(c).Grow(1).Children(func() {
			if e.source {
				page = ui.Column(c).Grow(1)
				e.imageDropTarget(page, e.sourceImageInsertAt())
				page.Children(func() {
					e.sourceArea(c, t)
				})
			} else {
				page = ui.Scroll(c).TrackScroll(&e.scroll).Grow(1)
				page.Children(func() {
					e.canvas(c)
				})
			}
			// Typora puts the sidebar's button at the top right of the
			// window, over the page.
			e.sideToggle(c, t)
		})
		e.findBar(c, t)
		e.status(c, t)
	})
	if b := page.Bounds(); b.H > 0 && (b.H != e.pageH || b.W != e.pageW) {
		e.pageH, e.pageW = b.H, b.W
		c.AnimationFrame()
	}
}

// sideToggle is the small button at the top right of the page that shows
// and hides the panel, as Typora's is.
func (e *Editor) sideToggle(c *ui.Context, t *ui.Theme) {
	row := ui.Row(c).Absolute().Top(8).Right(12).Padding(6, 8).Radius(4)
	if row.Hovered() {
		row.Background(t.Text.Alpha(0.06))
	}
	col := t.TextMuted
	if e.sh.Side != SideNone {
		col = t.Text
	}
	row.OnClick(e.sh.Toggle)
	row.Children(func() {
		ui.Text(c, "☰").FontSize(16).TextColor(col)
	})
}

// canvas is the page: the blocks, the one being written, and the room below
// them, all of it ready to take a click.
func (e *Editor) canvas(c *ui.Context) {
	blocks := e.doc.Blocks()
	// The heights a frame measured hold until the blocks themselves change
	// — one added or taken away, the measure or the type size moved.
	if len(blocks) != e.cullN || e.cullW != e.measure() || e.cullSize != e.sh.Size {
		e.heights = map[int]float32{}
		e.cullN, e.cullW, e.cullSize = len(blocks), e.measure(), e.sh.Size
	}
	at := e.pendingAfter()
	var canvasRow ui.Element
	canvasRow = ui.Row(c).MinHeight(e.pageH).AlignItems(ui.Stretch)
	e.imageDropTarget(canvasRow, len(e.doc.Source()))
	// Where the pointer is over the page is read before anything is built:
	// a menu's function runs while the row is being built, and the room it
	// was opened on has to be known by then — the last frame's, if the
	// pointer has not moved since, and this one's when it has.
	if _, y, over := canvasRow.PointerPosition(); over {
		e.canvasY = y
	}
	// In selection mode the page is the text's: a click in the room around
	// it would start a paragraph and leave the mode, so the room waits. A
	// selection made outlasts the modifier, so that Copy still has it once
	// the key is let go; the click that drops the selection ends the mode.
	sel := e.selecting(c)
	e.selMode = sel

	// The page takes the click that no block took: the room between and
	// below them, and the margins either side of the text. A click on a
	// block never reaches it. The room tells where a block put in from
	// there goes, so that a click in the middle of the text does not leave
	// its paragraph at the end of it. While the page selects, the room
	// keeps still: a click there would start a paragraph and end the
	// selection the reader is making.
	room := func(el ui.Element) ui.Element {
		if sel {
			return el
		}
		return el.OnClick(func() { e.startAt(e.insertAtY(e.canvasY)) })
	}
	room(canvasRow).ContextMenu(func(m *ui.Menu) { e.canvasMenu(c, m, e.insertAtY(e.canvasY)) })
	canvasRow.Children(func() {
		room(ui.Box(c).Grow(1))
		// The key keeps the page's own state — the selection across its
		// blocks — from one frame to the next, which a column without one
		// would lose as the blocks around it came and went.
		hadSelection := e.pageSel != 0
		page := ui.Column(c.Key(e.pageEdit.key)).Width(e.measure()).Padding(28, 0).ObserveInput(e.observePage)
		page = e.selectable(page)
		page = page.ContextMenu(func(m *ui.Menu) { e.selectMenu(c, m, page) })
		if e.pageEdit.proxy {
			e.bindPageInput(page)
		}
		page.Children(func() {
			centerWriting := e.typewriterMode && e.editing()
			if centerWriting {
				e.imageDropTarget(ui.Box(c.Key("before-writing")).Height(e.pageH/2), 0)
			}
			if e.pending && at < 0 {
				e.blankRoom(c, 0, e.at, e.at)
				e.newBlock(c)
			}
			for i := range blocks {
				if i > 0 {
					prev, _ := e.doc.Block(i - 1)
					cur, _ := e.doc.Block(i)
					e.blankRoom(c, prev.End, cur.Start, cur.Start)
				}
				if e.culled(i) {
					// Far from the viewport: its room stays, its content
					// waits for a frame that can see it.
					ui.Box(c).Height(e.heights[i])
				} else {
					e.block(c, i)
				}
				if e.pending && at == i {
					if b, ok := e.doc.Block(i); ok {
						e.blankRoom(c, b.End, e.at, e.at)
					}
					e.newBlock(c)
				}
			}
			if !e.editing() && len(blocks) == 0 {
				// An empty document is just an empty page: the click
				// below puts the caret in its first paragraph.
				ui.Box(c).Height(24)
			}
			// The room under the last block takes a click too, and puts the
			// caret in a new paragraph at the end.
			bottom := float32(60)
			if centerWriting {
				bottom = max(bottom, e.pageH/2)
			}
			room(ui.Box(c).Grow(1).MinHeight(bottom))
			e.showPageComposition(c, page.Bounds())
		})
		e.commitPageSelection(c, page, hadSelection)
		room(ui.Box(c).Grow(1))
	})
}

// blankRoom is the room the blank lines between two places in the source
// ask for: one line of them is the blank line every paragraph has after it,
// the ones beyond it are the empty lines the writer made with Return. A
// click on them puts the caret at at, the end of them, so that Backspace
// takes them away again.
func (e *Editor) blankRoom(c *ui.Context, from, to, at int) {
	src := e.doc.Source()
	if from < 0 || to <= from || to > len(src) {
		return
	}
	n := strings.Count(src[from:to], "\n") - 2
	if n <= 0 {
		return
	}
	if n > 20 {
		n = 20
	}
	b := ui.Box(c).Height(float32(n) * e.sh.Size * e.sh.LineHeight).AlignSelf(ui.Stretch)
	if at >= 0 {
		e.imageDropTarget(b, at)
		if !e.selMode {
			b.OnClick(func() { e.startAt(at) })
		}
	}
}

// backspaceBlank takes one of the blank lines under the paragraph being
// written, so that the lines Return made can be taken away again: the caret
// stays where it is and the line above it goes.
func (e *Editor) backspaceBlank() bool {
	if !e.pending || strings.TrimSpace(e.draft) != "" {
		return false
	}
	src := e.doc.Source()
	at := min(max(e.at, 0), len(src))
	from := 0
	above := -1
	if i := e.pendingAfter(); i >= 0 {
		above = i
		if b, ok := e.doc.Block(i); ok {
			from = b.End
		}
	}
	if at-from > 2 && at > 0 && src[at-1] == '\n' {
		// A blank line above the caret goes, and the caret takes its place.
		e.record()
		e.doc.SetSource(src[:at-1] + src[at:])
		e.at = at - 1

		return true
	}
	// The separation between the neighbours is all that is left above the
	// caret, or the caret sits right at it: the empty line joins the block
	// above, and the caret waits at the end of it, as Typora's does. In a
	// list the writing goes on in its last item, the rest rendered as it
	// reads.
	if above >= 0 {
		b, ok := e.doc.Block(above)
		if !ok {
			return false
		}
		e.pending = false
		e.active = above
		e.loadDraft(b)
		e.caret = doc.RuneOffset(e.draft, len(e.draft))
		e.refocusItem()

		return true
	}
	if at > 0 && src[at-1] == '\n' {
		// The document starts here: the leading room goes, line by line.
		e.record()
		e.doc.SetSource(src[:at-1] + src[at:])
		e.at = at - 1

		return true
	}
	return false
}

// measure is how wide the text column is: as wide as the look asks for,
// unless the window or the panel leaves less room than that.
func (e *Editor) measure() float32 {
	w := e.sh.Measure
	if e.pageW > 0 {
		if max := e.pageW - 96; w > max {
			w = max
		}
	}
	if w < 240 {
		w = 240
	}
	return w
}

// pendingAfter is the block the new block goes after, -1 before the first.
// A block the parser holds as nothing takes no room of its own and is not
// the one the writing goes after.
func (e *Editor) pendingAfter() int {
	if !e.pending {
		return -1
	}
	idx := -1
	for i, b := range e.doc.Blocks() {
		if b.End > e.at {
			break
		}
		if b.End > b.Start {
			idx = i
		}
	}
	return idx
}

func (e *Editor) block(c *ui.Context, i int) {
	b, ok := e.doc.Block(i)
	if !ok {
		return
	}
	e.laid++
	if i == e.active {
		// The block being written shows at the size its syntax says: a
		// heading grows as the "# " is typed, and the markers fade. It sits
		// on the page as the text it becomes does, with no frame of its own.
		// A list writes by the item: the item the caret is in is the input,
		// and the others show as they will read.
		ut := *e.ui
		ut.FontSize = doc.BlockSize(e.draft) * e.sh.Size / 16
		col := ui.Column(c.Key(i)).Padding(e.above(i), 0).
			ContextMenu(func(m *ui.Menu) { e.blockMenu(c, m, i) })
		e.imageDropTarget(col, b.End)
		col.Children(func() {
			ui.Themed(c, &ut).Children(func() {
				switch {
				case e.tbl.on:
					e.editTable(c)
				case e.itemsMode():
					e.editItems(c, c.Theme())
				default:
					e.codeToolbar(c)
					e.editArea(c)
				}
			})
		})
		e.reveal(col, i)
		e.place(i, col)
		return
	}
	// The view takes no selection of its own (ShareSelection), so the click
	// and the menu of the block around it get the pointer.
	original := e.doc.Source()[b.Start:b.End]
	col := ui.Column(c.Key(i)).Padding(e.above(i), 0)
	if !e.selecting(c) && !e.previewTextBlock(b) {
		col.ContextMenu(func(m *ui.Menu) { e.blockMenu(c, m, i) })
	}
	if e.printWidth == 0 {
		col.ObserveInput(func(ev ui.InputEvent) { e.observeBlock(i, ev) })
		if e.pageEdit.whole {
			col.Background(c.Theme().Accent.Alpha(0.15))
		}
	}
	e.imageDropTarget(col, b.End)
	if e.focusMode && e.editing() {
		col.Opacity(0.45)
	}
	if !e.selecting(c) && !e.previewTextBlock(b) {
		// Clicking a block opens it for writing; while the selection
		// modifier is held the block keeps that to itself no longer, and
		// its text joins the page's selection.
		col = col.OnClick(func() { e.Activate(i) })
	}

	// A block a search lands in shows its words marked: the matches are
	// wrapped in <mark> in the source the view draws, in a paragraph, a
	// heading, an item, a quote or a cell alike. A block with no text to
	// wrap — a code block, a table's rules — is tinted as a whole instead.
	// A block left as it is shows its pictures, whose addresses are made as
	// Markdown takes them.
	var overlays []doc.Span
	if span, selected := e.pageSelectionSpan(i); selected {
		overlays = append(overlays, span)
	}
	src, marked := e.previewBlockSource(i, overlays...)
	if !marked {
		if len(overlays) > 0 {
			col.Background(c.Theme().Accent.Alpha(0.18))
		} else if any, _ := e.blockHit(i); any {
			col.Background(e.highlightColor().Alpha(0.12))
		}
	}
	col.Children(func() {
		if b.Kind == parser.Paragraph {
			if strings.EqualFold(strings.TrimSpace(original), tocMarker) {
				e.tocView(c)
				return
			}
			if picture, ok := readImageBlock(original); ok {
				e.drawImageBlock(c, picture)
				return
			}
		}
		if b.Kind == parser.FootnoteDefinition {
			e.footnoteView(c, b, original, src)
			return
		}
		if len(overlays) > 0 && marked {
			theme := e.md.Theme
			on := *theme
			on.Mark = c.Theme().Accent.Alpha(0.24)
			e.md.Theme = &on
			defer func() { e.md.Theme = theme }()
		}
		e.taskView(c, src, original, b.Start)
	})
	e.reveal(col, i)
	e.place(i, col)
}

// place records where a block was laid out and how tall it is, so that the
// frames that follow can leave it out and still keep the page as tall: the
// blocks below it move by however much it grew or shrank.
func (e *Editor) place(i int, col ui.Element) {
	b := col.Bounds()
	if b.H <= 0 {
		return
	}
	e.tops[i] = b.Y + e.scroll.Y
	old, had := e.heights[i]
	e.heights[i] = b.H
	if !had {
		return
	}
	d := b.H - old
	if d > 0.5 || d < -0.5 {
		for j := i + 1; j < e.cullN; j++ {
			if t, ok := e.tops[j]; ok {
				e.tops[j] = t + d
			}
		}
	}
}

// culled tells whether a block can stay out of this frame: it is far enough
// from the viewport, its height is known, and it is not the one being
// written or the one the page is being asked to show. A small document lays
// itself out whole, as it always did.
func (e *Editor) culled(i int) bool {
	if e.cullN < 60 || len(e.heights) < e.cullN || e.pageH <= 0 {
		return false
	}
	// A block left out of the frame takes its text with it, and a
	// selection running through it could not hold what it does not show:
	// while the page selects, every block is laid out.
	if e.selMode && !e.pageEdit.proxy {
		return false
	}
	h, known := e.heights[i]
	if !known || h <= 0 {
		return false
	}
	if i == e.active {
		return false
	}
	if e.scrollTo >= 0 && i >= e.scrollTo-2 && i <= e.scrollTo+2 {
		return false
	}
	top, known := e.tops[i]
	if !known {
		return false
	}
	// A viewport of room above and below: a block is laid out before it
	// can be seen, so scrolling does not show blank paper.
	topEdge := e.scroll.Y - e.pageH
	bottomEdge := e.scroll.Y + 2*e.pageH
	return top+h < topEdge || top > bottomEdge
}

// reveal brings a block into view when an outline click asked for it: the
// scroll has to be asked in the frame that lays the block out.
func (e *Editor) reveal(el ui.Element, i int) {
	if e.scrollTo != i {
		return
	}
	el.ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollStart})
	e.scrollTo = -1
}

// newBlock shows the block being written that the document does not have
// yet.
func (e *Editor) newBlock(c *ui.Context) {
	ut := *e.ui
	ut.FontSize = doc.BlockSize(e.draft) * e.sh.Size / 16
	col := ui.Column(c.Key("new")).Padding(e.above(len(e.doc.Blocks())), 0).
		ContextMenu(func(m *ui.Menu) { e.blockMenu(c, m, -1) })
	e.imageDropTarget(col, e.at)
	col.Children(func() {
		ui.Themed(c, &ut).Children(func() { e.editArea(c) })
	})
	e.reveal(col, e.doc.Len())
}

// editArea is the source of the block being written, at the size and weight
// its markers say. It draws no frame: the text is on the page as the render
// of it is.
func (e *Editor) editArea(c *ui.Context) {
	t := c.Theme()
	ta := ui.TextAreaBase(c.Key("edit"), &e.draft).Lines(1, e.editLineLimit()).Padding(0, 0).AutoFocus()
	ta.Label(locales.EditArea())
	ta.Border(0, ui.Color{})
	ta.Background(ui.Color{})
	ta.FocusRing(false)
	// Typora's menu, with the input's own cut, copy and paste in front.
	ta.ContextMenu(func(m *ui.Menu) { e.editMenu(c, m, e.active) })
	// A paste of a picture puts the picture in, as Typora does; text goes on
	// to the input, which pastes it as it always did.
	ta.OnPaste(func(text string) bool {
		if t := strings.TrimSpace(text); t != "" && !isImage(t) {
			return false
		}
		return e.PasteImage()
	})
	// The caret decides which line's markers show: they hide on the other
	// lines, so the rest of the block reads as it will once done. The
	// selection is the input's own, as of the frame before, or the keys
	// this frame routed.
	_, head := ta.TextAnchorCaret()
	e.selA, e.selB = ta.TextSelection()
	caretLine := doc.LineOf(e.draft, doc.ByteOffset(e.draft, head))
	// The hidden markers take the page's own color: painted over, they are
	// gone, and the range stays a color the input accepts.
	ranges := e.ranges(e.draft, caretLine, t.TextMuted, t.Text, t.Background)
	ranges = append(ranges, e.findRanges(e.draft, e.blockStart(), e.highlightColor(), e.highlightColor())...)
	ta.TextRanges(ranges...)
	// A change that moved the caret for the writer, as Return continuing a
	// list does, puts it where the writing goes on.
	if e.caret >= 0 {
		// As the item's input does: the mirror takes the caret at once.
		ta.SetTextSelection(e.caret, e.caret)
		e.selA, e.selB = e.caret, e.caret
		e.caret = -1
	}
	e.queuedSelection(ta, 0)
	_, code := readCodeFence(e.draft)
	if bindPairs(ta, &e.draft, &e.draftPairs, code, e.observeHistoryInput) && e.pending {
		a, b := ta.TextSelection()
		e.selectionAfter = &textSelection{a, b}
	}
	e.selA, e.selB = ta.TextSelection()
	e.inputAnchor, e.inputHead = ta.TextAnchorCaret()
	e.followCaret(c, ta, -1, -1, e.inputHead, e.draft)
	// Every character reaches the document, so that the file and its edited
	// dot follow what is on the screen.
	ta.OnChange(e.sync)
	ta.OnTextKey(func(k ui.TextKey) bool {
		if e.indentKey(k) || e.codeReturnKey(k) || e.listReturnKey(k) {
			return true
		}
		switch k.Key {
		case ui.KeyEscape:
			e.Commit()
			return true
		case ui.KeyV:
			// A picture on the clipboard goes in as one; text goes on to
			// the input, which pastes it as it always did.
			if k.Mods&(ui.Cmd|ui.Ctrl) != 0 && k.Mods&(ui.Shift|ui.Alt) == 0 {
				if e.PasteImage() {
					return true
				}
			}
			return false
		case ui.KeyBackspace:
			// On an empty paragraph, Backspace takes the blank line Return
			// made, rather than leaving it there for good.
			if e.backspaceBlank() {
				return true
			}
			return false
		case ui.KeyEnter:
			// Return ends the paragraph where the caret is, as Typora does,
			// rather than adding a line only to jump to the document's end.
			if k.Mods&(ui.Shift|ui.Alt|ui.Ctrl|ui.Cmd) != 0 {
				return false
			}
			e.splitAtCaret()
			return true
		}
		return false
	})
}

// status is the bar under the page: how much is written, and the buttons
// that show the panels at the left.
func (e *Editor) status(c *ui.Context, t *ui.Theme) {
	if !e.sh.ShowStatusBar {
		return
	}
	chars := len([]rune(e.doc.Source()))
	selecting := e.selecting(c)
	ui.Row(c).Padding(6, 18).AlignItems(ui.Center).Gap(14).Children(func() {
		ui.Text(c, locales.StatusChars(chars)).FontSize(13).TextColor(t.TextMuted)
		if m := readingMinutes(chars, e.sh.ReadingSpeed); m != "" {
			ui.Text(c, m).FontSize(13).TextColor(t.TextMuted)
		}
		// The modifier is a mode of its own, and says so while it is held:
		// a click would open a block for writing on any other frame.
		e.pageRangeTip(c, t)
		if selecting && e.pageSel == 0 {
			ui.Text(c, locales.SelectMode()).FontSize(13).TextColor(t.TextMuted)
		}
	})
}

// above is the room a block asks for, as a heading opens a section.
func (e *Editor) above(i int) float32 {
	if i == 0 {
		return 0
	}
	b, ok := e.doc.Block(i)
	if !ok {
		return 0
	}
	prev, _ := e.doc.Block(i - 1)
	switch {
	case b.Kind == parser.Heading && b.Level == 1:
		return 36
	case b.Kind == parser.Heading && b.Level == 2:
		return 30
	case b.Kind == parser.Heading:
		return 24
	case prev.Kind == parser.Heading:
		return 4
	}
	return 0
}

// ranges turns the syntax runs of a block into the styles of its text input,
// in runes as the input counts them: the text its markers wrap at its
// weight, the markers faint. The markers of the line the caret is on show,
// and those of the other lines hide, so the rest of the block reads as it
// will once it is done; a line's own marker — the dash of an item, the
// angle of a quote — stays faint on every line, for hidden, the shape of
// the block goes with it.
func (e *Editor) ranges(s string, caretLine int, muted, plain, hidden ui.Color) []ui.TextRange {
	runs := doc.SyntaxRuns(s)
	out := make([]ui.TextRange, 0, len(runs))
	for _, r := range runs {
		c, weight := plain, r.Weight
		switch r.Kind {
		case doc.RunPrefix:
			c = muted
		case doc.RunMarker:
			c = hidden
			if doc.LineOf(s, r.Start) == caretLine {
				c = muted
			}
		}
		out = append(out, ui.TextRange{
			Start:  doc.RuneOffset(s, r.Start),
			End:    doc.RuneOffset(s, r.End),
			Color:  c,
			Weight: weight,
		})
	}
	return out
}

// readingMinutes is how long the text takes to read at the speed the reader
// set, as the status bar shows it: empty for text too short to say.
func readingMinutes(chars, speed int) string {
	if speed <= 0 || chars < 100 {
		return ""
	}
	m := (chars + speed - 1) / speed
	if m < 1 {
		m = 1
	}
	if m < 60 {
		return locales.ReadingMinutes(m)
	}
	return locales.ReadingHours(m/60, m%60)
}
