// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package catalogids

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

var today = time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)

func gz(t *testing.T, data []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	w := gzip.NewWriter(&out)
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// wingetArchive has the packages in the form of the public repository.
func wingetArchive(t *testing.T) []byte {
	t.Helper()
	files := map[string]string{
		"r/README.md": "# text",
		"r/manifests/a/Acme/Paint/9.0/Acme.Paint.yaml":               "PackageIdentifier: Acme.Paint\nDefaultLocale: en-US\n",
		"r/manifests/a/Acme/Paint/9.0/Acme.Paint.locale.en-US.yaml":  "PackageName: Old Name\nPublisher: Acme\n",
		"r/manifests/a/Acme/Paint/10.0/Acme.Paint.yaml":              "PackageIdentifier: Acme.Paint\nDefaultLocale: en-US\n",
		"r/manifests/a/Acme/Paint/10.0/Acme.Paint.locale.en-US.yaml": "PackageName: \"Acme Paint\"\nPublisher: Acme\nPackageUrl: https://acme.example/paint\n",
		// The player, whose name is the start of the name of the server.
		"r/manifests/r/Reel/Reel/1.0/Reel.Reel.yaml":              "PackageIdentifier: Reel.Reel\nDefaultLocale: en-US\n",
		"r/manifests/r/Reel/Reel/1.0/Reel.Reel.locale.en-US.yaml": "PackageName: Reel\nPublisher: Reel Inc.\n",
		// One file for everything, as the oldest packages have it.
		"r/manifests/s/Solo/App/1.0/Solo.App.yaml": "PackageIdentifier: Solo.App\nPackageName: Solo\nPublisher: Solo\n",
	}
	var out bytes.Buffer
	w := tar.NewWriter(&out)
	for name, text := range files {
		if err := w.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(text))}); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return gz(t, out.Bytes())
}

const flathubApps = `<?xml version="1.0"?><components>
<component type="desktop-application"><id>org.example.Notes.desktop</id><bundle type="flatpak">app/org.example.Notes/x86_64/stable</bundle>
 <name>Notes</name><name xml:lang="de">Notizen</name><developer><name>Example</name></developer>
 <url type="homepage">https://notes.example/</url><releases><release version="2.9"/><release version="2.10"/></releases></component>
<component type="desktop-application"><id>org.example.Fading</id><bundle type="flatpak">app/org.example.Fading/x86_64/stable</bundle><name>Fading</name></component>
</components>`

func chocoPackage(t *testing.T, id, version, script string, packed time.Time) []byte {
	t.Helper()
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for name, text := range map[string]string{
		id + ".nuspec": "\xef\xbb\xbf<package><metadata><id>" + id + "</id><version>" + version + "</version><title>Acme Paint</title><authors>Somebody</authors>" +
			"<projectUrl>https://acme.example/</projectUrl></metadata></package>",
		"tools/chocolateyInstall.ps1": script,
	} {
		f, err := w.CreateHeader(&zip.FileHeader{Name: name, Modified: packed})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// serve gives a Reader with small lists. A path without an entry answers 404, and one with nil 503.
func serve(t *testing.T, change map[string][]byte) *Reader {
	t.Helper()
	pages := map[string][]byte{
		"/winget":  wingetArchive(t),
		"/flathub": gz(t, []byte(flathubApps)),
		"/message": []byte(`{"org.example.Fading":"Nobody maintains it."}`),
		"/rebase":  []byte(`{"org.example.Notes":["org.example.OldNotes"]}`),
		"/cask":    []byte(`[{"token":"acme-paint","name":["Acme Paint"],"old_tokens":["paint"],"version":"10.0"},{"token":"stale","name":["Stale"],"deprecated":true,"deprecation_reason":"unmaintained"}]`),
		"/formula": []byte(`[{"name":"tool","aliases":["the-tool"],"versions":{"stable":"1.0"}}]`),
	}
	for path, content := range change {
		pages[path] = content
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		content, found := pages[r.URL.Path]
		switch {
		case !found:
			http.NotFound(w, r)
		case content == nil:
			http.Error(w, "busy", http.StatusServiceUnavailable)
		default:
			w.Write(content)
		}
	}))
	t.Cleanup(server.Close)
	return &Reader{
		Client:        server.Client(),
		WingetArchive: server.URL + "/winget", FlathubApps: server.URL + "/flathub", FlathubMessage: server.URL + "/message",
		FlathubRebase: server.URL + "/rebase", BrewCasks: server.URL + "/cask", BrewFormulae: server.URL + "/formula",
		ChocoPackage: server.URL + "/choco/", GitHub: server.URL + "/github/",
		Nix: func(context.Context, string, []string) ([]byte, error) {
			return []byte(`{"notes":{"exists":true,"name":"notes","program":"notes-bin","version":"2.10"},
				"oldnotes":{"exists":true,"alias":true,"name":"notes"},"removed":{"exists":false},
				"holes":{"exists":true,"unsafe":true,"name":"holes"}}`), nil
		},
	}
}

func judgeOne(t *testing.T, lists *Reader, now time.Time, list, id string, use Use) Row {
	t.Helper()
	if use.Where == "" {
		use.Where = "apps.example"
	}
	entries := []Entry{{List: list, ID: id, Uses: []Use{use}}}
	return Judge(entries, lists.Read(t.Context(), entries), map[string]map[string]string{Winget: {"Kept.App": "saves have it"}}, now)[0]
}

func TestEachListSaysWhatItHasForAnID(t *testing.T) {
	for _, test := range []struct {
		list, id, name string
		want           State
		note           string
	}{
		{Winget, "Acme.Paint", "Paint", Exists, ""},
		{Winget, "Solo.App", "Solo", Exists, ""},
		{Winget, "acme.paint", "Acme Paint", Look, "the list writes it Acme.Paint"},
		{Winget, "Reel.Reel", "Reel Media Server", Look, `"Reel" by "Reel Inc."`},
		{Winget, "Acme.Missing", "Missing", Gone, ""},
		{Winget, "Kept.App", "Kept", Kept, "saves have it"},
		{Flathub, "org.example.Notes", "Notes", Exists, ""},
		{Flathub, "org.example.notes", "Notes", Look, "the list writes it org.example.Notes"},
		{Flathub, "org.example.Fading", "Fading", Ended, "Nobody maintains it."},
		{Flathub, "org.example.OldNotes", "", Ended, "org.example.Notes now"},
		{Flathub, "org.example.Missing", "", Gone, ""},
		{Homebrew, "cask:acme-paint", "Acme Paint", Exists, ""},
		{Homebrew, "cask:paint", "Acme Paint", Ended, "cask:acme-paint now"},
		{Homebrew, "cask:stale", "Stale", Ended, "deprecated: unmaintained"},
		{Homebrew, "tool", "Tool", Exists, ""},
		{Homebrew, "the-tool", "Tool", Ended, "tool now"},
		{Homebrew, "acme-paint", "Acme Paint", Gone, ""}, // it is a cask, so this ID installs nothing
		{Nixpkgs, "notes", "Notes", Exists, ""},
		{Nixpkgs, "oldnotes", "Notes", Ended, "an earlier name"},
		{Nixpkgs, "holes", "Holes", Ended, "insecure"},
		{Nixpkgs, "removed", "Removed", Gone, ""},
	} {
		row := judgeOne(t, serve(t, nil), today, test.list, test.id, Use{Name: test.name})
		if row.State != test.want || !strings.Contains(strings.Join(row.Notes, "\n"), test.note) || test.note == "" && len(row.Notes) > 0 {
			t.Errorf("%s %s: %s %q, want %s with %q", test.list, test.id, row.State, row.Notes, test.want, test.note)
		}
	}
}

func TestTheNewestVersionOfAPackageCounts(t *testing.T) {
	row := judgeOne(t, serve(t, nil), today, Winget, "Acme.Paint", Use{Name: "Acme Paint"})
	if row.Found == nil || row.Found.Version != "10.0" || row.Found.Names[0] != "Acme Paint" {
		t.Fatalf("got %+v", row.Found)
	}
	if row := judgeOne(t, serve(t, nil), today, Flathub, "org.example.Notes", Use{Name: "Notes"}); row.Found.Version != "2.10" {
		t.Fatalf("got %+v", row.Found)
	}
}

// A list that cannot be read, or only in part, proves nothing about an ID.
func TestAListThatCannotBeReadChecksNothing(t *testing.T) {
	archive := wingetArchive(t)
	for name, test := range map[string]struct {
		list string
		id   string
		page map[string][]byte
	}{
		"Winget is busy":              {Winget, "Acme.Missing", map[string][]byte{"/winget": nil}},
		"Winget is cut":               {Winget, "Acme.Missing", map[string][]byte{"/winget": archive[:len(archive)/2]}},
		"Winget is no archive":        {Winget, "Acme.Missing", map[string][]byte{"/winget": []byte("<html>")}},
		"Flathub is cut":              {Flathub, "org.example.Missing", map[string][]byte{"/flathub": gz(t, []byte(flathubApps[:200]))}},
		"Flathub has no end-of-life":  {Flathub, "org.example.Notes", map[string][]byte{"/message": nil}},
		"Homebrew is cut":             {Homebrew, "cask:missing", map[string][]byte{"/cask": []byte(`[{"token":"acme-paint","name":["Acme Paint"]}`)}},
		"Homebrew has no formulae":    {Homebrew, "cask:missing", map[string][]byte{"/formula": nil}},
		"Chocolatey is busy":          {Chocolatey, "paint", map[string][]byte{"/choco/paint": nil}},
		"Chocolatey gives no package": {Chocolatey, "paint", map[string][]byte{"/choco/paint": []byte("<html>")}},
	} {
		row := judgeOne(t, serve(t, test.page), today, test.list, test.id, Use{Name: "Paint"})
		if row.State != NotChecked || len(row.Notes) == 0 {
			t.Errorf("%s: %s %q", name, row.State, row.Notes)
		}
	}
	lists := serve(t, nil)
	lists.Nix = func(context.Context, string, []string) ([]byte, error) { return nil, errors.New("nix is not here") }
	if row := judgeOne(t, lists, today, Nixpkgs, "removed", Use{}); row.State != NotChecked {
		t.Errorf("without Nix: %s", row.State)
	}
	lists.Nix = func(context.Context, string, []string) ([]byte, error) { return []byte(`{}`), nil }
	if row := judgeOne(t, lists, today, Nixpkgs, "removed", Use{}); row.State != NotChecked {
		t.Errorf("Nix without an answer for the attribute: %s", row.State)
	}
}

func TestAnEmptyListIsNotProofThatEverythingIsGone(t *testing.T) {
	entries := []Entry{{List: Homebrew, ID: "a"}, {List: Homebrew, ID: "b"}, {List: Flathub, ID: "a"}, {List: Flathub, ID: "b"}}
	lists := serve(t, map[string][]byte{"/cask": []byte(`[]`), "/formula": []byte(`[]`), "/flathub": gz(t, []byte(`<components></components>`))})
	for _, row := range Judge(entries, lists.Read(t.Context(), entries), nil, today) {
		if row.State != NotChecked {
			t.Errorf("%s %s: %s", row.List, row.ID, row.State)
		}
	}
}

func TestAPackageOfChocolateyHasItsAgeAndItsSources(t *testing.T) {
	lastMonth, longAgo := today.AddDate(0, -1, 0), today.AddDate(-3, 0, 0)
	for name, test := range map[string]struct {
		version, script string
		packed          time.Time
		want            State
		note            string
	}{
		"of the maker":       {"10.0", "$url = 'https://get.acme.example/$version/paint.exe'", lastMonth, Exists, "has 10.0, packed 2026-05-01; the newest known version is 10.0"},
		"in the package":     {"10.0", "Install-ChocolateyInstallPackage paint.exe", lastMonth, Exists, "10.0"},
		"behind":             {"7.2", "", lastMonth, Look, "has 7.2, packed 2026-05-01; the newest known version is 10.0"},
		"from somebody else": {"10.0", "$url = 'https://files.elsewhere.example/paint.exe'", lastMonth, Look, "loads from elsewhere.example"},
		"only in a comment":  {"10.0", "# see https://elsewhere.example/how-to", lastMonth, Exists, "10.0"},
		"old, no newer one":  {"10.0", "", longAgo, Exists, "packed 2023-06-01"},
		"from a bare number": {"10.0", "$url = 'http://192.0.2.7/paint.exe'", lastMonth, Look, "loads from http://192.0.2.7/paint.exe"},
	} {
		entries := []Entry{
			{List: Winget, ID: "Acme.Paint", Uses: []Use{{Where: "apps.paint", Name: "Acme Paint"}}},
			{List: Chocolatey, ID: "paint", Uses: []Use{{Where: "apps.paint", Name: "Acme Paint"}}},
		}
		lists := serve(t, map[string][]byte{"/choco/paint": chocoPackage(t, "paint", test.version, test.script, test.packed)})
		row := Judge(entries, lists.Read(t.Context(), entries), nil, today)[1]
		if row.State != test.want || !strings.Contains(strings.Join(row.Notes, "\n"), test.note) {
			t.Errorf("%s: %s %q", name, row.State, row.Notes)
		}
	}
	if row := judgeOne(t, serve(t, nil), today, Chocolatey, "missing", Use{}); row.State != Gone {
		t.Errorf("a package that is not there: %s", row.State)
	}
}

func TestAnOldPackageWithoutAnotherVersionIsLookedAt(t *testing.T) {
	for packed, want := range map[time.Time]State{today.AddDate(0, -1, 0): Exists, today.AddDate(-2, 0, 0): Look} {
		lists := serve(t, map[string][]byte{"/choco/paint": chocoPackage(t, "paint", "1.0", "", packed)})
		row := judgeOne(t, lists, today, Chocolatey, "paint", Use{Name: "Acme Paint"})
		if row.State != want || !strings.Contains(row.Notes[0], "no list here has the version of the maker") {
			t.Errorf("packed %s: %s %q", packed, row.State, row.Notes)
		}
	}
}

func TestTheMakerHasTheNewestVersion(t *testing.T) {
	lists := serve(t, map[string][]byte{"/github/acme/paint/releases/tag/v10.0.4": []byte("page")})
	inner := lists.Client.Transport
	lists.Client.Transport = redirect{inner, "/github/acme/paint/releases/latest", "/github/acme/paint/releases/tag/v10.0.4"}
	if got := lists.newestRelease(t.Context(), []string{"https://acme.example/", "https://github.com/acme/paint"}); got != "v10.0.4" {
		t.Fatalf("got %q", got)
	}
	if got := lists.newestRelease(t.Context(), []string{"https://github.com/acme/none"}); got != "" {
		t.Fatalf("a source without a release: %q", got)
	}
	// A small step behind is ordinary for a new package, and not for one that nobody has touched for a year.
	for packed, want := range map[time.Time]bool{today.AddDate(0, -1, 0): false, today.AddDate(-2, 0, 0): true} {
		if notes := packageNotes(&Found{Version: "10.0.1", Newest: "v10.0.4", Packed: packed}, nil, today); notes[0].look != want {
			t.Errorf("packed %s: %+v", packed, notes)
		}
	}
}

type redirect struct {
	inner    http.RoundTripper
	from, to string
}

func (r redirect) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.URL.Path == r.from {
		return &http.Response{StatusCode: http.StatusFound, Header: http.Header{"Location": {r.to}}, Body: http.NoBody, Request: request}, nil
	}
	return r.inner.RoundTrip(request)
}

func TestAnInstallerThatIsNotThereAnyMoreIsNamed(t *testing.T) {
	lists := serve(t, nil)
	// The test server is on an address without a name, which no script of a package may ask.
	if lists.isDead(t.Context(), lists.WingetArchive+"-missing") {
		t.Fatal("an address inside the computer was asked")
	}
	lists.Client.Transport = answers{"https://get.acme.example/old.exe": 404, "https://get.acme.example/new.exe": 200, "https://get.acme.example/shy.exe": 403}
	for address, want := range map[string]bool{
		"https://get.acme.example/old.exe": true, "https://get.acme.example/new.exe": false,
		"https://get.acme.example/shy.exe": false, "https://get.acme.example/$version.exe": false,
	} {
		if got := lists.isDead(t.Context(), address); got != want {
			t.Errorf("%s: %v", address, got)
		}
	}
	notes := packageNotes(&Found{Version: "1", Packed: today, DeadLinks: []string{"https://get.acme.example/old.exe"}}, nil, today)
	if last := notes[len(notes)-1]; !last.look || !strings.Contains(last.text, "cannot be installed") {
		t.Errorf("got %+v", notes)
	}
}

type answers map[string]int

func (a answers) RoundTrip(request *http.Request) (*http.Response, error) {
	code := a[request.URL.String()]
	if code == 0 {
		return nil, errors.New("unexpected " + request.URL.String())
	}
	return &http.Response{StatusCode: code, Body: http.NoBody, Request: request}, nil
}

func TestSite(t *testing.T) {
	for address, want := range map[string]string{
		"https://www.acme.example/a":                       "acme.example",
		"https://get.acme.co.uk/a":                         "acme.co.uk",
		"https://github.com/Acme/paint/releases/x.exe":     "github.com/acme",
		"https://acme.github.io/paint":                     "github.com/acme",
		"https://sourceforge.net/projects/paint/files":     "sourceforge.net/paint",
		"https://downloads.sourceforge.net/project/paint/": "sourceforge.net/paint",
		"https://paint.sourceforge.net/":                   "sourceforge.net/paint",
		"https://github.com":                               "",
		"http://localhost/a":                               "",
		"http://127.0.0.1:8080/a":                          "",
		"not an address":                                   "",
	} {
		if got := site(address); got != want {
			t.Errorf("%s: %q, want %q", address, got, want)
		}
	}
}

// The written list is for IDs that the catalog still has. An entry without its ID says nothing.
func TestTheKeptIDsAreInTheCatalog(t *testing.T) {
	entries, others, err := Collect(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	kept, err := KeptIDs()
	if err != nil {
		t.Fatal(err)
	}
	for list, ids := range kept {
		for id, reason := range ids {
			if reason == "" || !slices.ContainsFunc(entries, func(e Entry) bool { return e.List == list && e.ID == id }) {
				t.Errorf("%s %s: the catalog does not have it, or it has no reason", list, id)
			}
		}
	}
	for _, list := range []string{Winget, Flathub, Nixpkgs, Chocolatey} {
		if !slices.ContainsFunc(entries, func(e Entry) bool { return e.List == list }) {
			t.Errorf("no ID of %s was read", list)
		}
	}
	if others["winget"]+others["flatpak"]+others["nix"]+others["chocolatey"]+others["brew"] > 0 {
		t.Errorf("IDs of a list were left out: %v", others)
	}
}
