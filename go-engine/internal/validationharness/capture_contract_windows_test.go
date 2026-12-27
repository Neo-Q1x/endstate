// Copyright 2026 Substrate Systems OU
// SPDX-License-Identifier: Apache-2.0

//go:build windows

package validationharness

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunFreshBuiltEngineReviewedMultiFileCaptureContracts(t *testing.T) {
	engineRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(engineRoot)
	buildRoot := t.TempDir()
	engine := filepath.Join(buildRoot, "endstate.exe")
	build := exec.Command("go", "build", "-o", engine, "./cmd/endstate")
	build.Dir = engineRoot
	build.Env = append(withoutTestEnvironment(os.Environ(), "GOCACHE", "GOTELEMETRY"),
		"GOCACHE="+filepath.Join(buildRoot, "gocache"), "GOTELEMETRY=off")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build engine: %v\n%s", err, output)
	}

	rows := []string{"apps.mpv/default-v1"}
	for _, row := range rows {
		moduleID, scenarioID, _ := strings.Cut(row, "/")
		t.Run(row, func(t *testing.T) {
			result, err := Run(context.Background(), Request{EnginePath: engine, RepoRoot: repoRoot, ModuleID: moduleID, ScenarioID: scenarioID, ResultPath: filepath.Join(t.TempDir(), "result.json")})
			if err != nil {
				t.Fatal(err)
			}
			if result.Status != ResultStatusPassed || result.Failure != nil {
				t.Fatalf("failure = %+v; counts=%v", result.Failure, result.AssertionCounts)
			}
		})
	}
}
