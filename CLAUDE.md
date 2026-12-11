# Celestine

A notes app in Go: one binary, native UI on MyGo (`github.com/egoist/mygo`, itself, with no patch of ours waiting: the
fork `github.com/imhalid/mygo` replaces it in `go.mod` only while one does) and the Ryugo kit
(`github.com/imhalid/ryu-go`). docs/architecture.md has the file-by-file table; `docs/` has the design notes (the older ones in Turkish; new ones in English).

## Layout

- `app/` is the app: `package main`, the window and everything drawn in it, in one folder (a Go package is one
  folder), so that the repository's root shows its parts and not three hundred files. Its tests run in `app/` and
  read the repository's other files through `repoRoot` (`..`). What the binary embeds lives in `assets/` and is
  embedded by `assets/assets.go`, since a `go:embed` cannot reach out of its package's folder. One `app` struct
  (main.go) holds its state; a feature keeps its own in a struct of its own (`paneState`, `syncUI`, `welcomeState`).
- `internal/library/` is the library: collections, pages, the page file, properties, the one-file store
  (`store_sql.go`, `store_js.go` for the browser), versions, the trash, sync, the page's document and its Markdown,
  the Markdown export. It never imports `mygo`, `mygo/ui` or the app; the one package of MyGo's it imports is its
  Markdown parser (`mygo/ui/markdown/parser`), which imports nothing of MyGo's own (#595, `TestLibraryImportsNoUI`).
  New library code goes there.
- `core_alias.go` gives the library's names to the app unqualified (`type Page = library.Page`). A library name
  the app needs is exported and gets its line there (or the app writes `library.X`). A variable is not aliased
  but pointed at (`PagesGen`); `library.AllowHTTP` and `library.Format` are set as they are.
- The body of a page is the library's document (`internal/library/doc.go`, its JSON the page file's), and its
  Markdown is the library's too (`mdread.go`, `mdwrite.go`, `mdpage.go`, `mdobjects.go`): the library reads and writes
  pages alone, as the app does (#595). The app turns the document into the editor's text and back (`body.go`:
  `textOf`, `docObjectsOf`) and dresses its objects to be drawn (`dress`, chips.go).
- The app cannot add methods to the library's types: a function in the app (`dayTitle(c, d)`) or a method in
  the library.
- `web/`, `mobile/` (the Android app, a program of its own on the same library, #633) and `cloudflare/` (the sync and
  update Workers) are the other targets; `scripts/` builds them.

## Commands

```sh
go run ./app [library]              # ./kitaplik by default, made and seeded when missing
CELESTINE_WELCOME=1 go run ./app       # the first-run welcome, again
go test ./internal/library/         # the library alone: a second or two; run it after any library change
go test -run 'Sync|Store' ./app     # the app's tests of an area
go test ./...                       # everything: about four minutes, only before a release
```

Before a commit: `gofmt -l .` empty, `go vet ./...`, and the tests of what the change touches, not all of them:
`go test ./internal/library/` for the library, `go test -run '…' ./app` with the names of the app's tests of that area
(`-run 'TimeMachine|Version'` for the page history), and the builds a change could break (the wasm build when
`store_js.go` or a `js` file is touched).

The gate before a release tag (the release workflow runs it too, and `.github/workflows/nightly.yml` every evening
there were commits, with `-race` on the library and govulncheck; not on each push, as the repository's Actions
minutes are counted): `gofmt -l .` empty, `go vet ./...`,
`go test ./...`, and builds without cgo: `CGO_ENABLED=0 GOOS=darwin|linux|windows go build -o /dev/null ./app` and
`GOOS=js GOARCH=wasm go build -o /dev/null ./app` (with no `-o`, go build would write a program called app over the
folder). The Go of `go.mod` formats; another gofmt aligns differently.

## The rules of the code

- The app's state is behind `a.mu`: a frame holds it (`viewFrame`). A goroutine does its slow part outside it
  and writes what it found through `a.do(func() error { ... })`, and starts with `defer a.guard()`, which logs
  a panic instead of losing it.
- Time comes from `a.clock()`, not `time.Now()`, so tests can set it; a test that counts days sets the clock
  before anything is counted.
- English is the project's language: new words shown in the app, comments, docs, commit messages, release
  notes, tags, issues and PRs are written in English. Only the conversation with the maintainer is in Turkish.
- The app is English unless Turkish is chosen. Every word shown is a message of `locales/` (`en.json` the source,
  `tr.json`; docs/24-i18n.md): a new one is written in English with its Turkish, added to both catalogs, and
  `mygo generate` writes `locales/catalog_gen.go` again; the code calls it by its function (`locales.UpdateTitle()`),
  or keeps its id in a table (a command's title, a setting's name) and says it with `msg(id)`. A sentence with values
  is one message with named arguments and plurals; a notice tells its kind (`a.say(toastErr, …)`).
- Comments are sentences that say what a thing is and why, in the voice of the ones around them; a
  declaration's comment starts with its name.
- UI tests drive the real view with `ui.NewTester` (`newTestApp` in helpers_test.go). Shaders are off in tests
  where the CPU renderer is too slow (`welcomeShaders`).
- A change to the library comes with a test in `internal/library/` when it can be made without the app.
- Commits go to `main`: a one-line title that says what changed, then prose.
- No work without an issue: before anything is changed, the work has an issue on imhalid/celestine (open one first if
  there is none, a fix found along the way too) and is on the Celestine board. Every commit names its issue: `(#N)` at
  the end of the title, and `Fixes #N` in the body of the one that finishes it. A finished issue is closed with a
  note of its commits. The issues and the board are where what was done and what is left are read.
- Releases: a tag `vX.Y.Z` pushed to GitHub runs `.github/workflows/release.yml` (tests, the five builds, the
  GitHub release, notes from the commits since the tag before). A `v0.x` tag, or one with a "-", is a prerelease.
  Versions go up one at a time from v0.0.1; the gate passes before a tag. A commit the nightly tested whole (its
  status `celestine/tests`) is not tested again by the release: to release a fix, run the nightly on it by hand
  (`gh workflow run nightly.yml`) and tag it once that passed (#465).
- A local checkout of Ryugo beside this one is used through a `go.work` (ignored by git).
- MyGo is followed, not forked away from: `go.mod` requires MyGo itself. When the app needs a change MyGo has
  not taken yet, it is a small, general patch on the `celestine` branch of imhalid/mygo (MyGo's newest release or
  main and the patches), a pull request to MyGo at once, and `go.mod` replaces MyGo with that branch until MyGo
  takes it in. `scripts/sync-mygo.sh` puts the patches on MyGo's newest release (or main), drops those MyGo took,
  points `go.mod` at the branch (or at MyGo itself when none is left) and runs the gate. Whatever the app can do
  itself is not a patch.
- A pull request (to MyGo, Ryugo or this repository) is opened with its repository's PR template filled in whole:
  its summary, its testing with the platforms it was tried on, and its AI disclosure with the exact tool and model
  (Claude Code with the model's name and ID). Its last line says Claude Code made it:
  `🤖 Generated with [Claude Code](https://claude.com/claude-code)`. The disclosure's box that a human read every
  line is the maintainer's to tick, not the agent's (#503).
