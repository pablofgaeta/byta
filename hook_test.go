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

func requireShell(t *testing.T, name string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skipf("%s hook test skipped on windows", name)
	}
	path, err := exec.LookPath(name)
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatalf("%s not installed in CI: %v", name, err)
		}
		t.Skipf("%s not installed", name)
	}
	return path
}

func TestBashHook(t *testing.T) {
	bash := requireShell(t, "bash")

	hook, err := renderHook("bash")
	if err != nil {
		t.Fatal(err)
	}

	state := t.TempDir()
	home := t.TempDir()

	t.Run("state transitions, nocasematch, set -u, and XDG/HOME validation", func(t *testing.T) {
		script := `
set -u
shopt -s nocasematch
unset PROMPT_COMMAND GOOGLE_APPLICATION_CREDENTIALS BYTA_PROFILE
export HOME="` + home + `///"
export XDG_STATE_HOME="` + state + `///"
export CLOUDSDK_CONFIG="/preexisting"

eval "$HOOK_CODE"
eval "$HOOK_CODE"

echo "PRE:$CLOUDSDK_CONFIG"
echo "PC:$PROMPT_COMMAND"

# Valid profile with multiple trailing slashes normalized
export BYTA_PROFILE=work
__byta_sync
echo "WORK:$CLOUDSDK_CONFIG|$GOOGLE_APPLICATION_CREDENTIALS"

# Case-only invalid transition under nocasematch clears stale credentials
export BYTA_PROFILE=WORK
__byta_sync
__byta_sync
echo "CASEBAD:${CLOUDSDK_CONFIG-UNSET}|${GOOGLE_APPLICATION_CREDENTIALS-UNSET}"

# Switch to valid profile other
export BYTA_PROFILE=other
__byta_sync
echo "OTHER:$CLOUDSDK_CONFIG|$GOOGLE_APPLICATION_CREDENTIALS"

# Direct valid -> invalid transition clears both vars and warns once
export BYTA_PROFILE="../bad"
__byta_sync
__byta_sync
echo "BAD:${CLOUDSDK_CONFIG-UNSET}|${GOOGLE_APPLICATION_CREDENTIALS-UNSET}"

# Recovery from invalid -> valid
export BYTA_PROFILE=work
__byta_sync
echo "RECOVER:$CLOUDSDK_CONFIG|$GOOGLE_APPLICATION_CREDENTIALS"

# Root XDG_STATE_HOME="/" produces clean /byta/profiles/work (no //)
export XDG_STATE_HOME="/"
__byta_sync
echo "ROOTXDG:$CLOUDSDK_CONFIG|$GOOGLE_APPLICATION_CREDENTIALS"

# Relative XDG_STATE_HOME warns once, clears creds, and recovers when unset
export XDG_STATE_HOME="relative/state"
__byta_sync
__byta_sync
echo "RELXDG:${CLOUDSDK_CONFIG-UNSET}|${GOOGLE_APPLICATION_CREDENTIALS-UNSET}"

# Multi-slash HOME normalizes cleanly
unset XDG_STATE_HOME
__byta_sync
echo "HOMEFALLBACK:$CLOUDSDK_CONFIG|$GOOGLE_APPLICATION_CREDENTIALS"

# Relative HOME rejected and clears creds
export HOME="relative/home"
__byta_sync
__byta_sync
echo "RELHOME:${CLOUDSDK_CONFIG-UNSET}|${GOOGLE_APPLICATION_CREDENTIALS-UNSET}"

# Unset clears both vars
unset BYTA_PROFILE
__byta_sync
echo "UNSET:${CLOUDSDK_CONFIG-UNSET}|${GOOGLE_APPLICATION_CREDENTIALS-UNSET}"

# Exit status preserved across __byta_sync
(exit 42)
__byta_sync
echo "RC:$?"
`
		cmd := exec.Command(bash, "--noprofile", "--norc", "-c", script)
		cmd.Env = append(os.Environ(), "HOOK_CODE="+hook)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			t.Fatalf("bash hook test failed: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
		}

		assertFullTranscript(t, state, home, stdout.String(), stderr.String(), "PC:__byta_sync")
	})

	t.Run("inherited BYTA_PROFILE at startup", func(t *testing.T) {
		script := `
set -u
unset PROMPT_COMMAND CLOUDSDK_CONFIG GOOGLE_APPLICATION_CREDENTIALS
export XDG_STATE_HOME="` + state + `"
export BYTA_PROFILE=work
eval "$HOOK_CODE"
echo "INIT:$CLOUDSDK_CONFIG|$GOOGLE_APPLICATION_CREDENTIALS"
unset BYTA_PROFILE
__byta_sync
echo "AFTER:${CLOUDSDK_CONFIG-UNSET}|${GOOGLE_APPLICATION_CREDENTIALS-UNSET}"
`
		cmd := exec.Command(bash, "--noprofile", "--norc", "-c", script)
		cmd.Env = append(os.Environ(), "HOOK_CODE="+hook)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("failed: %v\n%s", err, out)
		}
		workDir := filepath.Join(state, "byta", "profiles", "work")
		wantInit := "INIT:" + workDir + "|" + filepath.Join(workDir, "application_default_credentials.json")
		if !strings.Contains(string(out), wantInit) || !strings.Contains(string(out), "AFTER:UNSET|UNSET") {
			t.Fatalf("unexpected output:\n%s", out)
		}
	})

	t.Run("PROMPT_COMMAND string and array registration edge cases", func(t *testing.T) {
		script := `
set -u
unset BYTA_PROFILE CLOUDSDK_CONFIG GOOGLE_APPLICATION_CREDENTIALS

# Trailing "; " must not produce a syntax error and must be idempotent
PROMPT_COMMAND="existing_cmd; "
existing_cmd() { :; }
eval "$HOOK_CODE"
eval "$HOOK_CODE"
eval "$PROMPT_COMMAND"
echo "SEMICOLON_COUNT:$(printf '%s' "$PROMPT_COMMAND" | grep -c '__byta_sync')"

# Trailing newline must not produce a syntax error and must be idempotent
PROMPT_COMMAND=$'existing_cmd\n'
eval "$HOOK_CODE"
eval "$HOOK_CODE"
eval "$PROMPT_COMMAND"
echo "NEWLINE_COUNT:$(printf '%s' "$PROMPT_COMMAND" | grep -c '__byta_sync')"

# Empty array under set -u
unset PROMPT_COMMAND
PROMPT_COMMAND=()
eval "$HOOK_CODE"
eval "$HOOK_CODE"
echo "EMPTY_ARR:${#PROMPT_COMMAND[@]}:${PROMPT_COMMAND[*]}"

# Non-empty array preserves order and deduplicates
PROMPT_COMMAND=(existing_cmd)
eval "$HOOK_CODE"
eval "$HOOK_CODE"
echo "ARR:${#PROMPT_COMMAND[@]}:${PROMPT_COMMAND[*]}"
`
		cmd := exec.Command(bash, "--noprofile", "--norc", "-c", script)
		cmd.Env = append(os.Environ(), "HOOK_CODE="+hook)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("PROMPT_COMMAND edge cases failed: %v\n%s", err, out)
		}
		for _, want := range []string{
			"SEMICOLON_COUNT:1",
			"NEWLINE_COUNT:1",
			"EMPTY_ARR:1:__byta_sync",
			"ARR:2:existing_cmd __byta_sync",
		} {
			if !strings.Contains(string(out), want) {
				t.Errorf("missing %q in:\n%s", want, out)
			}
		}
	})
}

func TestZshHook(t *testing.T) {
	zsh := requireShell(t, "zsh")

	hook, err := renderHook("zsh")
	if err != nil {
		t.Fatal(err)
	}

	state := t.TempDir()
	home := t.TempDir()

	t.Run("state transitions, NO_UNSET, WARN_CREATE_GLOBAL, and XDG/HOME validation", func(t *testing.T) {
		script := `
setopt NO_UNSET WARN_CREATE_GLOBAL
unset GOOGLE_APPLICATION_CREDENTIALS BYTA_PROFILE
export HOME="` + home + `///"
export XDG_STATE_HOME="` + state + `///"
export CLOUDSDK_CONFIG="/preexisting"

eval "$HOOK_CODE"
eval "$HOOK_CODE"

echo "PRE:$CLOUDSDK_CONFIG"
echo "HOOKS:${#precmd_functions}:${precmd_functions[*]}"

export BYTA_PROFILE=work
__byta_sync
echo "WORK:$CLOUDSDK_CONFIG|$GOOGLE_APPLICATION_CREDENTIALS"

export BYTA_PROFILE=WORK
__byta_sync
__byta_sync
echo "CASEBAD:${CLOUDSDK_CONFIG-UNSET}|${GOOGLE_APPLICATION_CREDENTIALS-UNSET}"

export BYTA_PROFILE=other
__byta_sync
echo "OTHER:$CLOUDSDK_CONFIG|$GOOGLE_APPLICATION_CREDENTIALS"

export BYTA_PROFILE="../bad"
__byta_sync
__byta_sync
echo "BAD:${CLOUDSDK_CONFIG-UNSET}|${GOOGLE_APPLICATION_CREDENTIALS-UNSET}"

export BYTA_PROFILE=work
__byta_sync
echo "RECOVER:$CLOUDSDK_CONFIG|$GOOGLE_APPLICATION_CREDENTIALS"

export XDG_STATE_HOME="/"
__byta_sync
echo "ROOTXDG:$CLOUDSDK_CONFIG|$GOOGLE_APPLICATION_CREDENTIALS"

export XDG_STATE_HOME="relative/state"
__byta_sync
__byta_sync
echo "RELXDG:${CLOUDSDK_CONFIG-UNSET}|${GOOGLE_APPLICATION_CREDENTIALS-UNSET}"

unset XDG_STATE_HOME
__byta_sync
echo "HOMEFALLBACK:$CLOUDSDK_CONFIG|$GOOGLE_APPLICATION_CREDENTIALS"

export HOME="relative/home"
__byta_sync
__byta_sync
echo "RELHOME:${CLOUDSDK_CONFIG-UNSET}|${GOOGLE_APPLICATION_CREDENTIALS-UNSET}"

unset BYTA_PROFILE
__byta_sync
echo "UNSET:${CLOUDSDK_CONFIG-UNSET}|${GOOGLE_APPLICATION_CREDENTIALS-UNSET}"

(exit 42)
__byta_sync
echo "RC:$?"
`

		cmd := exec.Command(zsh, "-f", "-c", script)
		cmd.Env = append(os.Environ(), "HOOK_CODE="+hook)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			t.Fatalf("zsh hook test failed: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
		}

		assertFullTranscript(t, state, home, stdout.String(), stderr.String(), "HOOKS:1:__byta_sync")
		if strings.Contains(stderr.String(), "created globally") {
			t.Errorf("unexpected WARN_CREATE_GLOBAL warning on stderr:\n%s", stderr.String())
		}
	})

	t.Run("inherited BYTA_PROFILE at startup", func(t *testing.T) {
		script := `
setopt NO_UNSET WARN_CREATE_GLOBAL
unset CLOUDSDK_CONFIG GOOGLE_APPLICATION_CREDENTIALS
export XDG_STATE_HOME="` + state + `"
export BYTA_PROFILE=work
eval "$HOOK_CODE"
echo "INIT:$CLOUDSDK_CONFIG|$GOOGLE_APPLICATION_CREDENTIALS"
unset BYTA_PROFILE
__byta_sync
echo "AFTER:${CLOUDSDK_CONFIG-UNSET}|${GOOGLE_APPLICATION_CREDENTIALS-UNSET}"
`
		cmd := exec.Command(zsh, "-f", "-c", script)
		cmd.Env = append(os.Environ(), "HOOK_CODE="+hook)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("failed: %v\n%s", err, out)
		}
		workDir := filepath.Join(state, "byta", "profiles", "work")
		wantInit := "INIT:" + workDir + "|" + filepath.Join(workDir, "application_default_credentials.json")
		if !strings.Contains(string(out), wantInit) || !strings.Contains(string(out), "AFTER:UNSET|UNSET") {
			t.Fatalf("unexpected output:\n%s", out)
		}
	})
}

func TestFishHook(t *testing.T) {
	fish := requireShell(t, "fish")

	hook, err := renderHook("fish")
	if err != nil {
		t.Fatal(err)
	}

	state := t.TempDir()
	home := t.TempDir()

	t.Run("automatic variable triggers, latching, and XDG/HOME validation", func(t *testing.T) {
		script := `
set -gx HOME "` + home + `///"
set -gx XDG_STATE_HOME "` + state + `///"
set -gx CLOUDSDK_CONFIG "/preexisting"
set -e GOOGLE_APPLICATION_CREDENTIALS
set -e BYTA_PROFILE

echo "$HOOK_CODE" | source
echo "$HOOK_CODE" | source

function __report --argument-names label
    set -l c UNSET
    set -l a UNSET
    if set -q CLOUDSDK_CONFIG; set c "$CLOUDSDK_CONFIG"; end
    if set -q GOOGLE_APPLICATION_CREDENTIALS; set a "$GOOGLE_APPLICATION_CREDENTIALS"; end
    echo "$label:$c|$a"
end

echo "PRE:$CLOUDSDK_CONFIG"

set -gx BYTA_PROFILE work
__report WORK

set -gx BYTA_PROFILE other
__report OTHER

# Direct valid -> invalid clears both vars and latches warning across repeated sets and re-source
set -gx BYTA_PROFILE "../bad"
set -gx BYTA_PROFILE "../bad"
echo "$HOOK_CODE" | source
__report BAD

# Trailing newline in profile name is rejected
set -gx BYTA_PROFILE (printf 'work\n\n' | string collect -N)
__report NEWLINEBAD

# Recovery to valid
set -gx BYTA_PROFILE work
__report RECOVER

# Root XDG_STATE_HOME="/" triggers automatically without //
set -gx XDG_STATE_HOME "/"
__report ROOTXDG

# Relative XDG_STATE_HOME triggers automatically, warns once, clears creds, and recovers automatically when unset
set -gx XDG_STATE_HOME "relative/state"
set -gx XDG_STATE_HOME "relative/state"
__report RELXDG

set -e XDG_STATE_HOME
__report HOMEFALLBACK

# Relative HOME triggers automatically, warns once, and clears creds
set -gx HOME "relative/home"
set -gx HOME "relative/home"
__report RELHOME

set -e BYTA_PROFILE
__report UNSET

# Direct __byta_sync call preserves $status
false
__byta_sync
echo "RC:$status"
`

		cmd := exec.Command(fish, "--no-config", "-c", script)
		cmd.Env = append(os.Environ(), "HOOK_CODE="+hook)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			t.Fatalf("fish hook test failed: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
		}

		workDir := filepath.Join(state, "byta", "profiles", "work")
		otherDir := filepath.Join(state, "byta", "profiles", "other")
		homeWorkDir := filepath.Join(home, ".local", "state", "byta", "profiles", "work")

		checks := []string{
			"PRE:/preexisting",
			"WORK:" + workDir + "|" + filepath.Join(workDir, "application_default_credentials.json"),
			"OTHER:" + otherDir + "|" + filepath.Join(otherDir, "application_default_credentials.json"),
			"BAD:UNSET|UNSET",
			"NEWLINEBAD:UNSET|UNSET",
			"RECOVER:" + workDir + "|" + filepath.Join(workDir, "application_default_credentials.json"),
			"ROOTXDG:/byta/profiles/work|/byta/profiles/work/application_default_credentials.json",
			"RELXDG:UNSET|UNSET",
			"HOMEFALLBACK:" + homeWorkDir + "|" + filepath.Join(homeWorkDir, "application_default_credentials.json"),
			"RELHOME:UNSET|UNSET",
			"UNSET:UNSET|UNSET",
			"RC:1",
		}
		out := stdout.String()
		for _, want := range checks {
			if !strings.Contains(out, want) {
				t.Errorf("fish stdout missing %q\ngot:\n%s", want, out)
			}
		}
		if count := strings.Count(stderr.String(), "invalid profile name '../bad'"); count != 1 {
			t.Errorf("expected 1 latched warning for '../bad', got %d:\n%s", count, stderr.String())
		}
		if count := strings.Count(stderr.String(), "XDG_STATE_HOME must be an absolute path"); count != 1 {
			t.Errorf("expected 1 latched warning for relative XDG_STATE_HOME, got %d:\n%s", count, stderr.String())
		}
		if count := strings.Count(stderr.String(), "home directory must be an absolute path"); count != 1 {
			t.Errorf("expected 1 latched warning for relative HOME, got %d:\n%s", count, stderr.String())
		}
	})

	t.Run("inherited BYTA_PROFILE at startup", func(t *testing.T) {
		script := `
set -gx XDG_STATE_HOME "` + state + `"
set -e CLOUDSDK_CONFIG
set -e GOOGLE_APPLICATION_CREDENTIALS
set -gx BYTA_PROFILE work
echo "$HOOK_CODE" | source
echo "INIT:$CLOUDSDK_CONFIG|$GOOGLE_APPLICATION_CREDENTIALS"
set -e BYTA_PROFILE
if set -q CLOUDSDK_CONFIG; or set -q GOOGLE_APPLICATION_CREDENTIALS
    echo "AFTER:STILLSET"
else
    echo "AFTER:UNSET|UNSET"
end
`
		cmd := exec.Command(fish, "--no-config", "-c", script)
		cmd.Env = append(os.Environ(), "HOOK_CODE="+hook)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("failed: %v\n%s", err, out)
		}
		workDir := filepath.Join(state, "byta", "profiles", "work")
		wantInit := "INIT:" + workDir + "|" + filepath.Join(workDir, "application_default_credentials.json")
		if !strings.Contains(string(out), wantInit) || !strings.Contains(string(out), "AFTER:UNSET|UNSET") {
			t.Fatalf("unexpected output:\n%s", out)
		}
	})
}

func assertFullTranscript(t *testing.T, state, home, stdout, stderr, registrationLine string) {
	t.Helper()
	workDir := filepath.Join(state, "byta", "profiles", "work")
	otherDir := filepath.Join(state, "byta", "profiles", "other")
	homeWorkDir := filepath.Join(home, ".local", "state", "byta", "profiles", "work")

	checks := []string{
		"PRE:/preexisting",
		registrationLine,
		"WORK:" + workDir + "|" + filepath.Join(workDir, "application_default_credentials.json"),
		"CASEBAD:UNSET|UNSET",
		"OTHER:" + otherDir + "|" + filepath.Join(otherDir, "application_default_credentials.json"),
		"BAD:UNSET|UNSET",
		"RECOVER:" + workDir + "|" + filepath.Join(workDir, "application_default_credentials.json"),
		"ROOTXDG:/byta/profiles/work|/byta/profiles/work/application_default_credentials.json",
		"RELXDG:UNSET|UNSET",
		"HOMEFALLBACK:" + homeWorkDir + "|" + filepath.Join(homeWorkDir, "application_default_credentials.json"),
		"RELHOME:UNSET|UNSET",
		"UNSET:UNSET|UNSET",
		"RC:42",
	}
	for _, want := range checks {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q\ngot:\n%s", want, stdout)
		}
	}
	if count := strings.Count(stderr, "invalid profile name 'WORK'"); count != 1 {
		t.Errorf("expected 1 latched warning for 'WORK', got %d:\n%s", count, stderr)
	}
	if count := strings.Count(stderr, "invalid profile name '../bad'"); count != 1 {
		t.Errorf("expected 1 latched warning for '../bad', got %d:\n%s", count, stderr)
	}
	if count := strings.Count(stderr, "XDG_STATE_HOME must be an absolute path"); count != 1 {
		t.Errorf("expected 1 latched warning for relative XDG_STATE_HOME, got %d:\n%s", count, stderr)
	}
	if count := strings.Count(stderr, "home directory must be an absolute path"); count != 1 {
		t.Errorf("expected 1 latched warning for relative HOME, got %d:\n%s", count, stderr)
	}
}
