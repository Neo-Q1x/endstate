// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

// Package tabletest writes tables as Winget does, for the tests of its readers.
package tabletest

import (
	"slices"
	"strings"

	"github.com/Artexis10/endstate/go-engine/internal/wingettable"
)

// Table writes rows as Winget does: TableOutput.h of winget-cli, with the 120 columns that it takes
// when nobody looks at a console. A column without any value is not there.
func Table(heading []string, rows ...[]string) string {
	wide := func(text string) (width int) {
		for _, letter := range text {
			width += wingettable.Width(letter)
		}
		return width
	}
	widths := make([]int, len(heading))
	total, last := 0, 0
	for i := range heading {
		for _, row := range rows {
			widths[i] = max(widths[i], wide(row[i]))
		}
		if widths[i] > 0 {
			widths[i] = max(widths[i], wide(heading[i]))
			last, total = i, total+widths[i]+1
		}
	}
	total--
	for ; total >= 120; total-- {
		widths[slices.Index(widths, slices.Max(widths))]--
	}
	var out strings.Builder
	line := func(cells []string) {
		for i, cell := range cells {
			if widths[i] == 0 {
				continue
			}
			if wide(cell) > widths[i] {
				short := ""
				for _, letter := range cell {
					if wide(short)+wingettable.Width(letter) > widths[i]-1 {
						break
					}
					short += string(letter)
				}
				cell = short + "…"
			}
			out.WriteString(cell)
			if i < last {
				out.WriteString(strings.Repeat(" ", widths[i]-wide(cell)+1))
			}
		}
		out.WriteString("\r\n")
	}
	line(heading)
	out.WriteString(strings.Repeat("-", total) + "\r\n")
	for _, row := range rows {
		line(row)
	}
	return out.String()
}

// English is the heading that most tests use.
var English = []string{"Name", "Id", "Version", "Available", "Source"}

// Headings are those of each language of Winget 1.11 (Localization/Resources of winget-cli).
var Headings = [][]string{
	English, {"Name", "ID", "Version", "Verfügbar", "Quelle"}, {"Nombre", "Id", "Versión", "Disponible", "Origen"},
	{"Nom", "ID", "Version", "Disponible", "Source"}, {"Nome", "Id", "Versione", "Disponibile", "Origine"}, {"名前", "ID", "バージョン", "利用可能", "ソース"},
	{"이름", "장치 ID", "버전", "사용 가능", "원본"}, {"Nome", "ID", "Versão", "Disponível", "Origem"}, {"Имя", "ИД", "Версия", "Доступно", "Источник"},
	{"名称", "ID", "版本", "可用", "源"}, {"名稱", "識別碼", "版本", "可用", "來源"},
}
