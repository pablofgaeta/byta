package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

var version = "dev"

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stderr)
		return 1
	}

	switch args[0] {
	case "ls":
		return cmdList(args[1:], stdout, stderr)
	case "rm":
		return cmdRemove(args[1:], stdin, stdout, stderr)
	case "run":
		return cmdRun(args[1:], stderr)
	case "shell":
		return cmdShell(args[1:], stderr)
	case "hook":
		return cmdHook(args[1:], stdout, stderr)
	case "version", "-v", "--version":
		fmt.Fprintf(stdout, "byta %s\n", version)
		return 0
	case "help", "-h", "--help":
		printUsage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "byta: unknown command '%s'\n", args[0])
		printUsage(stderr)
		return 1
	}
}

func printUsage(w io.Writer) {
	fmt.Fprint(w, `usage: byta <command>

commands:
  ls                      list available profiles (* marks $BYTA_PROFILE)
  rm [-f] <profile>       delete a profile's config directory
  run [<profile>] -- ...  run a command under <profile> (defaults to $BYTA_PROFILE)
  shell [<profile>]       start an interactive shell under <profile> (defaults to $BYTA_PROFILE)
  hook <zsh|bash|fish>    print shell hook code to sync $BYTA_PROFILE
  version                 print version
  help                    show usage
`)
}

func validateProfileName(name string) error {
	const msg = "invalid profile name %q (must start with a lowercase letter or digit, followed by lowercase letters, digits, '-' or '_')"
	if len(name) == 0 {
		return fmt.Errorf(msg, name)
	}
	if !isLowerAlphaNum(name[0]) {
		return fmt.Errorf(msg, name)
	}
	for i := 1; i < len(name); i++ {
		b := name[i]
		if !isLowerAlphaNum(b) && b != '-' && b != '_' {
			return fmt.Errorf(msg, name)
		}
	}
	return nil
}

func isLowerAlphaNum(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9')
}

func profilesDir() (string, error) {
	if xdg := os.Getenv("XDG_STATE_HOME"); xdg != "" {
		if !filepath.IsAbs(xdg) {
			return "", fmt.Errorf("XDG_STATE_HOME must be an absolute path: %q", xdg)
		}
		return filepath.Join(xdg, "byta", "profiles"), nil
	}

	if runtime.GOOS == "windows" {
		if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
			if !filepath.IsAbs(localAppData) {
				return "", fmt.Errorf("LOCALAPPDATA must be an absolute path: %q", localAppData)
			}
			return filepath.Join(localAppData, "byta", "profiles"), nil
		}
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("could not determine home directory: %w", err)
	}
	if !filepath.IsAbs(home) {
		return "", fmt.Errorf("home directory must be an absolute path: %q", home)
	}
	return filepath.Join(home, ".local", "state", "byta", "profiles"), nil
}

func ensureProfileDir(dir string) error {
	info, err := os.Lstat(dir)
	switch {
	case err == nil:
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("profile path %q must not be a symlink", dir)
		}
		if !info.IsDir() {
			return fmt.Errorf("profile path %q exists and is not a directory", dir)
		}
	case errors.Is(err, os.ErrNotExist):
		if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
			return fmt.Errorf("could not create profiles directory: %w", err)
		}
		if err := os.Mkdir(dir, 0o700); err != nil {
			if !errors.Is(err, os.ErrExist) {
				return fmt.Errorf("could not create profile directory %q: %w", dir, err)
			}
			info, lstatErr := os.Lstat(dir)
			if lstatErr != nil {
				return fmt.Errorf("could not inspect profile directory %q: %w", dir, lstatErr)
			}
			if info.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("profile path %q must not be a symlink", dir)
			}
			if !info.IsDir() {
				return fmt.Errorf("profile path %q exists and is not a directory", dir)
			}
		}
	default:
		return fmt.Errorf("could not inspect profile directory %q: %w", dir, err)
	}

	return ensurePrivateDir(dir)
}

func profileEnv(base []string, profile, dir string, isShell bool) []string {
	owned := map[string]struct{}{
		"CLOUDSDK_CONFIG":                {},
		"GOOGLE_APPLICATION_CREDENTIALS": {},
		"BYTA_PROFILE":                   {},
		"BYTA_SHELL":                     {},
	}

	isOwned := func(key string) bool {
		if runtime.GOOS == "windows" {
			key = strings.ToUpper(key)
		}
		_, ok := owned[key]
		return ok
	}

	out := make([]string, 0, len(base)+len(owned))
	for _, kv := range base {
		k, _, ok := strings.Cut(kv, "=")
		if ok && isOwned(k) {
			continue
		}
		out = append(out, kv)
	}

	out = append(out,
		"CLOUDSDK_CONFIG="+dir,
		"GOOGLE_APPLICATION_CREDENTIALS="+filepath.Join(dir, "application_default_credentials.json"),
		"BYTA_PROFILE="+profile,
	)
	if isShell {
		out = append(out, "BYTA_SHELL="+profile)
	}
	return out
}

func cmdList(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		fmt.Fprintln(stderr, "byta: ls takes no arguments")
		return 1
	}

	base, err := profilesDir()
	if err != nil {
		fmt.Fprintf(stderr, "byta: %v\n", err)
		return 1
	}

	entries, err := os.ReadDir(base)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			fmt.Fprintln(stderr, "byta: no profiles")
			return 0
		}
		fmt.Fprintf(stderr, "byta: could not read profiles directory: %v\n", err)
		return 1
	}

	active := os.Getenv("BYTA_PROFILE")
	found := false
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if validateProfileName(name) != nil {
			continue
		}
		found = true
		if name == active {
			fmt.Fprintf(stdout, "* %s\n", name)
		} else {
			fmt.Fprintf(stdout, "  %s\n", name)
		}
	}

	if !found {
		fmt.Fprintln(stderr, "byta: no profiles")
	}
	return 0
}

func cmdRemove(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	force := false
	var positional []string
	for _, arg := range args {
		switch arg {
		case "-f", "--force":
			force = true
		default:
			if strings.HasPrefix(arg, "-") {
				fmt.Fprintf(stderr, "byta: unknown flag '%s'\n", arg)
				return 1
			}
			positional = append(positional, arg)
		}
	}

	if len(positional) == 0 {
		fmt.Fprintln(stderr, "byta: rm requires a profile name")
		return 1
	}
	if len(positional) > 1 {
		fmt.Fprintln(stderr, "byta: rm takes a single profile name")
		return 1
	}

	profile := positional[0]
	if err := validateProfileName(profile); err != nil {
		fmt.Fprintf(stderr, "byta: %v\n", err)
		return 1
	}

	base, err := profilesDir()
	if err != nil {
		fmt.Fprintf(stderr, "byta: %v\n", err)
		return 1
	}

	dir := filepath.Join(base, profile)
	info, err := os.Lstat(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			fmt.Fprintf(stderr, "byta: no such profile '%s'\n", profile)
			return 1
		}
		fmt.Fprintf(stderr, "byta: could not inspect profile '%s': %v\n", profile, err)
		return 1
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		fmt.Fprintf(stderr, "byta: '%s' is not a profile directory\n", profile)
		return 1
	}

	if !force {
		fmt.Fprintf(stderr, "byta: delete profile '%s' (%s)? [y/N] ", profile, dir)
		line, readErr := bufio.NewReader(stdin).ReadString('\n')
		if readErr != nil && len(line) == 0 {
			fmt.Fprintln(stderr, "\nbyta: aborted")
			return 1
		}
		answer := strings.ToLower(strings.TrimSpace(line))
		if answer != "y" && answer != "yes" {
			fmt.Fprintln(stderr, "byta: aborted")
			return 1
		}
	}

	if err := os.RemoveAll(dir); err != nil {
		fmt.Fprintf(stderr, "byta: could not delete profile '%s': %v\n", profile, err)
		return 1
	}

	fmt.Fprintf(stdout, "byta: deleted '%s'\n", profile)
	return 0
}

func resolveProfileArg(positional []string) (string, error) {
	if len(positional) == 1 {
		if err := validateProfileName(positional[0]); err != nil {
			return "", err
		}
		return positional[0], nil
	}

	profile := os.Getenv("BYTA_PROFILE")
	if profile == "" {
		return "", errors.New("no profile set (pass <profile> or export BYTA_PROFILE)")
	}
	if err := validateProfileName(profile); err != nil {
		return "", err
	}
	return profile, nil
}

func cmdRun(args []string, stderr io.Writer) int {
	sepIdx := -1
	for i, arg := range args {
		if arg == "--" {
			sepIdx = i
			break
		}
	}
	if sepIdx == -1 {
		fmt.Fprintln(stderr, "byta: run requires '--' before the command (usage: byta run [<profile>] -- <cmd> [args...])")
		return 1
	}

	pre := args[:sepIdx]
	cmdArgs := args[sepIdx+1:]

	if len(pre) > 1 {
		fmt.Fprintln(stderr, "byta: too many arguments before '--'")
		return 1
	}

	profile, err := resolveProfileArg(pre)
	if err != nil {
		fmt.Fprintf(stderr, "byta: %v\n", err)
		return 1
	}
	if len(cmdArgs) == 0 {
		fmt.Fprintf(stderr, "byta: no command given for profile '%s'\n", profile)
		return 1
	}

	base, err := profilesDir()
	if err != nil {
		fmt.Fprintf(stderr, "byta: %v\n", err)
		return 1
	}

	binary, err := exec.LookPath(cmdArgs[0])
	if err != nil {
		fmt.Fprintf(stderr, "byta: %v\n", err)
		return 1
	}

	dir := filepath.Join(base, profile)
	if err := ensureProfileDir(dir); err != nil {
		fmt.Fprintf(stderr, "byta: %v\n", err)
		return 1
	}

	env := profileEnv(os.Environ(), profile, dir, false)
	code, err := execProcess(binary, cmdArgs, env)
	if err != nil {
		fmt.Fprintf(stderr, "byta: could not execute '%s': %v\n", cmdArgs[0], err)
		return 1
	}
	return code
}

func cmdShell(args []string, stderr io.Writer) int {
	if len(args) > 1 {
		fmt.Fprintln(stderr, "byta: shell takes at most one profile name")
		return 1
	}

	profile, err := resolveProfileArg(args)
	if err != nil {
		fmt.Fprintf(stderr, "byta: %v\n", err)
		return 1
	}

	base, err := profilesDir()
	if err != nil {
		fmt.Fprintf(stderr, "byta: %v\n", err)
		return 1
	}

	shellPath := defaultShell()
	binary, err := exec.LookPath(shellPath)
	if err != nil {
		fmt.Fprintf(stderr, "byta: %v\n", err)
		return 1
	}

	dir := filepath.Join(base, profile)
	if err := ensureProfileDir(dir); err != nil {
		fmt.Fprintf(stderr, "byta: %v\n", err)
		return 1
	}

	env := profileEnv(os.Environ(), profile, dir, true)
	code, err := execProcess(binary, []string{shellPath}, env)
	if err != nil {
		fmt.Fprintf(stderr, "byta: could not start shell '%s': %v\n", shellPath, err)
		return 1
	}
	return code
}

func defaultShell() string {
	if sh := os.Getenv("SHELL"); sh != "" {
		if runtime.GOOS != "windows" {
			return sh
		}
		if _, err := exec.LookPath(sh); err == nil {
			return sh
		}
	}
	if runtime.GOOS == "windows" {
		if comspec := os.Getenv("COMSPEC"); comspec != "" {
			return comspec
		}
		return "cmd.exe"
	}
	return "/bin/sh"
}

func cmdHook(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		fmt.Fprintln(stderr, "byta: hook requires a shell name (zsh, bash, fish)")
		return 1
	}

	script, err := renderHook(args[0])
	if err != nil {
		fmt.Fprintf(stderr, "byta: %v\n", err)
		return 1
	}

	fmt.Fprint(stdout, script)
	return 0
}
