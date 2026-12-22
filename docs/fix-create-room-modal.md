# Fix the "Create New Room" modal styling

The create-room modal is the one UI element that doesn't match the rest of the app.
It is built inline in `internal/client/ui/view.go` (`renderCreateRoomModal`) instead of
using the shared palette and static styles in `internal/client/ui/styles.go`, and it is
missing several of the visual conventions the other panels follow.

## Problems

1. **No dimmed backdrop.** The modal replaces the whole view
   (`view = m.renderCreateRoomModal()` in `View`), so it floats on the terminal's
   default background instead of dimming the app behind it. This is the main reason it
   looks disconnected from the rest of the UI.

2. **Wrong border color.** The modal uses `colorFocus` (the active-panel highlight color)
   for its border. Every other border in the app uses `colorMuted`; `colorFocus` is
   reserved for whichever panel currently has focus.

3. **Styles built inline.** `lipgloss.NewStyle()` is recreated on every render, unlike
   the rest of the app where styles are defined once in `styles.go`.

4. **Bare input.** `createRoomInput` has no prompt, no placeholder style, no cursor
   style, and its hardcoded `Width = 30` doesn't fill the modal (inner width is 34), so
   the input ends with a ragged gap.

5. **Flat title and help.** The title is only `Bold(true)` (no accent), and the help line
   is a single muted string instead of the key/description styling used in the help bar.

## Fixes

### 1. Move modal styles into `styles.go`

Add static styles alongside the existing ones, reusing the palette:

```go
const (
	colorOverlay  lipgloss.Color = "236" // dimmed backdrop behind the modal
)

var (
	styleOverlay = lipgloss.NewStyle().Background(colorOverlay)

	styleModal = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorMuted).
		Padding(1, 2).
		Width(40).
		Background(colorModalBg)

	styleModalTitle = lipgloss.NewStyle().Foreground(colorFocus).Bold(true)
	styleModalHelp  = lipgloss.NewStyle().Foreground(colorMuted)
	styleModalInput = lipgloss.NewStyle().Width(34) // 40 - 2 border - 4 padding
)
```

### 2. Add a dimmed backdrop and render the modal over it

Replace the body of `renderCreateRoomModal` so the modal sits on top of a dimmed
full-size overlay, mirroring the app's rounded-border look:

```go
func (m Model) renderCreateRoomModal() string {
	content := lipgloss.JoinVertical(
		lipgloss.Left,
		styleModalTitle.Render("Create New Room"),
		"",
		styleModalInput.Render(m.createRoomInput.View()),
		"",
		styleModalHelp.Render("Press Enter to create, Esc to cancel"),
	)

	modal := styleModal.Render(content)
	backdrop := styleOverlay.
		Width(m.width).
		Height(m.height).
		Render("")

	return lipgloss.Place(
		m.width,
		m.height,
		lipgloss.Center,
		lipgloss.Center,
		modal,
		lipgloss.WithWhitespaceChars(" "),
		lipgloss.WithWhitespaceForeground(colorOverlay),
	)
}
```

For a full dimmed backdrop, render `modal` over `backdrop` (see note below) rather than
relying on `Place` alone, so the area around the modal is darkened, not just padded.

### 3. Style the input in `model.go`

In `NewModel`, configure the `createInput` the same way a well-styled `textinput` should
be, and make its width match the modal's inner width:

```go
createInput := textinput.New()
createInput.Placeholder = "Enter room name..."
createInput.PlaceholderStyle = styleMuted
createInput.CharLimit = limits.MaxRoomNameLength
createInput.Width = 34
createInput.Prompt = "> "
createInput.PromptStyle = styleBold
```

Keep `createInput.Width` and the modal's inner width in a single constant so they can't
drift apart (see the `styleModal` / `styleModalInput` pair above).

## Result

- Modal border matches the muted borders used everywhere else.
- A dimmed backdrop ties the modal to the app instead of leaving it floating on black.
- The input fills the modal and has a visible prompt, muted placeholder, and matching width.
- The title uses the app's accent color and the help line follows the help-bar convention.

## Related files

- `internal/client/ui/view.go` — `renderCreateRoomModal`, `View`
- `internal/client/ui/styles.go` — palette and static styles
- `internal/client/ui/model.go` — `NewModel`, `createRoomInput` setup
