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

func TestBashHook(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell hook test")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not installed")
	}

	hook, err := renderHook("bash")
	if err != nil {
		t.Fatal(err)
	}

	state := t.TempDir()
	script := `
export XDG_STATE_HOME="` + state + `"
export CLOUDSDK_CONFIG="/preexisting"
unset BYTA_PROFILE

eval "$HOOK_CODE"
eval "$HOOK_CODE"

# 1. Pre-existing CLOUDSDK_CONFIG untouched when BYTA_PROFILE never set
echo "PRE:$CLOUDSDK_CONFIG"

# 2. Check idempotent PROMPT_COMMAND registration (string mode)
echo "PC:$PROMPT_COMMAND"

# 3. Set BYTA_PROFILE=work
export BYTA_PROFILE=work
__byta_sync
echo "WORK:$CLOUDSDK_CONFIG|$GOOGLE_APPLICATION_CREDENTIALS"

# 4. Switch to other
export BYTA_PROFILE=other
__byta_sync
echo "OTHER:$CLOUDSDK_CONFIG|$GOOGLE_APPLICATION_CREDENTIALS"

# 5. Unset BYTA_PROFILE clears vars
unset BYTA_PROFILE
__byta_sync
echo "UNSET:${CLOUDSDK_CONFIG-UNSET}|${GOOGLE_APPLICATION_CREDENTIALS-UNSET}"

# 6. Invalid profile warns once and unsets vars
export BYTA_PROFILE="../bad"
__byta_sync
__byta_sync
echo "BAD:${CLOUDSDK_CONFIG-UNSET}|${GOOGLE_APPLICATION_CREDENTIALS-UNSET}"

# 7. Exit status preserved across __byta_sync
unset BYTA_PROFILE
(exit 42)
__byta_sync
echo "RC:$?"
`

	cmd := exec.Command(bash, "-c", script)
	cmd.Env = append(os.Environ(), "HOOK_CODE="+hook)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("bash hook test failed: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
	}

	assertHookTranscript(t, state, stdout.String(), stderr.String(), "PC:__byta_sync")
}

func TestZshHook(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell hook test")
	}
	zsh, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("zsh not installed")
	}

	hook, err := renderHook("zsh")
	if err != nil {
		t.Fatal(err)
	}

	state := t.TempDir()
	script := `
export XDG_STATE_HOME="` + state + `"
export CLOUDSDK_CONFIG="/preexisting"
unset BYTA_PROFILE

eval "$HOOK_CODE"
eval "$HOOK_CODE"

echo "PRE:$CLOUDSDK_CONFIG"
echo "HOOKS:${#precmd_functions}:${precmd_functions[*]}"

export BYTA_PROFILE=work
__byta_sync
echo "WORK:$CLOUDSDK_CONFIG|$GOOGLE_APPLICATION_CREDENTIALS"

export BYTA_PROFILE=other
__byta_sync
echo "OTHER:$CLOUDSDK_CONFIG|$GOOGLE_APPLICATION_CREDENTIALS"

unset BYTA_PROFILE
__byta_sync
echo "UNSET:${CLOUDSDK_CONFIG-UNSET}|${GOOGLE_APPLICATION_CREDENTIALS-UNSET}"

export BYTA_PROFILE="../bad"
__byta_sync
__byta_sync
echo "BAD:${CLOUDSDK_CONFIG-UNSET}|${GOOGLE_APPLICATION_CREDENTIALS-UNSET}"

unset BYTA_PROFILE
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

	assertHookTranscript(t, state, stdout.String(), stderr.String(), "HOOKS:1:__byta_sync")
}

func TestFishHook(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fish hook test")
	}
	fish, err := exec.LookPath("fish")
	if err != nil {
		t.Skip("fish not installed")
	}

	hook, err := renderHook("fish")
	if err != nil {
		t.Fatal(err)
	}

	state := t.TempDir()
	script := `
set -gx XDG_STATE_HOME "` + state + `"
set -gx CLOUDSDK_CONFIG "/preexisting"
set -e BYTA_PROFILE

echo "$HOOK_CODE" | source
echo "$HOOK_CODE" | source

echo "PRE:$CLOUDSDK_CONFIG"

set -gx BYTA_PROFILE work
echo "WORK:$CLOUDSDK_CONFIG|$GOOGLE_APPLICATION_CREDENTIALS"

set -gx BYTA_PROFILE other
echo "OTHER:$CLOUDSDK_CONFIG|$GOOGLE_APPLICATION_CREDENTIALS"

set -e BYTA_PROFILE
if set -q CLOUDSDK_CONFIG
    echo "UNSET:$CLOUDSDK_CONFIG|$GOOGLE_APPLICATION_CREDENTIALS"
else
    echo "UNSET:UNSET|UNSET"
end

set -gx BYTA_PROFILE "../bad"
if set -q CLOUDSDK_CONFIG
    echo "BAD:$CLOUDSDK_CONFIG|$GOOGLE_APPLICATION_CREDENTIALS"
else
    echo "BAD:UNSET|UNSET"
end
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
	checks := []string{
		"PRE:/preexisting",
		"WORK:" + workDir + "|" + filepath.Join(workDir, "application_default_credentials.json"),
		"OTHER:" + otherDir + "|" + filepath.Join(otherDir, "application_default_credentials.json"),
		"UNSET:UNSET|UNSET",
		"BAD:UNSET|UNSET",
	}
	out := stdout.String()
	for _, want := range checks {
		if !strings.Contains(out, want) {
			t.Errorf("fish stdout missing %q\ngot:\n%s", want, out)
		}
	}
	if count := strings.Count(stderr.String(), "invalid profile name"); count != 1 {
		t.Errorf("expected 1 invalid profile warning on stderr, got %d:\n%s", count, stderr.String())
	}
}

func assertHookTranscript(t *testing.T, state, stdout, stderr, registrationLine string) {
	t.Helper()
	workDir := filepath.Join(state, "byta", "profiles", "work")
	otherDir := filepath.Join(state, "byta", "profiles", "other")

	checks := []string{
		"PRE:/preexisting",
		registrationLine,
		"WORK:" + workDir + "|" + filepath.Join(workDir, "application_default_credentials.json"),
		"OTHER:" + otherDir + "|" + filepath.Join(otherDir, "application_default_credentials.json"),
		"UNSET:UNSET|UNSET",
		"BAD:UNSET|UNSET",
		"RC:42",
	}
	for _, want := range checks {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q\ngot:\n%s", want, stdout)
		}
	}
	if count := strings.Count(stderr, "invalid profile name"); count != 1 {
		t.Errorf("expected 1 invalid profile warning on stderr, got %d:\n%s", count, stderr)
	}
}
