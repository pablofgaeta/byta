# byta

A small, zero-dependency CLI for switching isolated Google Cloud (`gcloud` + ADC) profiles across `zsh`, `bash`, and `fish` without re-authenticating.

## Why byta?

`gcloud config configurations` only allows one active configuration at a time and does not cleanly isolate Application Default Credentials (ADC) alongside CLI state.

`byta` gives each profile its own `CLOUDSDK_CONFIG` directory and points `GOOGLE_APPLICATION_CREDENTIALS` at `$CLOUDSDK_CONFIG/application_default_credentials.json`, so you can switch profiles instantaneously or run different profiles in parallel.

## Installation

Requires Go 1.23+.

```sh
go install github.com/pablofgaeta/byta@latest
```

Or build from source:

```sh
go build -o ~/.local/bin/byta .
```

## Shell hook setup

Add the hook to your shell rc file. If you use [`direnv`](https://direnv.net/), place `byta hook` **after** `direnv hook` so `byta` picks up `BYTA_PROFILE` changes on the same prompt.

- **zsh** (`~/.zshrc`):
  ```zsh
  eval "$(byta hook zsh)"
  ```
- **bash** (`~/.bashrc`):
  ```bash
  eval "$(byta hook bash)"
  ```
- **fish** (`~/.config/fish/config.fish`):
  ```fish
  byta hook fish | source
  ```

Notes:
- The generated hook is pure shell with zero subprocesses per prompt: whenever `$BYTA_PROFILE` changes, it updates `CLOUDSDK_CONFIG` and `GOOGLE_APPLICATION_CREDENTIALS` (and unsets them when `$BYTA_PROFILE` is cleared).
- In `zsh` and `bash`, the hook runs at prompt boundaries (`precmd` / `PROMPT_COMMAND`), so run `export BYTA_PROFILE=...` or `cd` on its own line before running `gcloud`, or pass the profile explicitly with `byta run` in compound one-liners (e.g. `cd repo && byta run work -- gcloud ...` or `export BYTA_PROFILE=work && byta run -- gcloud ...`).
- The hook does not create profile directories itself; a profile appears in `byta ls` once initialized by `byta run`, `byta shell`, or `gcloud`.
- Hooks target Unix/WSL shells (`zsh`, `bash`, and `fish`) only; on native Windows (PowerShell, `cmd.exe`, or Git Bash/MSYS2 with a Windows `byta` binary), use `byta run` / `byta shell` instead.

## Quickstart

```sh
# Set an ambient profile for the current shell (or put `export BYTA_PROFILE=work` in .envrc)
export BYTA_PROFILE=work

# Authenticate gcloud CLI and ADC for "work" (run on a new prompt in zsh/bash)
gcloud auth login --update-adc

# Start a sub-shell scoped to another profile and authenticate it; `exit` to return
byta shell personal
gcloud auth login --update-adc
exit

# List profiles (* marks $BYTA_PROFILE)
byta ls

# Run a one-off command under "personal"
byta run personal -- gcloud storage ls gs://<bucket>

# Delete a profile (prompts for confirmation; pass -f to skip)
# If deleting the active profile, run `unset BYTA_PROFILE` afterwards.
byta rm personal
```

## Commands

| Command | Description |
| --- | --- |
| `byta ls` | List available profiles (`*` marks `$BYTA_PROFILE`). |
| `byta rm [-f] <profile>` | Delete a profile directory (prompts unless `-f`/`--force` is set). |
| `byta run [<profile>] -- <cmd...>` | Run `<cmd...>` under `<profile>` (defaults to `$BYTA_PROFILE`). |
| `byta shell [<profile>]` | Start an interactive `$SHELL` (fallback: `/bin/sh` on Unix, `%COMSPEC%`/`cmd.exe` on Windows) under `<profile>` (defaults to `$BYTA_PROFILE`) with `BYTA_SHELL=<profile>` set. |
| `byta hook <zsh\|bash\|fish>` | Print shell hook code to sync `$BYTA_PROFILE`. |
| `byta version` | Print the `byta` version (also `-v`, `--version`). |
| `byta help` | Show usage (also `-h`, `--help`). |

`byta shell` launches an interactive shell that sources your normal rc file and hook, so avoid unconditionally setting `BYTA_PROFILE` in your rc file (and note that `direnv` or manual `BYTA_PROFILE` changes inside the sub-shell will update `CLOUDSDK_CONFIG`).

## Profile storage

Profiles are stored under:

```text
$XDG_STATE_HOME/byta/profiles/<profile>/
```

`XDG_STATE_HOME` must be an absolute path. When unset, `byta` defaults to `~/.local/state/byta/profiles/<profile>/` on Unix (or `%LOCALAPPDATA%\byta\profiles\<profile>\` on Windows). Profile names must match `[a-z0-9][a-z0-9_-]*`, and directories created by `byta run` or `byta shell` use `0700` permissions on Unix.

## Disclaimer

This is not an officially supported Google product.
