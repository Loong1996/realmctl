#!/bin/sh
# Install the Docker image matching the Docker daemon (including remote contexts).
set -eu
umask 077
LC_ALL=C
export LC_ALL
fail() { printf '%s\n' "$*" >&2; exit 1; }
offline=
case "$#" in
    0) ;;
    1) case "$1" in
        -h|--help)
            printf '%s\n' 'Usage: sh load-image.sh [--offline DIRECTORY]' \
                'Use HOPAXIS_VERSION, HOPAXIS_MIRRORS, HOPAXIS_MIRROR_ONLY, HOPAXIS_SUMS_FILE or HOPAXIS_SUMS_SHA256.'
            exit 0 ;;
        *) fail 'Usage: sh load-image.sh [--offline DIRECTORY]' ;;
    esac ;;
    2) [ "$1" = --offline ] && [ -d "$2" ] || fail 'Expected --offline and a trusted directory.'
       offline=$(CDPATH= cd -P -- "$2" && pwd -P) ;;
    *) fail 'Usage: sh load-image.sh [--offline DIRECTORY]' ;;
esac

# Shared dependency hints. Standalone scripts cannot source another file.
missing_tool() {
    printf '缺少 %s。请核对系统软件源，在宿主机以 root 执行以下命令后重试。\n' "$1" >&2
    packages='ca-certificates curl coreutils util-linux gawk tar gzip grep sed'
    case "$1" in
        python3|openssl|socat|chrony) packages=$1 ;;
        nginx) packages='nginx nginx-mod-stream' ;;
        docker|compose) packages='docker docker-compose' ;;
    esac
    if command -v apt-get >/dev/null; then
        cmd='apt-get update && apt-get install -y'
        case "$1" in
            docker|compose)
                packages='docker.io docker-compose-v2'
                if command -v apt-cache >/dev/null && apt-cache show docker-compose-plugin >/dev/null 2>&1; then
                    packages='docker-ce docker-ce-cli containerd.io docker-compose-plugin'
                elif command -v apt-cache >/dev/null && apt-cache show docker-compose 2>/dev/null | grep -Eq '^Version: ([0-9]+:)?[2-9]\.'; then
                    packages='docker.io docker-compose'
                fi
                if command -v docker >/dev/null; then packages=${packages##* }; fi ;;
            nginx) packages='nginx libnginx-mod-stream' ;;
        esac
    elif command -v dnf >/dev/null || command -v yum >/dev/null; then
        if command -v dnf >/dev/null; then cmd='dnf install -y'; else cmd='yum install -y'; fi
        case "$1" in docker|compose) packages='docker-ce docker-ce-cli containerd.io docker-compose-plugin';; esac
    elif command -v apk >/dev/null; then
        cmd='apk add'
        case "$1" in docker|compose) packages='docker docker-cli-compose';; esac
    elif command -v pacman >/dev/null; then
        cmd='pacman -S --needed'
        case "$1" in python3) packages=python;; esac
    elif command -v zypper >/dev/null; then cmd='zypper --non-interactive install'
    else printf '请用系统软件源安装 %s\n' "$packages" >&2; exit 1; fi
    printf '%s %s\n' "$cmd" "$packages" >&2
    case "$1" in docker|compose)
        echo '需 Docker Engine 和 Compose v2+。软件源未提供时请先配置 Docker 官方软件源，或改用原生安装。' >&2
        if [ -d /run/systemd/system ]; then echo 'systemctl --system enable --now docker' >&2; fi ;;
    esac
    exit 1
}
# End shared dependency hints.
for tool in mktemp awk grep tr wc; do command -v "$tool" >/dev/null || missing_tool "$tool"; done
command -v sha256sum >/dev/null || command -v shasum >/dev/null || missing_tool sha256sum
# Shared download policy. Keep these standalone release scripts in sync.
version=${HOPAXIS_VERSION:-v2.18.0}
# Selecting mirrors must not implicitly authorize an official fallback.
mirror_only=${HOPAXIS_MIRROR_ONLY:-0}
if [ -n "${HOPAXIS_MIRRORS:-}" ]; then mirror_only=${HOPAXIS_MIRROR_ONLY:-1}; fi
if [ "$version" = dev ]; then
    [ -n "$offline" ] || [ "$mirror_only" = 1 ] || fail 'Use --offline or a pinned mirror in mirror-only mode for a dev build.'
else
    case "$version" in *[!v0-9.]*) fail 'Invalid HOPAXIS_VERSION.' ;; esac
    printf '%s\n' "$version" | grep -Eq '^v2\.[0-9]{1,4}\.[0-9]{1,4}$' || fail 'Expected HOPAXIS_VERSION=v2.x.y.'
fi
mirrors=
if [ -z "$offline" ]; then
    case "$mirror_only" in 0|1) ;; *) fail 'Expected HOPAXIS_MIRROR_ONLY=0 or 1.' ;; esac
    if [ -n "${HOPAXIS_MIRRORS:-}" ]; then
        mirrors=$(printf '%s\n' "$HOPAXIS_MIRRORS" | awk -F, -v strict="$mirror_only" '
            NR != 1 || NF > 16 {exit 1}
            {
                for (i=1; i<=NF; i++) {
                    gsub(/^[ \t]+|[ \t]+$/, "", $i)
                    if ($i !~ /^https:\/\/([a-zA-Z0-9_.-]+|\[[a-fA-F0-9:]+\])(:[0-9]+)?(\/[a-zA-Z0-9_.~\/-]*)?$/ ||
                        $i ~ /\/\.\.?($|\/)/ || length($i)>2048) exit 1
                    host=tolower(substr($i, 9))
                    sub(/\/.*/, "", host)
                    if (match(host, /:[0-9]+$/)) {
                        port=substr(host, RSTART+1)
                        if(length(port)>5 || port+0<1 || port+0>65535) exit 1
                        host=substr(host,1,RSTART-1)
                    }
                    sub(/[.]+$/, "", host)
                    if (host=="" || host ~ /[.][.]/) exit 1
                    if (strict && host ~ /(^|[.])(github[.]com|githubusercontent[.]com|githubassets[.]com|ghcr[.]io|docker[.]io|docker[.]com)$/) exit 1
                    sub(/\/+$/, "", $i)
                    print $i
                }
            }') || fail 'Invalid HOPAXIS_MIRRORS. Use comma-separated HTTPS mirror roots.'
    fi
    [ "$mirror_only" = 0 ] || [ -n "$mirrors" ] || fail 'Set HOPAXIS_MIRRORS or use --offline.'
fi

hash() (
    if command -v sha256sum >/dev/null 2>&1; then
        line=$(sha256sum <"$1") || exit 1
    else
        line=$(shasum -a 256 <"$1") || exit 1
    fi
    printf '%s\n' "${line%% *}"
)
check_downloader() {
    if command -v curl >/dev/null 2>&1; then client=curl
    elif command -v wget >/dev/null 2>&1 && command -v timeout >/dev/null 2>&1; then client=wget
    else missing_tool 'curl 或 GNU wget + timeout'; fi
    ca=${HOPAXIS_CA_FILE:-}
    if [ -n "$ca" ]; then
        case "$ca" in /*) [ -s "$ca" ] && [ -f "$ca" ] && [ -r "$ca" ] || fail '无法读取分发站 CA 文件。' ;;
            *) fail 'HOPAXIS_CA_FILE 需要可信 CA 文件的绝对路径。' ;; esac
    elif [ -z "${HOPAXIS_PANEL_CA:-}" ] && [ ! -s /etc/ssl/certs/ca-certificates.crt ] && [ ! -s /etc/pki/tls/certs/ca-bundle.crt ] &&
         [ ! -s /etc/ssl/cert.pem ] && [ ! -s /etc/ssl/ca-bundle.pem ] && [ ! -s /etc/ca-certificates/extracted/tls-ca-bundle.pem ]; then
        missing_tool 'CA 证书（私有 CA 可设置 HOPAXIS_CA_FILE）'
    fi
}
# A wget redirect is followed manually only for an explicitly allowed official
# URL. --https-only alone does not constrain all versions of wget on redirect.
get_file() (
    url=$1 partial=$2 limit=$3 max_time=$4 official=$5 resume=$6
    # A private panel trust anchor is scoped to this exact HTTPS origin.
    # Other sources retain their independent CA policy.
    if [ -n "${HOPAXIS_PANEL_CA:-}" ] && [ -n "${HOPAXIS_PANEL_ORIGIN:-}" ] && [ "$official" = 0 ]; then
        case "$url" in "$HOPAXIS_PANEL_ORIGIN"/*) ca=$HOPAXIS_PANEL_CA ;; esac
    fi
    # Bound writes even with chunked responses or an older curl. Also check the
    # final byte count because different shells use 512 or 1024 byte blocks.
    ulimit -f $(((limit + 511) / 512)) || exit 1
    if [ "$client" = curl ]; then
        redirects=0
        if [ "$official" = 1 ]; then redirects=8; fi
        set -- -q -fsSL --globoff --proto '=https' --proto-redir '=https' --max-redirs "$redirects" \
            --connect-timeout 15 --max-time "$max_time" --max-filesize "$limit"
        if [ -n "$ca" ]; then set -- "$@" --cacert "$ca"; fi
        if [ "$resume" = 1 ]; then set -- "$@" --continue-at -; fi
        if [ -t 2 ] && [ "$official" = 0 ] && [ "$limit" -gt 4194304 ]; then
            exec curl "$@" --no-silent --progress-bar -o "$partial" "$url" </dev/null
        fi
        exec curl "$@" -o "$partial" "$url" </dev/null 2>/dev/null
    fi
    set -- --no-config --no-netrc --no-hsts --https-only --max-redirect=0 --timeout=15 --tries=1
    if [ -n "$ca" ]; then set -- "$@" "--ca-certificate=$ca"; fi
    if [ "$resume" = 1 ]; then set -- "$@" --continue; fi
    if [ "$official" = 0 ]; then
        if [ -t 2 ] && [ "$limit" -gt 4194304 ]; then
            exec timeout "$max_time" wget "$@" -q --show-progress -O "$partial" "$url" </dev/null
        fi
        exec timeout "$max_time" wget "$@" -q -O "$partial" "$url" </dev/null 2>/dev/null
    fi
    remaining=8
    while :; do
        if printf '%s\n' "$url" | timeout "$max_time" wget "$@" -nv -S -O "$partial" -i - 2>"$partial.headers"; then exit 0
        else rc=$?; fi
        [ "$remaining" -gt 0 ] || exit "$rc"
        url=$(awk 'tolower($1)=="location:" && $2 ~ /^https:\/\/([a-zA-Z0-9.-]+\.)?(github[.]com|githubusercontent[.]com)\// {print $2;exit}' "$partial.headers")
        [ -n "$url" ] || exit "$rc"
        remaining=$((remaining - 1))
    done
)
# $1 path, $2 official URL, $3 trusted digest, $4 private destination, $5 byte
# limit, $6 optional alternate mirror path for cached upstream driver archives.
download() (
    set -f
    check_downloader
    urls=
    if [ -n "$3" ]; then
        for root in $mirrors; do
            urls="$urls $root/$1"
            if [ -n "${6:-}" ]; then urls="$urls $root/$6"; fi
        done
    fi
    if [ "$mirror_only" = 0 ]; then urls="$urls $2"; fi
    partial=$4.part
    max_time=300
    if [ "$5" -le 4194304 ]; then max_time=90; fi
    for url in $urls; do
        rm -f "$partial" || exit 1
        official=0
        if [ "$mirror_only" = 0 ] && [ "$url" = "$2" ]; then official=1; fi
        resume=0
        for attempt in 1 2 3; do
            printf '下载 %s (尝试 %s/3)\n' "$url" "$attempt" >&2
            if get_file "$url" "$partial" "$5" "$max_time" "$official" "$resume"; then
                bytes=$(wc -c <"$partial") || exit 1
                if [ "$bytes" -gt 0 ] && [ "$bytes" -le "$5" ] &&
                   { [ -z "$3" ] || [ "$(hash "$partial")" = "$3" ]; }; then
                    mv "$partial" "$4" || exit 1
                    printf '完成 %s (%s bytes)\n' "$1" "$bytes" >&2
                    exit 0
                fi
                printf '文件大小或 SHA-256 不匹配，丢弃 %s\n' "$1" >&2
                break
            else rc=$?; fi
            case "$client/$rc" in
                curl/60|curl/77|wget/5) reason='TLS 验证失败，请核对证书、CA 和系统时间' ;;
                curl/22|wget/8) reason='HTTP 错误，请核对版本、文件和分发权限' ;;
                curl/47) reason='拒绝重定向，请提供直达 HTTPS 地址' ;;
                curl/5|curl/6|curl/7|curl/16|curl/18|curl/28|curl/33|curl/35|curl/52|curl/55|curl/56|curl/92|wget/4|wget/124)
                    printf '网络中断或超时 (%s %s)，将重试或切换来源。\n' "$client" "$rc" >&2
                    # Resume only pinned content from this very same URL, and
                    # discard any partial file before moving to another source.
                    if [ -n "$3" ] && [ -s "$partial" ] && [ "$client/$rc" != curl/33 ]; then
                        resume=1
                        printf '续传 %s (%s bytes)\n' "$1" "$(wc -c <"$partial")" >&2
                    else
                        resume=0
                        rm -f "$partial" || exit 1
                    fi
                    continue ;;
                wget/2) reason='需要支持 TLS、--no-config 的 GNU wget 或 curl' ;;
                *) reason='下载失败，请核对来源、下载器和可用空间' ;;
            esac
            printf '%s (%s %s)\n' "$reason" "$client" "$rc" >&2
            break
        done
    done
    rm -f "$partial"
    printf '无可用的已核验下载 %s，请检查上述来源或导入同版离线包。\n' "$1" >&2
    exit 1
)
# End shared download policy.

command -v docker >/dev/null || missing_tool docker
case "$(docker info --format '{{.Architecture}}')" in
    x86_64|amd64) arch=amd64 ;;
    aarch64|arm64) arch=arm64 ;;
    armv7l|armv7) arch=armv7 ;;
    *) echo 'Unsupported Docker architecture' >&2; exit 1 ;;
esac
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
trap 'exit 1' HUP INT TERM

# Shared release verification. Never source a manifest or use its file names as paths.
verify_release() {
    base=https://github.com/Loong1996/HopAxis/releases/download/$version
    sums=$work/SHA256SUMS
    pin=${HOPAXIS_SUMS_SHA256:-}
    if [ -n "$pin" ]; then
        case "$pin" in *[!a-fA-F0-9]*) fail 'Invalid HOPAXIS_SUMS_SHA256.' ;; esac
        [ "${#pin}" = 64 ] || fail 'Expected a 64-digit HOPAXIS_SUMS_SHA256.'
        pin=$(printf '%s' "$pin" | tr A-F a-f)
    fi
    if [ -n "${HOPAXIS_SUMS_FILE:-}" ] || [ -n "$offline" ]; then
        list=${HOPAXIS_SUMS_FILE:-$offline/SHA256SUMS}
        [ -f "$list" ] && [ ! -L "$list" ] || fail 'Missing trusted regular file SHA256SUMS.'
        cp -- "$list" "$sums" || fail 'Cannot read SHA256SUMS.'
    else
        [ "$mirror_only" = 0 ] || [ -n "$pin" ] || fail 'Mirror-only mode requires HOPAXIS_SUMS_SHA256 or HOPAXIS_SUMS_FILE.'
        download "$version/SHA256SUMS" "$base/SHA256SUMS" "$pin" "$sums" 4194304
    fi
    [ -s "$sums" ] && [ "$(wc -c <"$sums")" -le 4194304 ] || fail 'Invalid SHA256SUMS size.'
    [ -z "$pin" ] || [ "$(hash "$sums")" = "$pin" ] || fail 'SHA256SUMS digest mismatch.'
}
checksum() {
    awk -v n="$1" '
        {sub(/\r$/, ""); sub(/^\*/, "", $2); sub(/^\.\//, "", $2)}
        $2 == n {
            if (++count > 1 || NF != 2 || length($1) != 64 || $1 ~ /[^a-fA-F0-9]/) exit 1
            print tolower($1)
        }
    ' "$sums" || fail "Invalid or duplicate checksum for $1"
}
checked() {
    expected=$(checksum "$1") || exit 1
    [ -n "$expected" ] || fail "Missing checksum for $1"
    if [ -n "$offline" ]; then
        [ -f "$offline/$1" ] && [ ! -L "$offline/$1" ] || fail "Missing offline release file $1"
        cp "$offline/$1" "$work/$1" || fail "Cannot copy $1"
        [ -s "$work/$1" ] && [ "$(wc -c <"$work/$1")" -le "${2:-67108864}" ] &&
            [ "$(hash "$work/$1")" = "$expected" ] || fail "Checksum verification failed for $1"
    else
        download "$version/$1" "$base/$1" "$expected" "$work/$1" "${2:-67108864}"
    fi
}
# End shared release verification.
verify_release

name="hopaxis-docker-linux-$arch.tar.gz"
checked "$name" 1073741824
docker load -i "$work/$name"
tag="ghcr.io/loong1996/hopaxis:${version#v}"
if [ "$version" = dev ]; then tag=hopaxis:dev; fi
docker image inspect "$tag" --format '{{.Os}}/{{.Architecture}} {{.Id}}'
