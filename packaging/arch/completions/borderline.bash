# bash completion for borderline

# What borderline itself lists, one name in each line.
_borderline_list() {
  case $1 in
    sessions) command borderline sessions 2>/dev/null | sed -n 's/^\([0-9]\{8\}-[0-9]\{6\}-[a-z2-7]\{4\}\)  .*/\1/p' ;;
    *) command borderline "$1" 2>/dev/null | sed -n 's/^\([a-z0-9-]\{1,\}\)  (.*/\1/p' ;;
  esac
}

_borderline() {
  local cur=${COMP_WORDS[COMP_CWORD]} at=$COMP_CWORD words='' folders='' i
  COMPREPLY=()

  # What follows -- is another program's.
  if [[ ${COMP_WORDS[1]} == mcp && ${COMP_WORDS[2]} == add ]]; then
    for ((i = 3; i < at; i++)); do
      if [[ ${COMP_WORDS[i]} == -- ]]; then
        compopt -o filenames
        if ((i == at - 1)); then
          mapfile -t COMPREPLY < <(compgen -c -- "$cur" | sort -u)
        else
          mapfile -t COMPREPLY < <(compgen -f -- "$cur")
        fi
        return
      fi
    done
  fi

  if ((at == 1)); then
    words='claude codex antigravity orchestrator service resume sessions login logout status skills mcp clean setup version help'
    folders=1
  else
    case ${COMP_WORDS[1]}:$at in
      claude:2 | codex:2 | antigravity:2 | agy:2 | resume:3) folders=1 ;;
      resume:2) words=$(_borderline_list sessions) ;;
      orchestrator:2)
        words='claude codex antigravity'
        folders=1
        ;;
      orchestrator:3) folders=1 ;;
      service:2) words='status stop' ;;
      login:2 | logout:2) words='claude codex' ;;
      setup:2) words='--undo' ;;
      skills:2) words='list starter add remove' ;;
      skills:3)
        case ${COMP_WORDS[2]} in
          add) folders=1 ;;
          remove) words=$(_borderline_list skills) ;;
        esac
        ;;
      mcp:2) words='list add on off remove login update' ;;
      mcp:*)
        case ${COMP_WORDS[2]} in
          add)
            case ${COMP_WORDS[at - 1]} in
              --pass | --bearer)
                mapfile -t COMPREPLY < <(compgen -e -- "$cur")
                return
                ;;
              --env) return ;;
            esac
            words='--everywhere --pass --bearer --env --'
            ;;
          on | off) words="$(_borderline_list mcp) --everywhere" ;;
          remove | login) ((at == 3)) && words=$(_borderline_list mcp) ;;
        esac
        ;;
    esac
  fi

  # The names above hold only letters, digits and hyphens, so nothing in them
  # can be taken for a command by compgen.
  [[ -n $words ]] && mapfile -t COMPREPLY < <(compgen -W "$words" -- "$cur")
  if [[ -n $folders ]]; then
    compopt -o filenames
    mapfile -t -O "${#COMPREPLY[@]}" COMPREPLY < <(compgen -d -- "$cur")
  fi
}

complete -F _borderline borderline
