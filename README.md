# byta

A small, zero-dependency CLI for switching isolated Google Cloud (`gcloud` + ADC) profiles across `zsh`, `bash`, and `fish` without re-authenticating.

## Why byta?

`gcloud config configurations` only allows one active configuration at a time and does not cleanly isolate Application Default Credentials (ADC) alongside CLI state.

`byta` gives each profile its own `CLOUDSDK_CONFIG` directory and points `GOOGLE_APPLICATION_CREDENTIALS` at `<profile>/application_default_credentials.json`, so you can switch profiles instantaneously or run different profiles in parallel.

## Installation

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

The generated hook is pure shell with zero subprocesses per prompt: whenever `$BYTA_PROFILE` changes, it updates `CLOUDSDK_CONFIG` and `GOOGLE_APPLICATION_CREDENTIALS` (and unsets them when `$BYTA_PROFILE` is cleared).

## Quickstart

```sh
# Set an ambient profile for the current shell (or put `export BYTA_PROFILE=work` in .envrc)
export BYTA_PROFILE=work

# Authenticate gcloud CLI and ADC for "work"
gcloud auth login --update-adc

# Run a one-off command under another profile
byta run personal -- gcloud storage ls gs://<bucket>

# List profiles (* marks $BYTA_PROFILE)
byta ls

# Start a sub-shell scoped to a profile; `exit` to return
byta shell personal
gcloud auth login --update-adc
exit

# Delete a profile (prompts for confirmation; pass -f to skip)
byta rm personal
```

## Commands

| Command | Description |
| --- | --- |
| `byta ls` | List available profiles (`*` marks `$BYTA_PROFILE`). |
| `byta rm [-f] <profile>` | Delete a profile directory (prompts unless `-f`/`--force` is set). |
| `byta run [<profile>] -- <cmd...>` | Run `<cmd...>` under `<profile>` (defaults to `$BYTA_PROFILE`). |
| `byta shell [<profile>]` | Start an interactive `$SHELL` under `<profile>` (defaults to `$BYTA_PROFILE`). |
| `byta hook <zsh\|bash\|fish>` | Print shell hook code to sync `$BYTA_PROFILE`. |
| `byta version` | Print the `byta` version. |

## Profile storage

Profiles are stored under:

```text
$XDG_STATE_HOME/byta/profiles/<profile>/
```

When `XDG_STATE_HOME` is unset, `byta` defaults to `~/.local/state/byta/profiles/<profile>/` on Unix (or `%LOCALAPPDATA%\byta\profiles\<profile>\` on Windows). Profile names must match `[a-z0-9][a-z0-9_-]*`, and profile directories are created with `0700` permissions on Unix.
