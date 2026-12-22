# Lip Gloss v1 → v2 Migration Plan

Status: **Draft — revised after a trial migration (2026-12-22)**

## 1. Summary

Migrate the project's direct use of Lip Gloss from `github.com/charmbracelet/lipgloss`
(v1.1.0) to `charm.land/lipgloss/v2` (v2.1.1), with **no visible behaviour
regressions**. Implementation may change; the rendered TUI must not.

The migration is intentionally scoped to **Lip Gloss only**. Bubble Tea
(`v1.3.10`) and Bubbles (`v0.21.0`) stay on v1 in this plan. That decision has one
consequence we must handle explicitly (Section 4): Bubbles v1 exposes Lip Gloss
v1 style types, so a single field assignment will not compile unless bridged.

A trial migration in a scratch copy of the repo found three more problems. This
plan now handles them:

- The build fails unless `x/cellbuf` moves too (Section 5.1).
- `Width`/`Height` now include borders. The code still compiles, but the layout
  breaks (Section 3.3).
- `Render` no longer downsamples colours, and Bubble Tea v1 does not do it
  either (Section 3.4).

## 2. Current state

| Item | Value |
|---|---|
| Lip Gloss | `github.com/charmbracelet/lipgloss v1.1.0` (direct) |
| Bubble Tea | `github.com/charmbracelet/bubbletea v1.3.10` |
| Bubbles | `github.com/charmbracelet/bubbles v0.21.0` |
| `charmbracelet/x/ansi` | `v0.10.1` (direct — used by `placeOver`) |
| `charmbracelet/x/cellbuf` | `v0.0.13-0.20250311204145-2c3ea96c31dd` (indirect — used by Lip Gloss v1, Bubble Tea v1 and Bubbles v0.21) |
| Go | `1.26.0` (matches Lip Gloss v2.1.1's minimum) |

Files that import Lip Gloss directly:

| File | Usage |
|---|---|
| `internal/client/ui/styles.go` | Colour constants, static styles |
| `internal/client/ui/view.go` | Layout: borders, joins, place, size, width |
| `internal/client/ui/model.go` | `styleModal` sizing, `PromptStyle` assignment |
| `internal/client/ui/update_test.go` | Width assertions in tests |

Also affected (non-code):

- `go.mod` / `go.sum` — module path change.
- `docs/fix-create-room-modal.md` — references the old API (historical note only; no code impact).
- `CLAUDE.md` — mentions `lipgloss` in the dependency list (reference only).

`internal/client/ui/view.go` and `update_test.go` also import
`github.com/charmbracelet/x/ansi` directly (the `placeOver` helper uses
`ansi.Strip`, `ansi.Truncate`, `ansi.TruncateLeft`, `ansi.StringWidth`). This
matters for the dependency-convergence analysis in Section 7.1.

### 2.1 Complete API inventory

Every Lip Gloss symbol used in the codebase, with its v2 status:

| v1 usage | v2 status | Action |
|---|---|---|
| `lipgloss.NewStyle()` | Exists, same signature | None |
| `.Render(...)` | Exists, but **no longer downsamples colours** | **Change** (Section 3.4) |
| `.Foreground(c)` | Takes `color.Color` | None |
| `.Bold(bool)` / `.Italic(bool)` | Exist | None |
| `.Padding(…)` / `.PaddingLeft(int)` | Exist | None |
| `.Width(int)` / `.Height(int)` | Exist, but **now include borders** | **Change** (Section 3.3) |
| `.Border(Border)` / `.BorderStyle(Border)` | Both exist | None |
| `.BorderRight(bool)` | Exists | None |
| `.BorderForeground(…color.Color)` | Exists | None |
| `lipgloss.RoundedBorder()` | Exists | None |
| `lipgloss.JoinHorizontal` / `JoinVertical` | Exist | None |
| `lipgloss.Top/Left/Center/Right/Bottom` | Exist | None |
| `lipgloss.Place(w, h, hPos, vPos, str)` | Exists, same signature | None |
| `lipgloss.Width(string)` (measure) | Exists | None |
| `lipgloss.Size(string)` (measure) | Exists | None |
| `style.GetWidth()` / `style.GetHorizontalPadding()` | Exist; `GetWidth()` now includes borders | **Change** (Section 3.3) |
| `lipgloss.Color` **as a type** | **Removed** — now `func Color(string) color.Color` | **Change** |
| `lipgloss.Color(string)` as a call | Exists | None |

Symbols **not used** anywhere in the Go code (verified by grep; no action):
`WithWhitespaceForeground`, `WithWhitespaceBackground`, `WithWhitespaceChars`,
`Background`, `BorderBackground`, the renderer APIs (`DefaultRenderer`,
`SetDefaultRenderer`, `NewRenderer`, `SetColorProfile`), `AdaptiveColor`,
`CompleteColor`, `CompleteAdaptiveColor`, `HasDarkBackground`, `TerminalColor`,
and the print helpers (`lipgloss.Println`/`Sprint`; Section 3.4 adds one `Sprint` call).

## 3. Breaking changes that affect us

### 3.1 Module path

```
github.com/charmbracelet/lipgloss  →  charm.land/lipgloss/v2
```

### 3.2 `Color` is now a function, not a type

`styles.go` declares the palette as typed constants:

```go
const (
    colorFocus   lipgloss.Color = "62"
    colorMuted   lipgloss.Color = "240"
    colorSuccess lipgloss.Color = "40"
    colorWarning lipgloss.Color = "220"
    colorError   lipgloss.Color = "196"
)
```

`lipgloss.Color` is no longer a type, so these do not compile. They must become
package-level variables whose value is the result of the `Color` function:

```go
var (
    colorFocus   = lipgloss.Color("62")
    colorMuted   = lipgloss.Color("240")
    colorSuccess = lipgloss.Color("40")
    colorWarning = lipgloss.Color("220")
    colorError   = lipgloss.Color("196")
)
```

Each variable is now an `image/color.Color`. Every downstream call
(`.Foreground(colorError)`, `.Foreground(colorMuted)`, `.BorderForeground(colorMuted)`,
`.BorderForeground(colorFocus)`) already passes these as `color.Color`, so no
other call site changes.

`lipgloss.Color(v)` in `view.go` (profile colour swatch) is already a call, not a
type usage, so it continues to compile unchanged.

### 3.3 `Width` and `Height` now include borders

In v1, `Width`/`Height` set the size of the content plus padding, and the
border was drawn outside that size. In v2 they set the size of the whole block,
border included: the `Width` doc comment in `set.go` says "your styled content
will exactly equal the size set here", and `style.go:409-411` subtracts the
border. The upgrade guide does not mention this. The code still compiles, so
only the rendered output shows the change.

In the trial run without the fixes below, a 100×30 window rendered 49 rows: the
sidebar and main pane lines alternated, and the help bar wrapped. Every
bordered style that sets a size must grow by its border:

| Location | v1 | v2 |
|---|---|---|
| `view.go:31-32` (`appStyle`, full border) | `Width(m.width - 2).Height(m.height - 2)` | `Width(m.width).Height(m.height)` |
| `view.go:52` (sidebar, right border only) | `Width(width)` | `Width(width + 1)` |
| `view.go:202` (profile page, full border) | `Width(60)` | `Width(62)` |
| `styles.go:50` (`styleModal`, full border) | `Width(40)` | `Width(42)` |
| `model.go:124` (`createInput.Width`) | `- styleModal.GetHorizontalPadding()` | `- styleModal.GetHorizontalFrameSize()` |
| `update_test.go:82` (`inner`) | `- styleModal.GetHorizontalPadding()` | `- styleModal.GetHorizontalFrameSize()` |

The viewport style (`view.go:116`) sets no size, and the profile label style
(`view.go:190`) has no border, so neither changes.

With these fixes, the rendered text (escape codes removed) was byte-identical to
v1 in all five captured screens. `TestCreateRoomModal_InputFillsModal` passes
with or without the fixes, because it uses the same formula as the code, so it
does not guard this. The golden test (Section 6.5) does.

### 3.4 `Render` no longer downsamples colours

In v1, `Style.Render` downsampled colours to the terminal's profile (through
`termenv`) and honoured `NO_COLOR`. In v2, `Render` always writes full-fidelity
ANSI. Only Bubble Tea v2 or the Lip Gloss print helpers downsample (upgrade
guide, "Printing and Color Downsampling"), and Bubble Tea v1 writes `View()` as
it is. Without a fix:

- `NO_COLOR` no longer removes our colours.
- 16-colour terminals get 256-colour codes.
- The profile swatch always uses truecolor: v1 writes `38;5;208` on a
  256-colour terminal, v2 writes `38;2;255;136;0`.
- Bubbles' own styles still use v1 and still downsample, so one screen mixes
  both behaviours.

Fix: wrap both `return` values of `View()` (`view.go:18` and `view.go:44`) in
`lipgloss.Sprint(...)`. `Sprint` downsamples to the profile that
`lipgloss.Writer` detects for stdout when the program starts. In a
pseudo-terminal trial with a small test program (truecolor, `xterm-256color`
and `xterm` with 16 colours), v2 with `Sprint` wrote the same colour codes as
v1. Only the reset differs (`\e[m` for `\e[0m`, same effect). When stdout is
not a terminal (for example under `go test`), `Sprint` removes all escape
codes, as v1 does.

One difference stays: with `NO_COLOR` set, v1 also removed bold and italic. v2
keeps them and removes only the colours. See decision point 3 (Section 9).

### 3.5 Nothing else in scope changes

All other symbols used (Section 2.1) are source-compatible in v2. In particular:

- **No `WithWhitespace*` call sites exist** in the Go code. The modal dimming is
  done by the project's own `placeOver` helper, not by `lipgloss.Place` whitespace
  options, so the v2 `WithWhitespaceForeground`/`Background` removal does not
  touch any `.go` file. (The only `WithWhitespaceForeground`/`WithWhitespaceChars`
  references are in the historical note `docs/fix-create-room-modal.md`.)
- `Border` and `BorderStyle` both already exist in v1 and carry over unchanged;
  the single-argument form behaves identically.
- Padding/margin fill character: both v1.1.0 and v2 use a regular space `" "`,
  so there is no NBSP copy/paste regression. The trial run confirmed this.

## 4. The one hard coupling: Bubbles v1 exposes a v1 `Style`

Bubbles `v0.21.0` depends on Lip Gloss v1 and exposes its styles as v1 types:

```go
// github.com/charmbracelet/bubbles/textinput
type Model struct {
    PromptStyle      lipgloss.Style   // v1
    TextStyle        lipgloss.Style   // v1
    ...
}
```

`internal/client/ui/model.go` assigns our (now v2) style into a v1 field:

```go
createInput.PromptStyle = styleBold   // will not compile after the switch
```

This is the **only** place in the codebase where a project-owned style crosses
into a Bubbles type. (`viewport.Model.Style` exists but is never assigned by our
code.)

Two consequences:

1. **A direct v2 style cannot be assigned here** — the types differ.
2. **Lip Gloss v1 will remain in the module graph regardless**, because
   Bubble Tea v1 and Bubbles v1 require it transitively **and** the shim below
   imports it directly. A "v1-free" graph is only achievable by also migrating
   Bubble Tea and Bubbles to v2 (Section 8).

### 4.1 Recommended bridge

Keep a single, isolated, clearly-commented v1 import used only for the prompt
style, while the rest of the codebase uses v2:

```go
import (
    lipglossV1 "github.com/charmbracelet/lipgloss"
    "charm.land/lipgloss/v2"
    ...
)

// Bubbles v0.x exposes textinput.PromptStyle as a lipgloss v1 Style. The prompt
// must stay a v1 style until Bubbles is migrated to v2 (charm.land/bubbles/v2).
createInput.PromptStyle = lipglossV1.NewStyle().Bold(true)
```

This preserves the current behaviour exactly (bold, unstyled-colour prompt) and
is a two-line change contained in one file. It also means v1 remains a **direct**
requirement — which is expected and acceptable in this plan (see Sections 5.1 and
6.4).

Alternative (larger scope): migrate Bubbles (and Bubble Tea) to v2 so
`PromptStyle` becomes a v2 `Style` and the shim disappears — see Section 8.

## 5. Step-by-step changes

### 5.1 `go.mod`

```bash
go get charm.land/lipgloss/v2@v2.1.1 github.com/charmbracelet/x/cellbuf@v0.0.15
```

`cellbuf` must move too. Lip Gloss v2 raises `x/ansi` to v0.11.8, and the
current `cellbuf` (used by Lip Gloss v1, Bubble Tea v1 and Bubbles v0.21) does
not compile against it: `ansi.Style.Italic` now takes a `bool`, and `SlowBlink`
and `DoubleUnderline` no longer exist. `cellbuf` v0.0.15 compiles.

Do not remove the v1 requirement: `model.go` still imports v1 (the Section 4.1
shim), so v1 stays a **direct** requirement. This is expected.

Run `go mod tidy` after Sections 5.2–5.5, not now. Until a file imports v2,
tidy removes it again. See Section 7.1 for all version movements.

### 5.2 `internal/client/ui/styles.go`

1. Change the import to `"charm.land/lipgloss/v2"`.
2. Convert the colour `const` block to a `var` block using `lipgloss.Color("…")`
   (Section 3.2).
3. `styleModal`: change `Width(40)` to `Width(42)` (Section 3.3).

### 5.3 `internal/client/ui/view.go`

1. Change the import to `"charm.land/lipgloss/v2"`.
2. Apply the three `view.go` width changes in Section 3.3 (lines 31-32, 52
   and 202).
3. Wrap both `return` values of `View()` (lines 18 and 44) in
   `lipgloss.Sprint(...)` (Section 3.4).
4. No other changes. (`lipgloss.Place` at line 205 takes no whitespace options;
   `lipgloss.Size`/`lipgloss.Width`/`lipgloss.Color(v)` are all unchanged; the
   `x/ansi` import is untouched by the Lip Gloss switch.)

### 5.4 `internal/client/ui/model.go`

1. Change the import to `"charm.land/lipgloss/v2"`.
2. Add the aliased v1 import and bridge the `PromptStyle` assignment
   (Section 4.1).
3. Line 124: replace `styleModal.GetHorizontalPadding()` with
   `styleModal.GetHorizontalFrameSize()` (Section 3.3).

### 5.5 `internal/client/ui/update_test.go`

1. Change the import to `"charm.land/lipgloss/v2"`.
2. Line 82: replace `styleModal.GetHorizontalPadding()` with
   `styleModal.GetHorizontalFrameSize()` (Section 3.3).

### 5.6 Documentation (optional, low priority)

- `docs/fix-create-room-modal.md`: note that the historical snippet's
  `WithWhitespaceForeground`/`WithWhitespaceChars` correspond to v2's
  `WithWhitespaceStyle(...)`/`WithWhitespaceChars(...)`. This file is not compiled
  and has no code impact.
- `CLAUDE.md`: note the v2 dependency in the dependency list.

## 6. Verification (no-regression proof)

1. **Build**: `mise run build` (or `go build ./...`).
2. **Tests**: `go test ./...`.
3. **Vet / lint**: `go vet ./...` and `golangci-lint run` (if configured).
4. **Module graph**: `go list -m all | grep -E "lipgloss|x/ansi|x/cellbuf"` —
   confirm `charm.land/lipgloss/v2` is present, `github.com/charmbracelet/lipgloss`
   is still a **direct** requirement (expected, due to the shim), `x/ansi` is
   v0.11.8 and `x/cellbuf` is v0.0.15.
5. **Rendered-layout golden test** (the core regression guarantee). Add a test
   that snapshots `ansi.Strip(m.View())` for each state below and asserts
   byte-equality with committed golden files. Requirements to make this
   meaningful rather than vacuous:
   - **Compare the text without escape codes, not the raw bytes.** Raw bytes
     cannot match: under `go test`, stdout is not a terminal, so v1 writes no
     escape codes at all, and in a terminal v2 writes other bytes for the same
     colours (`\e[m` for `\e[0m`). `COLORTERM`/`TERM` do not change this; only
     v1's `SetColorProfile` does, and v2 does not have it. The stripped text
     catches every layout change, including Section 3.3. Step 6 checks colours.
   - **Drive state through `Update`, not a bare `NewModel()`.** `View()` returns
     the `"Loading..."` string until `m.ready` is true, and `ready`,
     `viewport`, and `input.Width` are only set when `Update` processes a
     `tea.WindowSizeMsg`. Use `m, _ = m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})`
     first (mirroring the existing `update_test.go` setup).
   - **Cover the distinct render paths, not just the default.** Use a small table
     of states: default (input focused), `focusRooms` (sidebar re-colour), a
     non-empty room list and message history, the error banner (`m.err != nil`),
     the "Reconnecting…" warning, `focusCreateRoom` (modal + `placeOver` overlay,
     including a wide rune such as `界` near the overlay edge to exercise the
     `x/ansi` path), a message with a ZWJ emoji such as `👩‍💻` (the `x/ansi`
     width engine changed), and `focusProfile` (the `lipgloss.Color(v)` swatch). A
     single default snapshot proves almost nothing.
   - **Capture the golden files from the v1 tree, and never regenerate them.**
     The point is to prove the migration is a no-op, so the golden files must be
     produced by the pre-migration code and left untouched by the migration diff.
     Commit the test and its golden files before the migration commit. Assert
     with `require.Equal` on the full string (not `Contains`).
6. **Manual smoke test**: `DEBUG=1 mise run dev` and visually confirm the sidebar
   borders, room list, message viewport, status/typing line, character counter,
   create-room modal (dimmed backdrop via `placeOver`), and profile page all
   render as before. Also confirm that:
   - the frame fills the window exactly, with no extra rows and no wrapped help
     bar (Section 3.3);
   - the colours look the same as v1 in your normal terminal and with
     `TERM=xterm`, and `NO_COLOR=1` removes all colour (Section 3.4).

Note: `TestPlaceOver_KeepsColumnsAroundWideRunes` (already in `update_test.go`)
is a useful narrow guard for the `x/ansi` overlay path and should be kept. It
passed on `x/ansi` v0.11.8 in the trial run.

## 7. Risks and mitigations

| Risk | Impact | Mitigation |
|---|---|---|
| `x/cellbuf` v0.0.13 against `x/ansi` v0.11.8 (Section 5.1) | **Compile error** (seen in the trial run) | Bump `cellbuf` to v0.0.15 (trial run: build, vet and `ui` tests pass) |
| `Width`/`Height` include borders (Section 3.3) | **Broken layout, no compile error** (49 rows in a 30-row window) | The fixes in Section 3.3; stripped-text golden test; smoke test |
| `Render` no longer downsamples colours (Section 3.4) | `NO_COLOR` ignored; colour codes the terminal cannot show | `lipgloss.Sprint` in `View()`; smoke test with `TERM=xterm` and `NO_COLOR=1` |
| `PromptStyle` type boundary (Section 4) | Compile error | Aliased v1 shim, isolated to one line + comment |
| `x/ansi` direct bump v0.10.1 → v0.11.8 (Section 7.1) | **Plausible silent rendering change** in `placeOver` and in Bubble Tea's line wrapping | The four used symbols (`Strip`/`Truncate`/`TruncateLeft`/`StringWidth`) keep their signatures; in the trial run the wide-rune test passed and the `界` screens did not change; add a ZWJ emoji state to the golden test; smoke test |
| `go-runewidth` v0.0.16 → v0.0.24 (Section 7.1) | Width-table drift changes wrapping/cursor/`lipgloss.Width` in Bubbles v1 | Covered by golden test + smoke test |
| `lipgloss.Color(v)` now parses at call time and returns `NoColor` on invalid input | The colour-swatch line could silently drop colour | The guard `len(v) == len("#ff8800")` checks length only, not validity, so the mitigation is weaker than it looks; in practice the value is a server-validated hex, so risk is negligible |
| Subtle rendering differences in v2 | Visual regression | Golden test + manual smoke test |

Rollback: do the migration as a **single atomic commit**; `git revert` then
undoes everything: the four source files plus `go.mod` and `go.sum`. The golden
test goes in an earlier commit (Section 6.5), so a revert keeps it.

### 7.1 Transitive / direct dependency convergence

Adding Lip Gloss v2 raises several shared libraries via Go's MVS (max of all
requirements). Movements seen in the trial run (`go get` + `go mod tidy`):

| Module | Current | Post-migration | Notes |
|---|---|---|---|
| `charmbracelet/x/ansi` | v0.10.1 (**direct**) | v0.11.8 | **Direct** first-party dep (`placeOver`); width engine changes from runewidth/uniseg to clipperhouse/displaywidth + uax29 — can shift `StringWidth`/`Truncate` for ZWJ emoji, flags, combining marks |
| `charmbracelet/x/cellbuf` | v0.0.13-0.20250311… | v0.0.15 | **Manual bump required**: v0.0.13 does not compile against `x/ansi` v0.11.8 (Section 5.1) |
| `charmbracelet/colorprofile` | v0.2.3-0.20250311… | v0.4.3 | Lip Gloss v2 requires it directly and uses it for `Sprint` (Section 3.4). Low risk |
| `charmbracelet/x/term` | v0.2.1 | v0.2.2 | Patch bump. Low risk |
| `lucasb-eyer/go-colorful` | v1.2.0 | v1.4.1 | Additive. Low risk |
| `mattn/go-runewidth` | v0.0.16 | v0.0.24 | Width tables moved; affects Bubbles v1 text measurement |
| `golang.org/x/sys` | v0.41.0 | v0.47.0 | Low risk |
| `golang.org/x/sync` | v0.19.0 | v0.22.0 | Low risk |
| `aymanbagabas/go-udiff` | v0.2.0 | v0.4.1 | Transitive. Low risk |
| *new*: `charmbracelet/ultraviolet`, `clipperhouse/displaywidth`, `clipperhouse/uax29/v2`, `charmbracelet/x/termios`, `charmbracelet/x/windows` | absent | added | Added by v2 |

Of these movements, **`x/cellbuf`** breaks the build until it is bumped. The
**`x/ansi`** bump (the width algorithm changes) and **`go-runewidth`** (width-table
drift under Bubbles v1) can change widths silently. In the trial run the `界`
screens did not change; ZWJ emoji, flags and combining marks are not yet tested.
Only the golden test and a smoke test will catch such changes.

## 8. Follow-up (out of scope for this plan)

To fully remove Lip Gloss v1 from the dependency graph, Bubble Tea and Bubbles
must also migrate to `charm.land/bubbletea/v2` and `charm.land/bubbles/v2`. This
is the state Charm recommends, removes the `PromptStyle` shim, and aligns all
shared `x/*` and `colorprofile` versions. It is a separate, larger migration
with its own breaking changes (Bubble Tea v2 model/program API, Bubbles v2
component changes) and should be planned and reviewed independently. Bubble Tea
v2 also downsamples colours itself, so the `lipgloss.Sprint` wrap (Section 3.4)
goes away. The width fixes (Section 3.3) are needed on both paths.

## 9. Decision points

1. **Scope** — Lip Gloss only (this plan), the full Charm v2 stack (Section 8),
   or no migration until we need a v2 feature? Lip Gloss only now needs the
   `cellbuf` bump, the v1 shim, the width fixes and the `Sprint` wrap, and
   Lip Gloss v1 stays in the module graph. The full stack removes the shim and
   the `Sprint` wrap, but changes the Bubble Tea and Bubbles APIs. This plan does
   not yet say why we migrate; choose with that reason in mind.
2. **Prompt shim style** — the inline aliased import in `model.go` (recommended)
   versus a named package-level `promptStyleV1` variable in `styles.go`.
3. **`NO_COLOR` and bold/italic** — with `NO_COLOR` set, v1 also removed bold and
   italic; v2 with `Sprint` keeps them (Section 3.4). Accept this (recommended:
   `NO_COLOR` asks only for no colour), or strip all escape codes in `View()`
   when `NO_COLOR` is set.

## 10. References

- [Lip Gloss v2 Upgrade Guide](https://github.com/charmbracelet/lipgloss/blob/main/UPGRADE_GUIDE_V2.md)
- [Lip Gloss v2.0.0 release notes](https://github.com/charmbracelet/lipgloss/releases/tag/v2.0.0)
- Local v2 source inspected at `$(go env GOMODCACHE)/charm.land/lipgloss/v2@v2.1.1`
  (`style.go`, `set.go`, `get.go`, `color.go`, `borders.go`, `join.go`,
  `align.go`, `position.go`, `size.go`, `whitespace.go`, `writer.go`).
