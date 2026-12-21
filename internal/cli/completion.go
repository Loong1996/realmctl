package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"realmctl/internal/paths"
)

const (
	completionMarkStart = "# >>> realmctl completion >>>"
	completionMarkEnd   = "# <<< realmctl completion <<<"
)

const bashCompletion = `_realmctl_words() {
  COMPREPLY=( $(compgen -W "$1" -- "$2") )
}

_realmctl_ids() {
  local bin kind cur ids
  bin=$1
  kind=$2
  cur=$3
  ids=$( "$bin" --json "$kind" list 2>/dev/null | sed -n 's/.*"id"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' ) || ids=
  COMPREPLY=( $(compgen -W "$ids" -- "$cur") )
}

_realmctl() {
  local cur prev i
  local -a args
  cur="${COMP_WORDS[COMP_CWORD]}"
  if [ "$COMP_CWORD" -gt 0 ]; then
    prev="${COMP_WORDS[COMP_CWORD-1]}"
  else
    prev=
  fi
  i=1
  while [ "$i" -lt "$COMP_CWORD" ]; do
    case "${COMP_WORDS[i]}" in
      --data)
        i=$((i + 2))
        continue
        ;;
      --json|--help|-h)
        i=$((i + 1))
        continue
        ;;
      --data=*)
        i=$((i + 1))
        continue
        ;;
      *)
        args[${#args[@]}]=${COMP_WORDS[i]}
        i=$((i + 1))
        ;;
    esac
  done

  case "$prev" in
    --data)
      COMPREPLY=( $(compgen -d -- "$cur") )
      return
      ;;
    --backend) _realmctl_words "auto nft iptables" "$cur"; return ;;
    --interfaces) _realmctl_words "all physical" "$cur"; return ;;
    --side) _realmctl_words "host client upstream combined" "$cur"; return ;;
    --direction) _realmctl_words "both rx tx" "$cur"; return ;;
    --action) _realmctl_words "warn pause" "$cur"; return ;;
    --api-tls|--tls) _realmctl_words "auto acme" "$cur"; return ;;
    --cert|--key|--api-cert|--api-key|--identity-file)
      COMPREPLY=( $(compgen -f -- "$cur") )
      return
      ;;
    --listen|--remote|--name|--remark|--alias|--host|--user|--port|--via|--origin|--tls-name|--fingerprint)
      COMPREPLY=()
      return
      ;;
  esac

  if [ "${cur#-}" != "$cur" ] && [ "${args[0]-}" != traffic ] && [ "${args[0]-}" != ssh ] && [ "${args[0]-}" != doctor ] && [ "${args[0]-}" != panel ] && [ "${args[0]-}" != api ] && [ "${args[0]-}" != service ] && [ "${args[0]-}" != serve ]; then
    _realmctl_words "--json --data --help -h --version -v" "$cur"
    return
  fi

  local n=${#args[@]}
  local a1= a2=
  if [ "$n" -ge 1 ]; then a1=${args[0]}; fi
  if [ "$n" -ge 2 ]; then a2=${args[1]}; fi

  if [ "$n" -eq 0 ]; then
    _realmctl_words "serve panel api status sync reload token password rule allow dns realm peer ssh app mfa traffic doctor storage service update completion version help" "$cur"
    return
  fi

  case "$a1" in
    panel)
      if [ "$n" -eq 1 ]; then _realmctl_words "install configure start stop restart status enable disable uninstall account password --listen --https --tls-name --cert --key" "$cur"
      elif [ "$a2" = account ]; then _realmctl_words "status set disable --password-stdin" "$cur"
      else _realmctl_words "--listen --https --tls-name --cert --key --json" "$cur"; fi
      ;;
    api)
      if [ "$n" -eq 1 ]; then _realmctl_words "status enable disable ca cert cancel" "$cur"
      else _realmctl_words "--listen --origin --tls --accept-terms --cert --key --json" "$cur"; fi
      ;;
    serve)
      _realmctl_words "--listen --api-listen --api-origin --api-cert --api-key --api-tls --api-accept-terms" "$cur"
      ;;
    status|sync|storage)
      _realmctl_words "--json" "$cur"
      ;;
    doctor)
      _realmctl_words "--json --install" "$cur"
      ;;
    traffic)
      if [ "$n" -eq 1 ]; then _realmctl_words "on off settings report quota help" "$cur"
      elif [ "$a2" = settings ]; then _realmctl_words "--backend --interfaces --json" "$cur"
      elif [ "$a2" = quota ] && [ "$n" -eq 2 ]; then _realmctl_words "list set remove" "$cur"
      elif [ "$prev" = --scope ]; then _realmctl_words "server target port rule" "$cur"
      elif [ "$a2" = report ]; then _realmctl_words "--scope --ref --side --json" "$cur"
      else _realmctl_words "--scope --ref --side --direction --limit --day --warn --action --json" "$cur"; fi
      ;;
    mfa)
      _realmctl_words "status enable disable" "$cur"
      ;;
    app)
      if [ "$n" -eq 1 ]; then
        _realmctl_words "list grant update pause resume rotate revoke webhook unhook test retry audit pending approve deny disconnect help" "$cur"
      elif [ "$prev" = --ttl ]; then
        _realmctl_words "720h 2160h 8760h permanent" "$cur"
      elif [ "$a2" = grant ]; then
        _realmctl_words "--kind --tenant --subject --redirect --connector-url --server --scope --rules --write --ttl --permanent --grants --key-out" "$cur"
      elif [ "$a2" = update ]; then
        _realmctl_words "--grants --ttl --permanent" "$cur"
      else
        _realmctl_words "--url --events --grants --ttl --key-out" "$cur"
      fi
      ;;
    reload)
      _realmctl_words "auto ports single" "$cur"
      ;;
    ssh)
      if [ "$n" -eq 1 ]; then _realmctl_words "list allow remove fingerprint test jump direct check install adopt upgrade rollback status" "$cur"
      elif [ "$a2" = allow ]; then _realmctl_words "--name --alias --host --user --port --batch --system --password --password-stdin --fingerprint --via --identity-file --passphrase --replace --json" "$cur"
      elif [ "$a2" = fingerprint ]; then _realmctl_words "--via --json" "$cur"
      elif [ "$a2" = list ]; then _realmctl_words "--details --json" "$cur"
      elif [ "$prev" = --version ]; then _realmctl_words "current latest" "$cur"
      elif [ "$prev" = --parallel ]; then _realmctl_words "1 2 3" "$cur"
      elif [ "$prev" = --pair ]; then _realmctl_words "keep read manage" "$cur"
      elif [ "$a2" = adopt ]; then _realmctl_words "--pair --dry-run --confirm --parallel --json" "$cur"
      elif [ "$a2" = upgrade ]; then _realmctl_words "--dry-run --version --parallel --json" "$cur"
      elif [ "$a2" = rollback ]; then _realmctl_words "--dry-run --parallel --json" "$cur"
      elif [ "$a2" = status ]; then _realmctl_words "--refresh --json" "$cur"
      else _realmctl_words "--manage --group --meter --deps" "$cur"; fi
      ;;
    peer)
      if [ "$n" -eq 1 ]; then
        _realmctl_words "list name listen off invite cancel connect receive reverse revoke remove" "$cur"
      elif [ "$a2" = name ]; then
        _realmctl_words "--reset --json" "$cur"
      elif [ "$a2" = invite ]; then
        _realmctl_words "--manage --address" "$cur"
      elif [ "$a2" = receive ]; then
        _realmctl_words "--address" "$cur"
      elif [ "$a2" = reverse ]; then
        _realmctl_words "--name --manage" "$cur"
      elif [ "$a2" = connect ]; then
        _realmctl_words "--name --ssh" "$cur"
      fi
      ;;
    rule)
      if [ "$n" -eq 1 ]; then
        _realmctl_words "list ls add rm delete enable disable" "$cur"
      elif [ "$a2" = add ]; then
        _realmctl_words "--listen --remote --name --tcp --udp --remark --tcp=true --tcp=false --udp=true --udp=false" "$cur"
      elif [ "$a2" = rm ] || [ "$a2" = delete ] || [ "$a2" = enable ] || [ "$a2" = disable ]; then
        _realmctl_ids "${COMP_WORDS[0]}" rule "$cur"
      fi
      ;;
    allow)
      if [ "$n" -eq 1 ]; then
        _realmctl_words "list ls add rm delete enable disable" "$cur"
      elif [ "$a2" = add ] && [ "$n" -eq 2 ]; then
        _realmctl_words "ip cidr domain" "$cur"
      elif [ "$a2" = add ]; then
        _realmctl_words "--remark" "$cur"
      elif [ "$a2" = rm ] || [ "$a2" = delete ] || [ "$a2" = enable ] || [ "$a2" = disable ]; then
        _realmctl_ids "${COMP_WORDS[0]}" allow "$cur"
      fi
      ;;
    dns)
      if [ "$n" -eq 1 ]; then
        _realmctl_words "list ls set interval" "$cur"
      fi
      ;;
    realm)
      _realmctl_words "install" "$cur"
      ;;
    service)
      if [ "$a2" = ensure ]; then _realmctl_words "--restart" "$cur"
      else _realmctl_words "install ensure uninstall" "$cur"; fi
      ;;
    completion)
      _realmctl_words "bash install" "$cur"
      ;;
    update|token|password|help|version|--version|-v)
      ;;
  esac
}

complete -F _realmctl realmctl
complete -F _realmctl ./realmctl
`

func (a *app) completion(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("用法：realmctl completion bash\n      realmctl completion install")
	}
	switch args[0] {
	case "bash":
		fmt.Fprint(os.Stdout, bashCompletion)
		return nil
	case "install":
		return a.installCompletion()
	default:
		return fmt.Errorf("用法：realmctl completion bash\n      realmctl completion install")
	}
}

func (a *app) installCompletion() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("找不到家目录：%w", err)
	}
	exe, err := paths.ExePath()
	if err != nil {
		return err
	}
	path, err := installBashCompletion(home, exe)
	if err != nil {
		return err
	}
	fmt.Printf("命令补全已写入 %s\n", path)
	fmt.Println("当前终端执行 source ~/.bashrc，或重新登录后再按 Tab。")
	fmt.Println("realmctl 和 ./realmctl 后面都可以补全。")
	return nil
}

func installBashCompletion(home, exe string) (string, error) {
	dir := filepath.Join(home, ".local", "share", "bash-completion", "completions")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "realmctl")
	script := bashCompletion
	if exe != "" {
		script += "complete -F _realmctl " + shellSingle(exe) + "\n"
	}
	if err := os.WriteFile(path, []byte(script), 0o644); err != nil {
		return "", err
	}
	if err := ensureBashrc(filepath.Join(home, ".bashrc"), path); err != nil {
		return "", err
	}
	if os.Geteuid() == 0 {
		sys := "/usr/share/bash-completion/completions"
		if st, err := os.Stat(sys); err == nil && st.IsDir() {
			_ = os.WriteFile(filepath.Join(sys, "realmctl"), []byte(script), 0o644)
		}
	}
	return path, nil
}

func ensureBashrc(path, scriptPath string) error {
	snippet := completionMarkStart + "\n" +
		"if [ -f " + shellSingle(scriptPath) + " ]; then . " + shellSingle(scriptPath) + "; fi\n" +
		completionMarkEnd + "\n"
	raw, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	text := string(raw)
	start := strings.Index(text, completionMarkStart)
	end := strings.Index(text, completionMarkEnd)
	if start >= 0 && end > start {
		end += len(completionMarkEnd)
		if end < len(text) && text[end] == '\n' {
			end++
		}
		text = text[:start] + snippet + text[end:]
	} else {
		if text != "" && !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		text += snippet
	}
	return os.WriteFile(path, []byte(text), 0o644)
}

func shellSingle(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
