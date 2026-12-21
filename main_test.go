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
		if err := validateProfileName(name); err == nil {
			t.Errorf("validateProfileName(%q) expected error, got nil", name)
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
	// When isShell is false, inherited BYTA_SHELL is left untouched; when true, it is replaced.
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

	t.Run("EOF aborts", func(t *testing.T) {
		dir := setupProfile(t, "work")
		var stdout, stderr bytes.Buffer
		code := run([]string{"rm", "work"}, strings.NewReader(""), &stdout, &stderr)
		if code != 1 {
			t.Fatalf("exit code = %d, want 1", code)
		}
		if _, err := os.Stat(dir); err != nil {
			t.Errorf("expected %q to still exist: %v", dir, err)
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

	if runtime.GOOS == "windows" {
		t.Skip("unix shell child command checks")
	}

	t.Run("explicit profile sets env, creates 0700 dir, and propagates exit code", func(t *testing.T) {
		state := t.TempDir()
		cmd := exec.Command(bin, "run", "work", "--", "/bin/sh", "-c",
			`printf '%s\n%s\n%s\n' "$BYTA_PROFILE" "$CLOUDSDK_CONFIG" "$GOOGLE_APPLICATION_CREDENTIALS"; exit 7`)
		cmd.Env = append(os.Environ(), "XDG_STATE_HOME="+state, "BYTA_PROFILE=")

		out, err := cmd.CombinedOutput()
		exitErr, ok := err.(*exec.ExitError)
		if !ok || exitErr.ExitCode() != 7 {
			t.Fatalf("expected exit code 7, got err=%v output=%s", err, out)
		}

		wantDir := filepath.Join(state, "byta", "profiles", "work")
		wantADC := filepath.Join(wantDir, "application_default_credentials.json")
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		if len(lines) != 3 || lines[0] != "work" || lines[1] != wantDir || lines[2] != wantADC {
			t.Fatalf("unexpected output:\n%s", out)
		}

		info, err := os.Stat(wantDir)
		if err != nil {
			t.Fatalf("profile dir not created: %v", err)
		}
		if perm := info.Mode().Perm(); perm != 0o700 {
			t.Errorf("profile dir mode = %o, want 700", perm)
		}
	})

	t.Run("defaults to BYTA_PROFILE when omitted", func(t *testing.T) {
		state := t.TempDir()
		cmd := exec.Command(bin, "run", "--", "/bin/sh", "-c", `printf '%s' "$BYTA_PROFILE"`)
		cmd.Env = append(os.Environ(), "XDG_STATE_HOME="+state, "BYTA_PROFILE=ambient")

		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("unexpected error: %v\n%s", err, out)
		}
		if string(out) != "ambient" {
			t.Errorf("got %q, want ambient", out)
		}
	})

	t.Run("error paths", func(t *testing.T) {
		cases := []struct {
			name string
			args []string
			env  string
		}{
			{"missing separator", []string{"run", "work", "true"}, ""},
			{"no profile", []string{"run", "--", "true"}, ""},
			{"no command", []string{"run", "work", "--"}, ""},
			{"invalid profile", []string{"run", "BadName", "--", "true"}, ""},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				cmd := exec.Command(bin, tc.args...)
				cmd.Env = append(os.Environ(), "XDG_STATE_HOME="+t.TempDir(), "BYTA_PROFILE="+tc.env)
				if err := cmd.Run(); err == nil {
					t.Errorf("expected error for args %v", tc.args)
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
	state := t.TempDir()

	fakeShell := filepath.Join(t.TempDir(), "fake-shell.sh")
	script := "#!/bin/sh\nprintf '%s|%s|%s|%s\n' \"$BYTA_PROFILE\" \"$BYTA_SHELL\" \"$CLOUDSDK_CONFIG\" \"$GOOGLE_APPLICATION_CREDENTIALS\"\n"
	if err := os.WriteFile(fakeShell, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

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
}
