// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package bootstrap

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestMain also serves as the child process that produces a real exit status.
func TestMain(m *testing.M) {
	if code := os.Getenv("BOOTSTRAP_TEST_EXIT"); code != "" {
		n, _ := strconv.Atoi(code)
		os.Exit(n)
	}
	os.Exit(m.Run())
}

func exitError(t *testing.T, code int) error {
	t.Helper()
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), fmt.Sprintf("BOOTSTRAP_TEST_EXIT=%d", code))
	err := cmd.Run()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != code {
		t.Fatalf("helper exit = %v, want status %d", err, code)
	}
	return err
}

// fakeNixHost is a Fedora desktop without Nix, whose repositories offer it and
// whose engine has no terminal. Every process it is asked to run is recorded.
type fakeNixHost struct {
	*linuxNixHost
	paths     map[string]bool
	calls     []string
	offered   string
	sourceErr error
	stepErr   error
}

func newFakeNixHost() *fakeNixHost {
	f := &fakeNixHost{paths: map[string]bool{nixStateDir: true}, offered: "nix\nnix-daemon\n"}
	f.linuxNixHost = &linuxNixHost{
		isRoot:      func() bool { return false },
		hasTerminal: func() bool { return false },
		userName:    func() string { return "person" },
		distroID:    func() string { return "fedora" },
		exists:      func(path string) bool { return f.paths[path] },
		dirHasFiles: func(path string) bool { return f.paths[path] },
		lookPath:    func(name string) (string, error) { return "/usr/bin/" + name, nil },
		nixBin:      func() string { return "" },
		sleep:       func(time.Duration) {},
		run: func(cmd *exec.Cmd) error {
			f.calls = append(f.calls, strings.Join(cmd.Args, " "))
			if cmd.Path == dnfPath {
				_, _ = io.WriteString(cmd.Stdout, f.offered)
				return f.sourceErr
			}
			return f.stepErr
		},
	}
	return f
}

func (f *fakeNixHost) runInstall() error { return f.install(nil, io.Discard, io.Discard) }

// privileged returns the calls other than the unprivileged repository check.
func (f *fakeNixHost) privileged() []string {
	var out []string
	for _, call := range f.calls {
		if !strings.HasPrefix(call, dnfPath) {
			out = append(out, call)
		}
	}
	return out
}

func failureOf(t *testing.T, err error) SetupFailure {
	t.Helper()
	var setupErr *SetupError
	if !errors.As(err, &setupErr) {
		t.Fatalf("error = %v, want a SetupError", err)
	}
	return setupErr.Failure
}

func TestFedoraSetup_OnePrivilegedCallPerWayToRoot(t *testing.T) {
	for _, test := range []struct {
		name           string
		root, terminal bool
		wantProgram    string
	}{
		{"root", true, false, shPath},
		{"terminal", false, true, sudoPath},
		{"desktop", false, false, pkexecPath},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newFakeNixHost()
			f.isRoot = func() bool { return test.root }
			f.hasTerminal = func() bool { return test.terminal }
			setup := f.setup()
			if setup.NeedsTerminal {
				t.Fatal("Fedora's own packages need no terminal")
			}
			if err := f.runInstall(); err != nil {
				t.Fatal(err)
			}
			calls := f.privileged()
			if len(calls) != 1 || !strings.HasPrefix(calls[0], test.wantProgram+" ") {
				t.Fatalf("privileged calls = %q, want one through %s", calls, test.wantProgram)
			}
			if calls[0] != strings.ReplaceAll(setup.Command, "'", "") {
				t.Errorf("shown command %q differs from the call %q", setup.Command, calls[0])
			}
			if !strings.Contains(calls[0], "nix-daemon.service") || strings.Contains(calls[0], ".socket") {
				t.Errorf("the step must enable the service, never the socket: %q", calls[0])
			}
			if strings.Contains(calls[0], "http") {
				t.Errorf("the step must not download an installer: %q", calls[0])
			}
		})
	}
}

// The packages can be installed while the daemon is stopped. The same step runs
// again and starts it.
func TestFedoraSetup_RepeatsOverInstalledPackages(t *testing.T) {
	f := newFakeNixHost()
	fresh := f.setup().Command
	f.nixBin = func() string { return distroNixPath }
	f.paths[distroNixPath] = true
	if got := f.setup().Command; got != fresh {
		t.Errorf("repeated step = %q, want the first one %q", got, fresh)
	}
}

// Fedora's packages over a Nix from the official installer would mix two
// installations in one store.
func TestFedoraSetup_LeavesAnotherInstallationInPlace(t *testing.T) {
	f := newFakeNixHost()
	f.nixBin = func() string { return "/nix/var/nix/profiles/default/bin/nix" }
	if err := f.runInstall(); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 1 || strings.Contains(f.calls[0], "dnf") || !strings.Contains(f.calls[0], "nix-daemon.service") {
		t.Errorf("calls = %q, want only the start of the daemon", f.calls)
	}
}

func TestFedoraSetup_AsksNobodyWhenItCannotSucceed(t *testing.T) {
	for _, test := range []struct {
		name    string
		arrange func(*fakeNixHost)
		want    SetupFailure
	}{
		{"repositories unreachable", func(f *fakeNixHost) { f.sourceErr = errors.New("offline") }, SetupSourcesUnavailable},
		{"package not offered", func(f *fakeNixHost) { f.offered = "nix\n" }, SetupSourcesUnavailable},
		{"update triggered", func(f *fakeNixHost) { f.paths["/system-update"] = true }, SetupBlocked},
		{"update stored by dnf", func(f *fakeNixHost) { f.paths["/usr/lib/sysimage/libdnf5/offline"] = true }, SetupUpdateStored},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newFakeNixHost()
			test.arrange(f)
			if got := failureOf(t, f.runInstall()); got != test.want {
				t.Errorf("failure = %s, want %s", got, test.want)
			}
			if calls := f.privileged(); len(calls) != 0 {
				t.Errorf("authorization was requested: %q", calls)
			}
		})
	}
}

func TestFedoraSetup_TellsOutcomesApart(t *testing.T) {
	missing := &exec.Error{Name: "missing", Err: exec.ErrNotFound}
	for _, test := range []struct {
		name           string
		root, terminal bool
		err            error
		want           SetupFailure
	}{
		{"window closed", false, false, exitError(t, 126), SetupCancelled},
		{"pkexec not authorized", false, false, exitError(t, 127), SetupNotAuthorized},
		{"pkexec missing", false, false, missing, SetupNotAuthorized},
		{"step failed under pkexec", false, false, exitError(t, stepFailedExit), SetupFailed},
		{"sudo refused", false, true, exitError(t, 1), SetupNotAuthorized},
		{"sudo missing", false, true, missing, SetupNotAuthorized},
		{"step failed under sudo", false, true, exitError(t, stepFailedExit), SetupFailed},
		{"step failed as root", true, false, exitError(t, stepFailedExit), SetupFailed},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newFakeNixHost()
			f.isRoot = func() bool { return test.root }
			f.hasTerminal = func() bool { return test.terminal }
			f.stepErr = test.err
			if got := failureOf(t, f.runInstall()); got != test.want {
				t.Errorf("failure = %s, want %s", got, test.want)
			}
		})
	}
}

// The statuses 126 and 127 belong to pkexec, so a missing or broken program in
// the step must not produce them.
func TestPrivilegedStep_NeverReturnsAnAuthorizationStatus(t *testing.T) {
	if _, err := os.Stat(shPath); err != nil {
		t.Skip("needs a POSIX shell")
	}
	f := newFakeNixHost()
	f.isRoot = func() bool { return true }
	args := f.privilegedArgs([]string{"true", "/nonexistent/program", "true"})
	var exit *exec.ExitError
	if err := exec.Command(args[0], args[1:]...).Run(); !errors.As(err, &exit) || exit.ExitCode() != stepFailedExit {
		t.Errorf("missing program ends with %v, want status %d", err, stepFailedExit)
	}
}

// openSUSE's package lets only a group reach the daemon, and a new member has the
// group from the next sign-in on. The access list of the folder counts at once.
func TestOpenSUSESetup_InstallsThePackageAndLetsThePersonReachTheDaemon(t *testing.T) {
	const (
		install = "/usr/bin/env ZYPP_LOCK_TIMEOUT=300 /usr/bin/zypper --non-interactive install --no-recommends nix acl || /usr/bin/test -x /usr/bin/nix"
		start   = "/usr/bin/systemctl enable --now nix-daemon.service"
		access  = "/usr/bin/gpasswd --add person nix-users && /usr/bin/setfacl --modify user:person:x /var/lib/nix/nix/daemon-socket"
	)
	installed := func(f *fakeNixHost) {
		f.nixBin = func() string { return distroNixPath }
		f.paths[distroNixPath], f.paths[setfaclPath] = true, true
	}
	for _, test := range []struct {
		name    string
		arrange func(*fakeNixHost)
		want    string // the one privileged call
	}{
		{"desktop", func(*fakeNixHost) {}, pkexecPath + " --disable-internal-agent /bin/sh -c " + install + " && " + start + " && " + access},
		{"terminal", func(f *fakeNixHost) { f.hasTerminal = func() bool { return true } }, sudoPath + " /bin/sh -c " + install + " && " + start + " && " + access},
		{"root", func(f *fakeNixHost) { f.isRoot = func() bool { return true } }, shPath + " -c " + install + " && " + start},
		{"Slowroll", func(f *fakeNixHost) { f.distroID = func() string { return "opensuse-slowroll" } }, pkexecPath + " --disable-internal-agent /bin/sh -c " + install + " && " + start + " && " + access},
		{"the package is there, and the person cannot reach the daemon", installed, pkexecPath + " --disable-internal-agent /bin/sh -c " + start + " && " + access},
		{"the package is there, and setfacl is not", func(f *fakeNixHost) {
			installed(f)
			delete(f.paths, setfaclPath)
		}, pkexecPath + " --disable-internal-agent /bin/sh -c " + install + " && " + start + " && " + access},
		{"the official installer stopped at SELinux", func(f *fakeNixHost) {
			f.nixBin = func() string { return installerNixPath }
			f.paths[selinuxDir], f.paths[systemctlPath] = true, true
		}, pkexecPath + " --disable-internal-agent /bin/sh -c " + install + " && " + start + " && " + access},
		{"the official installer finished, and its daemon is silent", func(f *fakeNixHost) {
			f.nixBin = func() string { return installerNixPath }
			f.paths[selinuxDir], f.paths[systemctlPath], f.paths[installerService] = true, true, true
		}, pkexecPath + " --disable-internal-agent /bin/sh -c " + start},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newFakeNixHost()
			f.distroID = func() string { return "opensuse-tumbleweed" }
			test.arrange(f)
			shown := f.setup()
			if err := f.runInstall(); err != nil {
				t.Fatal(err)
			}
			if want := test.want + " || exit 3"; len(f.calls) != 1 || f.calls[0] != want {
				t.Errorf("calls = %q\nwant one: %q", f.calls, want)
			}
			if len(f.calls) == 1 && f.calls[0] != strings.ReplaceAll(shown.Command, "'", "") {
				t.Errorf("shown command %q differs from the call %q", shown.Command, f.calls[0])
			}
		})
	}
}

// Leap has no such package, and a read-only system cannot take one.
func TestOpenSUSESetup_WithoutThePackageKeepsTheOfficialInstaller(t *testing.T) {
	for name, arrange := range map[string]func(*fakeNixHost){
		"Leap":      func(f *fakeNixHost) { f.distroID = func() string { return "opensuse-leap" } },
		"read-only": func(f *fakeNixHost) { f.paths[transactionalUpdatePath] = true },
	} {
		f := newFakeNixHost()
		f.distroID = func() string { return "opensuse-tumbleweed" }
		arrange(f)
		if got := f.setup(); !got.NeedsTerminal || got.TerminalCommand != InstallerCommand(BackendNix) {
			t.Errorf("%s: the setup is %+v, want the official installer in a terminal", name, got)
		}
	}
}

// A name can hold what a shell reads as more than a word.
func TestOpenSUSESetup_QuotesTheName(t *testing.T) {
	if _, err := os.Stat(shPath); err != nil {
		t.Skip("needs a POSIX shell")
	}
	for _, name := range []string{"person", "a b", "a'b", "$(id)", `EXAMPLE\person`, "person@example.org"} {
		out, err := exec.Command(shPath, "-c", "printf %s "+shellWord(name)).Output()
		if err != nil || string(out) != name {
			t.Errorf("the shell reads %q as %q (%v)", name, out, err)
		}
	}
}

// rootScript runs the script of the one privileged call of f with stand-ins for its programs,
// and returns their words, one call in each line.
func rootScript(t *testing.T, f *fakeNixHost, zypperExit int, installs bool) (calls []string, err error) {
	t.Helper()
	if _, err := os.Stat(shPath); err != nil {
		t.Skip("needs a POSIX shell")
	}
	var script string
	f.isRoot = func() bool { return false }
	f.hasTerminal = func() bool { return true }
	f.run = func(cmd *exec.Cmd) error { script = cmd.Args[len(cmd.Args)-1]; return nil }
	if err := f.runInstall(); err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	log := filepath.Join(bin, "log")
	for name, more := range map[string]string{"zypper": fmt.Sprintf("exit %d", zypperExit), "systemctl": "", "gpasswd": "", "setfacl": "", "nix": ""} {
		if name == "nix" && !installs {
			continue
		}
		text := "#!/bin/sh\n{ printf '%s' " + name + "; printf '|%s' \"$@\"; echo; } >> '" + log + "'\n" + more + "\n"
		if err := os.WriteFile(filepath.Join(bin, name), []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"zypper", "systemctl", "gpasswd", "setfacl", "nix"} {
		script = strings.ReplaceAll(script, "/usr/bin/"+name, filepath.Join(bin, name))
	}
	script = strings.NewReplacer("/usr/bin/env ", "env ", "/usr/bin/test ", "test ").Replace(script)
	_, err = exec.Command(shPath, "-c", script).Output()
	text, _ := os.ReadFile(log)
	return strings.Split(strings.TrimSpace(string(text)), "\n"), err
}

// The step as root and the commands that take the rights back both name one account, whatever
// characters its name has.
func TestOpenSUSESetup_NamesTheAccountAsOneWord(t *testing.T) {
	for _, name := range []string{"person", `a b'$(id)"&`, `EXAMPLE\person`} {
		f := newFakeNixHost()
		f.distroID = func() string { return "opensuse-tumbleweed" }
		f.userName = func() string { return name }
		undo := f.setup().Undo
		calls, err := rootScript(t, f, 0, true)
		want := []string{"gpasswd|--add|" + name + "|nix-users", "setfacl|--modify|user:" + name + ":x|/var/lib/nix/nix/daemon-socket"}
		if err != nil || len(calls) != 4 || !slices.Equal(calls[2:], want) {
			t.Errorf("%q: the script makes the calls %q (%v), want them to end with %q", name, calls, err, want)
		}
		var back []string
		for _, command := range undo {
			out, err := exec.Command(shPath, "-c", "sudo() { printf '%s|' \"$@\"; }; "+command).Output()
			if err != nil {
				t.Error(err)
			}
			back = append(back, string(out))
		}
		if want := []string{gpasswdPath + "|--delete|" + name + "|nix-users|", setfaclPath + "|--remove|user:" + name + "|/var/lib/nix/nix/daemon-socket|"}; !slices.Equal(back, want) {
			t.Errorf("%q: the way back is %q, want %q", name, back, want)
		}
	}
}

// zypper also ends with a failure after an installation that worked. The program decides.
func TestOpenSUSESetup_GoesOnWhenThePackageIsThere(t *testing.T) {
	for _, exit := range []int{0, 106, 107} {
		for _, installs := range []bool{true, false} {
			f := newFakeNixHost()
			f.distroID = func() string { return "opensuse-tumbleweed" }
			calls, err := rootScript(t, f, exit, installs)
			if done := installs || exit == 0; done != (err == nil && len(calls) == 4) {
				t.Errorf("zypper ends with %d, the package is there: %v, the script ends with %v after %q", exit, installs, err, calls)
			}
		}
	}
}

// The setup needs the name of the account, and nobody gives the password for a setup that stops.
func TestOpenSUSESetup_StopsWithoutAnAccountName(t *testing.T) {
	f := newFakeNixHost()
	f.distroID = func() string { return "opensuse-tumbleweed" }
	f.userName = func() string { return "" }
	if got := failureOf(t, f.runInstall()); got != SetupAccountUnknown || len(f.calls) != 0 {
		t.Errorf("failure = %s after %q, want %s before any call", got, f.calls, SetupAccountUnknown)
	}
	if got := f.setup(); len(got.Undo) != 0 || strings.Contains(got.TerminalCommand, nixUsersGroup) {
		t.Errorf("the setup is %+v, want no right for an account without a name", got)
	}
	f.isRoot = func() bool { return true }
	if err := f.runInstall(); err != nil || len(f.calls) != 1 {
		t.Errorf("as root: %v after %q", err, f.calls)
	}
}

// A setup gives a lasting right on openSUSE alone, and to nobody who is root.
func TestSetup_NamesTheWayBackForALastingRight(t *testing.T) {
	for _, test := range []struct {
		distro string
		root   bool
		want   int
	}{{"opensuse-tumbleweed", false, 2}, {"opensuse-tumbleweed", true, 0}, {"fedora", false, 0}, {"ubuntu", false, 0}} {
		f := newFakeNixHost()
		f.distroID, f.isRoot = func() string { return test.distro }, func() bool { return test.root }
		if got := f.setup().Undo; len(got) != test.want {
			t.Errorf("%s, root %v: the way back is %q", test.distro, test.root, got)
		}
	}
}

func TestAccountName_ComesFromTheUserID(t *testing.T) {
	out, err := exec.Command("id", "-un").Output()
	if err != nil || runtime.GOOS == "windows" {
		t.Skip("needs the program id")
	}
	for _, name := range []string{"USER", "LOGNAME", "USERNAME"} {
		t.Setenv(name, "somebody-else")
	}
	id, _ := exec.LookPath("id")
	if got := accountName(id); got == "" || got != strings.TrimSpace(string(out)) {
		t.Errorf("the name is %q, want %q", got, out)
	}
	if _, err := os.Stat(idPath); err == nil && newLinuxNixHost().userName() != strings.TrimSpace(string(out)) {
		t.Errorf("the setup is for %q, want %q", newLinuxNixHost().userName(), out)
	}
	stub := filepath.Join(t.TempDir(), "id")
	for text, want := range map[string]string{
		"echo 'EXAMPLE\\person'": `EXAMPLE\person`, "echo -- -x": "", "echo -x": "", "printf 'a\\nb\\n'": "", "exit 1": "", "echo 1000; exit 1": "",
	} {
		if err := os.WriteFile(stub, []byte("#!/bin/sh\n"+text+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		if got := accountName(stub); got != want {
			t.Errorf("%s: the name is %q, want %q", text, got, want)
		}
	}
}

// The official installer stopped, and a terminal opened later has its client first on the
// PATH. The package takes over: this run and the next ones ask the client of the package.
func TestStoppedInstaller_ThePackageFinishesTheSetup(t *testing.T) {
	t.Setenv("ENDSTATE_NIX_BIN", "")
	for _, id := range []string{"opensuse-tumbleweed", "fedora"} {
		t.Run(id, func(t *testing.T) {
			f := newFakeNixHost()
			f.distroID = func() string { return id }
			f.nixBin = func() string { return installerNixPath }
			f.paths[selinuxDir], f.paths[systemctlPath] = true, true
			asked := 0
			f.run = func(cmd *exec.Cmd) error {
				switch cmd.Path {
				case dnfPath:
					_, _ = io.WriteString(cmd.Stdout, f.offered)
				case pkexecPath:
					asked++
					f.paths[distroNixPath], f.paths[setfaclPath] = true, true
				case distroNixPath:
				default:
					return fmt.Errorf("%s has no daemon", cmd.Path)
				}
				return nil
			}
			run := func() *Bootstrapper {
				bs := &Bootstrapper{InstallerStdout: io.Discard, InstallerStderr: io.Discard}
				bs.useLinuxNix(f.linuxNixHost)
				return bs
			}
			bs := run()
			absent, _ := bs.Probe([]Backend{BackendNix})
			if len(absent) != 1 {
				t.Fatal("the stopped installation counts as working")
			}
			if got := bs.Provision(absent)[BackendNix]; got != OutcomeInstalled {
				t.Errorf("the setup ends with %v (%v)", got, bs.ProvisionError(BackendNix))
			}
			if _, present := run().Probe([]Backend{BackendNix}); len(present) != 1 || asked != 1 {
				t.Errorf("a later run finds %q after %d passwords, want a working setup after one", present, asked)
			}
			if runtime.GOOS != "linux" {
				return
			}
			before := linuxNixHostFn
			linuxNixHostFn = func() *linuxNixHost { return f.linuxNixHost }
			defer func() { linuxNixHostFn = before }()
			if got := NixBinary(); got != distroNixPath {
				t.Errorf("the engine runs %q, want the client of the package", got)
			}
		})
	}
}

// The repair of packaged Fedora never blames SELinux: its packages have their own rules.
func TestFedoraSetup_AfterAStoppedInstallerFailsAsAStep(t *testing.T) {
	f := newFakeNixHost()
	f.nixBin = func() string { return installerNixPath }
	f.paths[selinuxDir], f.paths[systemctlPath] = true, true
	f.stepErr = exitError(t, stepFailedExit)
	if got := failureOf(t, f.runInstall()); got != SetupFailed {
		t.Errorf("failure = %s, want %s", got, SetupFailed)
	}
}

func TestClient_OfAFinishedInstallerStays(t *testing.T) {
	t.Setenv("ENDSTATE_NIX_BIN", "")
	for name, arrange := range map[string]func(*fakeNixHost){
		"the installer finished": func(f *fakeNixHost) { f.paths[installerService] = true },
		"another distribution":   func(f *fakeNixHost) { f.distroID = func() string { return "arch" } },
	} {
		f := newFakeNixHost()
		f.nixBin = func() string { return installerNixPath }
		f.paths[distroNixPath] = true
		arrange(f)
		if got := f.client(); got != installerNixPath {
			t.Errorf("%s: the client is %q", name, got)
		}
	}
}

// A person without the administrator password does not read that a step failed.
func TestOtherLinux_ARefusedPasswordStartsNoInstaller(t *testing.T) {
	for _, test := range []struct {
		name     string
		err      error
		want     SetupFailure
		programs int
	}{
		{"three wrong passwords", exitError(t, 1), SetupNotAuthorized, 1},
		{"no sudo", &exec.Error{Name: sudoPath, Err: exec.ErrNotFound}, "", 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newFakeNixHost()
			f.distroID = func() string { return "ubuntu" }
			f.hasTerminal = func() bool { return true }
			var started []string
			f.run = func(cmd *exec.Cmd) error {
				started = append(started, cmd.Args[0])
				if cmd.Args[0] == sudoPath {
					return test.err
				}
				return nil
			}
			err := f.runInstall()
			var got SetupFailure
			var setupErr *SetupError
			if errors.As(err, &setupErr) {
				got = setupErr.Failure
			}
			if got != test.want || len(started) != test.programs {
				t.Errorf("failure = %q after %q, want %q after %d programs", got, started, test.want, test.programs)
			}
		})
	}
}

// The rules of the official installer are too old for some systems. It leaves its
// client there without a daemon, and the same setup would fail again.
func TestOtherLinux_NamesASetupThatSELinuxStops(t *testing.T) {
	stopped := []string{selinuxDir, systemctlPath}
	for _, test := range []struct {
		name  string
		there []string
		left  bool // the client is there after the installer
		want  SetupFailure
	}{
		{"SELinux refused the rules", stopped, true, SetupUnsupported},
		{"the download failed", stopped, false, ""},
		{"no SELinux", []string{systemctlPath}, true, ""},
		{"no systemd", []string{selinuxDir}, true, ""},
		{"the service is there", append([]string{installerService}, stopped...), true, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newFakeNixHost()
			f.paths[ostreeMarker] = true
			f.hasTerminal = func() bool { return true }
			for _, path := range test.there {
				f.paths[path] = true
			}
			run := f.run
			f.run = func(cmd *exec.Cmd) error {
				if cmd.Args[len(cmd.Args)-1] == ":" {
					return nil
				}
				if test.left {
					f.nixBin = func() string { return installerNixPath }
				}
				return run(cmd)
			}
			f.stepErr = exitError(t, stepFailedExit)
			for i := range 2 { // the first run, and a second one over what it left
				err := f.runInstall()
				var setupErr *SetupError
				errors.As(err, &setupErr)
				if got := setupErr != nil && setupErr.Failure == SetupUnsupported; err == nil || got != (test.want == SetupUnsupported) {
					t.Errorf("run %d ends with %v, want the failure %q", i+1, err, test.want)
				}
			}
		})
	}
}

func TestOtherLinux_NeedsATerminalOrRoot(t *testing.T) {
	for _, test := range []struct {
		name    string
		arrange func(*fakeNixHost)
	}{
		{"other distribution", func(f *fakeNixHost) { f.distroID = func() string { return "ubuntu" } }},
		{"image-based Fedora", func(f *fakeNixHost) { f.paths[ostreeMarker] = true }},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newFakeNixHost()
			test.arrange(f)
			if !f.setup().NeedsTerminal {
				t.Error("without root and a terminal the setup must be left to the person")
			}
			if err := f.runInstall(); err == nil || len(f.calls) != 0 {
				t.Errorf("install = %v after calls %q, want a refusal without a process", err, f.calls)
			}
			f.hasTerminal = func() bool { return true }
			if err := f.runInstall(); err != nil {
				t.Fatal(err)
			}
			if len(f.calls) != 2 || f.calls[0] != sudoPath+" /bin/sh -c :" || !strings.Contains(f.calls[1], InstallerCommand(BackendNix)) {
				t.Errorf("calls with a terminal = %q, want the password and the official installer", f.calls)
			}
		})
	}
}

func TestOtherLinux_InstallerUsesADownloaderTheHostHas(t *testing.T) {
	f := newFakeNixHost()
	f.distroID = func() string { return "ubuntu" }
	f.lookPath = func(name string) (string, error) {
		if name == "wget" {
			return "/usr/bin/wget", nil
		}
		return "", exec.ErrNotFound
	}
	if got := f.setup().TerminalCommand; !strings.HasPrefix(got, "wget ") {
		t.Errorf("command = %q, want wget on a host without curl", got)
	}
}

// The official installer repairs nothing over its own receipt, so a silent
// daemon is started, with the command that the person would be shown.
func TestOtherLinux_StartsASilentDaemonInsteadOfInstalling(t *testing.T) {
	f := newFakeNixHost()
	f.distroID = func() string { return "ubuntu" }
	f.nixBin = func() string { return "/nix/var/nix/profiles/default/bin/nix" }
	shown := f.setup()
	if !shown.NeedsTerminal || !strings.Contains(shown.TerminalCommand, "nix-daemon.service") || strings.Contains(shown.TerminalCommand, "http") {
		t.Fatalf("setup without a terminal = %+v, want the start of the daemon", shown)
	}
	start := strings.TrimPrefix(shown.TerminalCommand, "sudo ")
	for _, root := range []bool{true, false} {
		f.calls = nil
		f.isRoot = func() bool { return root }
		f.hasTerminal = func() bool { return !root }
		if err := f.runInstall(); err != nil {
			t.Fatal(err)
		}
		if len(f.calls) != 1 || !strings.Contains(f.calls[0], start) {
			t.Errorf("root=%v: calls = %q, want one that runs %q", root, f.calls, start)
		}
	}
}

// A single-user Nix has no daemon and works, so the probe asks the store that
// the engine uses and never names the daemon.
func TestNixPresence_AcceptsAStoreWithoutADaemon(t *testing.T) {
	f := newFakeNixHost()
	f.nixBin = func() string { return "/home/person/.nix-profile/bin/nix" }
	f.run = func(cmd *exec.Cmd) error {
		if strings.Contains(strings.Join(cmd.Args, " "), "daemon") {
			return errors.New("cannot connect to socket")
		}
		return nil
	}
	if ok, err := f.present(); !ok || err != nil {
		t.Errorf("present = %v, %v on a working single-user installation", ok, err)
	}
}

// Without the state directory Nix answers from a store in the home directory,
// whose programs do not start.
func TestNixPresence_RejectsTheHomeFallbackStore(t *testing.T) {
	f := newFakeNixHost()
	f.nixBin = func() string { return distroNixPath }
	delete(f.paths, nixStateDir)
	if ok, _ := f.present(); ok {
		t.Error("a host without a store counts as present")
	}
}

// openSUSE's package keeps its state in another folder, and /nix comes later.
func TestNixPresence_KnowsTheStateOfOpenSUSE(t *testing.T) {
	f := newFakeNixHost()
	delete(f.paths, nixStateDir)
	f.paths["/var/lib/nix/nix"] = true
	f.nixBin = func() string { return distroNixPath }
	if ok, err := f.present(); !ok || err != nil {
		t.Errorf("present = %v, %v with the package of openSUSE", ok, err)
	}
	f.nixBin = func() string { return installerNixPath }
	if ok, _ := f.present(); ok {
		t.Error("another client has no store there")
	}
}

func TestNixBinary_HonoursTheOverride(t *testing.T) {
	t.Setenv("ENDSTATE_NIX_BIN", "/example/nix")
	if got := NixBinary(); got != "/example/nix" {
		t.Errorf("NixBinary() = %q, want the override", got)
	}
}

func TestNixPresence_NeedsAnAnswerFromTheStore(t *testing.T) {
	f := newFakeNixHost()
	f.nixBin = func() string { return distroNixPath }
	f.stepErr = errors.New("cannot connect to socket")
	if ok, _ := f.present(); ok {
		t.Error("an installed Nix with a silent daemon counts as present")
	}
	if len(f.calls) != 1 || !strings.Contains(f.calls[0], "store info") {
		t.Errorf("probe = %q, want a request to the store", f.calls)
	}
	f.stepErr = nil
	if ok, err := f.present(); !ok || err != nil {
		t.Errorf("present = %v, %v with an answering daemon", ok, err)
	}
}

func TestNixVerify_WaitsForAStartingDaemon(t *testing.T) {
	f := newFakeNixHost()
	f.nixBin = func() string { return distroNixPath }
	silent := errors.New("connection refused")
	f.stepErr = silent
	waits := 0
	f.sleep = func(time.Duration) {
		if waits++; waits == 3 {
			f.stepErr = nil
		}
	}
	if ok, err := f.verify(); !ok || err != nil {
		t.Errorf("verify = %v, %v, want success after the daemon started", ok, err)
	}

	f.stepErr, f.sleep, f.calls = silent, func(time.Duration) {}, nil
	if ok, err := f.verify(); ok || err == nil {
		t.Errorf("verify = %v, %v, want the daemon's failure", ok, err)
	}
	if len(f.calls) < 2 || len(f.calls) > 100 {
		t.Errorf("a silent daemon was asked %d times, want a bounded retry", len(f.calls))
	}

	f.nixBin, waits = func() string { return "" }, 0
	f.sleep = func(time.Duration) { waits++ }
	if ok, _ := f.verify(); ok || waits != 0 {
		t.Errorf("verify without Nix = %v after %d waits, want an immediate no", ok, waits)
	}
}

// Only Nix changes on Linux. Other backends keep their seams.
func TestUseLinuxNix_LeavesOtherBackendsAlone(t *testing.T) {
	var seen []Backend
	bs := &Bootstrapper{
		Detect:  func(b Backend) (bool, error) { seen = append(seen, b); return true, nil },
		Install: func(b Backend) error { seen = append(seen, b); return nil },
		Verify:  func(b Backend) (bool, error) { seen = append(seen, b); return true, nil },
	}
	f := newFakeNixHost()
	bs.useLinuxNix(f.linuxNixHost)
	for _, b := range []Backend{BackendNix, BackendBrew} {
		_, _ = bs.Detect(b)
		_ = bs.Install(b)
		_, _ = bs.Verify(b)
	}
	if len(seen) != 3 || seen[0] != BackendBrew {
		t.Errorf("original seams saw %v, want only brew", seen)
	}
	if got := bs.Setup(BackendBrew).Command; got != InstallerCommand(BackendBrew) {
		t.Errorf("brew setup = %q", got)
	}
}
