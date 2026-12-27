// Copyright 2025 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package driver

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"time"

	"github.com/Artexis10/endstate/go-engine/internal/safepath"
)

// drainTime limits the wait for output after a package manager ended.
var drainTime = 5 * time.Second

// maxOutput is far above what a package manager says of one app.
const maxOutput = 16 << 20

// RunToEnd runs cmd and returns when the program itself ends. An installer can start its app, and a script a
// service. They then hold the output open for as long as they run, and a plain Run waits for that too. The
// output goes through files, so such a program can still write after this function returned.
func RunToEnd(cmd *exec.Cmd) error {
	cmd.WaitDelay = drainTime
	var after []func()
	defer func() {
		for _, do := range after {
			do()
		}
	}()
	throughFile := func(to io.Writer) io.Writer {
		if to == nil {
			return nil
		}
		file, err := os.CreateTemp("", safepath.Mine("endstate-output-")+".txt")
		if err != nil {
			return to // drainTime ends the wait
		}
		after = append(after, func() {
			_, _ = io.Copy(to, io.NewSectionReader(file, 0, maxOutput))
			_, _ = file.Close(), os.Remove(file.Name())
		})
		return file
	}
	if cmd.Stderr == cmd.Stdout { // one file keeps the order of the lines
		cmd.Stdout = throughFile(cmd.Stdout)
		cmd.Stderr = cmd.Stdout
	} else {
		cmd.Stdout, cmd.Stderr = throughFile(cmd.Stdout), throughFile(cmd.Stderr)
	}
	err := cmd.Run()
	if errors.Is(err, exec.ErrWaitDelay) {
		return nil // the program ended well, and only its output was still open
	}
	return err
}
