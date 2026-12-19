#!/bin/sh
# Install the realmctl release built by GitHub Actions into $REALMCTL_HOME
# (default: ~/realmctl). Set REALMCTL_VERSION=vX.Y.Z to pin a tag.
set -eu

repo="Loong1996/realmctl"
version="${REALMCTL_VERSION:-latest}"
dest="${REALMCTL_HOME:-$HOME/realmctl}"

if [ "$(uname -s)" != "Linux" ]; then
  echo "这个安装脚本只用于 Linux。其他系统请自己编译。" >&2
  exit 1
fi

case "$(uname -m)" in
  x86_64|amd64) asset="realmctl-linux-amd64" ;;
  aarch64|arm64) asset="realmctl-linux-arm64" ;;
  armv7l) asset="realmctl-linux-armv7" ;;
  *)
    echo "不支持的架构: $(uname -m)" >&2
    exit 1
    ;;
esac

if [ "$version" = "latest" ]; then
  base="https://github.com/${repo}/releases/latest/download"
else
  case "$version" in
    v*) ;;
    *) version="v${version}" ;;
  esac
  base="https://github.com/${repo}/releases/download/${version}"
fi

# auto: try China mirrors first for the binary, then GitHub.
# REALMCTL_MIRROR=direct uses GitHub only.
# REALMCTL_MIRROR=https://example.com/ uses that prefix, then GitHub.
mirror_mode=${REALMCTL_MIRROR:-auto}
mirror1=
mirror2=
mirror3=
case "$mirror_mode" in
  direct|off|github) ;;
  auto|"")
    mirror1="https://gh-proxy.com/"
    mirror2="https://ghfast.top/"
    mirror3="https://api.gitproxy.dev/"
    ;;
  *)
    mirror1=$mirror_mode
    case "$mirror1" in
      */) ;;
      *) mirror1="${mirror1}/" ;;
    esac
    ;;
esac

say() {
  printf '%s\n' "$*"
}

host_of() {
  rest=${1#*://}
  printf '%s\n' "${rest%%/*}"
}

fetch_one() {
  url=$1
  out=$2
  mode=$3
  if command -v curl >/dev/null 2>&1; then
    if [ "$mode" = "quick" ]; then
      curl -fL --connect-timeout 8 --max-time 25 --progress-bar -o "$out" "$url"
    else
      curl -fL --connect-timeout 8 --speed-limit 8192 --speed-time 30 --progress-bar -o "$out" "$url"
    fi
  elif command -v wget >/dev/null 2>&1; then
    wget -O "$out" --timeout=30 --tries=1 "$url"
  else
    echo "需要 curl 或 wget" >&2
    exit 1
  fi
}

try_one() {
  url=$1
  out=$2
  mode=$3
  host=$(host_of "$url")
  case "$host" in
    github.com|www.github.com) host="GitHub" ;;
  esac
  say "正在从 ${host} 下载…"
  if fetch_one "$url" "$out" "$mode"; then
    return 0
  fi
  echo "${host} 没下完" >&2
  rm -f "$out"
  return 1
}

try_mirrors() {
  official=$1
  out=$2
  mode=$3
  if [ -n "$mirror1" ] && try_one "${mirror1}${official}" "$out" "$mode"; then
    return 0
  fi
  if [ -n "$mirror2" ] && try_one "${mirror2}${official}" "$out" "$mode"; then
    return 0
  fi
  if [ -n "$mirror3" ] && try_one "${mirror3}${official}" "$out" "$mode"; then
    return 0
  fi
  return 1
}

verify_asset() {
  line=$(grep "  ${asset}$" "${tmp}/SHA256SUMS") || return 1
  printf '%s\n' "$line" | (cd "$tmp" && sha256sum -c -)
}

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

official_sums="${base}/SHA256SUMS"
official_bin="${base}/${asset}"

if ! try_one "$official_sums" "${tmp}/SHA256SUMS" quick \
  && ! try_mirrors "$official_sums" "${tmp}/SHA256SUMS" quick; then
  echo "校验文件没下载下来" >&2
  exit 1
fi
if ! grep -q "  ${asset}$" "${tmp}/SHA256SUMS"; then
  echo "校验文件里没有 ${asset}" >&2
  exit 1
fi

if ! command -v sha256sum >/dev/null 2>&1; then
  echo "需要 sha256sum 来核对安装包" >&2
  exit 1
fi

got_bin=0
if [ -n "$mirror1" ] && try_one "${mirror1}${official_bin}" "${tmp}/${asset}" big && verify_asset; then
  got_bin=1
fi
if [ "$got_bin" -eq 0 ] && [ -n "$mirror2" ] && try_one "${mirror2}${official_bin}" "${tmp}/${asset}" big && verify_asset; then
  got_bin=1
fi
if [ "$got_bin" -eq 0 ] && [ -n "$mirror3" ] && try_one "${mirror3}${official_bin}" "${tmp}/${asset}" big && verify_asset; then
  got_bin=1
fi
if [ "$got_bin" -eq 0 ] && try_one "$official_bin" "${tmp}/${asset}" big && verify_asset; then
  got_bin=1
fi
if [ "$got_bin" -eq 0 ]; then
  echo "${asset} 下载或校验失败" >&2
  exit 1
fi

mkdir -p "$dest"
say "正在写入 ${dest}/realmctl…"
cp "${tmp}/${asset}" "${dest}/realmctl"
chmod 755 "${dest}/realmctl"

say "已放入 ${dest}/realmctl"
if [ "${REALMCTL_INSTALL_DEPS:-0}" = 1 ]; then
  "${dest}/realmctl" doctor --install
fi
say "正在下载配套的 realm…"
if ! "${dest}/realmctl" realm install; then
  echo "realm 没有下载成功。进入 ${dest} 后执行 ./realmctl realm install" >&2
  exit 1
fi

say "已放入 ${dest}/realm"
if ! "${dest}/realmctl" completion install; then
  echo "命令补全没有装上。可以稍后执行 ${dest}/realmctl completion install" >&2
fi
echo "下一步：cd ${dest} && sudo ./realmctl serve"
echo "要开面板时另开一个终端：sudo ./realmctl panel"
