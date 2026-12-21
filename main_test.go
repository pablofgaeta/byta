package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRunDispatch(t *testing.T) {
	t.Run("no args prints usage to stderr", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		if code := run(nil, strings.NewReader(""), &stdout, &stderr); code != 1 {
			t.Fatalf("exit code = %d, want 1", code)
		}
		if !strings.Contains(stderr.String(), "usage: byta") {
			t.Errorf("stderr = %q, want usage", stderr.String())
		}
	})

	t.Run("help flags print usage to stdout", func(t *testing.T) {
		for _, arg := range []string{"help", "-h", "--help"} {
			var stdout, stderr bytes.Buffer
			if code := run([]string{arg}, strings.NewReader(""), &stdout, &stderr); code != 0 {
				t.Fatalf("%s: exit code = %d, want 0", arg, code)
			}
			if !strings.Contains(stdout.String(), "usage: byta") {
				t.Errorf("%s: stdout = %q, want usage", arg, stdout.String())
			}
		}
	})

	t.Run("version flags print version", func(t *testing.T) {
		for _, arg := range []string{"version", "-v", "--version"} {
			var stdout, stderr bytes.Buffer
			if code := run([]string{arg}, strings.NewReader(""), &stdout, &stderr); code != 0 {
				t.Fatalf("%s: exit code = %d, want 0", arg, code)
			}
			if !strings.HasPrefix(stdout.String(), "byta ") {
				t.Errorf("%s: stdout = %q, want 'byta ...'", arg, stdout.String())
			}
		}
	})

	t.Run("unknown command errors", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		if code := run([]string{"bogus"}, strings.NewReader(""), &stdout, &stderr); code != 1 {
			t.Fatalf("exit code = %d, want 1", code)
		}
		if !strings.Contains(stderr.String(), "unknown command 'bogus'") {
			t.Errorf("stderr = %q, want unknown command message", stderr.String())
		}
	})
}

func TestValidateProfileName(t *testing.T) {
	valid := []string{"a", "0", "work", "client-a", "proj_1", "a-b_c-9"}
	for _, name := range valid {
		if err := validateProfileName(name); err != nil {
			t.Errorf("validateProfileName(%q) unexpected error: %v", name, err)
		}
	}

	invalid := []string{
		"",
		"Work",
		"WORK",
		"-work",
		"_work",
		"../work",
		"a/b",
		"a b",
		"a.b",
		"work!",
	}
	for _, name := range invalid {
		err := validateProfileName(name)
		if err == nil {
			t.Errorf("validateProfileName(%q) expected error, got nil", name)
			continue
		}
		if !strings.Contains(err.Error(), "must start with a lowercase letter or digit") {
			t.Errorf("validateProfileName(%q) error = %q, want clear leading-char guidance", name, err)
		}
	}
}

func TestProfilesDir(t *testing.T) {
	t.Run("uses absolute XDG_STATE_HOME", func(t *testing.T) {
		state := t.TempDir()
		t.Setenv("XDG_STATE_HOME", state)

		got, err := profilesDir()
		if err != nil {
			t.Fatalf("profilesDir() error: %v", err)
		}
		want := filepath.Join(state, "byta", "profiles")
		if got != want {
			t.Fatalf("profilesDir() = %q, want %q", got, want)
		}
	})

	t.Run("rejects relative XDG_STATE_HOME", func(t *testing.T) {
		t.Setenv("XDG_STATE_HOME", "relative/state")

		if _, err := profilesDir(); err == nil {
			t.Fatal("profilesDir() expected error for relative XDG_STATE_HOME")
		}
	})

	t.Run("falls back to HOME on unix", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("unix HOME fallback test")
		}
		home := t.TempDir()
		t.Setenv("XDG_STATE_HOME", "")
		t.Setenv("HOME", home)

		got, err := profilesDir()
		if err != nil {
			t.Fatalf("profilesDir() error: %v", err)
		}
		want := filepath.Join(home, ".local", "state", "byta", "profiles")
		if got != want {
			t.Fatalf("profilesDir() = %q, want %q", got, want)
		}
	})

	t.Run("rejects relative HOME on unix", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("unix HOME fallback test")
		}
		t.Setenv("XDG_STATE_HOME", "")
		t.Setenv("HOME", "relative/home")

		if _, err := profilesDir(); err == nil {
			t.Fatal("profilesDir() expected error for relative HOME")
		}
	})

	t.Run("handles LOCALAPPDATA on windows", func(t *testing.T) {
		if runtime.GOOS != "windows" {
			t.Skip("windows LOCALAPPDATA test")
		}
		localAppData := t.TempDir()
		t.Setenv("XDG_STATE_HOME", "")
		t.Setenv("LOCALAPPDATA", localAppData)

		got, err := profilesDir()
		if err != nil {
			t.Fatalf("profilesDir() error: %v", err)
		}
		want := filepath.Join(localAppData, "byta", "profiles")
		if got != want {
			t.Fatalf("profilesDir() = %q, want %q", got, want)
		}

		t.Setenv("LOCALAPPDATA", "relative\\appdata")
		if _, err := profilesDir(); err == nil {
			t.Fatal("profilesDir() expected error for relative LOCALAPPDATA")
		}
	})
}

func TestEnsureProfileDir(t *testing.T) {
	t.Run("creates private dir and tightens existing permissions", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "profiles", "work")
		if err := ensureProfileDir(dir); err != nil {
			t.Fatalf("ensureProfileDir() error: %v", err)
		}

		if runtime.GOOS != "windows" {
			info, err := os.Lstat(dir)
			if err != nil {
				t.Fatal(err)
			}
			if perm := info.Mode().Perm(); perm != 0o700 {
				t.Errorf("mode = %o, want 700", perm)
			}

			if err := os.Chmod(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := ensureProfileDir(dir); err != nil {
				t.Fatalf("ensureProfileDir() on 0755 dir error: %v", err)
			}
			info, err = os.Lstat(dir)
			if err != nil {
				t.Fatal(err)
			}
			if perm := info.Mode().Perm(); perm != 0o700 {
				t.Errorf("tightened mode = %o, want 700", perm)
			}
		}
	})

	t.Run("rejects regular file", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "work")
		if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := ensureProfileDir(file); err == nil {
			t.Fatal("expected error when profile path is a file")
		}
	})

	t.Run("rejects symlink without modifying target permissions", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("symlink test requires privileges on windows")
		}
		root := t.TempDir()
		target := filepath.Join(root, "outside")
		if err := os.MkdirAll(target, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(target, 0o755); err != nil {
			t.Fatal(err)
		}

		link := filepath.Join(root, "profiles", "work")
		if err := os.MkdirAll(filepath.Dir(link), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}

		if err := ensureProfileDir(link); err == nil {
			t.Fatal("expected error for symlinked profile dir")
		}

		info, err := os.Stat(target)
		if err != nil {
			t.Fatal(err)
		}
		if perm := info.Mode().Perm(); perm != 0o755 {
			t.Errorf("symlink target permissions mutated to %o, want 755", perm)
		}
	})
}

func TestProfileEnv(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "work")
	base := []string{
		"PATH=/usr/bin",
		"CLOUDSDK_CONFIG=/old/config",
		"GOOGLE_APPLICATION_CREDENTIALS=/old/adc.json",
		"BYTA_PROFILE=old",
		"BYTA_SHELL=old",
	}

	env := profileEnv(base, "work", dir, false)
	envMap := toEnvMap(t, env)

	if envMap["PATH"] != "/usr/bin" {
		t.Errorf("PATH = %q, want /usr/bin", envMap["PATH"])
	}
	if envMap["CLOUDSDK_CONFIG"] != dir {
		t.Errorf("CLOUDSDK_CONFIG = %q, want %q", envMap["CLOUDSDK_CONFIG"], dir)
	}
	wantADC := filepath.Join(dir, "application_default_credentials.json")
	if envMap["GOOGLE_APPLICATION_CREDENTIALS"] != wantADC {
		t.Errorf("GOOGLE_APPLICATION_CREDENTIALS = %q, want %q", envMap["GOOGLE_APPLICATION_CREDENTIALS"], wantADC)
	}
	if envMap["BYTA_PROFILE"] != "work" {
		t.Errorf("BYTA_PROFILE = %q, want work", envMap["BYTA_PROFILE"])
	}
	if _, exists := envMap["BYTA_SHELL"]; exists {
		t.Errorf("BYTA_SHELL should be stripped for run, got %q", envMap["BYTA_SHELL"])
	}

	shellEnv := profileEnv(base, "work", dir, true)
	shellMap := toEnvMap(t, shellEnv)
	if shellMap["BYTA_SHELL"] != "work" {
		t.Errorf("BYTA_SHELL = %q, want work", shellMap["BYTA_SHELL"])
	}
}

func toEnvMap(t *testing.T, env []string) map[string]string {
	t.Helper()
	m := make(map[string]string, len(env))
	for _, kv := range env {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			t.Fatalf("malformed env entry: %q", kv)
		}
		if _, dup := m[k]; dup {
			t.Fatalf("duplicate env key %q in %v", k, env)
		}
		m[k] = v
	}
	return m
}

func TestList(t *testing.T) {
	t.Run("missing profiles dir", func(t *testing.T) {
		state := t.TempDir()
		t.Setenv("XDG_STATE_HOME", state)
		t.Setenv("BYTA_PROFILE", "")

		var stdout, stderr bytes.Buffer
		code := run([]string{"ls"}, strings.NewReader(""), &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, stderr.String())
		}
		if stdout.String() != "" {
			t.Errorf("stdout = %q, want empty", stdout.String())
		}
		if !strings.Contains(stderr.String(), "no profiles") {
			t.Errorf("stderr = %q, want 'no profiles'", stderr.String())
		}
	})

	t.Run("existing empty profiles dir", func(t *testing.T) {
		state := t.TempDir()
		t.Setenv("XDG_STATE_HOME", state)
		if err := os.MkdirAll(filepath.Join(state, "byta", "profiles"), 0o700); err != nil {
			t.Fatal(err)
		}

		var stdout, stderr bytes.Buffer
		code := run([]string{"ls"}, strings.NewReader(""), &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0", code)
		}
		if stdout.String() != "" || !strings.Contains(stderr.String(), "no profiles") {
			t.Errorf("stdout=%q stderr=%q, want empty stdout and 'no profiles' on stderr", stdout.String(), stderr.String())
		}
	})

	t.Run("rejects extra args", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		if code := run([]string{"ls", "extra"}, strings.NewReader(""), &stdout, &stderr); code != 1 {
			t.Fatalf("exit code = %d, want 1", code)
		}
		if !strings.Contains(stderr.String(), "ls takes no arguments") {
			t.Errorf("stderr = %q, want 'ls takes no arguments'", stderr.String())
		}
	})

	t.Run("sorted listing with active marker and filtering", func(t *testing.T) {
		state := t.TempDir()
		t.Setenv("XDG_STATE_HOME", state)
		t.Setenv("BYTA_PROFILE", "beta")

		base := filepath.Join(state, "byta", "profiles")
		for _, name := range []string{"zeta", "alpha", "beta", "InvalidName"} {
			if err := os.MkdirAll(filepath.Join(base, name), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(base, "stray-file"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if runtime.GOOS != "windows" {
			outside := filepath.Join(state, "outside-dir")
			if err := os.MkdirAll(outside, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(outside, filepath.Join(base, "linked")); err != nil {
				t.Fatal(err)
			}
		}

		var stdout, stderr bytes.Buffer
		code := run([]string{"ls"}, strings.NewReader(""), &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, stderr.String())
		}
		want := "  alpha\n* beta\n  zeta\n"
		if stdout.String() != want {
			t.Errorf("stdout =\n%q\nwant:\n%q", stdout.String(), want)
		}
	})
}

func TestRemove(t *testing.T) {
	setupProfile := func(t *testing.T, name string) string {
		t.Helper()
		state := t.TempDir()
		t.Setenv("XDG_STATE_HOME", state)
		dir := filepath.Join(state, "byta", "profiles", name)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		return dir
	}

	t.Run("interactive yes deletes", func(t *testing.T) {
		dir := setupProfile(t, "work")
		var stdout, stderr bytes.Buffer
		code := run([]string{"rm", "work"}, strings.NewReader("y\n"), &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, stderr.String())
		}
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Errorf("expected %q to be deleted", dir)
		}
		if !strings.Contains(stdout.String(), "deleted 'work'") {
			t.Errorf("stdout = %q, want deleted message", stdout.String())
		}
	})

	t.Run("interactive no aborts", func(t *testing.T) {
		dir := setupProfile(t, "work")
		var stdout, stderr bytes.Buffer
		code := run([]string{"rm", "work"}, strings.NewReader("n\n"), &stdout, &stderr)
		if code != 1 {
			t.Fatalf("exit code = %d, want 1", code)
		}
		if _, err := os.Stat(dir); err != nil {
			t.Errorf("expected %q to still exist: %v", dir, err)
		}
		if !strings.Contains(stderr.String(), "aborted") {
			t.Errorf("stderr = %q, want aborted", stderr.String())
		}
	})

	t.Run("EOF aborts on new line", func(t *testing.T) {
		dir := setupProfile(t, "work")
		var stdout, stderr bytes.Buffer
		code := run([]string{"rm", "work"}, strings.NewReader(""), &stdout, &stderr)
		if code != 1 {
			t.Fatalf("exit code = %d, want 1", code)
		}
		if _, err := os.Stat(dir); err != nil {
			t.Errorf("expected %q to still exist: %v", dir, err)
		}
		if !strings.Contains(stderr.String(), "\nbyta: aborted") {
			t.Errorf("stderr = %q, want newline before aborted", stderr.String())
		}
	})

	t.Run("force flags skip prompt", func(t *testing.T) {
		for _, args := range [][]string{
			{"rm", "-f", "work"},
			{"rm", "--force", "work"},
			{"rm", "work", "-f"},
		} {
			dir := setupProfile(t, "work")
			var stdout, stderr bytes.Buffer
			code := run(args, strings.NewReader(""), &stdout, &stderr)
			if code != 0 {
				t.Fatalf("args %v: exit code = %d, want 0 (stderr: %s)", args, code, stderr.String())
			}
			if _, err := os.Stat(dir); !os.IsNotExist(err) {
				t.Errorf("args %v: expected %q to be deleted", args, dir)
			}
		}
	})

	t.Run("unknown flag rejected", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		if code := run([]string{"rm", "--nope", "work"}, strings.NewReader(""), &stdout, &stderr); code != 1 {
			t.Fatalf("exit code = %d, want 1", code)
		}
		if !strings.Contains(stderr.String(), "unknown flag '--nope'") {
			t.Errorf("stderr = %q, want unknown flag", stderr.String())
		}
	})

	t.Run("missing profile errors", func(t *testing.T) {
		t.Setenv("XDG_STATE_HOME", t.TempDir())
		var stdout, stderr bytes.Buffer
		code := run([]string{"rm", "-f", "missing"}, strings.NewReader(""), &stdout, &stderr)
		if code != 1 {
			t.Fatalf("exit code = %d, want 1", code)
		}
		if !strings.Contains(stderr.String(), "no such profile") {
			t.Errorf("stderr = %q, want 'no such profile'", stderr.String())
		}
	})

	t.Run("non-directory file rejected", func(t *testing.T) {
		state := t.TempDir()
		t.Setenv("XDG_STATE_HOME", state)
		base := filepath.Join(state, "byta", "profiles")
		if err := os.MkdirAll(base, 0o700); err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(base, "work")
		if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}

		var stdout, stderr bytes.Buffer
		code := run([]string{"rm", "-f", "work"}, strings.NewReader(""), &stdout, &stderr)
		if code != 1 {
			t.Fatalf("exit code = %d, want 1", code)
		}
		if !strings.Contains(stderr.String(), "not a profile directory") {
			t.Errorf("stderr = %q, want 'not a profile directory'", stderr.String())
		}
		if _, err := os.Stat(file); err != nil {
			t.Fatalf("file should not have been deleted: %v", err)
		}
	})

	t.Run("symlink rejected without deleting target", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("symlink test requires privileges on windows")
		}
		state := t.TempDir()
		t.Setenv("XDG_STATE_HOME", state)
		target := filepath.Join(state, "outside")
		if err := os.MkdirAll(target, 0o700); err != nil {
			t.Fatal(err)
		}
		base := filepath.Join(state, "byta", "profiles")
		if err := os.MkdirAll(base, 0o700); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(base, "work")
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}

		var stdout, stderr bytes.Buffer
		code := run([]string{"rm", "-f", "work"}, strings.NewReader(""), &stdout, &stderr)
		if code != 1 {
			t.Fatalf("exit code = %d, want 1", code)
		}
		if !strings.Contains(stderr.String(), "not a profile directory") {
			t.Errorf("stderr = %q, want 'not a profile directory'", stderr.String())
		}
		if _, err := os.Stat(target); err != nil {
			t.Fatalf("target dir was touched: %v", err)
		}
	})

	t.Run("invalid name rejected before touching filesystem", func(t *testing.T) {
		state := t.TempDir()
		t.Setenv("XDG_STATE_HOME", state)
		sentinel := filepath.Join(state, "byta", "keep")
		if err := os.MkdirAll(sentinel, 0o700); err != nil {
			t.Fatal(err)
		}

		var stdout, stderr bytes.Buffer
		code := run([]string{"rm", "-f", "../keep"}, strings.NewReader(""), &stdout, &stderr)
		if code != 1 {
			t.Fatalf("exit code = %d, want 1", code)
		}
		if _, err := os.Stat(sentinel); err != nil {
			t.Fatalf("sentinel dir was touched: %v", err)
		}
	})
}

func TestHookCommand(t *testing.T) {
	for _, sh := range []string{"zsh", "bash", "fish"} {
		var stdout, stderr bytes.Buffer
		code := run([]string{"hook", sh}, strings.NewReader(""), &stdout, &stderr)
		if code != 0 {
			t.Fatalf("hook %s: exit code = %d, stderr = %s", sh, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "__byta_sync") {
			t.Errorf("hook %s output missing __byta_sync", sh)
		}
	}

	var stdout, stderr bytes.Buffer
	code := run([]string{"hook", "csh"}, strings.NewReader(""), &stdout, &stderr)
	if code != 1 {
		t.Fatalf("hook csh: exit code = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "unsupported shell") {
		t.Errorf("stderr = %q, want 'unsupported shell'", stderr.String())
	}

	for _, args := range [][]string{{"hook"}, {"hook", "zsh", "bash"}} {
		stdout.Reset()
		stderr.Reset()
		if code := run(args, strings.NewReader(""), &stdout, &stderr); code != 1 {
			t.Fatalf("%v: exit code = %d, want 1", args, code)
		}
		if !strings.Contains(stderr.String(), "requires a shell name") {
			t.Errorf("%v: stderr = %q, want 'requires a shell name'", args, stderr.String())
		}
	}
}

func buildTestBinary(t *testing.T) string {
	t.Helper()
	binName := "byta"
	if runtime.GOOS == "windows" {
		binName += ".exe"
	}
	binPath := filepath.Join(t.TempDir(), binName)
	cmd := exec.Command("go", "build", "-o", binPath, ".")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build failed: %v\n%s", err, out)
	}
	return binPath
}

func TestRunBinary(t *testing.T) {
	bin := buildTestBinary(t)

	t.Run("explicit profile sets env, creates private dir, and propagates exit code", func(t *testing.T) {
		state := t.TempDir()
		var cmd *exec.Cmd
		if runtime.GOOS == "windows" {
			cmd = exec.Command(bin, "run", "work", "--", "cmd", "/c",
				`echo %BYTA_PROFILE%& echo %CLOUDSDK_CONFIG%& echo %GOOGLE_APPLICATION_CREDENTIALS%& exit /b 7`)
		} else {
			cmd = exec.Command(bin, "run", "work", "--", "/bin/sh", "-c",
				`printf '%s\n%s\n%s\n' "$BYTA_PROFILE" "$CLOUDSDK_CONFIG" "$GOOGLE_APPLICATION_CREDENTIALS"; exit 7`)
		}
		cmd.Env = append(os.Environ(), "XDG_STATE_HOME="+state, "BYTA_PROFILE=")

		out, err := cmd.CombinedOutput()
		exitErr, ok := err.(*exec.ExitError)
		if !ok || exitErr.ExitCode() != 7 {
			t.Fatalf("expected exit code 7, got err=%v output=%s", err, out)
		}

		wantDir := filepath.Join(state, "byta", "profiles", "work")
		wantADC := filepath.Join(wantDir, "application_default_credentials.json")
		rawLines := strings.Split(strings.TrimSpace(strings.ReplaceAll(string(out), "\r\n", "\n")), "\n")
		if len(rawLines) != 3 || strings.TrimSpace(rawLines[0]) != "work" || strings.TrimSpace(rawLines[1]) != wantDir || strings.TrimSpace(rawLines[2]) != wantADC {
			t.Fatalf("unexpected output:\n%s", out)
		}

		info, err := os.Stat(wantDir)
		if err != nil {
			t.Fatalf("profile dir not created: %v", err)
		}
		if runtime.GOOS != "windows" {
			if perm := info.Mode().Perm(); perm != 0o700 {
				t.Errorf("profile dir mode = %o, want 700", perm)
			}
		}
	})

	t.Run("defaults to BYTA_PROFILE when omitted", func(t *testing.T) {
		state := t.TempDir()
		var cmd *exec.Cmd
		if runtime.GOOS == "windows" {
			cmd = exec.Command(bin, "run", "--", "cmd", "/c", `echo %BYTA_PROFILE%`)
		} else {
			cmd = exec.Command(bin, "run", "--", "/bin/sh", "-c", `printf '%s' "$BYTA_PROFILE"`)
		}
		cmd.Env = append(os.Environ(), "XDG_STATE_HOME="+state, "BYTA_PROFILE=ambient")

		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("unexpected error: %v\n%s", err, out)
		}
		if strings.TrimSpace(string(out)) != "ambient" {
			t.Errorf("got %q, want ambient", out)
		}
	})

	t.Run("missing command does not create profile dir", func(t *testing.T) {
		state := t.TempDir()
		cmd := exec.Command(bin, "run", "ghost", "--", "definitely-not-a-real-binary-xyz")
		cmd.Env = append(os.Environ(), "XDG_STATE_HOME="+state, "BYTA_PROFILE=")

		out, err := cmd.CombinedOutput()
		if err == nil {
			t.Fatalf("expected error for missing command, got output: %s", out)
		}
		if _, statErr := os.Stat(filepath.Join(state, "byta", "profiles", "ghost")); !os.IsNotExist(statErr) {
			t.Errorf("profile dir should not be created when command lookup fails")
		}
	})

	t.Run("error paths", func(t *testing.T) {
		cases := []struct {
			name       string
			args       []string
			env        string
			wantStderr string
		}{
			{"missing separator", []string{"run", "work", "true"}, "", "requires '--'"},
			{"too many args before separator", []string{"run", "a", "b", "--", "true"}, "", "too many arguments"},
			{"no profile", []string{"run", "--", "true"}, "", "no profile set"},
			{"explicit empty profile", []string{"run", "", "--", "true"}, "work", "invalid profile name"},
			{"no command", []string{"run", "work", "--"}, "", "no command given"},
			{"invalid profile", []string{"run", "BadName", "--", "true"}, "", "invalid profile name"},
			{"invalid BYTA_PROFILE", []string{"run", "--", "true"}, "BadName", "invalid profile name"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				cmd := exec.Command(bin, tc.args...)
				cmd.Env = append(os.Environ(), "XDG_STATE_HOME="+t.TempDir(), "BYTA_PROFILE="+tc.env)
				out, err := cmd.CombinedOutput()
				if err == nil {
					t.Fatalf("expected error for args %v", tc.args)
				}
				if !strings.Contains(string(out), tc.wantStderr) {
					t.Errorf("stderr = %q, want %q", string(out), tc.wantStderr)
				}
			})
		}
	})
}

func TestShellBinary(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix fake SHELL script test")
	}

	bin := buildTestBinary(t)

	fakeShell := filepath.Join(t.TempDir(), "fake-shell.sh")
	script := "#!/bin/sh\nprintf '%s|%s|%s|%s\n' \"$BYTA_PROFILE\" \"$BYTA_SHELL\" \"$CLOUDSDK_CONFIG\" \"$GOOGLE_APPLICATION_CREDENTIALS\"\nexit ${FAKE_EXIT:-0}\n"
	if err := os.WriteFile(fakeShell, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Run("explicit profile", func(t *testing.T) {
		state := t.TempDir()
		cmd := exec.Command(bin, "shell", "staging")
		cmd.Env = append(os.Environ(), "XDG_STATE_HOME="+state, "SHELL="+fakeShell, "BYTA_PROFILE=")

		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("byta shell failed: %v\n%s", err, out)
		}

		wantDir := filepath.Join(state, "byta", "profiles", "staging")
		wantADC := filepath.Join(wantDir, "application_default_credentials.json")
		want := "staging|staging|" + wantDir + "|" + wantADC
		if got := strings.TrimSpace(string(out)); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}

		info, err := os.Stat(wantDir)
		if err != nil {
			t.Fatalf("profile dir not created: %v", err)
		}
		if perm := info.Mode().Perm(); perm != 0o700 {
			t.Errorf("profile dir mode = %o, want 700", perm)
		}
	})

	t.Run("defaults to BYTA_PROFILE and propagates exit code", func(t *testing.T) {
		state := t.TempDir()
		cmd := exec.Command(bin, "shell")
		cmd.Env = append(os.Environ(), "XDG_STATE_HOME="+state, "SHELL="+fakeShell, "BYTA_PROFILE=ambient", "FAKE_EXIT=9")

		out, err := cmd.CombinedOutput()
		exitErr, ok := err.(*exec.ExitError)
		if !ok || exitErr.ExitCode() != 9 {
			t.Fatalf("expected exit code 9, got err=%v output=%s", err, out)
		}
		if !strings.HasPrefix(string(out), "ambient|ambient|") {
			t.Errorf("got %q, want prefix 'ambient|ambient|'", out)
		}
	})

	t.Run("bad SHELL does not create profile dir", func(t *testing.T) {
		state := t.TempDir()
		cmd := exec.Command(bin, "shell", "ghost")
		cmd.Env = append(os.Environ(), "XDG_STATE_HOME="+state, "SHELL=/nonexistent/shell-xyz", "BYTA_PROFILE=")

		if out, err := cmd.CombinedOutput(); err == nil {
			t.Fatalf("expected error for bad SHELL, got %s", out)
		}
		if _, statErr := os.Stat(filepath.Join(state, "byta", "profiles", "ghost")); !os.IsNotExist(statErr) {
			t.Errorf("profile dir should not be created when SHELL lookup fails")
		}
	})

	t.Run("error paths", func(t *testing.T) {
		cases := []struct {
			name       string
			args       []string
			env        string
			wantStderr string
		}{
			{"too many args", []string{"shell", "a", "b"}, "", "at most one profile"},
			{"no profile", []string{"shell"}, "", "no profile set"},
			{"explicit empty profile", []string{"shell", ""}, "work", "invalid profile name"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				cmd := exec.Command(bin, tc.args...)
				cmd.Env = append(os.Environ(), "XDG_STATE_HOME="+t.TempDir(), "SHELL="+fakeShell, "BYTA_PROFILE="+tc.env)
				out, err := cmd.CombinedOutput()
				if err == nil {
					t.Fatalf("expected error for args %v", tc.args)
				}
				if !strings.Contains(string(out), tc.wantStderr) {
					t.Errorf("stderr = %q, want %q", string(out), tc.wantStderr)
				}
			})
		}
	})
}
