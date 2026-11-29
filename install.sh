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

fetch() {
  url=$1
  out=$2
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL "$url" -o "$out"
  elif command -v wget >/dev/null 2>&1; then
    wget -q -O "$out" "$url"
  else
    echo "需要 curl 或 wget" >&2
    exit 1
  fi
}

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

fetch "${base}/${asset}" "${tmp}/${asset}"
fetch "${base}/SHA256SUMS" "${tmp}/SHA256SUMS"

if ! command -v sha256sum >/dev/null 2>&1; then
  echo "需要 sha256sum 来核对安装包" >&2
  exit 1
fi

line=$(grep "  ${asset}$" "${tmp}/SHA256SUMS") || {
  echo "校验文件里没有 ${asset}" >&2
  exit 1
}
printf '%s\n' "$line" | (cd "$tmp" && sha256sum -c -)

mkdir -p "$dest"
cp "${tmp}/${asset}" "${dest}/realmctl"
chmod 755 "${dest}/realmctl"

echo "已放入 ${dest}/realmctl"
if ! "${dest}/realmctl" realm install; then
  echo "realm 没有下载成功。进入 ${dest} 后执行 ./realmctl realm install" >&2
  exit 1
fi

echo "已放入 ${dest}/realm"
echo "下一步：cd ${dest} && sudo ./realmctl serve"
echo "要开面板时另开一个终端：sudo ./realmctl panel"
