<div align="center">

# <img src="assets/icon.png" height="44" alt="Paperly icon"> Paperly

**An open-source, native, single-binary Markdown editor — built with Go + MyGo's native UI**

The block under the caret shows its source; everything else always looks the way it will when you save.

[![Version](https://img.shields.io/badge/version-0.2.1_preview-blue)](#) [![Built with MyGo](https://img.shields.io/badge/built%20with-MyGo-3B82F6)](https://mygo.run) [![Platform](https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-lightgrey)](#) [![License](https://img.shields.io/badge/license-MIT-green)](#) [![Tests](https://img.shields.io/badge/tests-go%20test%20.%2F...-success)](#build-from-source)

<img src="testdata/shots/promo.jpg" alt="Paperly: block-level live preview, source only where the caret is" width="880">

<sub>English · [简体中文](README.md)</sub>

</div>

> [!IMPORTANT]
> **v0.2.1 preview** improves input method composition and undo across paragraphs, and recognizes YAML metadata, reference links, and footnotes in existing Markdown documents.
>
> Found a bug, something that feels off, or a feature you want? [Open an issue](https://github.com/jiangwanying/paperly/issues); a [pull request](https://github.com/jiangwanying/paperly/pulls) is even more welcome.

---

## Contents

- [Why Paperly](#why-paperly)
- [Features](#features)
- [Quick start](#quick-start)
- [Keyboard shortcuts](#keyboard-shortcuts)
- [How it compares](#how-it-compares)
- [Install](#install)
- [Build from source](#build-from-source)
- [Architecture](#architecture)
- [Roadmap](#roadmap)
- [FAQ](#faq)
- [Feedback and contributions](#feedback-and-contributions)
- [License](#license)

---

## Why Paperly

Markdown editors come in two camps:

- **The Typora camp** (WYSIWYG): a lovely feel, but the editor is a Chromium shell underneath, closed source and paid;
- **The Obsidian / VS Code camp** (source plus preview): powerful and extensible, but Electron costs a few hundred megabytes of memory, or you edit in one pane and read in another.

Paperly takes a third path: **a native app written in Go with [MyGo](https://mygo.run)** — the interface is drawn with native controls, with no Chromium and no WebView — a few megabytes on disk and light on memory, bringing Typora's block editing together with Obsidian's live preview. The whole design follows one rule:

> **The truth is always plain Markdown.** A file is an ordinary `.md`; there is no private format and no database lock-in, and you can move to any other editor whenever you like. Rendering is only a display state: the caret enters a block and that block turns back into source for you to edit; the caret leaves and it returns at once to how it will look.

## Features

### 1. Live preview

- The line with the caret shows its source: `#`, `**`, `` ` `` and friends go faint, so reading is not interrupted
- Every other block stays truly rendered: heading sizes, bold, code chips, tables, task checkboxes
- **Type and it transforms**: `# ` becomes a heading, `- ` a list, `> ` a quote
- Line markers (`- `, `> `, `1. `) stay faintly visible — lists keep their bullets, quotes keep their bar
- Esc commits the current block, which is parsed and rendered again whole

### 2. Item-level list editing

Lists are what you write most, so Paperly takes Typora's block in-and-out down to **each list item**:

<p align="center">
  <img src="testdata/shots/shot-editing.png" alt="Item-level editing: the item being written is source, the others stay rendered" width="880">
</p>

- The item being edited is a source input; the other items in the same list are **truly rendered** — code chips, bold, numbering and hanging indent match the reading view pixel for pixel
- Click any rendered item and the caret lands in that item
- `↑` at the start of an item goes to the end of the one above; `↓` at the end goes to the start of the one below
- Return at the end of an item continues the list (`1.` counts on to `2.`); Return in the middle splits the item in two
- Backspace at the start joins it to the item above, marker and all; Backspace in an emptied item leaves the list and opens a paragraph

### 3. File management

- **Quick Open** (`⌘P` on macOS, `Ctrl+P` on Windows/Linux) finds recent documents and Markdown files in the current folder by name or path. Use the arrow keys and Enter to open a result.
- **File sorting** in the sidebar offers both directions by name or modification date and remembers your choice.

- **Document tree**: browse folders, create files and folders with inline naming (`.md` is appended for you)
- **Renaming a file** keeps the current window, draft and undo history. Before renaming a folder, resolve any unsaved edits, external changes or deletions in open documents inside it.
- **Deleting a file** moves it to the system trash. Save pending changes first.
- Right-click any block, images included: **Delete Block** sits at the top level of the menu

### 4. Full-text search

The file list and file tree search file names and document text in the background.

- Results show 40 files at a time and the first 3 matching lines per file. Load more files or expand a file to see more lines, then click a line to jump to its source.
- Search goes up to six levels below the current folder and skips hidden files and folders.
- Content search reads Markdown text files smaller than 1 MiB. Larger files can still match by name.

<p align="center">
  <img src="testdata/shots/shot-search.png" alt="Full-text search: matching files and matching lines" width="620">
</p>

### 5. Links and images

- **Links are clickable** — a click in the reading view no longer drops you into editing:
  - `https://…` and `mailto:` → the default browser
  - `#heading` → scrolls to that heading in this document
  - a relative path to another `.md` in the folder → opens that document in Paperly (wiki-style links)
  - any other existing file → the default app for it
- **Import images** by dragging one or more files from your file manager. Dropping them onto a block inserts them below it in order. Imports use your image folder and link settings. Undo removes the whole batch of references.
- **Set image width and alignment** from the standalone image’s context menu. Percentages are relative to the text column. Paperly stores the layout in a Markdown comment and uses it when reopening the file or exporting to PDF. Click a standalone image to enlarge it.
- **Remote images** preview over HTTP or HTTPS. If an image cannot load, Paperly shows its alt text and preserves the link.

### Editing tools

- Click a table to edit it. The toolbar shows the current cell and provides row and column insertion, deletion and alignment. Changes can be undone.
- Tab moves a list item and its children under the preceding item. Shift+Tab moves them out one level. Return on an empty nested item also moves it out one level.
- Typing a bracket or quote inserts its closing partner. Typing a closing bracket already at the caret moves past it. Type an asterisk, underscore, tilde or backtick around a selection to wrap it in Markdown markers. Pasted text and input-method composition keep their original text.
- A code block’s language selector appears above its source. Tab / Shift+Tab indent or outdent selected body lines by four spaces. Return preserves indentation and increases it after an opening bracket or colon.

### 6. Writing details

- **Maths**: `$ … $` within a line and `$$ … $$` on a line of its own are typeset by a small native renderer of our own — no MathJax, no WebView — fractions, scripts, roots, sums and integrals with their limits, fences that grow, matrices and determinants (`matrix`, `pmatrix`, `bmatrix`, `vmatrix` …), piecewise functions (`cases`), aligned lines (`aligned` / `align`, the latter numbered), Greek, upright text and Chinese in `\text{}` (a subset of Noto Serif SC travels with the app, SIL OFL 1.1, see `internal/math/fonts/OFL.txt`), spaced the way TeX spaces them. Inline formulas take the size of the words around them, sit on the baseline and flow with the line; display formulas stand alone, centred, larger, with a sum's limits above and below it. Click a formula and its TeX shows; move the caret away and the picture comes back. **Paragraph / Insert → Formula block** makes one, and Settings → Markdown turns the whole thing off for documents that write about prices

<p align="center">
  <img src="testdata/shots/shot-math.png" alt="Maths: inline and display TeX drawn by the built-in renderer" width="720">
</p>

<p align="center">
  <img src="testdata/shots/shot-math-env.png" alt="Matrices, determinants, piecewise functions and aligned lines" width="700">
</p>
**Mermaid diagrams** are parsed, laid out, and drawn offline in Go with MyGo. Click a diagram to edit its source. Diagrams appear in PDF exports. A syntax error or unsupported feature shows its document line and preserves the code block.

- **Flowcharts** (`flowchart` / `graph`) support nested subgraphs, group directions, links across groups, parallel links, Unicode labels, and common `classDef`, `class`, `style`, and `linkStyle` properties.
- **Sequence diagrams** (`sequenceDiagram`) support participants and aliases, requests and replies, self messages, notes, and nested `alt` / `else`, `opt`, and `loop` fragments.
- **State diagrams** (`stateDiagram-v2`) support start and end states, aliases, labeled transitions, composite states, and layout directions.
- ER and Gantt diagrams, flowchart `click` directives, and other advanced extensions display as source.

````markdown
```mermaid
flowchart TD
    A([Start]) --> B{Changes?}
    B -->|Yes| C[Save]
    B -->|No| D[Close]
```
````

- **Existing documents** can resolve reference links and footnotes defined elsewhere in the file. Click a footnote marker to locate its definition. YAML front matter at the start of a file is shown as a separate metadata block and can be opened to edit the original YAML.
- **Task lists** have clickable checkboxes in the preview. Changes update the Markdown, can be undone and are written to the file when you save.
- **Focus mode** (F8) dims the other blocks while you edit. **Typewriter mode** (F9) follows the caret while editing blocks. Each window has its own toggles.
- **Editing across paragraphs** works from the preview. Drag across paragraphs to select text, then use an input method to replace it, or delete, cut, or paste. Canceling composition keeps the selection. Undo restores the original text and selection, and redo puts the caret back after the replacement. Right-click the selection to copy it as Markdown. **Edit → Select Entire Document** (`⇧⌘A` on macOS or `Ctrl+Shift+A` on Windows/Linux) includes images and code blocks. Use source mode for selections that start or end inside a table cell, code block, or another complex element.
- Click to clear the preview selection, then click a paragraph again to edit its source.
- **PDF export** (`⇧⌘E`) produces A4 pages with page numbers and heading bookmarks. Long paragraphs, code blocks and tables continue across pages, with breaks between lines where possible. Each page is an image, so you cannot select or search the text.
- **Find and replace**: block by block, hits highlighted (the colour is yours to choose)
- **Outline panel**: the heading structure of the whole document, click to jump. Use **Paragraph → Insert Table of Contents** to add a `[TOC]` marker. The contents update as headings change and appear in PDF exports.
- **Undo**: 200 snapshots, and undo still means the right thing while editing list items
- The **status bar** shows the Markdown source character count, including spaces and markup, and an estimated reading time.
- **Saving and recovery**  Press ⌘S or Ctrl+S to save, even while editing a block. MyGo periodically backs up unsaved changes for recovery after a crash. Changes made after the latest backup can still be lost.
- **Two languages**: Simplified Chinese and English follow the system; **light and dark** follow the system appearance

### 7. Two platforms and .md associations

- **macOS**: a dmg; `Info.plist` declares the `.md` / `.markdown` document types, so Paperly appears in Finder's "Open With" and can be made the default; double-clicking a `.md`, dropping one on the Dock icon, or passing a path on the command line all open it
- **Windows**: an NSIS installer — choose the install folder, opt into a desktop shortcut, and `.md` associations are registered (ProgID + OpenWithProgids) and cleaned up on uninstall; a portable single-file exe comes alongside it

### 8. Table editing

Click into a table and it is no longer source, but a grid of cells:

<p align="center">
  <img src="testdata/shots/shot-table.png" alt="Table editing: a grid of cells, the header above them" width="720">
</p>

- **Every cell is an input**: click and write, and each change goes back into the Markdown source at once
- **Tab / Shift-Tab** move along a row, **Return** moves down a cell (and adds a row when it is on the last one)
- **Right-click a cell**: insert a row above or below, a column left or right, delete the row or the column
- **Alignment survives**: `---`, `:--`, `:-:` and `--:` are kept as they were written
- A `|` inside a cell is escaped as `\|` and read back whole
- Source and block editing share the same undo history, save state and character count.

---

## Quick start

1. **Open a folder**: pick your notes directory from the menu or the sidebar (a repo's `docs/`, say)
2. **Click any paragraph**: it turns into editable source, caret in place
3. **Write**: `# ` makes a heading, `- ` a list, `**` wraps bold; Return continues the structure for you
4. Press **Esc** to return to preview and **⌘S** or **Ctrl+S** to save. You can save while typing.
5. **Search the sidebar**: forgot which note that sentence was in? Type a word and go

## Keyboard shortcuts

Open **Help → Shortcuts** to see the menu shortcuts for your platform.

| Action | macOS | Windows / Linux |
| --- | --- | --- |
| Bold | ⌘B | Ctrl+B |
| Italic | ⌘I | Ctrl+I |
| Inline code | ⌘E | Ctrl+E |
| Highlight | ⌘⇧H | Ctrl+Shift+H |
| Find / replace | ⌘F / ⌥⌘F | Ctrl+F / Alt+Ctrl+F |
| Insert table | ⌥⌘T | Alt+Ctrl+T |
| Focus mode / typewriter mode | F8 / F9 | F8 / F9 |
| New window | ⌘N | Ctrl+N |
| Save | ⌘S | Ctrl+S |
| Undo / redo | ⌘Z / ⌘⇧Z | Ctrl+Z / Ctrl+Shift+Z |
| Commit block / leave editing | Esc | Esc |
| Outline / document tree | top left of the sidebar | top left of the sidebar |

---

## How it compares

| | **Paperly** | Typora | Obsidian | MarkText | VS Code |
| --- | --- | --- | --- | --- | --- |
| Price | Free, open source | $14.99, closed | Free for personal use, closed | Free, open source | Free, open source |
| Built on | **Native Go** | Chromium | Electron | Electron | Electron |
| Download size | **4–13 MB** | ~100 MB | ~300 MB | ~250 MB | ~350 MB |
| Editing model | Block-level live preview | Rich-text WYSIWYG | Live Preview | WYSIWYG | Source + preview |
| Rendered off the caret | ✅ | ✅ | ✅ | ✅ | ❌ separate preview |
| Item-level list editing | ✅ | ✅ | Partial | ✅ | ❌ |
| File tree edits | ✅ | ✅ | ✅ | ✅ | ✅ |
| Full-text search | ✅ jumps to the line | ✅ | ✅ stronger | ✅ | ✅ stronger |
| `.md` associations | ✅ both platforms | ✅ | ✅ | ✅ | Manual |
| Plugins | On the roadmap | ❌ | ✅ huge | Weak | ✅ huge |
| Selection and editing across paragraphs | ✅ | ✅ | ✅ | ✅ | ✅ |
| Memory use | **Low (native)** | Medium | High | High | High |
| Chinese UI | ✅ built in | ✅ | ✅ | Partial | Language pack |

**One line each:**

- **Typora**: the benchmark for feel, closed and paid, and the whole Chromium sits underneath — neither the size nor the memory comes down.
- **Obsidian**: the king of linked notes with an unmatched plugin ecosystem, but Electron-heavy and closed at the core; Live Preview is a recent addition, and it thinks the way Paperly does.
- **MarkText**: an open-source Electron WYSIWYG, but maintenance stalled years ago and fixes are slow.
- **VS Code**: a wonderful do-anything editor with a Markdown extension, but it is a code editor, not an app for focused writing; the preview lives in another pane.

**Where Paperly fits**: if you want Typora's feel and Obsidian's live preview, without paying for closed software or carrying two hundred megabytes of Electron, this is a single file of a few megabytes whose data is always plain Markdown.

Paperly supports macOS (Intel and Apple Silicon), Windows (x64) and Linux (x64 and ARM64).

---

## Install

Download from [Releases](https://github.com/jiangwanying/paperly/releases):

### macOS

1. Pick the build for your chip: Apple Silicon (M1/M2/M3/M4) takes `paperly-x.y.z-arm64.dmg`, Intel takes `paperly-x.y.z-amd64.dmg` (unsure?  → About This Mac → "Chip"), then drag Paperly into Applications
2. If the first launch says the developer cannot be verified (the app is not notarised): right-click → Open → Open again. Once is enough
3. To make it the default Markdown editor: right-click any `.md` in Finder → Get Info → Open with → Paperly → Change All

### Windows

1. Download `paperly-setup-x.y.z-amd64.exe` and run it (the install folder is yours to choose, and the last page has a desktop-shortcut checkbox)
2. `.md` associations are written to the registry during install; set Paperly as the default in Settings → Default apps, or from the file's "Open with" menu
3. Prefer not to install? Download the portable `Paperly.exe` and run it

### Linux

Choose an asset from [Releases](https://github.com/jiangwanying/paperly/releases). Select `amd64` for x64 or `arm64` for ARM64.

- **Debian / Ubuntu** users can download the `.deb` and run `sudo apt install ./paperly_0.2.1_amd64.deb` from the download directory. On ARM64, replace `amd64` with `arm64` in the filename.
- **Other distributions** can use `paperly-x.y.z-linux-amd64.tar.gz` or its arm64 counterpart. Extract the archive into a separate directory, keep the files together and run `./paperly` there. The desktop environment needs GTK 3.

For a local build, see [Build from source](#build-from-source).

### From the command line

```bash
# macOS
open -a Paperly notes.md
# Windows (installed version)
paperly notes.md
```

---

## Build from source

Install [Go](https://go.dev) 1.27.3 or later. Run `go tool mygo` from the project root to use the same [MyGo](https://github.com/egoist/mygo) version for both the CLI and the UI library, as specified in [go.mod](go.mod).

```bash
git clone https://github.com/jiangwanying/paperly.git
cd paperly

# Run the unit and offscreen rendering tests
go test ./...

# On a desktop, test saving, reopening, recovery and file switching in isolated hidden windows
go test -tags integration -count=1 .

# run it from source: a development build that reloads as you edit
go tool mygo dev

# or build the binary for this machine and run it
go build -o paperly . && ./paperly

# package the macOS app and dmg
go tool mygo build

# package the Windows exe and NSIS installer (needs makensis)
go tool mygo build -platform windows/amd64

# package Linux (amd64 / arm64)
go tool mygo build -platform linux/amd64
go tool mygo build -platform linux/arm64
```

`go tool mygo dev` opens the app in development mode and reloads it when the code changes. `go build` produces a `paperly` executable you can launch from a terminal or a file manager.

Linux builds place the `paperly` executable, Debian package, portable `.tar.gz` archive, `install.sh` and Arch `PKGBUILD` in `build/linux-<arch>/`. To install under `~/.local`, put `install.sh` and the matching archive in the same directory on the target Linux machine and run `sh install.sh`.

---

## Architecture

```
┌────────────────────────────────────────────────────────────┐
│ mygo.json         packaging: version, document types,      │
│                   file associations                        │
├────────────────────────────────────────────────────────────┤
│ internal/editor   block editor: edit state machine, live   │
│                   preview, file tree, search, outline      │
├────────────────────────────────────────────────────────────┤
│ internal/doc      Markdown model: block parsing,           │
│                   incremental edits, syntax runs, undo     │
├────────────────────────────────────────────────────────────┤
│ MyGo ui           native UI: declarative element tree,     │
│                   text-range styles, markdown.View         │
└────────────────────────────────────────────────────────────┘

Edit → doc.Replace or doc.SetSource → MyGo Document.Set
Save → original file                 Timed backup → recovery copy
```

### internal/doc — the document model

- **Block parsing**: a document is a list of blocks (heading, paragraph, list, quote, fenced code, table, rule), each carrying the span of its source, `Span{Start, End}`; the blank lines between blocks belong to no block
- **Incremental editing**: an edit calls `Replace(span, draft)` on the active block only, and the rest of the document is kept as it was when the document is parsed again — this is why block editing is cheap
- **Syntax runs (`SyntaxRuns`)**: the source is cut into typed runs — `RunPrefix` (line markers: `- `/`> `/`# `/task checkbox/fence, matched line by line, so every line of a multi-line list carries its own prefix) and `RunMarker` (inline markers: `**`, `*`, `` ` ``) — which the view turns into text-range styles
- **Offset conversion**: `RuneOffset` / `ByteOffset` convert between rune coordinates (what the input's selection counts) and byte coordinates (the document's source)
- **Undo**: a stack of 200 document snapshots

### internal/editor — the block editor

**A block has three states**: reading (`markdown.View`, truly rendered), whole-block editing (a `TextArea` bound to the block's draft), and item-level editing (for multi-line lists, below). Clicking a block in the reading state enters editing; Esc commits and returns to reading.

Each change to the draft calls `sync()`. The editor tracks the byte range it wrote so it can handle incomplete list items, trailing spaces and final line breaks that the parser may omit. Source edits, replacements and undo all update the same document.

**Item-level editing** is the most involved state machine in the editor: the draft is still the whole block's source, but the input is bound to just the current item's line (`lineDraft`) while the other lines go to the rendered view. The item caret (`itemLine` / `itemCaret`) and the draft offsets are mapped both ways (`refocusItem`); Return and Backspace are decided in item coordinates (continue, split, join, leave the list) and then land on the whole-block draft through the same pipeline.

**Live preview**: every frame reads the line the input's caret sits on; inline markers (`**` and friends) go faint on that line only, and on the other lines they are painted in the page's background colour to disappear. Line markers stay faint always — hiding them would cost lists their bullets, and the plain-text layer cannot draw a bullet. Find hits and semantic highlights use the same text-range machinery.

**Platform integration**:

- MyGo’s `Shell.TrashItem` moves files to the system trash. Paperly reports failures and leaves the file in place.
- Renaming a file uses `Document.Rename`. After a folder rename, Paperly opens each document at its new path before closing its old window.
- Folder search includes `.md` and `.markdown`. Changing the query cancels the previous scan.
- File associations: the packager writes the macOS `Info.plist` and the Windows registry; at runtime the app registers for the system's open-file event, so a double-clicked `.md`, a drop on the Dock icon or a command-line path opens a window

### Working with the UI framework

An editor that renders live asks a lot of its UI framework. A few details worth writing down:

- **Elements expire across frames**: an input handle captured in a key callback is invalid by the next frame (the framework rebuilds the element tree each frame) — key handling reads mirrored values and never calls element methods inside a callback
- **Write imperatively**: changing a bound value inside a key callback is not enough, because the framework writes back what it holds; it takes `TextKey.SetText` to say it outright — joining list items was fixed this way
- **Mirror the caret**: when the caret is set programmatically (landing in a new item after Return, say), the mirrored selection is updated at the same time, or the next key reads a position one frame stale
- **Text ranges carry colour and weight only**: there is no primitive that replaces text with a rendered element (CodeMirror's replace or widgets), so hidden markers are painted in the page's background colour — and item-level editing makes up the difference in rendering precision

### Tests

The editor's correctness rests on **offscreen rendering tests**: `ui.Tester` drives the whole UI tree, simulating click coordinates, key sequences, input-method word commits and bursts of events in a single frame, then asserts on the document source and the editing state machine. Tests cover block parsing and syntax runs, live-preview show and hide, the whole item-editing chain (continue, split, join, leave, undo), blank-line Backspace, file-tree edits and the trash, full-text search and the menu structure.

---

## Roadmap

- [x] Table editing (a grid of cells)
- [x] Selection and editing across paragraphs
- [x] Maths (inline `$…$` and display `$$ … $$`, typeset natively — no WebView, no MathJax)
- [x] Matrices and determinants, `cases`, `aligned` / `align`
- [x] Native Mermaid flowcharts, sequence diagrams, and state diagrams with PDF export
- [ ] Rarer AMS environments (`tikzcd`, `alignat` …)
- [x] Batch image drops, image width and alignment, and remote image previews
- [x] PDF export (A4, WYSIWYG: each page is drawn as the screen draws it, with page numbers and heading bookmarks; the text is not yet selectable — real text layout is on the roadmap)
- [x] Performance for large documents (viewport culling: only the blocks near the viewport are laid out — 13 ms down to 1.4 ms a frame on a 600-block document)

## FAQ

**Why another Markdown editor?**
Because the combination was not on offer: Typora's feel, open source, a native footprint, and data that stays plain Markdown.

**Will my files be locked into some private format?**
No. Paperly reads and writes ordinary `.md` text; images are ordinary files in the folder; uninstall the app and your notes are untouched.

**Do you support Vim or Emacs keys?**
Not yet — it is being evaluated on the roadmap.

---

## Feedback and contributions

During the preview, feedback matters more than anything:

- **[Open an issue](https://github.com/jiangwanying/paperly/issues)** for bugs, rough edges or feature ideas — even a sentence saying "this feels wrong" helps. Version, OS, steps to reproduce or a screenshot make a fix much faster
- **[Send a pull request](https://github.com/jiangwanying/paperly/pulls)** if you would rather fix it yourself: fork → branch → `go test ./...` → PR. Behaviour changes to the editor should come with offscreen rendering tests (see the existing ones in `internal/editor`)
- **Want to talk first?** Open an issue titled `[Discussion]` for architecture, implementation, or whether something is worth building

The code is laid out in [Architecture](#architecture), and the commands to run it from scratch are in [Build from source](#build-from-source).

---

## License

[MIT](LICENSE).
