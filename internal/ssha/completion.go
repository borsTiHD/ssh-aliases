package ssha

func completionScript(shell string) string {
	switch shell {
	case "bash":
		return bashCompletion
	case "zsh":
		return zshCompletion
	default:
		return ""
	}
}

const bashCompletion = `_ssha_add_hosts() {
  local current="$1" insert="${2-}" file name config dir had_nullglob=0 had_dotglob=0
  local -a candidates=()
  if config=$(command ssha hosts --plain 2>/dev/null); then
    while IFS= read -r name; do
      [[ "$name" != -* && "$name" != . && "$name" != .. && "$name" =~ ^[A-Za-z0-9._-]+$ ]] || continue
      candidates+=("$name")
    done <<< "$config"
  fi
  case "${XDG_CONFIG_HOME-}" in
    /*) dir=$XDG_CONFIG_HOME/ssha/remote/hosts ;;
    *) dir=$HOME/.config/ssha/remote/hosts ;;
  esac
  shopt -q nullglob && had_nullglob=1
  shopt -q dotglob && had_dotglob=1
  shopt -s nullglob dotglob
  for file in "$dir"/*; do
    [[ -f "$file" ]] || continue
    name=${file##*/}
    [[ "$name" == -* || "$name" == . || "$name" == .. ]] && continue
    [[ "$name" =~ ^[A-Za-z0-9._-]+$ ]] || continue
    candidates+=("$name")
  done
  shopt -u nullglob dotglob
  (( had_nullglob )) && shopt -s nullglob
  (( had_dotglob )) && shopt -s dotglob
  if (( ${#candidates[@]} )); then
    while IFS= read -r name; do
      [[ "$name" == "$current"* ]] && COMPREPLY+=("$insert$name")
    done < <(printf '%s\n' "${candidates[@]}" | LC_ALL=C sort -u)
  fi
  return 0
}

_ssha_complete() {
  # Split COMP_LINE only at whitespace so user@host stays one word, whatever
  # COMP_WORDBREAKS contains.
  local line="${COMP_LINE:0:COMP_POINT}" current user="" insert=""
  local -a words
  read -ra words <<< "$line"
  [[ -z "$line" || "$line" == *[[:space:]] ]] && words+=("")
  local cword=$(( ${#words[@]} - 1 ))
  COMPREPLY=()
  (( cword >= 1 )) || return 0
  current="${words[cword]}"
  if [[ "$current" == *@* ]]; then
    user="${current%%@*}"
    current="${current#*@}"
    [[ "$user" =~ ^[A-Za-z0-9._+][A-Za-z0-9._+-]*$ && "$current" != *@* ]] || return 0
    # Readline replaces the text after the last word break character, but
    # Bash keeps a breaking @ in that text (rl_special_prefixes).
    if [[ "$COMP_WORDBREAKS" == *@* ]]; then insert="@"; else insert="$user@"; fi
  fi
  if (( cword == 1 )); then
    [[ -n "$user" ]] || COMPREPLY=( $(compgen -W "list hosts doctor init completion --check-updates --update --help --version --" -- "$current") )
    _ssha_add_hosts "$current" "$insert"
    return 0
  fi
  case "${words[1]}" in
    hosts)
      if (( cword == 2 )) && [[ -z "$user" ]]; then
        COMPREPLY+=( $(compgen -W "--plain --json" -- "$current") )
      fi
      ;;
    --)
      _ssha_add_hosts "$current" "$insert"
      ;;
    list)
      if [[ -z "$user" && "$current" == -* ]]; then
        COMPREPLY+=( $(compgen -W "--json" -- "$current") )
      fi
      if (( cword == 2 )) || { (( cword == 3 )) && [[ "${words[2]}" == --json ]]; }; then
        _ssha_add_hosts "$current" "$insert"
      fi
      ;;
    doctor)
      if [[ -z "$user" && "$current" == -* ]]; then
        COMPREPLY+=( $(compgen -W "--connect" -- "$current") )
      fi
      if (( cword == 2 )) || { (( cword == 3 )) && [[ "${words[2]}" == --connect ]]; }; then
        _ssha_add_hosts "$current" "$insert"
      fi
      ;;
    init|completion)
      [[ -n "$user" ]] || COMPREPLY+=( $(compgen -W "bash zsh" -- "$current") )
      ;;
  esac
}

complete -F _ssha_complete ssha
`

const zshCompletion = `#compdef ssha

_ssha_add_hosts() {
  local file name config dir
  local -a candidates=()
  if config=$(command ssha hosts --plain 2>/dev/null); then
    for name in "${(@f)config}"; do
      [[ -n "$name" && "$name" != -* && "$name" != . && "$name" != .. && "$name" != *[^A-Za-z0-9._-]* ]] || continue
      candidates+=("$name")
    done
  fi
  case "${XDG_CONFIG_HOME-}" in
    /*) dir=$XDG_CONFIG_HOME/ssha/remote/hosts ;;
    *) dir=$HOME/.config/ssha/remote/hosts ;;
  esac
  for file in "$dir"/*(DN); do
    [[ -f "$file" ]] || continue
    name=${file:t}
    [[ "$name" == -* || "$name" == . || "$name" == .. ]] && continue
    [[ "$name" == *[^A-Za-z0-9._-]* ]] && continue
    candidates+=("$name")
  done
  for name in "${(@ou)candidates}"; do
    compadd -Q -- "$name"
  done
  return 0
}

# Complete a [user@]host target; a valid user part moves into IPREFIX so that
# only the host is matched.
_ssha_target() {
  if [[ "$PREFIX" == *@* ]]; then
    local user="${PREFIX%%@*}"
    [[ -n "$user" && "$user" != -* && "$user" != *[^A-Za-z0-9._+-]* ]] || return 0
    [[ "${PREFIX#*@}" != *@* ]] || return 0
    compset -P '*@' || return 0
  fi
  _ssha_add_hosts
}

_ssha() {
  local -a commands
  if (( CURRENT == 2 )); then
    if [[ "$PREFIX" != *@* ]]; then
      commands=(list hosts doctor init completion --check-updates --update --help --version --)
      compadd -Q -- $commands
    fi
    _ssha_target
    return
  fi
  case "$words[2]" in
    hosts)
      if (( CURRENT == 3 )) && [[ "$PREFIX" != *@* ]]; then
        compadd -Q -- --plain --json
      fi
      ;;
    --)
      _ssha_target
      ;;
    list)
      if [[ "$PREFIX" == -* ]]; then
        compadd -Q -- --json
      fi
      if (( CURRENT == 3 )) || { (( CURRENT == 4 )) && [[ "$words[3]" == --json ]]; }; then
        _ssha_target
      fi
      ;;
    doctor)
      if [[ "$PREFIX" == -* ]]; then
        compadd -Q -- --connect
      fi
      if (( CURRENT == 3 )) || { (( CURRENT == 4 )) && [[ "$words[3]" == --connect ]]; }; then
        _ssha_target
      fi
      ;;
    init|completion)
      compadd -Q -- bash zsh
      ;;
  esac
}

# When autoloaded from fpath, this file is the body of _ssha and must complete now.
if [[ "${zsh_eval_context[-1]}" == loadautofunc ]]; then
  _ssha "$@"
else
  compdef _ssha ssha
fi
`
