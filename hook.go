package main

import "fmt"

const posixSyncFn = `__byta_sync() {
  local _byta_rc=$?
  local _byta_profile="${BYTA_PROFILE-}"

  if [[ "$_byta_profile" == "${__BYTA_LAST_PROFILE-}" ]]; then
    return $_byta_rc
  fi

  if [[ -z "$_byta_profile" ]]; then
    unset CLOUDSDK_CONFIG GOOGLE_APPLICATION_CREDENTIALS
    __BYTA_LAST_PROFILE=""
    return $_byta_rc
  fi

  case "$_byta_profile" in
    [abcdefghijklmnopqrstuvwxyz0123456789]*)
      case "$_byta_profile" in
        *[!abcdefghijklmnopqrstuvwxyz0123456789_-]*)
          printf "byta: invalid profile name '%s'\n" "$_byta_profile" >&2
          unset CLOUDSDK_CONFIG GOOGLE_APPLICATION_CREDENTIALS
          __BYTA_LAST_PROFILE="$_byta_profile"
          return $_byta_rc
          ;;
      esac
      ;;
    *)
      printf "byta: invalid profile name '%s'\n" "$_byta_profile" >&2
      unset CLOUDSDK_CONFIG GOOGLE_APPLICATION_CREDENTIALS
      __BYTA_LAST_PROFILE="$_byta_profile"
      return $_byta_rc
      ;;
  esac

  local _byta_state="${XDG_STATE_HOME:-$HOME/.local/state}"
  export CLOUDSDK_CONFIG="$_byta_state/byta/profiles/$_byta_profile"
  export GOOGLE_APPLICATION_CREDENTIALS="$CLOUDSDK_CONFIG/application_default_credentials.json"
  __BYTA_LAST_PROFILE="$_byta_profile"
  return $_byta_rc
}
`

const zshHook = posixSyncFn + `
autoload -Uz add-zsh-hook
add-zsh-hook precmd __byta_sync
__byta_sync
`

const bashHook = posixSyncFn + `
__byta_register_hook() {
  if [[ "$(declare -p PROMPT_COMMAND 2>/dev/null)" == "declare -a"* ]]; then
    local _byta_cmd
    for _byta_cmd in "${PROMPT_COMMAND[@]}"; do
      if [[ "$_byta_cmd" == "__byta_sync" ]]; then
        return 0
      fi
    done
    PROMPT_COMMAND+=(__byta_sync)
  else
    case ";${PROMPT_COMMAND-};" in
      *";__byta_sync;"*) ;;
      *)
        if [[ -z "${PROMPT_COMMAND-}" ]]; then
          PROMPT_COMMAND="__byta_sync"
        else
          PROMPT_COMMAND="${PROMPT_COMMAND%;};__byta_sync"
        fi
        ;;
    esac
  fi
}
__byta_register_hook
unset -f __byta_register_hook
__byta_sync
`

const fishHook = `function __byta_sync --on-variable BYTA_PROFILE --description "Sync gcloud config/ADC env with \$BYTA_PROFILE"
    if not set -q BYTA_PROFILE[1]; or test -z "$BYTA_PROFILE"
        if set -q __BYTA_LAST_PROFILE[1]; and test -n "$__BYTA_LAST_PROFILE"
            set -e CLOUDSDK_CONFIG
            set -e GOOGLE_APPLICATION_CREDENTIALS
            set -e __BYTA_LAST_PROFILE
        end
        return
    end

    if not string match -qr '^[a-z0-9][a-z0-9_-]*$' -- "$BYTA_PROFILE"
        echo "byta: invalid profile name '$BYTA_PROFILE'" >&2
        set -e CLOUDSDK_CONFIG
        set -e GOOGLE_APPLICATION_CREDENTIALS
        set -g __BYTA_LAST_PROFILE "$BYTA_PROFILE"
        return
    end

    set -l _byta_state "$XDG_STATE_HOME"
    test -n "$_byta_state"; or set _byta_state "$HOME/.local/state"
    set -gx CLOUDSDK_CONFIG "$_byta_state/byta/profiles/$BYTA_PROFILE"
    set -gx GOOGLE_APPLICATION_CREDENTIALS "$CLOUDSDK_CONFIG/application_default_credentials.json"
    set -g __BYTA_LAST_PROFILE "$BYTA_PROFILE"
end

__byta_sync
`

func renderHook(shell string) (string, error) {
	switch shell {
	case "zsh":
		return zshHook, nil
	case "bash":
		return bashHook, nil
	case "fish":
		return fishHook, nil
	default:
		return "", fmt.Errorf("unsupported shell %q (supported: zsh, bash, fish)", shell)
	}
}
