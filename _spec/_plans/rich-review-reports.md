# Rich review reports

status: phases 1 and 2 built; phase 3 open

A review leaves a folder, not one Markdown file. The dashboard reads that folder:
diagrams in the right pane, the demo recording, and a read-only walk of the PR with
call tracking.

Decisions (2026-12-04, operator):

| Fork | Chosen |
| --- | --- |
| Where the report lives | Keep the mounted folder: `<stamp>.report/` holds `report.md` |
| Diagrams in the pane | Gate + native WBS |
| Demo in the dashboard | Contact sheet + chapters in the pane |
| Video tiers | Player handoff (mpv `--vo=kitty`, timg) on capable terminals, OS viewer elsewhere |
| Read-only walk | SCIP index in the report, host Fresh on a read-only snapshot, native navigation keys |
| Who builds the index | The agent, as the prompt instructs; proveo verifies |

## Phase 1: folder, diagram gate, native WBS

Spec: `_spec/internal/dashboard/review-reports.puml`

- [x] Spec and plan.
- [x] The runner keeps `<stamp>.report/` and points `Result.Report` at `report.md` inside.
- [x] `internal/reportdir` walks the folder, refuses unsafe includes, and runs plantuml
      under the ALLOWLIST profile. It writes `manifest.json`.
- [x] `internal/plantuml` holds the runner the dashboard and the gate share.
- [x] The report pane appends a "Report folder" section; ↵ on a diagram opens it.
- [x] proveo draws `@startwbs` itself, with tree edges and A/M/D/R marks.
- [x] `review_live.md` asks for pane-safe diagrams in `diagrams/`.
- [x] Tests: reportdir unit tests, schedule collection, dashboard report folder, WBS
      renderer, and the e2e tmux test `e2e/dashboard_report_folder_tmux_test.go`.

### Diagram zoom

Press `z` on a diagram to fit the whole drawing in the current pane.
Use `+` and `-` to zoom between 1× and 64×. Pan with arrows or `hjkl`.
Press `0` to fit, Esc to return to the preview, or `o` from the preview
to open the original SVG externally.

PlantUML draws one SVG per opening. The modal keeps it in memory and
uses `resvg` to rasterize only the visible rectangle when the view changes.
Install PlantUML, `resvg` and `kitten` on the host. Use a Kitty graphics
terminal and, inside tmux 3.3+, enable `allow-passthrough on` for that
window. The text preview remains available without the graphics tools.

[Full review flow](../_assets/zoom.png) · [Component map at 8×](../_assets/pan.png) · [Diagram spec](../internal/dashboard/diagram-preview.puml)

## Phase 2: demo tiers

[Live walkthrough](../_assets/review.gif) · [MP4 with seven chapters](../_assets/review.mp4) · [Review result](../_assets/report.png) · [Chapter selection](../_assets/chapters.png)

The walkthrough captures the CLI running in Kitty and tmux with a locally seeded review job for PR #125. It opens the repository component map, zooms to 8×, pans to the coding harnesses and returns to the review. The title bar shows the keys. The result screenshots show the same report after collection with the recording and comparison images attached.

- `demo/demo.mp4`, `demo/chapters.json` (`[{"at": 3.2, "title": "…"}]`), `demo/sheet.png`,
  `demo/pairs/<slug>.{before,after,diff}.jpg`.
- The gate checks that the mp4 exists, parses the chapters, and records the duration
  (`ffprobe` when present).
- The pane shows the sheet and the pairs as half-block thumbnails, with one reference
  per chapter.
- ↵ on a chapter picks a tier:
  - kitty graphics (kitty, Ghostty, WezTerm): hand the terminal to `mpv --vo=kitty --start=<s>`.
  - sixel or iTerm2: hand it to `timg -ps` or `timg -pi`.
  - Inside tmux, a capable tier also needs tmux 3.3+ and `allow-passthrough on`. Without
    them, fall back and name the setting.
  - Otherwise: a GUI `mpv --start=<s>` when present, else `open`/`xdg-open`.

## Phase 3: index and read-only walk

- The agent runs scip-go, scip-typescript or scip-python into `index/index.scip`.
- proveo parses the index with the SCIP Go bindings (Apache-2.0) and records documents,
  symbols and errors in `manifest.json`.
- proveo derives `index/calls.json` for the changed functions. A callee is a function
  symbol referenced inside the caller definition's enclosing range.
- proveo snapshots the PR head into `index/src/` with `git archive` and makes it
  read-only (`chmod a-w`), so Fresh's `editor.auto_read_only` locks every buffer.
- Preview keys: `gd` definition, `gr` references, `gc` callers and callees.
- `e` on a review opens host Fresh on the snapshot. It uses a generated config whose
  LSP command is a proveo shim serving the index (definition, references,
  callHierarchy), plus a code tour of the findings and the changed functions.

## Research (2026-12-04)

Fresh (v0.5.10, GPL-3.0-or-later):
- No `--read-only` flag; a buffer goes read-only per buffer or automatically when the
  file is unwritable. https://getfresh.dev/docs/features/editing#read-only-mode
- https://github.com/sinelaw/fresh/blob/c3b9259/crates/fresh-editor/src/app/file_open_orchestrators.rs#L1286-L1300
- LSP: definition, references, implementation and hover; no call hierarchy.
  https://getfresh.dev/docs/features/lsp
- Plugins can send any LSP method.
  https://github.com/sinelaw/fresh/blob/c3b9259/crates/fresh-editor/src/app/plugin_commands.rs#L2623-L2658
- Code tours. https://getfresh.dev/docs/features/code-tours

Index:
- SCIP schema; call edges come from `enclosing_range`. https://github.com/scip-code/scip/blob/main/scip.proto
- Go bindings. https://github.com/scip-code/scip/blob/main/bindings/go/scip/parse.go
- An LSP server over SCIP (no call hierarchy, old SCIP pin). https://github.com/uber/scip-lsp
- Live call hierarchy, the fallback. https://github.com/golang/tools/blob/master/gopls/doc/features/navigation.md#call-hierarchy

Video:
- mpv `--vo=kitty`. https://github.com/mpv-player/mpv/blob/master/DOCS/man/vo.rst
- timg (kitty, sixel, iTerm2, half blocks). https://github.com/hzeller/timg
- tmux passthrough. https://cashmere.rs/blog/kitty-graphicsel-v060-video-browser-and-improved-tmux/
- Alacritty draws no images. https://github.com/alacritty/alacritty/issues/4763

## Known gaps

- Pre-existing: the diagram preview runs plantuml on a PR's own `.puml` files with the
  default security profile, so a third-party PR can make the host fetch any URL. Phase 1
  hardens only report-folder diagrams. Ticket: to draft.
