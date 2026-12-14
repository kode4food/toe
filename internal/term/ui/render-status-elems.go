package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/mattn/go-runewidth"

	"github.com/kode4food/toe/internal/core"
	"github.com/kode4food/toe/internal/i18n"
	"github.com/kode4food/toe/internal/view"
)

type (
	statusElemFn func(*statusElemCtx) statusElem

	statusDocFlags struct {
		readOnly bool
		modified bool
	}
)

const (
	statusReadOnlyIcon  = "\uf023" // '' - nf-fa-lock
	statusModifiedIcon  = "\uf448" // '' - nf-oct-pencil
	statusReadOnlyAscii = "ro"
	statusModifiedAscii = "*"
)

var (
	statusElemFns = map[view.StatusLineElement]statusElemFn{
		view.StatusLineMode:             statusElemMode,
		view.StatusLineFileName:         statusElemFileName,
		view.StatusLineFileBaseName:     statusElemFileBaseName,
		view.StatusLineFileAbsolutePath: statusElemFileAbsPath,
		view.StatusLineFileStatus:       statusElemFileStatus,
		view.StatusLineReadOnly:         statusElemReadOnly,
		view.StatusLineModified:         statusElemModified,
		view.StatusLineSelections:       statusElemSelections,
		view.StatusLinePrimaryLen:       statusElemPrimaryLen,
		view.StatusLinePosition:         statusElemPosition,
		view.StatusLinePercent:          statusElemPercent,
		view.StatusLineTotalLines:       statusElemTotalLines,
		view.StatusLineFileEncoding:     statusElemEncoding,
		view.StatusLineFileLineEnding:   statusElemLineEnding,
		view.StatusLineFileIndentStyle:  statusElemIndentStyle,
		view.StatusLineFileType:         statusElemFileType,
		view.StatusLineDiagnostics:      statusElemDiagnostics,
		view.StatusLineVersionControl:   statusElemVersionControl,
		view.StatusLineSpinner:          statusElemSpinner,
	}

	spinFrames = []string{
		"\u280b", // ⠋
		"\u2819", // ⠙
		"\u2839", // ⠹
		"\u2838", // ⠸
		"\u283c", // ⠼
		"\u2834", // ⠴
		"\u2826", // ⠦
		"\u2827", // ⠧
		"\u2807", // ⠇
		"\u280f", // ⠏
	}
)

func statusElemMode(s *statusElemCtx) statusElem {
	return statusBadge(s.mode.String(), s.modeSt)
}

func statusElemFileName(s *statusElemCtx) statusElem {
	return statusElem{
		text:  s.doc.RelativeName(s.editor.Cwd()),
		style: s.baseTUI,
		prose: true,
		title: fitPathTitle,
	}
}

func statusElemFileBaseName(s *statusElemCtx) statusElem {
	return statusElem{
		text:  filepath.Base(s.doc.Path()),
		style: s.baseTUI,
		prose: true,
		title: fitPlainTitle,
	}
}

func statusElemFileAbsPath(s *statusElemCtx) statusElem {
	return statusElem{
		text:  s.doc.Path(),
		style: s.baseTUI,
		prose: true,
		title: fitPathTitle,
	}
}

func statusElemFileStatus(s *statusElemCtx) statusElem {
	return statusFlags(s, statusDocFlags{
		readOnly: s.doc.ReadOnly(),
		modified: s.doc.Modified(),
	})
}

func statusElemReadOnly(s *statusElemCtx) statusElem {
	return statusFlags(s, statusDocFlags{readOnly: s.doc.ReadOnly()})
}

func statusElemModified(s *statusElemCtx) statusElem {
	return statusFlags(s, statusDocFlags{modified: s.doc.Modified()})
}

func statusElemSelections(s *statusElemCtx) statusElem {
	if s.selCount == 1 {
		return statusElem{
			text:  "1 sel",
			style: s.baseTUI,
		}
	}
	return statusElem{
		text:  fmt.Sprintf("%d/%d sels", s.primIdx+1, s.selCount),
		style: s.baseTUI,
	}
}

func statusElemPrimaryLen(s *statusElemCtx) statusElem {
	return statusElem{
		text:  fmt.Sprintf("%d", s.primLen),
		style: s.baseTUI,
	}
}

func statusElemPosition(s *statusElemCtx) statusElem {
	return statusElem{
		text:  fmt.Sprintf("%d:%d", s.cursor.Line, s.cursor.Column),
		style: s.baseTUI,
	}
}

func statusElemPercent(s *statusElemCtx) statusElem {
	pct := 0
	if s.totalLines > 0 {
		pct = (s.cursor.Line * 100) / s.totalLines
	}
	return statusElem{
		text:  fmt.Sprintf("%d%%", pct),
		style: s.baseTUI,
	}
}

func statusElemTotalLines(s *statusElemCtx) statusElem {
	return statusElem{
		text:  fmt.Sprintf("%d", s.totalLines),
		style: s.baseTUI,
	}
}

func statusElemEncoding(s *statusElemCtx) statusElem {
	label := view.EncodingUTF8
	if s.doc.HasBOM() {
		label = view.EncodingUTF8BOM
	}
	return statusElem{
		text:  label,
		style: s.baseTUI,
	}
}

func statusElemLineEnding(s *statusElemCtx) statusElem {
	label := core.LineEndingNameLF
	if s.doc.LineEnding() == core.LineEndingCRLF {
		label = core.LineEndingNameCRLF
	}
	return statusElem{
		text:  label,
		style: s.baseTUI,
	}
}

func statusElemIndentStyle(s *statusElemCtx) statusElem {
	indent := s.doc.IndentStyle()
	var label string
	if indent.IsTabs() {
		label = "tabs"
	} else {
		label = fmt.Sprintf("spaces:%d", indent.Width())
	}
	return statusElem{
		text:  label,
		style: s.baseTUI,
	}
}

func statusElemFileType(s *statusElemCtx) statusElem {
	lang := s.doc.Lang()
	if lang == "" {
		lang = view.DefaultLanguage
	}
	return statusElem{
		text:  lang,
		style: s.baseTUI,
	}
}

func statusElemDiagnostics(s *statusElemCtx) statusElem {
	counts := s.doc.DiagnosticCounts()
	var parts []string
	if counts.Errors > 0 {
		parts = append(parts, fmt.Sprintf("E:%d", counts.Errors))
	}
	if counts.Warnings > 0 {
		parts = append(parts, fmt.Sprintf("W:%d", counts.Warnings))
	}
	if counts.Info > 0 {
		parts = append(parts, fmt.Sprintf("I:%d", counts.Info))
	}
	if counts.Hints > 0 {
		parts = append(parts, fmt.Sprintf("H:%d", counts.Hints))
	}
	if len(parts) == 0 {
		return statusElem{}
	}
	return statusElem{
		text:  strings.Join(parts, " "),
		style: s.baseTUI,
	}
}

func statusElemVersionControl(s *statusElemCtx) statusElem {
	vc := s.editor.VersionControl()
	if vc == nil {
		return statusElem{}
	}
	head, _ := vc.HeadName(s.doc)
	if head == "" {
		return statusElem{}
	}
	return statusElem{
		text:  head,
		style: s.baseTUI,
	}
}

func statusElemSpinner(s *statusElemCtx) statusElem {
	ls := s.editor.LanguageServerController()
	if ls == nil || !ls.Busy() {
		return statusElem{}
	}
	frame := spinFrames[s.spinFrame%len(spinFrames)]
	return statusElem{
		text:  frame,
		style: s.spinSt,
	}
}

func statusElemMacroRecording(s *statusElemCtx) statusElem {
	if !s.recording {
		return statusElem{}
	}
	text := fmt.Sprintf("%s %c", i18n.Text(i18n.StatusMacroRecording), s.macroReg)
	if s.blinkFrame%2 == 1 {
		return statusBadge(strings.Repeat(" ", runewidth.StringWidth(text)), s.baseTUI)
	}
	return statusBadge(text, s.macroSt)
}

func statusElemPaneMaximized(s *statusElemCtx) statusElem {
	if !s.editor.Tree().Maximized() {
		return statusElem{}
	}
	return statusBadge(i18n.Text(i18n.StatusPaneMaximized), s.maximizeSt)
}

func statusElemRegister(s *statusElemCtx) statusElem {
	reg := s.editor.ActiveRegister()
	if reg == 0 {
		return statusElem{}
	}
	return statusElem{
		text:  fmt.Sprintf("reg=%c", reg),
		style: s.baseTUI,
	}
}

func statusFlags(s *statusElemCtx, flags statusDocFlags) statusElem {
	ro, mod := statusReadOnlyAscii, statusModifiedAscii
	if s.editor.Options().NerdFonts {
		ro, mod = statusReadOnlyIcon, statusModifiedIcon
	}
	var marks []string
	if flags.readOnly {
		marks = append(marks, ro)
	}
	if flags.modified {
		marks = append(marks, mod)
	}
	if len(marks) == 0 {
		return statusElem{}
	}
	return statusElem{
		text:    strings.Join(marks, " "),
		style:   s.baseTUI,
		compact: true,
		prose:   true,
	}
}
