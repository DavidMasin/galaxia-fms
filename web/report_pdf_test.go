// Copyright 2026 Team 254. All Rights Reserved.
// Author: pat@patfairbank.com (Patrick Fairbank)

package web

import (
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/jung-kurt/gofpdf"
	"github.com/stretchr/testify/assert"
	"path/filepath"
	"testing"
)

func TestFindArialFontFilesFindsRegularOnly(t *testing.T) {
	fontDir := t.TempDir()
	fontPath := filepath.Join(fontDir, "Arial.ttf")

	assert.Equal(t, reportArialFontFiles{regularPath: fontPath}, findArialFontFiles([]string{fontPath}))
}

func TestFindArialFontFiles(t *testing.T) {
	fontDir := t.TempDir()
	regularPath := filepath.Join(fontDir, "Arial.ttf")
	boldPath := filepath.Join(fontDir, "Arial Bold.ttf")

	assert.Equal(
		t,
		reportArialFontFiles{regularPath: regularPath, boldPath: boldPath},
		findArialFontFiles([]string{regularPath, boldPath}),
	)
}

func TestFindArialFontFilesAcceptsSyntheticPlatformPaths(t *testing.T) {
	tempDir := t.TempDir()
	testCases := []struct {
		name     string
		fontPath string
	}{
		{
			name:     "Windows",
			fontPath: filepath.Join(tempDir, "Windows", "Fonts", "Arial.ttf"),
		},
		{
			name:     "macOS",
			fontPath: filepath.Join(tempDir, "Library", "Fonts", "ArialMT.ttf"),
		},
		{
			name:     "Linux",
			fontPath: filepath.Join(tempDir, "usr", "share", "fonts", "truetype", "msttcorefonts", "arial.ttf"),
		},
	}

	for _, testCase := range testCases {
		t.Run(
			testCase.name,
			func(t *testing.T) {
				assert.Equal(
					t,
					reportArialFontFiles{regularPath: testCase.fontPath},
					findArialFontFiles([]string{testCase.fontPath}),
				)
			},
		)
	}
}

func TestFindArialFontFilesIgnoresUnsupportedStyles(t *testing.T) {
	fontDir := t.TempDir()

	assert.Equal(
		t,
		reportArialFontFiles{},
		findArialFontFiles([]string{
			filepath.Join(fontDir, "ariali.ttf"),
			filepath.Join(fontDir, "Arial Bold Italic.ttf"),
			filepath.Join(fontDir, "Arial Narrow.ttf"),
		}),
	)
}

func TestFindArialFontFilesPrefersArialUnicodeForRegularText(t *testing.T) {
	fontDir := t.TempDir()
	arialUnicodePath := filepath.Join(fontDir, "Arial Unicode MS.ttf")
	arialPath := filepath.Join(fontDir, "Arial.ttf")

	assert.Equal(
		t,
		reportArialFontFiles{regularPath: arialUnicodePath},
		findArialFontFiles([]string{arialPath, arialUnicodePath}),
	)
}

func TestFindArialFontFilesUsesArialAfterRejectedFonts(t *testing.T) {
	fontDir := t.TempDir()
	arialItalicPath := filepath.Join(fontDir, "Arial Italic.ttf")
	arialPath := filepath.Join(fontDir, "ArialMT.ttf")
	boldPath := filepath.Join(fontDir, "arialbd.ttf")

	assert.Equal(
		t,
		reportArialFontFiles{regularPath: arialPath, boldPath: boldPath},
		findArialFontFiles([]string{arialItalicPath, arialPath, boldPath}),
	)
}

func TestFindArialFontFilesMissingCandidatesUsesCoreFallback(t *testing.T) {
	assert.Equal(t, reportArialFontFiles{}, findArialFontFiles([]string{}))
}

// gofpdf draws every line left to right, so Hebrew is put in the order it is drawn in first.
func TestHebrewIsDrawnRightToLeft(t *testing.T) {
	for text, want := range map[string]string{
		"Galaxia 5987":       "Galaxia 5987",
		"גלקסיה":             "היסקלג",
		"Team גלקסיה":        "Team היסקלג",
		"קבוצה ראשונה":       "הנושאר הצובק",
		"גלקסיה 5987":        "5987 היסקלג",
		"Team גלקסיה (5987)": "Team היסקלג (5987)",
	} {
		assert.Equal(t, want, visualOrder(text), text)
	}
}

func TestPdfReportsTakeAnyName(t *testing.T) {
	web := setupTestWeb(t)
	assert.Nil(t, web.arena.Database.CreateTeam(&model.Team{Id: 5987, Name: "Équipe Ça", Nickname: "גלקסיה"}))
	for _, path := range []string{"/reports/pdf/teams", "/reports/pdf/rankings", "/reports/pdf/coupons"} {
		recorder := web.getHttpResponse(path)
		assert.Equal(t, 200, recorder.Code, path)
	}
	// With the built-in fonts, accented letters are sent in their code page rather than as two garbled bytes.
	pdf := &reportPdf{Fpdf: gofpdf.New("P", "mm", "Letter", "font")}
	pdf.SetFont("Arial", "", 10)
	assert.Equal(t, "\xc9quipe \xc7a", pdf.printable("Équipe Ça"))
}
