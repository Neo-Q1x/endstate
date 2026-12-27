// Copyright 2025 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package restore

import (
	"encoding/binary"
	"maps"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Artexis10/endstate/go-engine/internal/configdoc"
)

func TestMergeINIChangesOnlyTheLinesOfTheSavedKeys(t *testing.T) {
	const own = "; mine\r\n\r\n[view]\r\n# large\r\n\tzoom = 1 \r\n\r\nfont=small\r\n; end of view\r\n\r\n; keys\r\n[keys]\r\nopen=f5\r\n; two\r\nopen=f6\r\nclose=esc"
	const pip = "[global]\ntimeout = 60\nfind-links =\n    https://one.example/a\n    https://two.example/b?x=1\n    /srv/wheels\n; note\nretries = 2\n"
	const bindings = "KEY 1 65 40001 0\nKEY 1 66 40002 0\nACT 0 0 \"one\" \"Two words\"\n"
	for name, tc := range map[string]struct{ target, source, want string }{
		"one key":                           {own, "[view]\nzoom=2\n", strings.Replace(own, "\tzoom = 1 ", "\tzoom=2", 1)},
		"the same value, written otherwise": {own, "[keys]\nopen = f5\nopen =f6\n[view]\nzoom=1\n", own},
		"a longer list":                     {own, "[keys]\nopen=f1\nopen=f6\nopen=f7\n", strings.Replace(strings.Replace(own, "f5", "f1", 1), "open=f6", "open=f6\r\nopen=f7", 1)},
		"a shorter list":                    {own, "[keys]\nopen=f1\n", strings.Replace(strings.Replace(own, "f5", "f1", 1), "open=f6\r\n", "", 1)},
		"an empty list line":                {"[a]\nk[]=1\n", "[a]\nk[] =\nk[] = 1\n", "[a]\nk[] =\nk[] = 1\n"},
		"the order of the save":             {"", "[a]\nk=2\nj=x\nk=1\nk=2\n", "[a]\nk=2\nj=x\nk=1\nk=2\n"},
		"new keys and sections": {own, "top=1\n; not mine\n[new]\nz=1\na=2\n[keys]\nsave=f2\nfind=f3\n[view]\nwide=yes\n[]\nlow=1\n[last]\nk=1",
			"top=1\r\nlow=1\r\n" + strings.Replace(own, "font=small\r\n", "font=small\r\nwide=yes\r\n", 1) + "\r\nsave=f2\r\nfind=f3\r\n[new]\r\nz=1\r\na=2\r\n[last]\r\nk=1"},
		"a new key after the first ones":  {"; one\nk=1\n\n[a]\n", "j=1\nk=1\n", "; one\nk=1\nj=1\n\n[a]\n"},
		"a section that has notes only":   {"[a]\n; k=1\n\n[b]\nk=1\n", "[a]\nk=2\n", "[a]\nk=2\n; k=1\n\n[b]\nk=1\n"},
		"a section twice":                 {"[a]\nk=1\n[b]\nz=1\n[a]\nk=2\n", "[a]\nk=1\nk=3\nj=1\n[b]\nz=1\n[a]\nk=4\n", "[a]\nk=1\nj=1\n[b]\nz=1\n[a]\nk=3\nk=4\n"},
		"keys that are further in":        {"[a]\n\tk=1\n\t\tj=2\n", "[a]\nj=3\n    i=1\n", "[a]\n\tk=1\n\t\tj=3\n\ti=1\n"},
		"mixed line ends":                 {"a=1\r\nb=1\nc=1\r\n", "a=2\nb=2\r\n", "a=2\r\nb=2\nc=1\r\n"},
		"one line without an end":         {"k=1", "k=2\r\nj=1\r\n", "k=2\r\nj=1"},
		"a mark before the first key":     {"\ufeffk=1\r\n", "k=2\n", "\ufeffk=2\r\n"},
		"a mark before the first section": {"\ufeff[a]\nk=1\n", "\ufeff[a]\nj=2\n", "\ufeff[a]\nk=1\nj=2\n"},
		"a mark and nothing else":         {"\ufeff", "k=1\n", "\ufeffk=1"},
		"letters of an old encoding":      {"[a]\nname=\xfcber\nk=1\n", "[a]\nk=2\n", "[a]\nname=\xfcber\nk=2\n"},
		"a file that was sorted before":   {"[a]\nj=x\nk=1\nk=2\n\n[b]\nz=2", "[b]\nz=3\n[a]\nk=3\n", "[a]\nj=x\nk=3\n\n[b]\nz=3"},

		"a value over several lines stays": {pip, "[global]\nretries=3\n", strings.Replace(pip, "retries = 2", "retries=3", 1)},
		"a value over several lines comes": {"[global]\r\n  timeout=1\r\n", "[global]\nfind-links =\n    /one\n\n    ; two\n    /three?x=1\n", "[global]\r\n  timeout=1\r\n  find-links =\r\n      /one\r\n\r\n      ; two\r\n      /three?x=1\r\n"},
		"a note inside the same value":     {"k =\n  1\n; mine\n  2\n", "k =\n  1\n  2\n", "k =\n  1\n; mine\n  2\n"},
		"options below a key":              {"", "[a]\nconfig-settings =\n    editable_mode=compat\n", "[a]\nconfig-settings =\n    editable_mode=compat\n"},
		"an option below a key comes":      {"[a]\nz=1\n", "[a]\nconfig-settings =\n    mode=compat\n", "[a]\nz=1\nconfig-settings =\n    mode=compat\n"},
		"an option below a key changes":    {"[a]\nconfig-settings =\n    mode=one\n    other=two\nz=1\n", "[a]\nconfig-settings =\n    other=two\n    mode=compat\n", "[a]\nconfig-settings =\n    other=two\n    mode=compat\nz=1\n"},

		"a colon in one file only":              {"[a]\nk=1\nj : 2\n", "[a]\nk: 3\nj=4\n", "[a]\nk: 3\nj=4\n"},
		"a colon and an address with a sign":    {"[a]\nindex-url: https://one.example/simple?x=1\n", "[a]\nindex-url: https://two.example/simple\n", "[a]\nindex-url: https://two.example/simple\n"},
		"a colon and signs in both values":      {"[a]\nindex-url: https://one.example/?x=1\n", "[a]\nindex-url: https://two.example/?y=1\n", "[a]\nindex-url: https://two.example/?y=1\n"},
		"a colon in the name of a key":          {"[a]\nmain: one=1\nmain: two=2\nk=1\n", "[a]\nmain: one=3\n", "[a]\nmain: one=3\nmain: two=2\nk=1\n"},
		"a colon in a value":                    {"[a]\nk=x: y\n", "[a]\nk=x: z\n", "[a]\nk=x: z\n"},
		"a colon and a word that is not a name": {"[a]\nk: 1\none two: 3\n", "[a]\nk: 2\none two: 4\n", "[a]\nk: 2\none two: 3\none two: 4\n"},
		"colons that separate nothing":          {"[a]\nC:\\one\n12:30\nhttps://one.example\n", "[a]\nk=1\n", "[a]\nC:\\one\n12:30\nhttps://one.example\nk=1\n"},

		"bindings are added once": {"KEY 1 66 40002 0\r\n; mine\r\nKEY 9 9 9\r\n", bindings,
			"KEY 1 66 40002 0\r\n; mine\r\nKEY 9 9 9\r\nKEY 1 65 40001 0\r\nACT 0 0 \"one\" \"Two words\"\r\n"},
		"words among keys":              {"first\n[a]\none\nk=1\ntwo\nz=1\n", "[a]\nk=2\nthree\ntwo\n[b]\nfour\n", "first\n[a]\none\nk=2\ntwo\nz=1\nthree\n[b]\nfour\n"},
		"a word with lines below it":    {"[a]\nk=1\none\n  same\n", "[a]\ntwo\n  same\n", "[a]\nk=1\none\n  same\ntwo\n  same\n"},
		"a word above a key and a word": {"[a]\none\n  k=1\n  two\n", "[a]\nk=2\n", "[a]\none\n  k=2\n  two\n"},
		"a word above keys":             {"[a]\none\n  k=1\n", "[a]\ntwo\n  k=2\n", "[a]\none\n  k=2\ntwo\n"},
		"a line that starts with =":     {"[a]\n=1\nk=1\n", "[a]\nk=2\n", "[a]\n=1\nk=2\n"},
		"a note after a section":        {"[a]\nk=1\n[b] ; x=1\nk=2\n", "[b]\nk=3\n", "[a]\nk=1\n[b] ; x=1\nk=3\n"},

		"a value over several lines goes":    {"[a]\nk =\n  /one\n  https://one.example/b\n; mine\n  --two\nz=1\n", "[a]\nk = 2\n", "[a]\nk = 2\nz=1\n"},
		"an address with a sign changes":     {"[a]\nk =\n  https://one.example/?x=1\n  /one\n", "[a]\nk =\n  https://one.example/?x=2\n", "[a]\nk =\n  https://one.example/?x=2\n"},
		"a colon without a space stays":      {"[a]\nk=1\nred:1\n", "[a]\nk=2\nred: 2\n", "[a]\nk=2\nred:1\nred: 2\n"},
		"a colon without a space comes":      {"[a]\nk=\n  red:1\n  blue:2\n", "[a]\nk=\n  blue:3\n  red:4\n", "[a]\nk=\n  blue:3\n  red:4\n"},
		"two colons before =, the same key":  {"[a]\nk=1\n  a:b:c=1\n  word\n", "[a]\nk=2\na:b:c=4\n", "[a]\nk=2\na:b:c=4\n"},
		"two colons in a setting of its own": {"k=1\n  a:b:c=1\n", "k=2\na=3\n", "k=2\n  a:b:c=1\na=3\n"},
		"two colons, the same name":          {"[a]\nk=1\n  editor:font: 12\n  word\n", "[a]\nk=2\n  editor:font: 14\n  word\n", "[a]\nk=2\n  editor:font: 14\n  word\n"},
		"a time as the value of a name":      {"[a]\nk=1\n  start: 11:45\n  word\n", "[a]\nk=2\n  start: 12:30\n  word\n", "[a]\nk=2\n  start: 12:30\n  word\n"},
		"a folder as the value of a name":    {"[a]\nk=1\n  dir: C:/one\n  word\n", "[a]\nk=2\n  dir: D:/two\n  word\n", "[a]\nk=2\n  dir: D:/two\n  word\n"},
		"folders and addresses go":           {"[a]\nk=\n  C:\\one\n  d:\\two\n  https://one.example:80/b\n  git+ssh://c\n", "[a]\nk=1\n", "[a]\nk=1\n"},
		"a \\ above two words and =":         {"[a]\nk=C:\\one\\\none two=1\n", "[a]\nk=2\n", "[a]\nk=2\none two=1\n"},
		"a colon in a setting below":         {"[a]\nk=1\n  x=1: 2\n  word\n", "[a]\nk=2\n  x=3\n  word\n", "[a]\nk=2\n  x=3\n  word\n"},
		"a setting comes for one below":      {"[a]\nk=1\n  x=1\n  word\n", "[a]\nk=2\nx=3\n", "[a]\nk=2\nx=3\n"},
		"marks that open nothing":            {"[a]\nk=\"C:\\one\\\"\nj=\"a\" \"\nword\nx=\"a\" b\nz=5\"\nkey: \"\\\"\n[b]\nk=1\n", "[b]\nk=2\n", "[a]\nk=\"C:\\one\\\"\nj=\"a\" \"\nword\nx=\"a\" b\nz=5\"\nkey: \"\\\"\n[b]\nk=2\n"},
		"a mark in a line without a key":     {"[a]\nk=1\n\"one\n  two\"\n", "[a]\nk=2\n", "[a]\nk=2\n\"one\n  two\"\n"},
		"a \\ above settings":                {"[a]\nk=C:\\one\\\nj=1\nz=C:\\two\\\n[b]\n", "[a]\nk=C:\\three\\\n", "[a]\nk=C:\\three\\\nj=1\nz=C:\\two\\\n[b]\n"},
		"a \\ in a value":                    {"[a]\nk = one \\\n  two \\\n  three\nz=1\n", "[a]\nk=4\n", "[a]\nk=4\nz=1\n"},
		"no text":                            {"[a]\n; k=<<<T\nj=x<<<T\n<<<T\nk=1\n", "[a]\nk=2\n", "[a]\n; k=<<<T\nj=x<<<T\n<<<T\nk=2\n"},
		"a \\ above an empty line":           {"k=a \\\n\nb\n", "k=1\n", "k=1\n\nb\n"},
		"a sign for inches":                  {"k=5\"\nword\n", "k=6\"\n", "k=6\"\nword\n"},
		"an old line end in a note":          {"; one\rtwo\r\n[a]\nk=1\r\r\nj=1\n", "[a]\nj=2\n", "; one\rtwo\r\n[a]\nk=1\r\r\nj=2\n"},
		"a colon and the same name":          {"note: x\nmain: two=2\n", "main: two=3\n", "note: x\nmain: two=3\n"},
		"names in another case":              {"[a]\nIndex-Url=1\n", "[a]\nindex-url=2\n", "[a]\nIndex-Url=1\nindex-url=2\n"},
		"a note inside a value goes":         {"k =\n  1\n; mine\n  2\n", "k =\n  3\n", "k =\n  3\n"},
		"a key below an empty key":           {"k =\n  j=1\nz=1\n", "k=2\nj=3\n", "k=2\nz=1\nj=3\n"},

		"keys that start with a bracket": {"k=1\n  [x]=1\n  [y]=2\n", "k=2\n[y]=3\n", "k=2\n  [x]=1\n  [y]=3\n"},
		"lines of spaces in a value":     {"[a]\nz=1\n", "[a]\nk =\n  1\n \t \n  2\n", "[a]\nz=1\nk =\n  1\n \t \n  2\n"},

		"an empty save":                   {own, "", own},
		"a save of notes and sections":    {own, "\ufeff; k=1\n\n[view]\n[other]\n", own},
		"notes, for a file it can't read": {"[a]\rk=1\r", "; one\n[a]\n", "[a]\rk=1\r"},
		"an empty file and notes":         {"", "; one\n", ""},
		"an empty file and a key":         {"", "; one\r\n k = 1\r\n", "; one\r\n k = 1\r\n"},
		"an empty file and bindings":      {"", bindings, bindings},
		"empty lines and bindings":        {"\r\n\r\n", bindings, strings.ReplaceAll(bindings, "\n", "\r\n") + "\r\n\r\n"},
	} {
		got, err := MergeINI([]byte(tc.target), true, []byte(tc.source))
		if err != nil || string(got) != tc.want {
			t.Errorf("%s: got %q, %v, want %q", name, got, err, tc.want)
			continue
		}
		if again, err := MergeINI(got, true, []byte(tc.source)); err != nil || string(again) != tc.want {
			t.Errorf("%s, second time: got %q, %v, want %q", name, again, err, tc.want)
		}
		if whole, err := MergeINI(nil, false, []byte(tc.source)); err != nil || string(whole) != tc.source {
			t.Errorf("%s, without a file: got %q, %v", name, whole, err)
		}
	}
}

func iniUTF16(text string, order binary.AppendByteOrder) string {
	return string(configdoc.EncodeINIText(utf8Mark+text, order))
}

func TestMergeINIKeepsTheEncodingOrRefuses(t *testing.T) {
	little, big := binary.AppendByteOrder(binary.LittleEndian), binary.AppendByteOrder(binary.BigEndian)
	const own, saved = "; größer\r\n[a]\r\nk=1\r\n[b]\r\nz=🙂\r\n", "[a]\nk=ü2\n[b]\nj=1\n"
	const want = "; größer\r\n[a]\r\nk=ü2\r\n[b]\r\nz=🙂\r\nj=1\r\n"
	for name, tc := range map[string]struct {
		target, source, want string
		refused              bool
	}{
		"both in UTF-16":                {iniUTF16(own, little), iniUTF16(saved, little), iniUTF16(want, little), false},
		"both in UTF-16, another order": {iniUTF16(own, big), iniUTF16(saved, little), iniUTF16(want, big), false},
		"UTF-16 without a key":          {iniUTF16(own, little), iniUTF16("; one\n", little), iniUTF16(own, little), false},
		"UTF-16 comes to an empty file": {"", iniUTF16(saved, little), iniUTF16(saved, little), false},
		"notes in UTF-16, another file": {own, iniUTF16("; one\n[a]\n", little), own, false},
		"notes in UTF-16, empty file":   {"", iniUTF16("; one\n", little), "", false},
		"the save in UTF-16":            {own, iniUTF16(saved, little), "", true},
		"the file in UTF-16":            {iniUTF16(own, little), saved, "", true},
		"UTF-16 without its mark":       {iniUTF16(own, little)[2:], iniUTF16(saved, little)[2:], "", true},
		"half a letter in UTF-16":       {iniUTF16(own, little) + "\x00", iniUTF16(saved, little), "", true},
		"half a pair in UTF-16":         {iniUTF16(own, little) + "\x00\xd8", iniUTF16(saved, little), "", true},
		"a zero byte in the file":       {own + "\x00", saved, "", true},
		"a zero byte in the save":       {own, saved + "\x00", "", true},
		"an old encoding in the file":   {"[a]\nk=\xfc\n", saved, "", true},
		"an old encoding in the save":   {own, "[a]\nk=\xfc\n", "", true},
		"an old encoding in both":       {"[a]\nk=\xfc\n", "[a]\nk=\xe4\n", "[a]\nk=\xe4\n", false},
	} {
		got, err := MergeINI([]byte(tc.target), true, []byte(tc.source))
		if string(got) != tc.want || (err != nil) != tc.refused {
			t.Errorf("%s: got %q, %v, want %q", name, got, err, tc.want)
		}
	}
}

// iniSentence is the one answer of every refusal.
const iniSentence = "The saved settings were not merged. This step left the file on this computer as it is and wrote nothing. To use the saved file as it is, close the app, rename its file on this computer and restore again."

const iniFine = "[a]\nz=1\n"

// iniRefusals has a pair of files for each kind of refusal.
var iniRefusals = map[string]struct{ own, saved string }{
	"a zero byte":                      {iniFine + "\x00", iniFine},
	"a zero byte, saved":               {iniFine, iniFine + "\x00"},
	"two encodings":                    {"[a]\nz=\xfc\n", "[a]\nz=ü\n"},
	"old line ends":                    {"[a]\rk=1\r", iniFine},
	"old line ends, saved":             {iniFine, "[a]\rk=1\r"},
	"a setting after a note":           {"; one\rk=1\n" + iniFine, "k=2\n"},
	"a colon after a note":             {"; one\rk: 1\n" + iniFine, "k=2\n"},
	"a section after a note":           {"k=1\n", "; one\r [a]\n" + iniFine},
	"a section below a value":          {"[a]\nk=1\n  [b]\n  z=1\n", iniFine},
	"a section below a value, saved":   {iniFine, "[a]\nk=1\n  [b]\n  z=1\n"},
	"a section below an empty key":     {"[a]\nk =\n  one\n  [ b ]\n", iniFine},
	"a section below a word":           {"[a]\nword\n  [b] ; one\n", iniFine},
	"a test below a value":             {"[a]\nk=b\n  [ -f c ]\n", iniFine},
	"a test with a sign":               {"[a]\nk=b\n  [ \"c\" = d ]\n", iniFine},
	"a bracket that stays open":        {"[a]\nk=\n  [b\n", iniFine},
	"a mark alone":                     {"[a]\nk=\"\nx=1\n  [b]\n\"\n", iniFine},
	"a mark alone, saved":              {iniFine, "[a]\nk=\"\nx=1\n\"\n"},
	"three marks alone":                {"[a]\nk=\"\"\"\none\n\"\"\"\n", iniFine},
	"a mark that nothing ends":         {"[a]\nk=1\nz=\"5\n", "[a]\nk=2\n"},
	"a mark after a colon":             {"[a]\nk: \"one\n  size=27\"\n", iniFine},
	"a mark after a colon, and a sign": {"[a]\nk: \"one=1\n  two\"\n", iniFine},
	"a mark after a colon and a sign":  {"[a]\nk: one=\"1\n  two\"\n", iniFine},
	"a mark and a name in it":          {"[a]\nk=\"24\n  size=27\"\n", "[a]\nk=2\n"},
	"a mark below a key":               {"[a]\nk=\n  j=\"one\n  two\"\n", iniFine},
	"a mark after a bracket":           {"[a]\n[x]=\"one\n", iniFine},
	"a text":                           {"[a]\nk=<<<T\n[b]\nj=1\nT\n", iniFine},
	"a text, saved":                    {iniFine, "[a]\nk = <<<T\n one\nT\n"},
	"a text after a colon":             {"[a]\nk: <<<T\none\nT\n", iniFine},
	"a text without a tag":             {"[a]\nk=<<<\nj=1\n", iniFine},
	"a line that goes on":              {"[a]\nk=a \\\nb\n", iniFine},
	"a line that goes on, saved":       {iniFine, "[a]\nk=a \\\nb\n"},
	"a line further in that goes on":   {"[a]\nword\n  k=a \\\n  b\n", "[a]\nk=1\n"},
	"a word that goes on":              {"[a]\nword \\\ntwo\n", iniFine},
	"a setting below a value":          {"k=1\n  x=1\n  word\n", "k=2\n"},
	"a colon below a value":            {"k=1\n  x: 1\n  word\n", "k=2\n"},
	"a name with spaces":               {"k=1\n  one two: 1\n  word\n", "k=2\n"},
	"a name that starts with [":        {"k=1\n  [ x ]=1\n  word\n", "k=2\n"},
	"an option below a value":          {"k=1\n  --one=1\n", "k=2\n"},
	"an address below a value":         {"k=1\n  https://one.example/?x=1\n", "k=2\n"},
	"a setting in a note below":        {"k=1\n  one\n  ; x=1\n  two\n", "k=2\n"},
	"settings below an empty key":      {"k =\n  j=1\nz=1\n", "k=2\n"},
	"a part of the settings below":     {"k =\n  i=1\n  j=1\n", "k =\n  j=2\n"},
	"a setting of another section":     {"[a]\nk=1\n  x=1\n  word\n", "[a]\nk=2\n[b]\nx=1\n"},
	"a setting below a second value":   {"k=1\nk =\n  j=1\nz=1\n", "k=1\n"},
	"an empty key above settings":      {"[a]\nk=1\n  j=2\n", "[a]\nk=\n"},
	"an empty key above a section":     {" [b]\n", "k =\n"},
	"a word below a line that ends \\": {"[a]\nk=C:\\\n", "[a]\nword\n"},
	"a colon and another name":         {"note: x\nmain: two=2\n", "main: one=3\n"},
	"a colon and another name goes":    {"note: x\nmain: one=1\nmain: two=2\n", "main: one=1\n"},
	"another reading in the next run":  {"j: 1\nk: one=\n  x=1\n", "j=2\nx=1\n"},

	// a line further in with a name before a colon, with and without a space
	"a colon without a space":             {"[a]\nk=1\n  red:1\nz=1\n", "[a]\nk=2\n"},
	"colons without a space":              {"colors:\n  red:1\n  blue:2\n", "colors: none\n"},
	"a name in quotation marks":           {"k=1\n  \"red\":1\n", "k=2\n"},
	"a note without a space":              {"k=1\n  ;red:1\n  two\n", "k=2\n"},
	"a colon that goes with a list":       {"k=1\nk=2\n  red:1\n", "k=1\n"},
	"a colon at the end":                  {"k=1\n  red:\n", "k=2\n"},
	"a colon after a bracket":             {"k=1\n  [x]:1\n", "k=2\n"},
	"a colon after an option":             {"k=1\n  --index-url https://one.example\n", "k=2\n"},
	"a folder and a letter":               {"k=1\n  C:/one\n", "k=2\n"},
	"a folder in quotation marks":         {"k=1\n  \"C:\\one\"\n", "k=2\n"},
	"two letters and a \\":                {"k=1\n  ab:\\one\n", "k=2\n"},
	"an equals sign first":                {"k=1\n  =red:1\n", "k=2\n"},
	"one colon of two":                    {"k=1\n  red:1\n  blue:2\n", "k=2\n  red:3\n"},
	"a colon below another saved key":     {"k=1\n  red:1\n", "k=2\nj=\n  red:1\n"},
	"a colon after a note, no space":      {"; one\rred:1\n" + iniFine, "k=2\n"},
	"a colon below a line that ends \\":   {"[a]\nk=a \\\nred:1\n", iniFine},
	"a folder with a value":               {"[a]\nk=1\n  D:\\Photos: 2\nz=1\n", "[a]\nk=2\n"},
	"an address with a value":             {"k=1\n  https://one.example: on\n", "k=2\n"},
	"an address with a port, a value":     {"k=1\n  https://one.example:80: on\n", "k=2\n"},
	"an address with digits and a letter": {"k=1\n  https://one:80x\n", "k=2\n"},
	"two settings with one start":         {"k=1\n  editor:font: 12\n  editor:size: 10\n", "k=2\n  editor:font: 14\n"},
	"two settings, no space":              {"k=1\n  editor:font:12\n  editor:size:10\n", "k=2\n  editor:font:14\n"},
	"a name and a longer one":             {"k=1\n  editor: vim\n", "k=2\n  editor:size: 10\n"},
	"a host and the same with a port":     {"k=1\n  one.example: on\n", "k=2\n  one.example:80: off\n"},
	"a folder and a longer name":          {"k=1\n  D:\\Photos: 2\n", "k=2\n  D:\\Photos:raw: 3\n"},
	"a name in one of two readings":       {"k=1\n  x=1\n  word\n", "k=2\n  x: y=2\n  word\n"},
	"a colon in the place of =":           {"k=\n  x=1\n", "k=\n  x:2\n"},
	"a colon that lost its space":         {"k=1\n  red: 1\n", "k=2\n  red:2\n"},
	"two colons, one lost its space":      {"k=1\n  a:b: 1\n", "k=2\n  a:b:2\n"},
	"a colon that lost its tab":           {"k=1\n  red:\t1\n", "k=2\n  red:2\n"},
	"a colon at the end that got a value": {"k=1\n  red:\n", "k=2\n  red:2\n"},
	"a colon below, the same as a word":   {"k=1\n  red:1\n  word\n", "k=2\nred:4\n"},
	"a note that lost its space":          {"k=1\n  ; red: 1\n  word\n", "k=2\n  ; red:2\n  word\n"},
	"a key in one of two readings":        {"k=1\n  x=1\n  word\n", "k=2\nx: y=2\n"},
	"two hosts with one name":             {"k=1\n  one.example:443: on\n  one.example:80: off\n", "k=2\n  one.example:443: off\n"},
	"two colons before =":                 {"k=1\n  a:b:c=1\n  word\n", "k=2\na=3\na:b=4\n"},
	"a colon below, = as a key":           {"k=1\n  red:1\n  word\n", "k=2\nred=4\n"},
	"notes with two colons":               {"k=1\n  ; C:\\Music: 1\n  ; D:\\Photos: 2\n  two\n", "k=2\n  ; C:\\Music: 3\n  two\n"},
	"an option below a line with \\":      {"args=run \\\n--one=1\n", "args=go \\\n--two=2\n"},
	"two words below \\":                  {"[a]\nk=a \\\none two: 1\n", iniFine},

	"an address with a name and =": {"k=1\n  j: https://one.example/?x=1\n  word\n", "k=2\nj=3\n"},

	// notes only, with a line in them that an app can read as a setting
	"a save of notes and a setting": {"[a]\nk=1\n", "; one\rk=2\n"},

	// more than one reading can be the cause
	"a mark that a \\ takes back":     {"recent=\"say \\\"a\", b\n", "k=1\n"},
	"a mark in a note at the end":     {"k=\"a\" ; 5\" wide\n", "j=1\n"},
	"the same setting, two readings":  {"port: 1\neditor: code --wait=1\n", "editor: vim +x=1\n"},
	"only the save is not clear":      {"[b]\nz=1\n", "[a]\nx=\n[a]\n    y=1\n"},
	"a damaged letter":                {"k=ü\n", "k=ü\xfc\n"},
	"two causes, a colon and a value": {"[a]\nk: 1\nk: b=1\nj: 1\nj:\n  x: 2\n", "[a]\nk: 1\nj: 1\n"},
}

func TestMergeINIRefusesWhatItCannotTell(t *testing.T) {
	for name, tc := range iniRefusals {
		for range 100 { // the answer does not depend on the order of a map
			got, err := MergeINI([]byte(tc.own), true, []byte(tc.saved))
			if got != nil || err == nil || err.Error() != iniSentence {
				t.Errorf("%s: got %q, %v", name, got, err)
				break
			}
		}
	}
}

// A preview gives the status and the reason of the run. A refusal leaves the file and its folder
// as they are and makes no backup, and the next step that it names works.
func TestRestoreMergeIniAnswersAsItsPreview(t *testing.T) {
	type pair struct{ own, saved string }
	pairs := map[string]pair{}
	for name, tc := range iniRefusals {
		pairs[name] = pair(tc)
	}
	random := rand.New(rand.NewPCG(3, 4))
	for i := range 1_500 {
		own, saved := iniPair(random, i%2 == 0)
		pairs["pair "+strconv.Itoa(i)] = pair{own, saved}
	}
	statuses := map[string]int{}
	for name, tc := range pairs {
		dir := t.TempDir()
		writeAll(t, dir, map[string]string{"save.ini": tc.saved, "own.ini": tc.own})
		source, target, backups := filepath.Join(dir, "save.ini"), filepath.Join(dir, "own.ini"), filepath.Join(dir, "backups")
		restore := func(preview bool) RestoreResult {
			t.Helper()
			results, err := RunRestore([]RestoreAction{{ID: "one", Type: "merge-ini", Source: source, Target: target, Backup: true}},
				RestoreOptions{BackupDir: backups, DryRun: preview}, nil)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			return results[0]
		}
		untouched := func(when string) {
			t.Helper()
			own, _ := os.ReadFile(target)
			if files, _ := os.ReadDir(dir); string(own) != tc.own || len(files) != 2 {
				t.Errorf("%s: %s left %q and %v", name, when, own, files)
			}
		}
		preview := restore(true)
		untouched("the preview")
		run := restore(false)
		statuses[run.Status]++
		if preview.Status != run.Status || preview.Error != run.Error {
			t.Errorf("%s: preview %s %q, run %s %q", name, preview.Status, preview.Error, run.Status, run.Error)
		}
		if run.Status != "failed" {
			continue
		}
		untouched("the refusal")
		if run.Error != iniSentence || run.BackupCreated || run.BackupPath != "" {
			t.Errorf("%s: %+v", name, run)
		}
		if err := os.Rename(target, target+".mine"); err != nil {
			t.Fatal(err)
		}
		again := restore(false)
		if got, _ := os.ReadFile(target); again.Status != "restored" || string(got) != tc.saved {
			t.Errorf("%s: without its file: %+v, %q", name, again, got)
		}
	}
	if statuses["failed"] < len(iniRefusals)+200 || statuses["restored"] < 200 {
		t.Errorf("the pairs do not show both answers: %v", statuses)
	}
}

// The preview says what the run does, a second run changes nothing, and a revert gives back the
// bytes of the person.
func TestRestoreMergeIniRunsOnceAndCanBeUndone(t *testing.T) {
	const own = "; a note\r\n[b]\r\nk = 1\r\nk = 2\r\nword\r\n\r\n[a]\r\nz=\r\n  1\r\n  2\r\n"
	const bindings = "; mine\r\nKEY 1 65 1 0\r\nKEY 1 65 1 0\r\n"
	for name, tc := range map[string]struct {
		own, saved, want string
		exists           bool
		status           string
	}{
		"lists":              {own, "[a]\nopen[]=f5\nopen[]=ctrl+r\nw=\n  3\n[b]\nk=2\n", "; a note\r\n[b]\r\nk=2\r\nword\r\n\r\n[a]\r\nz=\r\n  1\r\n  2\r\nopen[]=f5\r\nopen[]=ctrl+r\r\nw=\r\n  3\r\n", true, "restored"},
		"bindings":           {"KEY 9 9 9 0\r\n", bindings, "KEY 9 9 9 0\r\nKEY 1 65 1 0\r\nKEY 1 65 1 0\r\n", true, "restored"},
		"bindings, no file":  {"", bindings, bindings, false, "restored"},
		"notes only":         {own, "; one\n[a]\n", own, true, "skipped_up_to_date"},
		"notes, no file":     {"", "; one\n", "; one\n", false, "restored"},
		"notes, empty file":  {"", "; one\n", "", true, "skipped_up_to_date"},
		"nothing, no file":   {"", "", "", false, "restored"},
		"the same, sorted":   {"[a]\nk=1\n\n[b]\nk=2", "[b]\nk = 2\n[a]\nk = 1\n", "[a]\nk=1\n\n[b]\nk=2", true, "skipped_up_to_date"},
		"another encoding":   {own, "k\x00=\x001\x00", own, true, "failed"},
		"a file it can't be": {"[a]\nk=1\n  j=2\n", "[a]\nk=\n", "[a]\nk=1\n  j=2\n", true, "failed"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			source, target, backups := filepath.Join(dir, "save.ini"), filepath.Join(dir, "own.ini"), filepath.Join(dir, "backups")
			writeAll(t, dir, map[string]string{"save.ini": tc.saved})
			if tc.exists {
				writeAll(t, dir, map[string]string{"own.ini": tc.own})
			}
			holds := func(when, want string, exists bool) {
				t.Helper()
				got, err := os.ReadFile(target)
				if string(got) != want || (err == nil) != exists {
					t.Errorf("%s: %q, %v, want %q", when, got, err, want)
				}
			}
			entry := []RestoreAction{{ID: "one", Type: "merge-ini", Source: source, Target: target, Backup: true}}

			preview, err := RunRestore(entry, RestoreOptions{BackupDir: backups, DryRun: true}, nil)
			if err != nil || preview[0].Status != tc.status {
				t.Fatalf("preview: %+v, %v", preview, err)
			}
			holds("after the preview", tc.own, tc.exists)
			first, err := RunRestore(entry, RestoreOptions{BackupDir: backups}, nil)
			if err != nil || first[0].Status != tc.status || first[0].Error != preview[0].Error {
				t.Fatalf("first run: %+v, %v", first, err)
			}
			holds("after the restore", tc.want, true)
			if tc.status == "failed" {
				return
			}
			second, err := RunRestore(entry, RestoreOptions{BackupDir: backups}, nil)
			if err != nil || second[0].Status != "skipped_up_to_date" {
				t.Errorf("second run: %+v, %v", second, err)
			}
			holds("after the second run", tc.want, true)
			if _, err := RunRevert(&Journal{RunID: "run", Entries: []JournalEntry{NewJournalEntry(first[0])}}, backups); err != nil {
				t.Fatal(err)
			}
			holds("after the revert", tc.own, tc.exists)
		})
	}
}

// Long files of every shape merge. Work that grows with the square would allocate more than the
// length allows.
func TestMergeINITakesLongFilesOfEveryShape(t *testing.T) {
	lines := configdoc.SavedLines.Values
	for name, line := range map[string]func(i int) string{
		"one block":        func(i int) string { return "  value\n" },
		"one block of k=v": func(i int) string { return "  --one=1\n" },
		"one list":         func(i int) string { return "k=1\n" },
		"many keys":        func(i int) string { return strconv.Itoa(i) + "=1\n" },
		"many sections":    func(i int) string { return "[" + strconv.Itoa(i) + "]\nk=1\n" },
		"many words":       func(i int) string { return "word " + strconv.Itoa(i) + "\n" },
		"stairs":           func(i int) string { return strings.Repeat(" ", i%2000) + "k=1\n" },
		"stairs of words":  func(i int) string { return strings.Repeat(" ", i%2000) + "word\n" },
		"stairs down":      func(i int) string { return strings.Repeat(" ", 1999-i%2000) + "k=\n" },
		"empty keys":       func(i int) string { return "k=\n  j=1\n" },
	} {
		var text strings.Builder
		text.WriteString("first =\n")
		for i := 0; i < lines/4 && text.Len() < int(configdoc.SavedLines.Bytes)-4000; i++ {
			text.WriteString(line(i))
		}
		saved := text.String()
		for kind, own := range map[string]string{
			"itself":  "; mine\n" + saved,
			"another": strings.ReplaceAll(strings.ReplaceAll(saved, "1\n", "2\n"), "e\n", "f\n"),
			"short":   "[own]\nk=1\n",
		} {
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			_, err := MergeINI([]byte(own), true, []byte(saved))
			runtime.ReadMemStats(&after)
			if err != nil {
				t.Errorf("%s into %s: %v", name, kind, err)
			}
			if perLine := (after.TotalAlloc - before.TotalAlloc) / uint64(len(saved)+len(own)+200*lines); perLine > 40 {
				t.Errorf("%s into %s: %d bytes allocated", name, kind, after.TotalAlloc-before.TotalAlloc)
			}
		}
	}
}

// The time grows with the length for each kind of line that the reader knows or refuses. One merge
// of 200,000 lines is compared with five times five merges of 8,000 lines: the same work, and 25
// times the work when it grows with the square. A busy machine slows both, and one quiet round is
// enough. The file of this computer is as long as the saved one.
func TestMergeINITakesTwiceTheTimeForTwiceTheLength(t *testing.T) {
	const short, long = 8_000, 200_000
	for name, tc := range map[string]struct {
		line    string // # is the number of the line
		other   int    // the first number in the file of this computer; 2 in the saved file
		refused bool
	}{
		"notes":                        {"; k=#\n", 1, false},
		"empty lines":                  {"\n \t \nk=#\n", 1, false},
		"the same keys":                {"k#=1\n", 1, false},
		"other keys":                   {"k#=1\n", 1_000_000, false},
		"keys with a colon":            {"k#: 1\n", 1, false},
		"one list":                     {"k=#\n", 1, false},
		"the same sections":            {"[#]\nk=1\n", 1, false},
		"other sections":               {"[#]\nk=1\n", 1_000_000, false},
		"the same words":               {"KEY 1 65 # 0\n", 1, false},
		"other words":                  {"KEY 1 65 # 0\n", 1_000_000, false},
		"one long value":               {"  /one/#\n", 1, false},
		"addresses in one value":       {"  a://b/?x=#\n", 1, false},
		"many values":                  {"k#=\n  1\n  ; 2\n  3\n", 1, false},
		"options below empty keys":     {"k=\n  j=#\n", 1, false},
		"settings further in":          {"k#=1\n  j#=1\n", 1, false},
		"marks that end":               {"k#=\"a\" \"\n\"one\n", 1, false},
		"a \\ above a setting":         {"k#=C:\\\n", 1, false},
		"open marks":                   {"k=\"#\n", 1, true},
		"open marks after a colon":     {"k: \"#\n", 1, true},
		"open marks over lines":        {"k=\"\n  x=1\n  #\"\n", 1, true},
		"marks in names":               {"a\"#=\"x\n", 1, true},
		"texts":                        {"k#=<<<T\n#\nT\n", 1, true},
		"lines that go on":             {"word # \\\n", 1, true},
		"sections further in":          {"k=1\n  [#]\n", 1, true},
		"old line ends":                {"k=#\rj=1\n", 1, true},
		"old line ends in notes":       {"; one\rk=#\n", 1, true},
		"a new setting below the last": {"k=#\n  x#=1\n  one\n", 3, true},
		"settings below values":        {"k=#\n  x=1\n  one\n", 1, false},
		"settings in one long value":   {"  x#: 1\n", 3, true},
		"names without a space":        {"k=#\n  x#:1\n  one\n", 3, true},
		"names with a colon and =":     {"n: x\na: b#=1\n", 1, true},
	} {
		text := func(first, lines int) []byte {
			var text strings.Builder
			text.WriteString("[a]\nfirst =\n")
			for i := range lines/strings.Count(tc.line, "\n") - 2 {
				text.WriteString(strings.ReplaceAll(tc.line, "#", strconv.Itoa(first+i)))
			}
			return []byte(text.String())
		}
		merges := func(times, lines int) time.Duration {
			own, saved := text(tc.other, lines), text(2, lines)
			start := time.Now()
			for range times {
				if _, err := MergeINI(own, true, saved); (err != nil) != tc.refused {
					t.Fatalf("%s: %v", name, err)
				}
			}
			return time.Since(start)
		}
		least, longest := math.Inf(1), time.Duration(0)
		for round := 0; round < 6 && least > 2.5; round++ {
			few := 5 * merges(long/short/5, short)
			longest = merges(1, long)
			least = min(least, float64(longest)/float64(few))
		}
		t.Logf("%s: %d lines took %v, %.1f times as long as %d merges of %d lines", name, long, longest.Round(time.Millisecond), least, long/short, short)
		if least > 2.5 {
			t.Errorf("%s: the time grows faster than the length", name)
		}
	}
}

// iniValues reads a file for the comparison below: the values by section and key.
func iniValues(text string) map[string][]string {
	values, section := map[string][]string{}, ""
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == ';' || line[0] == '#' {
			continue
		}
		if line[0] == '[' && line[len(line)-1] == ']' {
			section = line
			if line == "[]" {
				section = ""
			}
			continue
		}
		if key, value, found := strings.Cut(line, "="); found && key != "" {
			key = section + "\n" + strings.TrimSpace(key)
			values[key] = append(values[key], strings.TrimSpace(value))
		}
	}
	return values
}

// iniOther gives the lines of a file, without those of the keys in skip.
func iniOther(text string, skip map[string][]string) (lines []string) {
	section := ""
	for line := range strings.Lines(text) {
		plain := strings.TrimSpace(line)
		if plain != "" && plain[0] == '[' && plain[len(plain)-1] == ']' {
			section = plain
			if plain == "[]" {
				section = ""
			}
		}
		key, _, found := strings.Cut(plain, "=")
		if _, skipped := skip[section+"\n"+strings.TrimSpace(key)]; found && skipped && plain[0] != ';' && plain[0] != '#' {
			continue
		}
		lines = append(lines, line)
	}
	return lines
}

func TestMergeINIOfRandomFiles(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	pick := func(from ...string) string { return from[random.IntN(len(from))] }
	file := func() string {
		var text strings.Builder
		for range random.IntN(12) {
			switch random.IntN(8) {
			case 0, 1:
				text.WriteString("[" + pick("", "a", "b", "B", "a][b", "c d") + "]")
			case 2:
				text.WriteString(pick("", "; k=9", "# k=9", " "))
			default:
				text.WriteString(pick("k", "k[]", "K", "j", "1\\k") + pick("=", " = ") + pick("", "1", "2", "a=b", "\"x ; y\""))
			}
			text.WriteString(pick("\n", "\n", "\r\n"))
		}
		return text.String()
	}
	anyFile := func() string {
		var text strings.Builder
		for range random.IntN(12) {
			text.WriteString(pick("", "", " ", "   "))
			text.WriteString(pick("[a]", "[b]", "[b] ; k=1", "", "; k=9", "k=1", "k = 2", "k =", "j=3", "k: 4", "j:", "k: j=1", "j: https://one.example/?x=1", "word", "two words", "=no key", "https://one.example/?x=1", "--one=1", "C:\\one"))
			text.WriteString(pick("\n", "\n", "\r\n", ""))
		}
		return pick("", "", "\ufeff") + text.String()
	}
	refused := 0
	doubtful := regexp.MustCompile(`k: j=1|\n\x{feff}? +\[|^\x{feff}? +\[`)
	for range 20_000 {
		target, source := anyFile(), anyFile()
		got, err := MergeINI([]byte(target), true, []byte(source))
		if err != nil {
			// "k: j=1" has two readings, and so has an indented section below an open value.
			if !doubtful.MatchString(target + "\n" + source) {
				refused++
			}
			continue
		}
		if again, err := MergeINI(got, true, []byte(source)); err != nil || string(again) != string(got) {
			t.Fatalf("second merge of %q into %q: got %q, %v, want %q", source, target, again, err, got)
		}
		for line := range strings.Lines(source) {
			line = strings.Join(strings.Fields(strings.TrimPrefix(line, utf8Mark)), "")
			if line != "" && line[0] != ';' && line[0] != '[' && !strings.Contains(strings.NewReplacer(" ", "", "k:", "k=", "j:", "j=").Replace(string(got)), strings.NewReplacer("k:", "k=", "j:", "j=").Replace(line)) {
				t.Fatalf("merge of %q into %q lost %q: %q", source, target, line, got)
			}
		}
	}
	// Among them are the pairs where a line below a value has a saved name with another sign, as "k: 4"
	// has for "k = 2".
	if refused > 420 {
		t.Errorf("%d of 20000 pairs refused without a doubtful line", refused)
	}
	merged := 0
	for range 20_000 {
		target, source := file(), file()
		data, err := MergeINI([]byte(target), target != "", []byte(source))
		if err != nil {
			t.Fatalf("merge of %q into %q: %v", source, target, err)
		}
		got, saved := string(data), iniValues(source)
		want := iniValues(target)
		maps.Copy(want, saved)
		if !maps.EqualFunc(iniValues(got), want, slices.Equal) {
			t.Fatalf("merge of %q into %q: got %q", source, target, got)
		}
		if target == "" {
			continue
		}
		merged++
		// The other lines of the person are the same bytes in the same order, and only the
		// headers of new sections come beside them.
		others := iniOther(target, saved)
		rest := iniOther(got, saved)
		if len(rest) < len(others) || !slices.Equal(rest[:len(others)], others) {
			t.Fatalf("merge of %q into %q changed other lines: %q", source, target, got)
		}
		for _, line := range rest[len(others):] {
			if line[0] != '[' || slices.ContainsFunc(others, func(own string) bool { return strings.TrimSpace(own) == strings.TrimSpace(line) }) {
				t.Fatalf("merge of %q into %q added %q: %q", source, target, line, got)
			}
		}
	}
	if merged < 10_000 {
		t.Errorf("%d pairs merged", merged)
	}
}
