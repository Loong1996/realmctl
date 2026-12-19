#!/bin/sh
# Linux installer for Loong1996/realmctl. It never starts or restarts a service.
# Optional REALMCTL_VERSION=vX.Y.Z, REALMCTL_HOME, REALMCTL_MIRROR,
# REALMCTL_SHA256 (with a pinned version), REALMCTL_INSTALL_DEPS=1,
# REALMCTL_INSTALL_REALM=auto|always|never, REALMCTL_COMPLETION=0.
set -eu
umask 077
repo=Loong1996/realmctl
version=${REALMCTL_VERSION:-latest}
dest=${REALMCTL_HOME:-${HOME:?请设置 HOME 或 REALMCTL_HOME}/realmctl}
mirror=${REALMCTL_MIRROR:-direct}
digest=${REALMCTL_SHA256:-}
engine=${REALMCTL_INSTALL_REALM:-auto}
deps=${REALMCTL_INSTALL_DEPS:-0}
completion=${REALMCTL_COMPLETION:-1}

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
case "$deps:$completion" in 0:0|0:1|1:0|1:1) ;; *) fail '安装依赖和补全的开关应为 0 或 1。' ;; esac
case "$mirror" in
  direct|off|github|auto) ;;
  https://?*) mirror=${mirror%/}/ ;;
  *) fail '自定义镜像地址必须使用 HTTPS。' ;;
esac
for tool in sha256sum mktemp awk grep; do
  have "$tool" || fail "缺少 $tool，请先安装系统基础工具。"
done
have curl || have wget || fail '请先安装 curl 或 wget。'
if [ "$deps" = 1 ] && [ "$(id -u)" != 0 ]; then
  fail '安装系统依赖需要 root。也可先完成安装，再执行 sudo ./realmctl doctor --install。'
fi
valid_version() {
  case "$1" in *[!v0-9.]*) return 1 ;; esac
  printf '%s\n' "$1" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$'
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
[ ! -L "$dest" ] || fail '安装目录不能是符号链接，请直接指定真实路径。'
mkdir -p "$dest"
dest=$(CDPATH='' cd "$dest" && pwd -P)
[ "$dest" != / ] || fail '请指定独立安装目录。'
for file in realmctl realm; do
  if [ -L "$dest/$file" ] || { [ -e "$dest/$file" ] && [ ! -f "$dest/$file" ]; }; then
    fail "发现非普通文件 $dest/$file，未覆盖。"
  fi
done
# Stage on the destination filesystem. Never truncate a running executable.
if have flock; then
  exec 9<"$dest"
  flock -n 9 || fail '另一个安装进程正在使用此目录，或文件系统不支持锁。'
fi
stage=$(mktemp -d "$dest/.realmctl-install.XXXXXXXX")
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
  if have curl; then
    curl -q --proto '=https' --proto-redir '=https' --connect-timeout 12 --max-time "$3" \
      --speed-limit 1024 --speed-time 30 --retry 1 -fsSL -o "$2" "$1"
  else
    wget --https-only --timeout=30 --tries=2 -q -O "$2" "$1"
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
  tagged=$(awk 'NR==1 && $1=="#" && $2=="realmctl" {print $3}' "$stage/SHA256SUMS")
  if [ -n "$tagged" ]; then
    valid_version "$tagged" || fail '校验文件中的版本号无效。'
    [ "$version" = latest ] || [ "$tagged" = "$version" ] || fail '发行版与指定版本不一致。'
    version=$tagged
    base="$root/download/$version"
  fi
fi

fetch_binary() {
  say "正在下载 $asset（$2）…"
  if fetch "$1" "$stage/realmctl" 300 &&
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
        if fetch_binary "$prefix$base/$asset" '镜像'; then return 0; fi
      done ;;
    https://*) if fetch_binary "$mirror$base/$asset" '自定义镜像'; then return 0; fi ;;
  esac
  fetch_binary "$base/$asset" 'GitHub'
}
download || fail '下载未完成，原程序与数据已保留。'
chmod 0755 "$stage/realmctl"
case "$version" in
  v0.1.[0-4]) installed=$version ;; # These releases predate the version command.
  *) installed=$("$stage/realmctl" version) || fail '无法运行下载的程序，请检查架构和目录执行权限。' ;;
esac
if [ "$version" != latest ] && [ "$installed" != "$version" ]; then
  fail "程序版本 $installed 与指定版本 $version 不一致。"
fi

if [ "$deps" = 1 ]; then
  "$stage/realmctl" --data "${REALMCTL_DATA:-$dest/data}" doctor --install
fi
if [ "$engine" = always ] || { [ "$engine" = auto ] && [ ! -x "$dest/realm" ]; }; then
  say '正在准备校验过的配套 Realm…'
  "$stage/realmctl" realm install || fail 'Realm 下载失败，原程序未替换。'
  [ -x "$stage/realm" ] || fail '未找到配套 Realm。'
fi
# The staging directory contains only verified programs. Keep rollback links
# until the controller has been published successfully.
if [ -f "$stage/realm" ]; then
  if [ -f "$dest/realm" ]; then ln "$dest/realm" "$stage/old-realm"; fi
  replacing=1
  mv -f "$stage/realm" "$dest/realm"
fi
mv -f "$stage/realmctl" "$dest/realmctl" || fail '无法替换 realmctl，原控制程序已保留。'
replacing=0
say "已安装 realmctl $installed 到 $dest"
if [ "$completion" = 1 ] && ! "$dest/realmctl" completion install; then
  say '命令补全可稍后使用 ./realmctl completion install 安装。' >&2
fi
say '首次使用可在安装目录执行 sudo ./realmctl doctor，然后运行 sudo ./realmctl serve。'
say '开机自启可使用 sudo ./realmctl service install。已有服务请在合适时间重启以加载新版。'
say '本机面板使用 sudo ./realmctl panel --listen 127.0.0.1:8686，远程访问建议通过 SSH 隧道。'
