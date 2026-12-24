package ui

import (
	_ "embed"
	"runtime"
	"runtime/debug"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/mattn/go-runewidth"

	"github.com/kode4food/toe/internal/geom"
	"github.com/kode4food/toe/internal/i18n"
	"github.com/kode4food/toe/internal/tui"
)

type aboutComponent struct {
	overlayBuf
	lines    []popupLine
	logo     *previewImageEntry
	showLogo bool
}

const (
	AboutVersion     i18n.Key = "about.version"
	AboutDevelopment i18n.Key = "about.development"
)

const (
	// The popup is bounded so it stays readable on a large screen
	aboutMaxWidth  = 52
	aboutMaxHeight = 16

	aboutLogoName   = "about-logo.png"
	aboutLogoWidth  = 10
	aboutLogoHeight = 5
	aboutLogoGap    = 1

	// Branding and legal notices are not translated
	aboutTitle     = "Thom's Own Editor (toe)"
	aboutTagline   = "A modal terminal editor\nfor systems programming"
	aboutCopyright = "Copyright (c) 2026 Thomas S. Bradford"
	aboutLicense   = "MIT License"
	aboutURL       = "https://github.com/kode4food/toe"
)

var (
	//go:embed about-logo.png
	aboutLogo string

	_ BufferOverlayComponent = (*aboutComponent)(nil)
	_ previewImager          = (*aboutComponent)(nil)
)

func newAboutComponent(images *imageRegistry) *aboutComponent {
	a := &aboutComponent{}
	if !images.graphics {
		return a
	}
	if img, err := decodeImage(aboutLogoName, []byte(aboutLogo)); err == nil {
		a.logo = imagePreview(img, "")
	}
	return a
}

// HandleEvent dismisses the popup on any key or click
func (*aboutComponent) HandleEvent(_ *Context, msg tea.Msg) (EventResult, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.Code {
		case tea.KeyEscape:
			return consumedWith(popLayer), nil
		}
		return ignoredWith(popLayer), nil
	case tea.MouseClickMsg:
		return consumedWith(popLayer), nil
	case tea.MouseWheelMsg:
		// swallowed so the document behind the popup does not scroll
		return consumed(), nil
	}
	return ignored(), nil
}

// Cursor leaves the cursor to the layer below
func (*aboutComponent) Cursor(*Context, geom.Size) (tea.Cursor, bool) {
	return tea.Cursor{}, false
}

// Layout centers the popup on the screen
func (a *aboutComponent) Layout(_ *Context, screen geom.Size) (geom.Area, bool) {
	lines, size := measureTextPopup(geom.Size{
		Width:  min(screen.Width, aboutMaxWidth),
		Height: min(screen.Height, aboutMaxHeight),
	}, aboutText())
	centerPopupLines(lines, (popup{padX: overlayPadX}).innerArea(geom.Area{Size: size}).Width)
	withLogo := size.Height + aboutLogoHeight + aboutLogoGap
	a.showLogo = a.logo != nil && withLogo <= screen.Height-overlayKeepClear
	if a.showLogo {
		lines = append(make([]popupLine, aboutLogoHeight+aboutLogoGap), lines...)
		size.Height = withLogo
	}
	a.lines = lines
	return geom.Area{
		X:    max((screen.Width-size.Width)/2, 0),
		Y:    max((screen.Height-size.Height)/2, 0),
		Size: size,
	}, true
}

// PaintBuffer draws the about popup
func (a *aboutComponent) PaintBuffer(cx *Context, pl geom.Area) *tui.Buffer {
	return a.maybePaint(cx, pl.Size, func(buf *tui.Buffer) {
		paintTextPopup(cx, buf, a.lines)
		a.paintLogo(cx, buf)
	})
}

func (a *aboutComponent) previewImageCmd(cx *Context, _ geom.Size) tea.Cmd {
	if a.logo == nil {
		return nil
	}
	return cx.images.display(displayArgs{
		img:   a.logo.image,
		id:    a.logo.id,
		cells: aboutLogoSize(),
	})
}

func (a *aboutComponent) hasPreviewImage(*Context, geom.Size) bool {
	return a.logo != nil
}

func (a *aboutComponent) paintLogo(cx *Context, buf *tui.Buffer) {
	cells := aboutLogoSize()
	if !a.showLogo || !cx.images.isReady(a.logo.id, cells) {
		return
	}
	th := cx.Theme()
	inner := (popup{padX: overlayPadX}).innerArea(geom.Area{Size: buf.Size})
	a.logo.renderInto(&previewCtx{
		images:     cx.images,
		size:       cells,
		theme:      th,
		background: th.Get("ui.popup").BgColor(),
	}, buf, geom.Point{
		X: inner.Center(cells).X,
		Y: inner.Y,
	})
}

func aboutLogoSize() geom.Size {
	return geom.Size{
		Width:  aboutLogoWidth,
		Height: aboutLogoHeight,
	}
}

func centerPopupLines(lines []popupLine, width int) {
	for i, line := range lines {
		pad := max((width-runewidth.StringWidth(line.text))/2, 0)
		lines[i].text = strings.Repeat(" ", pad) + line.text
	}
}

func aboutText() string {
	version := i18n.Text(AboutDevelopment)
	if v := buildVersion(); v != "" {
		version = i18n.Text(AboutVersion) + " " + v
	}
	platform := runtime.Version() + " " + runtime.GOOS + "/" + runtime.GOARCH
	return strings.Join([]string{
		"# " + aboutTitle,
		"",
		aboutTagline,
		"",
		version,
		platform,
		"",
		aboutCopyright,
		aboutLicense,
		"",
		aboutURL,
	}, "\n")
}

func buildVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	v := info.Main.Version
	if v == "" || v == "(devel)" || strings.Contains(v, "+") ||
		strings.Count(v, "-") > 1 {
		return ""
	}
	return v
}
