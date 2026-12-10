// Copyright 2026 Team 254. All Rights Reserved.
// Author: pat@patfairbank.com (Patrick Fairbank)

package web

import (
	"github.com/flopp/go-findfont"
	"github.com/jung-kurt/gofpdf"
	"path/filepath"
	"strings"
	"sync"
	"unicode"
)

const reportCoreFontFamily = "Arial"
const reportUtf8FontFamily = "ArialUTF8"

var (
	reportArialFontOnce sync.Once
	reportArialFonts    reportArialFontFiles
)

type reportArialFontFiles struct {
	regularPath string
	boldPath    string
}

type reportPdf struct {
	*gofpdf.Fpdf
	utf8Regular bool
	utf8Bold    bool
	usingUtf8   bool                     // The font set last is a UTF-8 one.
	coreText    func(text string) string // Turns UTF-8 into the built-in fonts' code page (cp1252).
}

// newReportPdf creates a PDF configured to use installed regular and bold Arial TTFs when available. If font discovery
// or registration fails, the PDF falls back to gofpdf's built-in Arial/Helvetica behavior.
func newReportPdf() *reportPdf {
	reportArialFontOnce.Do(
		func() {
			reportArialFonts = findArialFontFiles(findfont.List())
		},
	)
	pdf := gofpdf.New("P", "mm", "Letter", "font")
	if reportArialFonts.regularPath == "" {
		return &reportPdf{Fpdf: pdf}
	}

	if !registerReportFont(pdf, reportArialFonts.regularPath, "") {
		return &reportPdf{Fpdf: gofpdf.New("P", "mm", "Letter", "font")}
	}
	if reportArialFonts.boldPath != "" && !registerReportFont(pdf, reportArialFonts.boldPath, "B") {
		// A bad bold font should not break regular UTF-8 text; rebuild the PDF with only the regular font registered.
		pdf = gofpdf.New("P", "mm", "Letter", "font")
		if !registerReportFont(pdf, reportArialFonts.regularPath, "") {
			return &reportPdf{Fpdf: gofpdf.New("P", "mm", "Letter", "font")}
		}
		return &reportPdf{Fpdf: pdf, utf8Regular: true}
	}
	return &reportPdf{Fpdf: pdf, utf8Regular: true, utf8Bold: reportArialFonts.boldPath != ""}
}

func registerReportFont(pdf *gofpdf.Fpdf, fontPath string, style string) bool {
	pdf.SetFontLocation(filepath.Dir(fontPath))
	pdf.AddUTF8Font(reportUtf8FontFamily, style, filepath.Base(fontPath))
	return pdf.Ok()
}

// SetFont preserves the existing report call sites while swapping regular and bold Arial text to installed UTF-8 fonts.
func (pdf *reportPdf) SetFont(familyStr string, styleStr string, size float64) {
	if strings.EqualFold(familyStr, reportCoreFontFamily) {
		switch strings.ToUpper(styleStr) {
		case "":
			if pdf.utf8Regular {
				pdf.Fpdf.SetFont(reportUtf8FontFamily, "", size)
				pdf.usingUtf8 = true
				return
			}
		case "B":
			if pdf.utf8Bold {
				pdf.Fpdf.SetFont(reportUtf8FontFamily, "B", size)
				pdf.usingUtf8 = true
				return
			}
		}
	}
	pdf.Fpdf.SetFont(familyStr, styleStr, size)
	pdf.usingUtf8 = false
}

// printable readies text for the font in use. A UTF-8 font gets Hebrew in the order it is drawn in, since gofpdf
// draws every line left to right; a built-in font gets its own code page, which has the accented Latin letters
// (é, ç) but no Hebrew, which shows as dots rather than as garbled bytes.
func (pdf *reportPdf) printable(text string) string {
	if pdf.usingUtf8 {
		return visualOrder(text)
	}
	if pdf.coreText == nil {
		pdf.coreText = pdf.Fpdf.UnicodeTranslatorFromDescriptor("")
	}
	return pdf.coreText(text)
}

func (pdf *reportPdf) CellFormat(w, h float64, txtStr, borderStr string, ln int, alignStr string, fill bool,
	link int, linkStr string) {
	pdf.Fpdf.CellFormat(w, h, pdf.printable(txtStr), borderStr, ln, alignStr, fill, link, linkStr)
}

func (pdf *reportPdf) MultiCell(w, h float64, txtStr, borderStr, alignStr string, fill bool) {
	pdf.Fpdf.MultiCell(w, h, pdf.printable(txtStr), borderStr, alignStr, fill)
}

func (pdf *reportPdf) Text(x, y float64, txtStr string) {
	pdf.Fpdf.Text(x, y, pdf.printable(txtStr))
}

func isHebrew(r rune) bool { return r >= 0x0590 && r <= 0x05FF }

// isStrongLtr is a letter or digit of a left-to-right script, which ends a run of Hebrew.
func isStrongLtr(r rune) bool { return !isHebrew(r) && (unicode.IsLetter(r) || unicode.IsDigit(r)) }

// visualOrder puts a line holding Hebrew in the order it is drawn in, left to right: each run of Hebrew (with the
// spaces and punctuation between its words) is reversed, and in a line that starts in Hebrew the runs themselves are
// laid out right to left. Text without Hebrew is returned as is. This is the simple case of the Unicode bidirectional
// algorithm, enough for names: numbers and Latin words keep their own order.
func visualOrder(text string) string {
	runes := []rune(text)
	firstStrong := -1
	for i, r := range runes {
		if isHebrew(r) || isStrongLtr(r) {
			firstStrong = i
			break
		}
	}
	hasHebrew := false
	for _, r := range runes {
		hasHebrew = hasHebrew || isHebrew(r)
	}
	if !hasHebrew {
		return text
	}

	// Split into runs: a Hebrew run spans from a Hebrew letter to the last Hebrew letter before a left-to-right one.
	type run struct {
		text []rune
		rtl  bool
	}
	var runs []run
	for i := 0; i < len(runes); {
		if !isHebrew(runes[i]) {
			j := i
			for j < len(runes) && !isHebrew(runes[j]) {
				j++
			}
			runs = append(runs, run{runes[i:j], false})
			i = j
			continue
		}
		end, j := i, i
		for j < len(runes) && !isStrongLtr(runes[j]) {
			if isHebrew(runes[j]) {
				end = j
			}
			j++
		}
		runs = append(runs, run{runes[i : end+1], true})
		i = end + 1
	}

	rtlLine := firstStrong >= 0 && isHebrew(runes[firstStrong])
	var out []rune
	for k := range runs {
		r := runs[k]
		if rtlLine {
			r = runs[len(runs)-1-k]
		}
		piece := append([]rune(nil), r.text...)
		if r.rtl || rtlLine {
			// Hebrew is reversed; in a right-to-left line, so is the spacing around the left-to-right runs.
			if r.rtl {
				for a, b := 0, len(piece)-1; a < b; a, b = a+1, b-1 {
					piece[a], piece[b] = piece[b], piece[a]
				}
			} else {
				trimmed := strings.TrimSpace(string(piece))
				lead := len(string(piece)) - len(strings.TrimLeft(string(piece), " "))
				trail := len(string(piece)) - len(strings.TrimRight(string(piece), " "))
				piece = []rune(strings.Repeat(" ", trail) + trimmed + strings.Repeat(" ", lead))
			}
		}
		out = append(out, piece...)
	}
	return string(out)
}

// findArialFontFiles picks Arial-family TTFs from the font list returned by go-findfont. Arial Unicode is preferred for
// regular text when installed because regular Arial can lack symbols such as △ and ◅.
func findArialFontFiles(fontPaths []string) reportArialFontFiles {
	var fontFiles reportArialFontFiles
	var regularPath string
	var unicodePath string
	for _, fontPath := range fontPaths {
		style, ok := arialFontStyle(fontPath)
		if !ok {
			continue
		}
		switch style {
		case "":
			if regularPath == "" {
				regularPath = fontPath
			}
		case "U":
			if unicodePath == "" {
				unicodePath = fontPath
			}
		case "B":
			if fontFiles.boldPath == "" {
				fontFiles.boldPath = fontPath
			}
		}
		if unicodePath != "" && fontFiles.boldPath != "" {
			fontFiles.regularPath = unicodePath
			return fontFiles
		}
	}
	if fontFiles.regularPath == "" {
		if unicodePath != "" {
			fontFiles.regularPath = unicodePath
		} else {
			fontFiles.regularPath = regularPath
		}
	}
	return fontFiles
}

// arialFontStyle accepts common filenames for regular, Unicode, and bold Arial only.
func arialFontStyle(fontPath string) (string, bool) {
	fontName := strings.ToLower(filepath.Base(fontPath))
	if !strings.HasSuffix(fontName, ".ttf") {
		return "", false
	}
	normalizedName := normalizeFontName(strings.TrimSuffix(fontName, filepath.Ext(fontName)))
	for _, styleName := range []string{"italic", "oblique", "narrow", "black"} {
		if strings.Contains(normalizedName, styleName) {
			return "", false
		}
	}
	switch normalizedName {
	case "arial", "arialregular", "arialmt", "arialmtregular":
		return "", true
	case "arialunicode", "arialunicoderegular", "arialunicodems", "arialunicodemsregular", "arialuni":
		return "U", true
	case "arialbold", "arialboldmt", "arialmtbold", "arialbd":
		return "B", true
	default:
		return "", false
	}
}

func normalizeFontName(fontName string) string {
	replacer := strings.NewReplacer(" ", "", "-", "", "_", "")
	return replacer.Replace(fontName)
}
