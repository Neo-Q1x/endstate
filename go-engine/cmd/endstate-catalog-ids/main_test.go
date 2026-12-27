// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Artexis10/endstate/go-engine/internal/catalogids"
)

type offline struct{}

func (offline) RoundTrip(*http.Request) (*http.Response, error) { return nil, errors.New("no network") }

// Without the lists, the tool says so, and nothing is "gone".
func TestWithoutNetworkNothingIsGone(t *testing.T) {
	lists := catalogids.Public()
	lists.Client.Transport = offline{}
	lists.Nix = func(context.Context, string, []string) ([]byte, error) { return nil, errors.New("no Nix") }
	var out bytes.Buffer
	gone, err := run(t.Context(), filepath.Join("..", "..", ".."), false, lists, &out, time.Now())
	if err != nil || gone != 0 {
		t.Fatalf("gone %d, %v", gone, err)
	}
	for _, want := range []string{"winget: NOT CHECKED", "flathub: NOT CHECKED", "nixpkgs: NOT CHECKED", "not checked:\n  chocolatey "} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("%q is not in the report", want)
		}
	}
	if strings.Contains(out.String(), " exists") {
		t.Errorf("the report names an ID that exists:\n%.2000s", out.String())
	}
}

func TestTheReportCountsWhatIsGone(t *testing.T) {
	rows := []catalogids.Row{
		{List: catalogids.Winget, ID: "Acme.Paint", Where: []string{"apps.paint"}, State: catalogids.Exists},
		{List: catalogids.Winget, ID: "Acme.Missing", Where: []string{"apps.missing"}, State: catalogids.Gone},
		{List: catalogids.Winget, ID: "Acme.Other", Where: []string{"apps.other"}, State: catalogids.Look, Notes: []string{"another name"}},
	}
	var out bytes.Buffer
	if err := report(&out, rows, count(rows), nil, nil); err != nil {
		t.Fatal(err)
	}
	want := "gone:\n  winget Acme.Missing (apps.missing)\nlook at this:\n  winget Acme.Other (apps.other)\n      another name\n" +
		"lists:\n  winget: 1 gone, 1 look at this, 1 exists\n"
	if !strings.HasPrefix(out.String(), want) {
		t.Errorf("got\n%s", out.String())
	}
}
