// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package wingettable_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/wingettable"
)

// said is what Winget says in each of its languages (Localization/Resources of winget-cli, versions 1.28.240 and
// 1.30.320): that it could not search a source, that it could not update one, and that no app is there.
var said = map[string][3]string{
	"English":    {"Failed when searching source; results will not be included: msstore", "Failed in attempting to update the source: msstore", "No installed package found matching input criteria."},
	"German":     {"Fehler beim Durchsuchen der Quelle. Ergebnisse werden nicht einbezogen: msstore", "Fehler beim Versuch, die Quelle zu aktualisieren: msstore", "Es wurde kein installiertes Paket gefunden, das den Eingabekriterien entspricht."},
	"Spanish":    {"Error al buscar en el origen, los resultados no se incluirán: msstore", "Error al intentar actualizar el origen: msstore", "No se encontró ningún paquete que coincida con los criterios de entrada."},
	"French":     {"Échec lors de la recherche de la source\u00a0; les résultats ne seront pas inclus\u00a0: msstore", "Échec de la tentative de mise à jour de la source\u00a0: msstore", "Aucun package installé ne correspond aux critères saisis."},
	"Italian":    {"Errore durante la ricerca nell'origine; i risultati non verranno inclusi: 'msstore'", "Non è stato possibile aggiornare l'origine: msstore", "Non è stato trovato alcun pacchetto installato corrispondente ai criteri di input."},
	"Japanese":   {"ソースの検索中にエラーが発生しました;結果は含まれません: msstore", "ソースを更新できませんでした: msstore", "入力条件に一致するインストール済みのパッケージが見つかりませんでした。"},
	"Korean":     {"원본을 검색하는 동안 실패했습니다. 결과가 포함되지 않습니다. msstore", "원본을 업데이트하지 못했습니다. msstore", "입력 조건과 일치하는 설치된 패키지를 찾을 수 없습니다."},
	"Portuguese": {"Falha ao pesquisar origem; os resultados não serão incluídos: msstore", "Falha ao tentar atualizar a origem: msstore", "Nenhum pacote instalado foi encontrado que corresponda aos critérios de entrada."},
	"Russian":    {"Сбой при поиске в источнике; результаты не будут включены: msstore", "Не удалось обновить источник: msstore", "Не найдены установленные пакеты, соответствующие введенным условиям."},
	"Chinese":    {"搜索源时失败;结果将不包括在内： msstore", "尝试更新源失败: msstore", "找不到与输入条件匹配的已安装程序包。"},
	"Taiwanese":  {"搜尋來源時失敗; 將不會包含結果: msstore", "嘗試更新來源失敗: msstore", "未找到符合輸入條件的已安裝套件。"},
}

func TestTheWordsOfWingetInEachLanguage(t *testing.T) {
	for language, words := range said {
		failed, old, nothing := words[0]+"\r\n", words[1]+"\r\n", words[2]+"\r\n"
		for _, tc := range []struct {
			name, out           string
			notSearched, saysNo bool
		}{
			{"no app", nothing, false, true},
			{"no app after a progress bar", "\r-\r      \r" + nothing, false, true},
			{"no app in an old copy of the source", old + nothing, false, true},
			{"no app after the agreements", "One.\r\nTerms: https://example.com/terms\r\nThree.\r\n\r\n" + nothing, false, true},
			{"not searched", failed + nothing, true, true},
			{"not searched, an old copy", old + failed + nothing, true, true},
			{"text behind it", nothing + "One.\r\n", false, false},
			{"no text", "", false, false},
			{"two lines", "One.\r\nTwo.\r\n", false, false},
		} {
			if got := wingettable.NotSearched(tc.out, "msstore"); got != tc.notSearched {
				t.Errorf("%s, %s: not searched %v", language, tc.name, got)
			}
			if wingettable.NotSearched(tc.out, "winget") {
				t.Errorf("%s, %s: the other source counts as not searched", language, tc.name)
			}
			if one, all := wingettable.SaysNoApp(tc.out), wingettable.ListsNoApp(tc.out); one != tc.saysNo || all != tc.saysNo {
				t.Errorf("%s, %s: says that there is no app: %v, in a list of all apps %v", language, tc.name, one, all)
			}
		}
	}
	const newWords = "New words of Winget.\r\n"
	if wingettable.SaysNoApp(newWords) || !wingettable.ListsNoApp(newWords) || wingettable.ListsNoApp("One.\r\n"+newWords) {
		t.Error("words that nobody knows count only alone, and only in a list of all apps")
	}
}

// These tables have the layout of real ones that people showed in the issues of winget-cli (5941, 1442 and 752),
// with other names of the same width. The tables of tabletest use Width themselves, so only these can show
// that it is wrong.
func TestRealTablesWithWideLetters(t *testing.T) {
	for name, tc := range map[string]struct {
		lines []string
		want  []wingettable.Row
	}{
		"Chinese, the Store": {[]string{
			"名称   ID             版本    源",
			"--------------------------------------",
			"例文字 XP9EXAMPLE0001 Unknown msstore",
		}, []wingettable.Row{{Name: "例文字", Ref: "XP9EXAMPLE0001", Version: "Unknown", Source: "msstore"}}},
		"Chinese, updates": {[]string{
			"名称                                ID                             版本                  可用                  源",
			"---------------------------------------------------------------------------------------------------------------------",
			"例文笔记                            Example.ADrive                 3.0.0                 3.1.1                 winget",
			"Example Reader                      Example.Reader                 100.0.1101.10         100.0.1101.11         winget",
			"Example Studio for Open Source Work Example.Studio.OpenSources     2031.02.0+113         2031.02.1+114         winget",
		}, []wingettable.Row{
			{Name: "例文笔记", Ref: "Example.ADrive", Version: "3.0.0", Available: "3.1.1", Source: "winget"},
			{Name: "Example Reader", Ref: "Example.Reader", Version: "100.0.1101.10", Available: "100.0.1101.11", Source: "winget"},
			{Name: "Example Studio for Open Source Work", Ref: "Example.Studio.OpenSources", Version: "2031.02.0+113", Available: "2031.02.1+114", Source: "winget"},
		}},
		"Japanese": {[]string{
			"名前      ID                  バージョン 利用可能 ソース",
			"--------------------------------------------------------",
			"Notes Pro Example.NotesProApp 1.20.0     1.20.1   winget",
		}, []wingettable.Row{{Name: "Notes Pro", Ref: "Example.NotesProApp", Version: "1.20.0", Available: "1.20.1", Source: "winget"}}},
	} {
		answer := wingettable.Read(strings.Join(tc.lines, "\r\n") + "\r\n")
		if !reflect.DeepEqual(answer.Rows, tc.want) || len(answer.Unclear) > 0 {
			t.Errorf("%s: %+v, not clear %q", name, answer.Rows, answer.Unclear)
		}
	}
}
