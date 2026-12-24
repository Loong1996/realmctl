#!/bin/sh
# Linux installer for Loong1996/realmctl. Services are opt-in only.
# Optional REALMCTL_CHECK_ONLY=1, REALMCTL_VERSION=vX.Y.Z, REALMCTL_HOME, REALMCTL_DATA,
# REALMCTL_MIRROR (auto by default, direct to skip mirrors), REALMCTL_SHA256 (with a pinned version), REALMCTL_INSTALL_DEPS=1,
# REALMCTL_INSTALL_REALM=auto|always|never, REALMCTL_COMPLETION=0.
# REALMCTL_INSTALL_SERVICE=1, REALMCTL_INSTALL_PANEL=1, REALMCTL_ENABLE_API=1.
# REALMCTL_API_TLS=auto|acme. ACME requires explicit REALMCTL_API_ACCEPT_TERMS=1.
# An already running service restarts only with REALMCTL_RESTART_SERVICE=1.
set -eu
umask 077
repo=Loong1996/realmctl
version=${REALMCTL_VERSION:-latest}
dest=${REALMCTL_HOME:-${HOME:?请设置 HOME 或 REALMCTL_HOME}/realmctl}
mirror=${REALMCTL_MIRROR:-auto}
digest=${REALMCTL_SHA256:-}
engine=${REALMCTL_INSTALL_REALM:-auto}
deps=${REALMCTL_INSTALL_DEPS:-0}
completion=${REALMCTL_COMPLETION:-1}
check_only=${REALMCTL_CHECK_ONLY:-0}
service=${REALMCTL_INSTALL_SERVICE:-0}
panel=${REALMCTL_INSTALL_PANEL:-0}
external=${REALMCTL_ENABLE_API:-0}
restart=${REALMCTL_RESTART_SERVICE:-0}
panel_listen=${REALMCTL_PANEL_LISTEN:-}
panel_https=${REALMCTL_PANEL_HTTPS:-}
panel_name=${REALMCTL_PANEL_TLS_NAME:-}
panel_cert=${REALMCTL_PANEL_CERT:-}
panel_key=${REALMCTL_PANEL_KEY:-}
api_listen=${REALMCTL_API_LISTEN:-127.0.0.1:9443}
api_origin=${REALMCTL_API_ORIGIN:-}
api_cert=${REALMCTL_API_CERT:-}
api_key=${REALMCTL_API_KEY:-}
api_tls=${REALMCTL_API_TLS:-}
api_terms=${REALMCTL_API_ACCEPT_TERMS:-0}

say() { printf '%s\n' "$*"; }
fail() { say "$*" >&2; exit 1; }
have() { command -v "$1" >/dev/null 2>&1; }

[ "$(uname -s)" = Linux ] || fail '此安装脚本仅用于 Linux。'
case "$(uname -m)" in
  x86_64|amd64) asset=realmctl-linux-amd64 ;;
  aarch64|arm64) asset=realmctl-linux-arm64 ;;
  armv7l) asset=realmctl-linux-armv7 ;;
  *) fail "未支持的 CPU 架构 $(uname -m)" ;;
esac
case "$engine" in auto|always|never) ;; *) fail 'REALMCTL_INSTALL_REALM 应为 auto、always 或 never。' ;; esac
case "$check_only" in 0|1) ;; *) fail 'REALMCTL_CHECK_ONLY 应为 0 或 1。' ;; esac
case "$deps:$completion" in 0:0|0:1|1:0|1:1) ;; *) fail '安装依赖和补全的开关应为 0 或 1。' ;; esac
for switch in "$service" "$panel" "$external" "$restart"; do
  case "$switch" in 0|1) ;; *) fail '服务、面板、API 与重启开关应为 0 或 1。' ;; esac
done
case "$panel_https" in ''|0|1) ;; *) fail 'REALMCTL_PANEL_HTTPS 应为 0 或 1。' ;; esac
check_pair() {
  if [ -n "$1$2" ]; then
    case "$1" in /*) ;; *) fail '请为证书指定绝对路径。' ;; esac
    case "$2" in /*) ;; *) fail '请为私钥指定绝对路径。' ;; esac
    if [ ! -f "$1" ] || [ ! -f "$2" ]; then fail '请检查证书和私钥文件。'; fi
  fi
}
if [ "$panel" = 1 ]; then
  service=1
  check_pair "$panel_cert" "$panel_key"
  if [ -n "$panel_name" ]; then
    if [ "$panel_https" = 0 ] || [ -n "$panel_cert" ]; then fail '自签名证书名称不能与关闭 HTTPS 或指定证书同时使用。'; fi
    panel_https=1
  fi
  if [ -n "$panel_cert" ]; then
    [ "$panel_https" != 0 ] || fail '使用面板证书时不能关闭 HTTPS。'
    panel_https=1
  fi
  case "$panel_listen" in
    ''|127.*:*|'[::1]:'*) ;;
    *) [ "$panel_https" = 1 ] || fail '远程常驻面板请设置 REALMCTL_PANEL_HTTPS=1 或提供证书与私钥。' ;;
  esac
fi
if [ "$external" = 1 ]; then
  service=1
  case "$api_origin" in https://?*) ;; *) fail '请设置 REALMCTL_API_ORIGIN=https://实际接口域名。' ;; esac
  check_pair "$api_cert" "$api_key"
  case "$api_tls:$api_terms" in
    :0|auto:0|acme:1) ;;
    acme:0) fail "请阅读 Let's Encrypt 订户协议，接受后设置 REALMCTL_API_ACCEPT_TERMS=1。" ;;
    *) fail 'REALMCTL_API_TLS 可设为 auto 或 acme。仅 acme 需要确认订户协议。' ;;
  esac
  if [ -n "$api_tls" ] && [ -n "$api_cert" ]; then fail '自动管理证书与自定义证书只能选一种。'; fi
  case "$api_listen" in
    127.*:*|'[::1]:'*) ;;
    *) if [ -z "$api_tls$api_cert" ]; then api_tls=auto; fi ;;
  esac
  if [ "$api_tls" = acme ]; then
    case "$api_listen" in *:80) fail '申请可信证书时，请为 HTTP-01 验证保留 TCP 80。' ;; esac
  fi
fi
if [ "$restart" = 1 ] && [ "$service" = 0 ]; then fail '重启选项只适用于显式启用服务的安装。'; fi
if [ "$service" = 1 ] && [ "$check_only" = 0 ]; then
  if [ "$(id -u)" != 0 ] || ! have systemctl || [ ! -d /run/systemd/system ]; then fail '启用服务需要 root 和运行中的 Linux systemd。'; fi
fi
case "$mirror" in
  direct|off|github|auto) ;;
  https://?*) mirror=${mirror%/}/ ;;
  *) fail '自定义镜像地址必须使用 HTTPS。' ;;
esac
for tool in sha256sum mktemp awk grep; do
  have "$tool" || fail "缺少 $tool，请先安装系统基础工具。"
done
if [ "$check_only" = 0 ] && [ "$deps" = 1 ] && [ "$(id -u)" != 0 ]; then
  fail '安装系统依赖需要 root。也可先完成安装，再执行 sudo ./realmctl doctor --install。'
fi
valid_version() {
  case "$1" in *[!v0-9.]*) return 1 ;; esac
  printf '%s\n' "$1" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$'
}
# Compare minimum versions so a new minor release keeps the existing
# upgrade checks and guidance. "latest" alone does not identify a build.
version_at_least() {
  [ "$1" != latest ] || return 1
  awk -v current="${1#v}" -v minimum="${2#v}" 'BEGIN {
    if (split(current, a, /[.]/) != 3 || split(minimum, b, /[.]/) != 3) exit 1
    for (i = 1; i <= 3; i++) {
      if (a[i]+0 > b[i]+0) exit 0
      if (a[i]+0 < b[i]+0) exit 1
    }
  }'
}
valid_digest() {
  case "$1" in *[!a-fA-F0-9]*) return 1 ;; esac
  [ "${#1}" -eq 64 ]
}

root="https://github.com/$repo/releases"
if [ "$version" = latest ]; then
  [ -z "$digest" ] || fail '指定 REALMCTL_SHA256 时必须指定 REALMCTL_VERSION。'
  base="$root/latest/download"
else
  case "$version" in v*) ;; *) version="v$version" ;; esac
  valid_version "$version" || fail '版本号应为 vX.Y.Z 或 latest。'
  base="$root/download/$version"
fi
if [ -n "$digest" ]; then valid_digest "$digest" || fail '指定的 SHA-256 无效。'; fi
case "$dest" in /*) ;; *) dest="$PWD/$dest" ;; esac
while [ "$dest" != / ] && [ "${dest%/}" != "$dest" ]; do dest=${dest%/}; done
[ ! -L "$dest" ] || fail '安装目录不能是符号链接，请直接指定真实路径。'
if [ "$check_only" = 0 ]; then mkdir -p "$dest"; fi
if [ -e "$dest" ]; then
  [ -d "$dest" ] || fail '安装路径不是目录。'
  dest=$(CDPATH='' cd "$dest" && pwd -P)
fi
[ "$dest" != / ] || fail '请指定独立安装目录。'
for file in realmctl realm; do
  if [ -L "$dest/$file" ] || { [ -e "$dest/$file" ] && [ ! -f "$dest/$file" ]; }; then
    fail "发现非普通文件 $dest/$file，未覆盖。"
  fi
done
if [ "$check_only" = 1 ]; then
  # Preview can fetch a manifest, but must not create or lock the install directory.
  stage=$(mktemp -d "${TMPDIR:-/tmp}/realmctl-check.XXXXXXXX")
else
  # Stage on the destination filesystem. Never truncate a running executable.
  if have flock; then
    exec 9<"$dest"
    flock -n 9 || fail '另一个安装进程正在使用此目录，或文件系统不支持锁。'
  fi
  if [ -f "$dest/.ssh-managed" ]; then
    # Coordinate with the independent SSH activation and rollback worker.
    have flock || fail 'SSH 托管目录需要 flock 才能与批量升级互斥。'
    updates="$dest/.upgrades"
    if [ -L "$updates" ] || [ -L "$updates/.lock" ]; then
      fail '升级目录或锁文件不能是符号链接。'
    fi
    mkdir -p "$updates"
    [ ! -e "$updates/.lock" ] || [ -f "$updates/.lock" ] || fail '升级锁文件异常。'
    exec 8>>"$updates/.lock"
    flock -n 8 || fail '目标机正在进行 SSH 升级或回滚，请等任务结束后再试。'
  fi
  stage=$(mktemp -d "$dest/.realmctl-install.XXXXXXXX")
fi
replacing=0
cleanup() {
  result=$?
  trap - EXIT
  trap '' HUP INT TERM
  # Same-filesystem rename removes its source on success. This also handles
  # a signal received just after either mv but before the next shell command.
  if [ "$replacing" = 1 ] && [ ! -e "$stage/realm" ] && [ -f "$stage/realmctl" ]; then
    if [ -f "$stage/old-realm" ]; then
      if ! mv -f "$stage/old-realm" "$dest/realm"; then
        say "自动恢复失败，原 Realm 保留在 $stage/old-realm，请检查后恢复。" >&2
        exit 1
      fi
    else
      rm -f "$dest/realm"
    fi
  fi
  rm -rf "$stage"
  exit "$result"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM

fetch() {
  have curl || have wget || fail '请先安装 curl 或 wget。'
  connect=12 idle=30 retry=1
  if [ "${4:-}" = auto ]; then
    connect=6 idle=12 retry=0
  fi
  if have curl; then
    curl -q --proto '=https' --proto-redir '=https' --connect-timeout "$connect" --max-time "$3" \
      --max-filesize 41943040 --speed-limit 1024 --speed-time "$idle" --retry "$retry" -fsSL -o "$2" "$1"
  else
    wget --https-only --timeout="$idle" --tries="$((retry+1))" -q -O "$2" "$1"
  fi
}

if [ -z "$digest" ]; then
  # A binary mirror must not also choose the trusted checksum. An offline
  # administrator can supply the expected digest from another trusted channel.
  say '正在从 GitHub 获取发行版校验文件…'
  fetch "$base/SHA256SUMS" "$stage/SHA256SUMS" 45 ||
    fail '无法获取官方校验文件。请改用离线包，或同时指定版本和独立核对过的 SHA-256。'
  digest=$(awk -v asset="$asset" '
    NF==2 && ($2==asset || $2=="*"asset) { count++; sum=$1 }
    END { if(count!=1) exit 1; print sum }' "$stage/SHA256SUMS") ||
    fail "官方校验文件缺少唯一的 $asset 条目。"
  valid_digest "$digest" || fail '官方校验文件格式错误。'
  # Pin the download to the release whose checksum was retrieved, even if a
  # new latest release appears between requests. Also accept older manifests.
  tagged=$(awk 'NR==1 && $1=="#" && $2=="realmctl" {
    if(NF!=3) exit 1; print $3
  }' "$stage/SHA256SUMS") || fail '校验文件中的版本声明无效。'
  if [ -n "$tagged" ]; then
    valid_version "$tagged" || fail '校验文件中的版本号无效。'
    [ "$version" = latest ] || [ "$tagged" = "$version" ] || fail '发行版与指定版本不一致。'
    version=$tagged
    base="$root/download/$version"
  fi
fi

fetch_binary() {
  say "正在下载 $asset（$2）…"
  if fetch "$1" "$stage/realmctl" 300 "${3:-}" &&
     printf '%s  realmctl\n' "$digest" | (cd "$stage" && sha256sum -c -); then
    return 0
  fi
  rm -f "$stage/realmctl"
  say "$2 下载或校验失败。" >&2
  return 1
}
download() {
  case "$mirror" in
    auto)
      for prefix in https://gh-proxy.com/ https://ghfast.top/ https://api.gitproxy.dev/; do
        host=${prefix#https://}
        if fetch_binary "$prefix$base/$asset" "镜像 ${host%/}" auto; then return 0; fi
      done ;;
    https://*) if fetch_binary "$mirror$base/$asset" '自定义镜像'; then return 0; fi ;;
  esac
  fetch_binary "$base/$asset" 'GitHub'
}
same=0
if [ -x "$dest/realmctl" ] && printf '%s  realmctl\n' "$digest" |
   (cd "$dest" && sha256sum -c - >/dev/null 2>&1); then
  same=1
fi
need_realm=0
if [ "$engine" = always ] || { [ "$engine" = auto ] && [ ! -x "$dest/realm" ]; }; then
  need_realm=1
fi
# New metering limits apply when the daemon loads its data. Inspect only
# metadata, never run an old binary or rewrite a live checkpoint here.
data_dir=${REALMCTL_DATA:-$dest/data}
case "$data_dir" in /*) ;; *) data_dir="$PWD/$data_dir" ;; esac
check_traffic() {
  checkpoint="$data_dir/$1"
  if [ -L "$checkpoint" ] || { [ -e "$checkpoint" ] && [ ! -f "$checkpoint" ]; }; then
    say "注意：$1 不是普通文件，请先核对计量数据。"
    return
  fi
  [ -f "$checkpoint" ] || return 0
  size=$(stat -c %s "$checkpoint" 2>/dev/null || stat -f %z "$checkpoint" 2>/dev/null || :)
  case "$size" in
    ''|*[!0-9]*) say "注意：无法核对 $1 的大小，请手动检查。" ;;
    0) say "注意：$1 为空，请核对计量数据和备份。" ;;
    *)
      if [ "$size" -gt "$(($2 * 1024 * 1024))" ]; then
        say "注意：$1 超过 $2 MiB。新版会保留原文件并限制计量写入。请先备份，重启服务前核对流量与配额。"
      fi ;;
  esac
}
say "目标版本 $version · $asset · 目录 $dest"
if [ "$same" = 0 ] || [ "$need_realm" = 1 ]; then
  case "$mirror" in
    auto) say '程序包默认使用自动镜像，下载或校验失败会换源，最后尝试 GitHub。' ;;
    direct|off|github) say '程序包仅从 GitHub 下载。' ;;
    *) say '优先使用指定的 HTTPS 镜像。' ;;
  esac
fi
if [ "$service" = 1 ]; then
  version_at_least "$version" v0.5.0 || fail '服务安装选项需要 v0.5.0 或更新的正式版本。'
  say '将安装或启用核心服务 realmctl.service。'
  if [ "$restart" = 1 ]; then say '将重启已运行的核心服务，可能中断转发连接。'; fi
  if [ "$panel" = 1 ]; then say "将启用常驻面板（${panel_listen:-沿用设置，新安装为 127.0.0.1:8686}）。"; fi
  if [ "$external" = 1 ]; then
    if [ -n "$api_tls" ]; then
      version_at_least "$version" v0.8.0 || fail '自动证书需要 v0.8.0 或更新版本。旧版直连请指定 REALMCTL_API_CERT 和 REALMCTL_API_KEY。'
    fi
    say "将启用独立第三方 API（$api_listen）。"
    case "$api_tls" in
      auto) say '管理机将自动生成和续签服务证书，客户端需导入 API 本地 CA。' ;;
      acme) say "将向 Let's Encrypt 申请可信证书，申请与续期时须允许公网访问 TCP 80。" ;;
    esac
  fi
fi
if [ -d "$data_dir" ] && version_at_least "$version" v0.4.0; then
  say "核对数据目录 $data_dir"
  if [ -f "$dest/realmctl" ] && [ "$same" = 0 ]; then
    say '升级前请备份原程序及完整数据目录。'
    if [ -z "${REALMCTL_DATA:-}" ]; then say '服务另设数据目录时，请用 REALMCTL_DATA 指定对应路径。'; fi
  fi
  check_traffic traffic.json 112
  check_traffic traffic.recent.json 16
fi
if [ "$check_only" = 1 ]; then
  if [ "$same" = 1 ]; then
    say 'realmctl 已匹配目标构建，无需替换。'
  elif [ -f "$dest/realmctl" ]; then
    say '将替换现有 realmctl，保留数据目录。'
  else
    say '将新安装 realmctl。'
  fi
  if [ "$need_realm" = 1 ]; then
    say '将安装配套 Realm。'
  elif [ -x "$dest/realm" ]; then
    say '将保留现有 Realm。'
  else
    say '已选择跳过 Realm 安装。'
  fi
  if [ "$deps" = 1 ]; then say '将检查并按需安装系统依赖，需要 root。'; fi
  if [ "$completion" = 1 ]; then say '将安装或更新 Bash 补全。'; fi
  say '仅检查，未安装或重启服务。'
  exit 0
fi

program="$stage/realmctl"
if [ "$same" = 1 ]; then
  # Replacing an identical binary would make a healthy systemd service
  # appear to be running a different build during SSH upgrade checks.
  if [ "$need_realm" = 1 ]; then
    # realm install writes next to its executable. Keep that action staged.
    cp "$dest/realmctl" "$program"
    chmod 0755 "$program"
  else
    program="$dest/realmctl"
  fi
else
  download || fail '下载未完成，原程序与数据已保留。'
  chmod 0755 "$program"
fi
case "$version" in
  v0.1.[0-4]) installed=$version ;; # These releases predate the version command.
  *) installed=$("$program" version) || fail '无法运行校验过的程序，请检查架构和目录执行权限。' ;;
esac
if [ "$version" != latest ] && [ "$installed" != "$version" ]; then
  fail "程序版本 $installed 与指定版本 $version 不一致。"
fi

if [ "$deps" = 1 ]; then
  "$program" --data "$data_dir" doctor --install </dev/null
fi
if [ "$need_realm" = 1 ]; then
  say '正在准备校验过的配套 Realm…'
  REALMCTL_MIRROR="$mirror" "$stage/realmctl" realm install || fail 'Realm 下载失败，原程序未替换。'
  [ -x "$stage/realm" ] || fail '未找到配套 Realm。'
fi
# The staging directory contains only verified programs. Keep rollback links
# until the controller has been published successfully.
if [ -f "$stage/realm" ]; then
  if [ -f "$dest/realm" ]; then ln "$dest/realm" "$stage/old-realm"; fi
  replacing=1
  mv -f "$stage/realm" "$dest/realm"
fi
if [ "$same" = 0 ]; then
  mv -f "$stage/realmctl" "$dest/realmctl" || fail '无法替换 realmctl，原控制程序已保留。'
fi
replacing=0
if [ "$same" = 1 ]; then
  say "realmctl $installed 已匹配目标构建，未替换程序。"
else
  say "已安装 realmctl $installed 到 $dest"
fi
if [ "$completion" = 1 ] && ! "$dest/realmctl" completion install; then
  say '命令补全可稍后使用 ./realmctl completion install 安装。' >&2
fi
if [ "$service" = 1 ]; then
  set -- service ensure
  if [ "$restart" = 1 ]; then set -- "$@" --restart; fi
  "$dest/realmctl" --data "$data_dir" "$@" </dev/null || fail '程序已安装，核心服务未就绪。请核对现有服务配置和版本。'
  if [ "$panel" = 1 ]; then
    set -- panel install
    if [ -n "$panel_listen" ]; then set -- "$@" --listen "$panel_listen"; fi
    if [ "$panel_https" = 1 ]; then set -- "$@" --https; fi
    if [ "$panel_https" = 0 ]; then set -- "$@" --https=false; fi
    if [ -n "$panel_name" ]; then set -- "$@" --tls-name "$panel_name"; fi
    if [ -n "$panel_cert" ]; then set -- "$@" --cert "$panel_cert" --key "$panel_key"; fi
    "$dest/realmctl" --data "$data_dir" "$@" </dev/null || fail '面板安装失败，请检查 realmctl panel status。'
  fi
  if [ "$external" = 1 ]; then
    set -- api enable --listen "$api_listen" --origin "$api_origin"
    if [ -n "$api_cert" ]; then set -- "$@" --cert "$api_cert" --key "$api_key"; fi
    if [ -n "$api_tls" ]; then set -- "$@" --tls "$api_tls"; fi
    if [ "$api_terms" = 1 ]; then set -- "$@" --accept-terms; fi
    "$dest/realmctl" --data "$data_dir" "$@" </dev/null || fail '独立 API 设置失败，请核对监听地址和证书。'
  fi
else
  say '首次使用可在安装目录执行 sudo ./realmctl doctor，然后运行 sudo ./realmctl serve。'
  say '开机自启可使用 sudo ./realmctl service install。已有服务请在合适时间重启以加载新版。'
fi
if version_at_least "$installed" v0.3.0; then
  say '新版服务启动后，使用 sudo ./realmctl reload 查看更新方式，使用 sudo ./realmctl storage 查看存储占用。'
  say '管理端可用 sudo ./realmctl ssh upgrade --dry-run 主机名 预览 SSH 托管服务器升级。'
fi
if version_at_least "$installed" v0.4.0; then
  if version_at_least "$installed" v0.11.0; then
    say '首次添加 SSH 服务器可用中文别名。在「服务器管理」点地球图标设置对外地址和线路健康检测。'
    say '打开「线路管理 → 新建线路」选择入口与中转，填写落地地址和端口，预览后确认执行。'
  else
    say '打开「全局总览 → 线路与审批」登记业务地址、端口池和下一跳。第三方授权在「应用接入」中设置。'
  fi
  say '无公网 IX 可用 sudo ./realmctl ssh jump 目标机 前置机 设置跳板。两台主机都需先加入本机 SSH 清单。'
fi
if version_at_least "$installed" v0.5.0; then
  say '常驻面板可用 sudo ./realmctl panel install 安装，使用 sudo ./realmctl panel account set admin 设置账号。'
  if version_at_least "$installed" v0.8.0; then
    say "「设置 → 第三方 API」直连默认自动生成证书。调用方可从面板下载 CA，或选择 Let's Encrypt。"
    say 'DNS、日志和超时在「设置 → 高级设置」。'
  elif version_at_least "$installed" v0.7.1; then
    say '「设置 → 第三方 API」首次预选直接对外访问，确认启用后才会监听。「设置 → 高级设置」可调整 DNS、日志和超时。'
  else
    say '可从面板「服务与登录」查看状态、配置证书和第三方 API。'
  fi
fi
if version_at_least "$installed" v0.7.0; then
  say '在「全局总览 → 添加服务器」连接新机或预览接管。「全部规则 → 添加转发」可选择转发服务器和下一跳。'
  if version_at_least "$installed" v0.10.0; then
    say '「应用接入」支持权限预设和批量授权。完整管理包含全部第三方 API 权限，自定义可一键全选。密钥默认 30 天，可选永久有效。'
    say '「服务器管理」点本机旁的铅笔可编辑本机名称。命令行使用 sudo ./realmctl peer name 名称。'
  elif version_at_least "$installed" v0.9.0; then
    say '「应用接入」可选权限预设，按分组或端口批量授权，也可要求审批。密钥默认有效 30 天，可选永久有效。'
  else
    say '「应用接入」支持永久有效的密钥。新建应用默认有效 30 天。'
  fi
elif version_at_least "$installed" v0.6.0; then
  say '管理已有服务可用「全局总览 → 批量升级 → 接管」。选择目标后先检查并预览，确认后原地更新。'
fi
if version_at_least "$installed" v0.6.0; then
  say '命令行使用 sudo ./realmctl ssh adopt 主机别名 查看接管预览，未指定 --confirm 时不会执行。'
fi
if version_at_least "$installed" v0.6.1; then
  say '目标机禁用 SSH 转发时，安装或接管后可自动使用专用会话。上次配对未完成可在「批量升级」点「继续配对」。'
fi
if [ "$panel" = 0 ]; then say '本机面板使用 sudo ./realmctl panel --listen 127.0.0.1:8686，远程访问建议通过 SSH 隧道。'; fi
