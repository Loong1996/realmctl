#!/bin/sh
# Only unpack the local binaries. Starting a service remains a separate action.
set -eu
cd "$(dirname "$0")"
umask 077
test "$(uname -s)" = Linux || { echo "请在 Linux 上准备程序。" >&2; exit 1; }
case "$(uname -m)" in
 x86_64|amd64) ctl=realmctl-linux-amd64; archive=realm-x86_64-unknown-linux-musl.tar.gz ;;
 aarch64|arm64) ctl=realmctl-linux-arm64; archive=realm-aarch64-unknown-linux-musl.tar.gz ;;
 armv7l) ctl=realmctl-linux-armv7; archive=realm-armv7-unknown-linux-musleabihf.tar.gz ;;
 *) echo "不支持当前 CPU 架构。" >&2; exit 1;;
esac
for file in realm realmctl data;do
 if test -e "$file" || test -L "$file"; then echo "检测到已有 $file，未覆盖。请在空目录中使用。" >&2;exit 1;fi
done
sha256sum -c SHA256SUMS
tmp=$(mktemp -d ./.stage.XXXXXXXX)
cleanup(){
 if test -d "$tmp"; then
   if test -f "$tmp/realm"; then unlink "$tmp/realm"; fi
   if test -f "$tmp/realmctl"; then unlink "$tmp/realmctl"; fi
   rmdir "$tmp"
 fi
}
trap cleanup EXIT
tar -xzf "$archive" -C "$tmp" realm
cp "$ctl" "$tmp/realmctl"
chmod 755 "$tmp/realmctl" "$tmp/realm"
"$tmp/realmctl" version
ln "$tmp/realmctl" realmctl
ln "$tmp/realm" realm
echo '程序已解压到当前目录。未启动服务，也未修改防火墙。操作步骤见 使用说明.md。'
