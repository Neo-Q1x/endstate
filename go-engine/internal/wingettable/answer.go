// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package wingettable

import (
	"regexp"
	"slices"
)

// Winget says in words what its exit code does not: that a source did not answer, and that no app is there.
// These functions are the only place that reads these words.

// failedSource is the sentence in which Winget says that it could not search a source. It then goes on with what
// it has, and the exit code says nothing of it. The sentence is translated, but ends with the name of the source
// in each language. Of the other sentences, only notUpdated does.
var failedSource = regexp.MustCompile(`(?m)[:：.][ \x{A0}]+'?(winget|msstore)'?[ \r]*$`)

// notUpdated is the sentence before the name of a source that Winget could not bring up to date, in its
// languages. Without a network, Winget searches the index that it has, and then the answer is complete.
var notUpdated = regexp.MustCompile(`(?m)^.*(?:Failed in attempting to update the source|Fehler beim Versuch, die Quelle zu aktualisieren|Error al intentar actualizar el origen|Échec de la tentative de mise à jour de la source|Non è stato possibile aggiornare l'origine|ソースを更新できませんでした|원본을 업데이트하지 못했습니다|Falha ao tentar atualizar a origem|Не удалось обновить источник|尝试更新源失败|嘗試更新來源失敗).*$`)

// NotSearched says that in text Winget did not search source, whatever its exit code was. text must have no row
// of a table and no details of an app: these can end with the name of the source too.
func NotSearched(text, source string) bool {
	found := failedSource.FindAllStringSubmatch(notUpdated.ReplaceAllString(text, ""), -1)
	return slices.ContainsFunc(found, func(part []string) bool { return part[1] == source })
}

// noApp is the sentence that no installed app fits the call, in the languages of Winget.
var noApp = []string{
	"No installed package found matching input criteria.",
	"Es wurde kein installiertes Paket gefunden, das den Eingabekriterien entspricht.",
	"No se encontró ningún paquete que coincida con los criterios de entrada.",
	"Aucun package installé ne correspond aux critères saisis.",
	"Non è stato trovato alcun pacchetto installato corrispondente ai criteri di input.",
	"入力条件に一致するインストール済みのパッケージが見つかりませんでした。",
	"입력 조건과 일치하는 설치된 패키지를 찾을 수 없습니다.",
	"Nenhum pacote instalado foi encontrado que corresponda aos critérios de entrada.",
	"Не найдены установленные пакеты, соответствующие введенным условиям.",
	"找不到与输入条件匹配的已安装程序包。",
	"未找到符合輸入條件的已安裝套件。",
}

// SaysNoApp says that text ends with the sentence that no installed app fits the call. Winget can print
// something before it, for example the agreements of the Store when it uses that source for the first time.
func SaysNoApp(text string) bool {
	lines := Lines(notUpdated.ReplaceAllString(text, ""))
	return len(lines) > 0 && slices.Contains(noApp, lines[len(lines)-1])
}

// ListsNoApp is SaysNoApp for a list of all apps of a source. There a sentence that nobody knows counts too, when
// it is all that Winget printed: a later Winget can have other words. In the answer about one app it does not
// count, because an engine that believed it would install the app again.
func ListsNoApp(text string) bool {
	lines := Lines(notUpdated.ReplaceAllString(text, ""))
	return SaysNoApp(text) || len(lines) == 1 && !IsRule(lines[0])
}
