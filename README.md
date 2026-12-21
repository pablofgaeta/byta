# byta

[![CI](https://github.com/pablofgaeta/byta/actions/workflows/ci.yml/badge.svg)](https://github.com/pablofgaeta/byta/actions/workflows/ci.yml)

Switch isolated Google Cloud profiles instantly without re-authentication.

- **Isolated CLI + ADC state:** Each profile keeps its own `gcloud` login, active project, and Application Default Credentials separate.
- **Run profiles side by side:** Work across multiple accounts or projects in parallel terminals without clobbering global state.
- **Zero-overhead shell integration:** Pure-shell hooks for `zsh`, `bash`, and `fish` sync automatically when `$BYTA_PROFILE` changes—great with [`direnv`](https://direnv.net/).

## Quickstart

### 1. Install

Requires Go 1.23+.

```sh
go install github.com/pablofgaeta/byta@latest
```

Or build from source with `go install .` (or `mkdir -p ~/.local/bin && go build -o ~/.local/bin/byta .`).

### 2. Add the shell hook

Add the line for your shell to its config file:

| Shell | Add to config |
| --- | --- |
| **zsh** (`~/.zshrc`) | `eval "$(byta hook zsh)"` |
| **bash** (`~/.bashrc`) | `eval "$(byta hook bash)"` |
| **fish** (`~/.config/fish/config.fish`) | `byta hook fish \| source` |

> [!TIP]
> Using [`direnv`](https://direnv.net/)? Place `byta hook` **after** `direnv hook`, then add `export BYTA_PROFILE=work` to a project's `.envrc` for automatic per-directory switching.

### 3. Use it

Set an ambient profile for your shell (or via `.envrc`) and authenticate once:

```sh
export BYTA_PROFILE=work
gcloud auth login --update-adc
```

Drop into a temporary sub-shell for another profile (`exit` returns to your previous profile):

```sh
byta shell personal
gcloud auth login --update-adc
exit
```

Run a single command under another profile:

```sh
byta run personal -- gcloud storage ls gs://<bucket>
```

List or remove profiles:

```sh
byta ls          # * marks the active profile
byta rm personal # prompts for confirmation (-f to skip)
```

## Commands

| Command | Description |
| --- | --- |
| `byta ls` | List profiles (`*` marks `$BYTA_PROFILE`). |
| `byta rm [-f] <profile>` | Delete a profile directory (prompts unless `-f` / `--force`). |
| `byta run [<profile>] -- <cmd...>` | Run `<cmd...>` under `<profile>` (defaults to `$BYTA_PROFILE`). |
| `byta shell [<profile>]` | Start an interactive shell under `<profile>` (defaults to `$BYTA_PROFILE`). |
| `byta hook <zsh\|bash\|fish>` | Print shell hook code to sync `$BYTA_PROFILE`. |
| `byta version` | Print version (also `-v`, `--version`). |
| `byta help` | Show usage (also `-h`, `--help`). |

## How it works

`byta` isolates each profile by setting `CLOUDSDK_CONFIG` to a dedicated directory and pointing `GOOGLE_APPLICATION_CREDENTIALS` at `$CLOUDSDK_CONFIG/application_default_credentials.json`. The shell hook is pure shell with zero subprocesses per prompt, and clears both variables when `$BYTA_PROFILE` is unset.

<details>
<summary>Storage, shell behavior, and platform details</summary>

- **Profile storage:** `$XDG_STATE_HOME/byta/profiles/<profile>/` (`XDG_STATE_HOME` must be an absolute path). Defaults to `~/.local/state/byta/profiles/<profile>/` on Unix and `%LOCALAPPDATA%\byta\profiles\<profile>\` on Windows. Profile names must match `[a-z0-9][a-z0-9_-]*`, and directories created by `byta run` or `byta shell` use `0700` permissions on Unix. The shell hook does not create directories itself—a profile appears in `byta ls` once initialized by `byta` or `gcloud`.
- **Prompt timing (`zsh` / `bash`):** Hooks run at prompt boundaries (`precmd` / `PROMPT_COMMAND`). Run `export BYTA_PROFILE=...` or `cd` on its own line before `gcloud`, or pass the profile explicitly with `byta run` in compound one-liners (e.g. `cd repo && byta run work -- gcloud ...` or `export BYTA_PROFILE=work && byta run -- gcloud ...`).
- **`byta shell` environment:** Exports `BYTA_SHELL=<profile>` and launches `$SHELL` (falling back to `/bin/sh` on Unix or `%COMSPEC%` / `cmd.exe` on Windows). Because the sub-shell sources your normal rc file and hook, avoid unconditionally exporting `BYTA_PROFILE` in your rc file; `direnv` or manual `BYTA_PROFILE` changes inside the sub-shell will update `CLOUDSDK_CONFIG` and `GOOGLE_APPLICATION_CREDENTIALS`.
- **Removing the active profile:** `byta rm` cannot unset variables in the parent shell—run `unset BYTA_PROFILE` afterwards if you delete the currently active profile.
- **Windows:** Hooks target Unix/WSL shells (`zsh`, `bash`, and `fish`) only. On native Windows (PowerShell, `cmd.exe`, or Git Bash/MSYS2 with a Windows `byta` binary), use `byta run` and `byta shell`.

</details>

## Disclaimer

This is not an officially supported Google product.
