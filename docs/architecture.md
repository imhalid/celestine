# How celestine is made

The technical notes that were the README: the page format, the library on disk, the MCP tools and the file-by-file layout. The README is now for people who use the app.

A block-based, WYSIWYG editor with its own page format, on [MyGo](https://github.com/egoist/mygo)'s native UI.

The editor is MyGo's own rich text editor (`ui/richtext`). The document is blocks — paragraphs, headings, lists, tasks, quotes, code — and the Markdown you type turns
into structure as you type it: `# ` makes a heading and the `#` is gone, `**word**` makes the word bold and the stars
are gone. Markdown is never seen in the editor and is not how a page is kept: a page is a list of typed blocks (`body.go`), in a file of its own format. Markdown only comes in (an import, a file dropped, what an agent writes) and goes out (export, what an agent reads).

```bash
go run ./app [library]  # default: kitaplik.db in the data folder (one already beside the program stays there; never inside an app bundle); a folder given opens a folder library
```

The library is a tree of folders, as [Locus](https://github.com/oneo-me/locus) keeps notes: a collection is a folder with a
`collection.json`, a page a folder with its `page.json` (what is known of the page - title, creation time, place, the
values of its properties - and its body as blocks), a sub-page a page's folder inside another's. A library of the time of
`index.md` files is made `page.json` files once, when it is opened. The home screen is a cross over a moving wave, after
iBox's PS3 theme (#698): a bar of categories (the profile, the settings, the journal, the collections, the tasks, the tags,
the files, the trash) and under the chosen one a column of rows. A collection, and a page with pages under it, opens in place
as a folder; a row opens its screen over the wave, which goes on moving under it, and ⌘\ or ⌘[ comes back to the cross as it was. A collection's row makes a
page in it, a page's menu a page under it, ⌃N a page in the open one's collection.

Blocks richtext has no kind for - a link to a page, a day, a page's card, a picture - are typed objects in the
body. Markdown that comes in with what richtext does not know (HTML, math, a footnote, an Obsidian callout) shows as a
raw block. The library folder is watched: a page file changed outside shows at once, and if the open page has unsaved
edits both versions are kept.

A collection has no properties until one is added, as in Thymer: **+ Özellik ekle** under a page's title adds a choice,
a text, a number, a date or a link to every page of its collection. Regular collections always render a sortable **Table** view with property columns; the single **Journal** renders the unified **Calendar** aggregating all items added across the entire library.

| Type | Becomes |
| --- | --- |
| `# ` `## ` `### ` | heading 1–3 |
| `- ` `* ` `1. ` | bullet, numbered list |
| `[] ` `[x] ` | task |
| `> ` | quote |
| `**x**` `_x_` `` `x` `` `~~x~~` | bold, italic, code, strike |
| ```` ``` ```` | block of code |
| `---` | divider |

Keys are the editor's, a word processor's: ⌘B ⌘I ⌘U, ⌘K a link, Tab ⇧Tab indent; ⌘Z undoes a conversion and
gives the marks back. ⌘⇧M switches the caret (Slime, line, Back-man, speedDemon) with optional jelly effect. ⌘P opens the palette of commands and every setting, ⌘K
goes to any page or collection by a few letters of it, ⌘F finds and replaces in the page, ⌘[ ⌘] go back and forward. A block - a paragraph and what is under it - has a grip (⋮⋮) on its left: its menu
turns it into another kind, duplicates, moves or deletes it, and it drags; ⌥↑ ⌥↓ move it, or the blocks selected, `/` at the start of a
line turns it into a kind of block. `@` links a page or a date, or sets one of the page's choices: links are chips
in the text and Obsidian's `[[Page]]`, `[[Page|alias]]`, `[[2026-11-05]]` in the file; a click on one opens its page,
or makes it.

## MCP

Turned on in the settings, the app serves its library to agents over MCP at
`http://127.0.0.1:7457/mcp`, with a token; the settings show the line that adds it to Claude Code:

```bash
claude mcp add --transport http celestine http://127.0.0.1:7457/mcp --header "Authorization: Bearer <token>"
```

That line sends the token itself to whatever holds the port, so a process that took it before the app would collect
it; the stdio bridge (`celestine mcp`) does not: it sends only a proof, once the server has proved it holds the token
too (`mcp_auth.go`).

Its tools: `list_collections`, `list_pages`, `read_page`, `search`, `create_collection`, `create_page`,
`update_page` (title, text replaced or appended, property values), `add_property`, `move_page`, `trash_page`,
`list_tags`, `list_tasks`, `set_task`, `list_versions`, `read_version`, `restore_version`, and `list_commands`/`run_command`. Pages are named by their
folders (`kitaplar/dune`); text is Markdown. What an agent does shows in the window at once.

## Layout

| Path | What |
| --- | --- |
| `internal/library/`, `internal/library/library.go`, `internal/library/vault.go`, `internal/library/filter.go`, `internal/library/store.go`, `internal/library/store_sql.go`, `internal/library/store_js.go`, `internal/library/backup_sql.go`, `internal/library/history.go`, `internal/library/history_sql.go`, `internal/library/synctrash.go`, `internal/library/safepath.go`, `internal/library/bodyformat.go`, `internal/library/doc.go`, `internal/library/docmd.go`, `internal/library/mdread.go`, `internal/library/mdwrite.go`, `internal/library/mdhtml.go`, `internal/library/mdpage.go`, `internal/library/mdobjects.go`, `internal/library/exportmd.go`, `app/core_alias.go` | The library, a package of its own that knows nothing of the window: collections, pages, sub-pages (`library.go`), the encrypted file vault (`vault.go`), filters (`filter.go`), the store (`store.go`, `store_sql.go`, `store_js.go`, `backup_sql.go`), versions and history (`history.go`, `history_sql.go`), the trash, sync (`synctrash.go`), safe paths (`safepath.go`), the page's document and its JSON (`doc.go`), Markdown reading/writing (`mdread.go`, `mdwrite.go`, `mdhtml.go`, `mdpage.go`, `mdobjects.go`), the body format (`bodyformat.go`, `docmd.go`), and Markdown export (`exportmd.go`). `core_alias.go` aliases it into `main` |
| `app/views.go`, `app/pagerows.go`, `app/calendarview.go`, `app/bulk.go` | Regular collections render a sortable table with property columns whose values are changed in their cells with the page's own property editors (`propsui.go`, `propkinds.go`), bulk selection and column toggles (`views.go`, `bulk.go`), under a head as the PS3 headed a folder (#698): no toolbar or search, the collection's picture of glass, its name large and thin, its count and description, the head an arrows' stop whose options (↵, a click) are a new page, choosing pages, the columns, renaming in place and the collection's own (`views.go`); the table is the PS3's own rows (#698): no grid, a row for each page lit with the cross's bar of light while the keys are on it, ↓ and ↑ along the rows and the toolbar, → into a row's values, ↵ to open its page, the columns' widths, order and hiding as the view has them, sideways scrolling where they are wider than the screen (`pagerows.go`); the single Journal renders the unified Calendar aggregating every item added across the entire library, each page also on the days its date properties name, as the PS3 would have drawn it (#698): no toolbar, buttons, search or pills, the month's days numbers on the wave with a tile of glass sliding to the day the keys are on and dots of light for its pages, the day chosen beside them with its pages as the cross's rows, the arrows from day to day and into the months around, PageUp and PageDown a month, ↵ into the day's pages or today's page made (`calendarview.go`) |
| `app/main.go`, `app/app_lifecycle.go`, `app/page_editor.go`, `app/screen.go`, `app/uihelpers.go`, `app/embed.go`, `app/prewarm.go`, `app/mobile.go` | The window (`main.go`: the `app` struct, the view and its frame, the status bar, `a.do`; #695), its life (`app_lifecycle.go`: `main`, `newApp`, opening the library, the window coming forward and going behind, autosave and the saves tried again, the second instance), the page editor (`page_editor.go`: `editorState`, opening a page and its document, the page's head and body, the caret tracked and painted), single-screen routing (`screen.go`: `paneState` is the screen shown and the state of each screen embedded in it, `collectionState` in `views.go`, `calendarState` in `calendarview.go`, `tasksState` in `tasks.go`, `searchState` in `search.go`, `tagState` in `tags.go`, #694), shared UI helpers (`uihelpers.go`), `![[Page]]` embed cards (`embed.go`), startup prewarming, and mobile layout |
| `app/wallpaper.go`, `internal/wallpaper/wallpaper.go` | The desktop's wallpaper as the frame's ground (#606): blurred wallpaper behind the frame, in place of the wave, when enabled |
| `app/appstate.go` | Grouped app state embedded in `app` (#596, #695): indexes (`indexState`), updates (`updateRuntime`), MCP (`mcpRuntime`), sync (`syncRuntime`), chrome (`chromeState`), the shell and the wave (`shellState`), the editors and caret (`editorRuntime`), saving (`saveState`), crashes (`crashState`), settings (`settingsRuntime`), the clipboard (`clipboardState`), pictures (`imageCache`), menus and dialogs (`overlayState`), the trash (`trashState`), history (`navState`), the journal's days (`journalState`), small fields (`fieldState`), and the views' caches (`viewCaches`) |
| `app/cross.go`, `app/crosswave.go`, `app/crosssilk.go`, `app/crosssettings.go`, `app/crossglyphs.go`, `app/crossglass.go`, `app/crossbands.go`, `app/accountscreen.go`, `app/crossdialog.go`, `app/xmbcontrols.go`, `app/xmbpanels.go`, `app/xmbtext.go`, `app/xmbnav.go`, `app/crosslists.go`, `app/crosssound.go`, `app/crossfx.go`, `app/rows.go`, `internal/cross/`, `internal/cross/wave.go`, `internal/cross/layout.go`, `internal/cross/sound.go` | The home screen (#698): the cross of categories and their columns, folders opened in place, its keys, and the window's top over the wave: where a screen is, which goes back to the cross, and the day and the time in a pane of glass at the right, as the PS3 had them, the time in full white and the clock's face a disk of glass (`cross.go`); the settings as folders of the cross, a setting's values on a panel at the right, a switch flipped in its row, and each setting's own picture (`crosssettings.go`, `crossglyphs.go`); the cross's pictures in glass, as the PS3's were and iOS's are again, dim at their tops, light toward their bottoms and edged with light, made once from a glyph's shape, a setting's with a disk of glass at its corner, a wrench cut out of it, and a coloring's a tile of glass with the wave under it (`crossglass.go`); what a setting's row cannot hold as rows that do it in place, folders, or a band over the cross for what is typed, a typeface searched for (`crossbands.go`); the account, a screen of its own over the wave (`accountscreen.go`); the trash, the tasks and the files as columns of the cross, what is done to a row among its options on the panel (`crosslists.go`); the dialogs as a band of dark glass across the window, its buttons the PS3's boxes of glass (`crossdialog.go`); the controls in place of Ryugo's, a box of glass to type in that lights as it takes the keys, a switch's On | Off, a list's value between ‹ and ›, a line of light for what is done (`xmbcontrols.go`); what floats over the window and holds values, a panel of dark glass for a popover, a menu and a tip, its lit line a bar of light, tags and badges of glass, Escape or a choice giving the focus back to what opened them (`xmbpanels.go`); a page's text in the PS3's colors over the wave, white words, pale links, code, a table and a callout cards of dark glass edged with light, tags soft plates of glass, a divider and a quotation's bar lines of light, a page's chip and an embedded page's card glass (`xmbtext.go`); ↓ and ↑ going among the controls of a screen with no rows of the cross's, the account's and a collection's, as the PS3 went down its settings (`xmbnav.go`); its sounds, made in Go after iBox's and played with MyGo's audio (`crosssound.go`, `internal/cross/sound.go`); the chosen row's sheen and glinting star, a task's mark, a flat coin of two faces turning over as it is ticked, a row's flash as its setting changes, and the cross's coming as the app starts (`crossfx.go`); the wave under it and under the screens, which have no card on it and dim it: a shader of a near-black blue (Midnight) or a coloring chosen, with a veil and specks, and Twilight, a deep violet neither bright nor dark, to whose tone the other colorings are brought down; Midnight, Twilight, Silk and the month's coloring offered first and the others in a folder (`crosswave.go`); the Silk scene, a ground drawn whole by a shader of its own in place of the wave, sheets and threads of silk turning slowly (`crosssilk.go`); the small buttons, chevrons and in-place rename the screens share (`rows.go`); and `internal/cross`, apart from the window: the wave's colorings, its veil and specks, and where the bar and the rows go (after iBox's PS3 theme, MIT: `internal/cross/LICENSE-ibox`) |
| `app/topbar.go`, `app/sidepanel.go` | The top header row, and the page-info side panel |
| `app/windowframe.go`, `app/windowcontrols.go`, `app/scrollareas.go`, `app/edges.go`, `app/statusbar.go`, `app/framemeter.go` | Window frame card, custom window controls, the scroll areas, which show no scroll bar (`scrollareas.go`, #698), the side panel's resize edge (`edges.go`), status bar and its keys of the screen shown, the calendar's among them (`statusbar.go`), and debug frame meter (`framemeter.go`) |
| `app/hidetitle.go`, `app/titlesize.go`, `app/titlemenu.go`, `app/pagemenu.go`, `app/emptystate.go` | Page header controls: hiding/sizing the title, title and page menus, and empty-state placeholders |
| `app/viewfly.go` | A page opening from the cross as a view transition (#721): its row's words fly into the page's title, growing to its size, while the cross fades out and the page fades in; Escape runs it back |
| `app/spell.go`, `internal/spell/engine.go`, `internal/spell/corrector.go`, `internal/spell/sentence.go`, `internal/spell/context.go`, `internal/spell/contextmodel.go`, `internal/spell/onnx/proto.go`, `internal/spell/onnx/tensor.go`, `internal/spell/onnx/ops.go`, `internal/spell/onnx/model.go`, `internal/spell/lexicon.go`, `internal/spell/lexiconbin.go`, `internal/spell/known.go`, `internal/spell/rules.go`, `internal/spell/names.go`, `internal/spell/js.go`, `internal/spell/morph/morph.go`, `internal/spell/morph/types.go`, `internal/spell/morph/phonetics.go`, `internal/spell/morph/morphotactics.go`, `internal/spell/morph/dictionary.go`, `internal/spell/morph/binary.go`, `internal/spell/morph/prior.go`, `internal/spell/morph/analyzer.go`, `internal/spell/morph/fuzzy.go`, `internal/spell/morph/jsutil.go`, `internal/spell/tr/tr.go`, `internal/spell/model/model.go` | Pure-Go Turkish spell checking (#623) with Zemberek-based morphology and ONNX context model |
| `internal/textnorm/textnorm.go` | Pure text normalization and matching: Turkish ASCII folding, plain-word Markdown stripping, and fuzzy scoring |
| `app/editing.go`, `app/tab.go`, `app/footnote.go` | Paragraph spacing, autosave, Tab/⇧Tab indent handling (`tab.go`), and footnotes |
| `app/cmdreg.go`, `app/appcmds.go` | Settings registry and app command list shared by menu bar, shortcuts, palette, and MCP |
| `app/fonts.go`, `app/appthemes.go`, `app/themebutton.go`, `app/codecolors.go`, `app/radius.go`, `app/motion.go`, `app/winzoom.go` | Typefaces, window zoom (⌘+, ⌘−, ⌘0), color themes, theme switcher button, syntax highlighting colors, corner radii, and reduced-motion helpers |
| `app/fontsbuiltin.go` | Embedded default typefaces (Geist and Departure Mono) |
| `app/crash.go` | Crash log persistence and recovery notice on next start |
| `internal/backup/`, `internal/backup/backup.go`, `app/backup.go` | Library backups (#696): `internal/backup` takes, lists, prunes and restores them and knows nothing of the window (its restore errors are `RestoreError`s the app says in its words); `backup.go` is the app's side: when they are taken, the restore planned from the palette, and zip export |
| `internal/updater/`, `internal/updater/updater.go`, `internal/updater/updater_other.go`, `internal/updater/updater_windows.go`, `app/update.go`, `app/relaunch.go`, `app/updateui.go`, `app/version.go` | Updates (#696): `internal/updater` reads the signed release manifest (SHA-256 + Ed25519), downloads, installs and rolls back, apart from the window; `update.go` is when the app asks and what it does with the answer (the manifest's address and key are put into `main` at a release's build), `updateui.go` its chip and card, `relaunch.go` the restart, `version.go` the version |
| `internal/library/sync.go`, `app/syncapp.go`, `app/netsync.go`, `app/account.go`, `internal/account/account.go` | Three-way sync (folder or server), end-to-end encryption, conflict copies, tombstones, background sync, and account sign-in |
| `internal/library/merge.go`, `internal/library/syncbase.go`, `internal/library/syncbase_store.go` | Block-by-block three-way merge from last synced base |
| `internal/library/journal.go` | Single journal calendar view and post-sync journal deduplication |
| `internal/library/appdir.go` | App folder name (`AppName`), and making the app's own folders private (`HardenPrivateDir`) |
| `internal/library/format.go` | Library format version checking and migration |
| `internal/library/linkmeta.go`, `internal/library/linkguard.go`, `internal/library/linkguard_js.go`, `app/linkcards.go` | Web link metadata/favicons/hover cards with SSRF guard |
| `app/keychain.go`, `app/keychain_os.go`, `app/keychain_file.go`, `app/keychain_js.go` | Secret storage for sync/MCP tokens |
| `app/i18n.go`, `locales/`, `mygo.json` | Typed i18n catalogs (`en.json`, `tr.json`) generated via `mygo generate` |
| `app/perf_test.go` | Performance budget tests |
| `app/blocks.go` | Divider and fenced code block shortcuts |
| `app/rawview.go` | A table and a callout drawn as what they say while the caret is elsewhere: their Markdown's lines keep their places, drawn in no color, the table's cells or the callout's title and words drawn over them; the caret going into one, by a click or the arrows, shows its Markdown to be edited, and nothing of the text changes either way |
| `app/trash.go`, `app/trashask.go` | The trash: reading it, putting back, deleting for good; it is shown on the cross (`crosslists.go`); Backspace asks before it trashes what the keys are on (`trashask.go`) |
| `app/vault.go`, `app/vaultcard.go`, `app/vaulticons.go`, `app/vaulthue.go`, `app/vault3d.go` | The encrypted files (Files): importing them by a drop or the picker, saving, moving and folders, their edit and folder dialogs, file kind styling (`vaulticons.go`), a picture's own color in place of its kind's (`vaulthue.go`), and the file inspector (`vaultcard.go`); they are shown on the cross (`crosslists.go`) and All files as a strand in 3D, a twisting ribbon of glass blades painted in perspective, the chosen file lit and what it is written beside it (`vault3d.go`) |
| `internal/caret/`, `internal/caret/caret.go`, `internal/caret/slime.go`, `internal/caret/ambient.go`, `internal/caret/delete.go`, `internal/caret/look.go`, `internal/caret/util.go`, `internal/caret/ps3.go`, `app/caretfx.go`, `app/fieldcaret.go`, `app/caretstyle.go`, `app/fxmath.go` | Carets (#696): `internal/caret` is the carets apart from the editor and the app - Slime's physics (`slime.go`), the presets (line, Back-man, speedDemon) and what they are told each frame (`Frame`, `Kick`), the jelly (`look.go`), the PS3's caret, a bar of light that sways and pops as letters are written (`ps3.go`); the app picks the caret and feeds it (`caretfx.go`), finds the text's style under it (`caretstyle.go`), keeps its own copy of the small animation and color math (`fxmath.go`), and draws the PS3's caret in every text field in place of MyGo's (`fieldcaret.go`) |
| `app/body.go`, `app/bodyedit.go`, `internal/library/pagefile.go` | Typed page document conversion, chip attachment mapping, and `page.json` persistence |
| `app/markdown.go`, `app/importmd.go`, `app/dropfiles.go`, `internal/library/frontmatter.go` | Edge Markdown import/export, file drops, and plain-text indexing |
| `app/watch.go` | External file-change watching and live library reload |
| `app/collsettings.go`, `app/collicons.go` | Collection settings (General, Properties, Pages) and collection icons/colors |
| `internal/library/properties.go`, `app/propsui.go`, `app/propkinds.go`, `app/tagfield.go` | Collection and page property schemas, typed editors, and tag inputs |
| `app/chips.go`, `app/attachfile.go`, `app/images.go`, `app/limits.go`, `app/cover.go`, `app/banner.go`, `app/backlinks.go`, `app/links.go`, `app/headinglinks.go`, `app/relink.go`, `internal/library/relink.go` | Page/date chips, attached files, images, manual covers, banners, backlinks, heading links, and rename relinking |
| `app/blockops.go`, `app/blockui.go`, `app/blockkeys.go`, `app/movecmd.go`, `app/selbar.go`, `app/slash.go` | Block drag (by the grip, or ⌥↑ ⌥↓)/reorder/duplicate, the link field ⌘K opens over a selection, grip menu, and `/` block menu |
| `app/palette.go`, `app/palgroups.go`, `app/find.go`, `app/nav.go`, `app/menu.go`, `app/ctxmenu.go`, `app/fieldmenu.go`, `app/menupanel.go`, `app/popmenu.go`, `app/confirm.go`, `app/toast.go`, `app/notify.go`, `app/recent.go`, `app/loadring.go` | Command palette (⌘K/⌘P), a band of glass as the dialogs are, its rows coming in and its lists sliding, in-page find & replace (⌘F), history navigation, menus, confirmations, toasts as the PS3's notices, in the pane of the day and the time at the top right, which opens downward for them, one at a time, system notifications, recent libraries, and the PS3's turning ring while a link's page comes (`loadring.go`) |
| `app/mcp.go`, `app/mcp_server.go`, `app/mcp_extra.go`, `app/mcp_more.go`, `app/mcp_help.go`, `app/mcp_js.go`, `app/mcpsetup.go` | MCP HTTP server, agent tools, and per-collection permissions |
| `app/settings_model.go`, `app/settings.go` | The settings (`Settings`, read, defaulted and written: `settings_model.go`, out of `mcp.go` since #695); their sections, each a folder of the cross, and the rows the bands of the cross and the account's screen are made of, white words parted by lines of light (`settings.go`: the settings' screen of its own is gone, #698) |
| `app/mcpbridge.go`, `app/mcp_auth.go`, `internal/mcpauth/auth.go` | `celestine mcp` stdio bridge with HMAC nonce challenge-response auth |
| `app/agentedits.go` | Tracking and one-click undo of agent edits |
| `app/clipmodes.go` | Copy/paste as Markdown, plain text, HTML, and internal rich blocks |
| `app/search.go`, `app/searchindex.go`, `app/tags.go`, `app/tasks.go` | Full-text search index, tag view, and the tasks: reading them, ticking them off, coming again, the rows of a journal's day; they are shown on the cross (`crosslists.go`) |
| `app/journal.go`, `app/dayextras.go`, `app/naturaldate.go`, `app/dates.go`, `app/taskkinds.go`, `app/subtasks.go` | Daily journal, past-day lock, natural date parsing, task kinds, and subtask counts |
| `app/listmarks.go` | Custom emoji bullet markers for bullet lists |
| `app/taskstyle.go`, `app/taskfaces.go` | Stylized task boxes (Neon Glass, Vivid Solid, Minimal Crisp), tag statuses, and burst animations |
| `app/welcome.go` | First-run welcome screen, as the PS3 started (#698), in the app's own window on every system: the window darkens to black, the wave comes up out of the dark, the name in white, blooming, and a box of white glass that opens the app on the cross |
| `app/icons.go` | SVG icons |
| `app/shown.go`, `app/caret.go` | Visible paragraph slicing and caret placement |
| `app/web_js.go`, `app/web_other.go` | Web/WASM browser bridges and desktop no-op stubs |
| `app/` | The app: `package main`, the window and everything drawn in it, in one folder because a Go package is one folder (`go run ./app`) |
| `assets/`, `assets/assets.go` | The icons, typefaces and pictures; `assets.go` embeds the ones the binary carries (the icons, Geist, Departure Mono), since a `go:embed` reaches only into its own package's folder |
| `web/` | Web / PWA shell assets |
| `mobile/` | Standalone Android app sharing `internal/library` |
| `cloudflare/` | Sync and update Cloudflare Workers |
| `scripts/` | Build, packaging, release, and test scripts |
| `docs/` | Project documentation |
| `prototypes/slime-md` | Caret prototype |

Decisions: no plugin system and no outside code — only themes (data files) change from outside; MCP exposes the
app's own operations.

The gate before a release: `gofmt -l .` empty, `go vet ./...`, `go test ./...`, and builds without cgo for darwin,
linux and windows, and for wasm (`go build -o /dev/null ./app`). Before a commit, only the tests of what the change touches.
