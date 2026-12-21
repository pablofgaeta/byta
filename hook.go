package main

import "fmt"

const posixSyncFn = `__byta_sync() {
  local _byta_rc=$?
  if [ -n "${ZSH_VERSION-}" ]; then
    emulate -L zsh
  fi

  local _byta_profile="${BYTA_PROFILE-}"
  local _byta_xdg="${XDG_STATE_HOME-}"
  local _byta_home="${HOME-}"

  if [ -z "$_byta_profile" ] && [ -z "${__BYTA_LAST_PROFILE-}" ]; then
    return $_byta_rc
  fi

  if [ "$_byta_profile" = "${__BYTA_LAST_PROFILE-}" ] && [ "$_byta_xdg" = "${__BYTA_LAST_XDG-}" ] && [ "$_byta_home" = "${__BYTA_LAST_HOME-}" ]; then
    return $_byta_rc
  fi

  if [ -z "$_byta_profile" ]; then
    unset CLOUDSDK_CONFIG GOOGLE_APPLICATION_CREDENTIALS
    __BYTA_LAST_PROFILE=""
    __BYTA_LAST_XDG=""
    __BYTA_LAST_HOME=""
    return $_byta_rc
  fi

  local _byta_restore_ncm=0
  if [ -n "${BASH_VERSION-}" ] && shopt -q nocasematch; then
    shopt -u nocasematch
    _byta_restore_ncm=1
  fi

  local _byta_valid=0
  case "$_byta_profile" in
    [abcdefghijklmnopqrstuvwxyz0123456789]*)
      case "$_byta_profile" in
        *[!abcdefghijklmnopqrstuvwxyz0123456789_-]*) ;;
        *) _byta_valid=1 ;;
      esac
      ;;
  esac

  if [ "$_byta_restore_ncm" -eq 1 ]; then
    shopt -s nocasematch
  fi

  if [ "$_byta_valid" -ne 1 ]; then
    printf "byta: invalid profile name '%s'\n" "$_byta_profile" >&2
    unset CLOUDSDK_CONFIG GOOGLE_APPLICATION_CREDENTIALS
    __BYTA_LAST_PROFILE="$_byta_profile"
    __BYTA_LAST_XDG="$_byta_xdg"
    __BYTA_LAST_HOME="$_byta_home"
    return $_byta_rc
  fi

  local _byta_state=""
  local _byta_suffix=""
  if [ -n "$_byta_xdg" ]; then
    case "$_byta_xdg" in
      /*) _byta_state="$_byta_xdg" ;;
      *)
        printf "byta: XDG_STATE_HOME must be an absolute path: '%s'\n" "$_byta_xdg" >&2
        unset CLOUDSDK_CONFIG GOOGLE_APPLICATION_CREDENTIALS
        __BYTA_LAST_PROFILE="$_byta_profile"
        __BYTA_LAST_XDG="$_byta_xdg"
        __BYTA_LAST_HOME="$_byta_home"
        return $_byta_rc
        ;;
    esac
  else
    case "$_byta_home" in
      /*)
        _byta_state="$_byta_home"
        _byta_suffix="/.local/state"
        ;;
      *)
        printf "byta: home directory must be an absolute path: '%s'\n" "$_byta_home" >&2
        unset CLOUDSDK_CONFIG GOOGLE_APPLICATION_CREDENTIALS
        __BYTA_LAST_PROFILE="$_byta_profile"
        __BYTA_LAST_XDG="$_byta_xdg"
        __BYTA_LAST_HOME="$_byta_home"
        return $_byta_rc
        ;;
    esac
  fi

  while [ "$_byta_state" != "/" ] && [ "${_byta_state%/}" != "$_byta_state" ]; do
    _byta_state="${_byta_state%/}"
  done
  if [ "$_byta_state" = "/" ]; then
    _byta_state=""
  fi
  _byta_state="${_byta_state}${_byta_suffix}"

  export CLOUDSDK_CONFIG="$_byta_state/byta/profiles/$_byta_profile"
  export GOOGLE_APPLICATION_CREDENTIALS="$CLOUDSDK_CONFIG/application_default_credentials.json"
  __BYTA_LAST_PROFILE="$_byta_profile"
  __BYTA_LAST_XDG="$_byta_xdg"
  __BYTA_LAST_HOME="$_byta_home"
  return $_byta_rc
}
`

const zshHook = posixSyncFn + `
typeset -g __BYTA_LAST_PROFILE __BYTA_LAST_XDG __BYTA_LAST_HOME
autoload -Uz add-zsh-hook
add-zsh-hook precmd __byta_sync
__byta_sync
`

const bashHook = posixSyncFn + `
__byta_register_hook() {
  if [[ "$(declare -p PROMPT_COMMAND 2>/dev/null)" == "declare -a"* ]]; then
    local _byta_cmd
    for _byta_cmd in "${PROMPT_COMMAND[@]+"${PROMPT_COMMAND[@]}"}"; do
      if [[ "$_byta_cmd" == "__byta_sync" ]]; then
        return 0
      fi
    done
    PROMPT_COMMAND+=(__byta_sync)
  else
    case $'\n'"${PROMPT_COMMAND-}"$'\n' in
      *[[:space:]\;]__byta_sync[[:space:]\;]*) ;;
      *)
        if [[ -z "${PROMPT_COMMAND-}" ]]; then
          PROMPT_COMMAND="__byta_sync"
        else
          PROMPT_COMMAND="${PROMPT_COMMAND}"$'\n'"__byta_sync"
        fi
        ;;
    esac
  fi
}
__byta_register_hook
unset -f __byta_register_hook
__byta_sync
`

const fishHook = `function __byta_sync --on-variable BYTA_PROFILE --on-variable XDG_STATE_HOME --on-variable HOME --description "Sync gcloud config/ADC env with \$BYTA_PROFILE"
    set -l _byta_rc $status
    set -l _byta_xdg "$XDG_STATE_HOME"
    set -l _byta_home "$HOME"

    if not set -q BYTA_PROFILE[1]; or test -z "$BYTA_PROFILE"
        if set -q __BYTA_LAST_PROFILE[1]; and test -n "$__BYTA_LAST_PROFILE"
            set -e CLOUDSDK_CONFIG
            set -e GOOGLE_APPLICATION_CREDENTIALS
            set -e __BYTA_LAST_PROFILE
            set -e __BYTA_LAST_XDG
            set -e __BYTA_LAST_HOME
        end
        return $_byta_rc
    end

    if set -q __BYTA_LAST_PROFILE[1]; and test "$BYTA_PROFILE" = "$__BYTA_LAST_PROFILE"; and set -q __BYTA_LAST_XDG[1]; and test "$_byta_xdg" = "$__BYTA_LAST_XDG"; and set -q __BYTA_LAST_HOME[1]; and test "$_byta_home" = "$__BYTA_LAST_HOME"
        return $_byta_rc
    end

    if not string match -qr '\A[a-z0-9][a-z0-9_-]*\z' -- "$BYTA_PROFILE"
        echo "byta: invalid profile name '$BYTA_PROFILE'" >&2
        set -e CLOUDSDK_CONFIG
        set -e GOOGLE_APPLICATION_CREDENTIALS
        set -g __BYTA_LAST_PROFILE "$BYTA_PROFILE"
        set -g __BYTA_LAST_XDG "$_byta_xdg"
        set -g __BYTA_LAST_HOME "$_byta_home"
        return $_byta_rc
    end

    set -l _byta_state ""
    if test -n "$_byta_xdg"
        if not string match -q '/*' -- "$_byta_xdg"
            echo "byta: XDG_STATE_HOME must be an absolute path: '$_byta_xdg'" >&2
            set -e CLOUDSDK_CONFIG
            set -e GOOGLE_APPLICATION_CREDENTIALS
            set -g __BYTA_LAST_PROFILE "$BYTA_PROFILE"
            set -g __BYTA_LAST_XDG "$_byta_xdg"
            set -g __BYTA_LAST_HOME "$_byta_home"
            return $_byta_rc
        end
        set _byta_state (string trim -r -c / -- "$_byta_xdg")
    else
        if not string match -q '/*' -- "$_byta_home"
            echo "byta: home directory must be an absolute path: '$_byta_home'" >&2
            set -e CLOUDSDK_CONFIG
            set -e GOOGLE_APPLICATION_CREDENTIALS
            set -g __BYTA_LAST_PROFILE "$BYTA_PROFILE"
            set -g __BYTA_LAST_XDG "$_byta_xdg"
            set -g __BYTA_LAST_HOME "$_byta_home"
            return $_byta_rc
        end
        set _byta_state (string trim -r -c / -- "$_byta_home")"/.local/state"
    end

    set -gx CLOUDSDK_CONFIG "$_byta_state/byta/profiles/$BYTA_PROFILE"
    set -gx GOOGLE_APPLICATION_CREDENTIALS "$CLOUDSDK_CONFIG/application_default_credentials.json"
    set -g __BYTA_LAST_PROFILE "$BYTA_PROFILE"
    set -g __BYTA_LAST_XDG "$_byta_xdg"
    set -g __BYTA_LAST_HOME "$_byta_home"
    return $_byta_rc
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
