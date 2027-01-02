#!/bin/sh
# Install HopAxis files only. Start each role explicitly after reviewing its configuration.
set -eu
umask 077
unset DBUS_SYSTEM_BUS_ADDRESS SYSTEMD_BUS_ADDRESS SYSTEMD_HOST SYSTEMD_MACHINE SYSTEMD_OFFLINE SYSTEMD_UNIT_PATH
unset CDPATH ENV BASH_ENV
PATH=/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin
export PATH
# Verify this script independently before running it as root. See docs/china-install.md.
LC_ALL=C
export LC_ALL
roles=
offline=
upgrade=0 commands_only=0 repair_host=0 upgrade_panel=0 cleanup=0 preview=0 auto_update=${HOPAXIS_ALLOW_UPDATES-1}
drivers=0 manage=0 manage_only=0 lite=0 init=auto sync_time=0
tools= packages=0 fxp= fxp_sha= fxp_trust=0 fxp_release=0 allow_fxwg=0 tools_only=0
fail() { printf '%s\n' "$*" >&2; exit 1; }
while [ "$#" -gt 0 ]; do
    case "$1" in
        controller|node|both) [ -z "$roles" ] || fail 'Specify one role or both.'; roles=$1 ;;
        --drivers) drivers=1 ;;
        --lite) lite=1 ;;
        --init|--tools|--mirror)
            [ "$#" -ge 2 ] && [ -n "$2" ] || fail "缺少 $1 参数。"
            case "$1" in
                --init) init=$2 ;;
                --tools) tools=$2 ;;
                --mirror) HOPAXIS_MIRRORS=$2 HOPAXIS_MIRROR_ONLY=1; export HOPAXIS_MIRRORS HOPAXIS_MIRROR_ONLY ;;
            esac
            shift ;;
        --time-sync) sync_time=1 ;;
        --manage) manage=1 ;;
        --manage-only) manage=1 manage_only=1 ;;
        --commands-only) commands_only=1 ;;
        --repair-host) commands_only=1; repair_host=1 ;;
        --upgrade-panel) commands_only=1; repair_host=1; upgrade_panel=1 ;;
        --cleanup) commands_only=1; cleanup=1 ;;
        --check) preview=1 ;;
        --no-updates) auto_update=0 ;;
        --tools-only) tools_only=1 ;;
        --packages) packages=1 ;;
        --fxp) [ "$#" -ge 3 ] || fail '--fxp 需要本地程序路径和可信 SHA-256。'; fxp=$2 fxp_sha=$3; shift 2 ;;
        --trusted-fxp-peers) fxp_trust=1 ;;
        --fxp-release) fxp_release=1 ;;
        --allow-forwardxwg) allow_fxwg=1 ;;
        --upgrade) upgrade=1 ;;
        --offline) [ "$#" -gt 1 ] && [ -d "$2" ] || fail 'Expected a trusted release directory.'; offline=$(CDPATH= cd -P -- "$2" && pwd -P); shift ;;
        --help|-h)
            printf '%s\n' 'Usage: sudo sh install.sh [controller|node|both] [--drivers] [--lite] [--upgrade] [--offline DIRECTORY]' \
               '仅补装宿主机升级与卸载命令 --commands-only。使用 --repair-host 同时刷新受管 Docker 面板命令和独立监管服务。标准 systemd 面板新装可加 --no-updates 保持关闭更新服务。' \
               '旧版一键面板统一升级 --upgrade-panel。清理旧版残留 --cleanup（加 --check 只预览），无需重装。' \
               '可选 --init auto|systemd|openrc|sysv、--time-sync、--manage（仅装管理命令用 --manage-only）' \
               '可选 --mirror HTTPS根地址[,备用地址]（禁回源）、--tools realm,gost,nginx,socat,fxp,forwardxwg' \
               '仅维护工具 --tools-only。--packages 允许从系统源安装 nginx Stream/socat（仅在线）。' \
               'FXP 需 --fxp-release 或 --fxp /绝对路径 SHA256，并显式指定 --trusted-fxp-peers。' \
               'ForwardxWG 适配器需要 --allow-forwardxwg，仅安装组件，受管组网和对端需另行授权。' \
               'Use trusted --offline files or HOPAXIS_MIRRORS=https://host/path,... with' \
               'HOPAXIS_SUMS_FILE or HOPAXIS_SUMS_SHA256. Set HOPAXIS_MIRROR_ONLY=1 to prohibit fallback.' \
               'Default: install only /usr/local/bin/hopaxis. No services are started or stopped.'; exit 0 ;;
        *) fail "Unknown argument: $1" ;;
    esac
    shift
done
[ "$(uname -s)" = Linux ] && [ "$(id -u)" = 0 ] || fail 'Run this installer as root on Linux.'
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
for tool in awk grep mktemp cat cp tr wc od stat install ln mv rm; do command -v "$tool" >/dev/null || missing_tool "$tool"; done
command -v sha256sum >/dev/null || command -v shasum >/dev/null || missing_tool sha256sum
[ "$preview" = 0 ] || [ "$cleanup" = 1 ] || fail '--check 仅可与 --cleanup 一起使用。'
[ "$cleanup$repair_host" != 11 ] || fail '清理残留不能与补装或升级同时使用。'
if [ "$commands_only" = 1 ]; then
    [ -z "$roles$tools$fxp" ] && [ "$drivers$manage$tools_only$lite$packages$sync_time$upgrade" = 0000000 ] ||
        fail '--commands-only 不能同时安装服务、修改配置或升级引导程序。'
fi
# Shared download policy. Keep these standalone release scripts in sync.
version=${HOPAXIS_VERSION:-v2.18.1}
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
case "$(uname -m)" in
    x86_64|amd64) arch=amd64 ;;
    arm64|aarch64) arch=arm64 ;;
    armv7|armv7l) arch=armv7 ;;
    *) fail 'Linux amd64, arm64 and armv7 are supported.' ;;
esac
# Shared service manager selection. No fallback from a running systemd host.
select_init() {
    case "$init" in
        auto)
            if [ -d /run/systemd/system ]; then init=systemd
            elif command -v rc-service >/dev/null && command -v rc-update >/dev/null; then init=openrc
            elif command -v update-rc.d >/dev/null && [ -d /etc/init.d ]; then init=sysv
            else init=systemd; fi ;;
        systemd|openrc|sysv) ;;
        *) fail '--init 仅允许 auto、systemd、openrc 或 sysv。' ;;
    esac
    case "$init" in
        systemd)
            command -v systemctl >/dev/null || fail '未找到 systemd，请指定 --init openrc 或 --init sysv。'
            revision=$(systemctl --version | awk 'NR==1 {print $2}')
            [ "$revision" -ge 247 ] || fail 'These units require systemd 247 or newer.' ;;
        openrc|sysv)
            [ ! -d /run/systemd/system ] && [ -d /etc/init.d ] || fail '不能在运行 systemd 的机器上混装，或缺少 /etc/init.d。'
            if [ "$init" = openrc ]; then
                command -v rc-service >/dev/null && command -v rc-update >/dev/null && [ -x /sbin/openrc-run ] ||
                    fail '需要 OpenRC 的 openrc-run、rc-service 和 rc-update。'
            else
                command -v update-rc.d >/dev/null && ! command -v rc-service >/dev/null || fail '需要 SysV 的 update-rc.d，不能混用 OpenRC。'
            fi
            command -v python3 >/dev/null || missing_tool python3
            python3 -I -B -c 'import sys; sys.exit(sys.version_info < (3,9))' || fail '需要 Python 3.9 或更新版本。' ;;
    esac
}
# End shared service manager selection.
# Shared opt-in time sync. Never replace a provider, change the clock directly,
# install packages or edit the host's server/peer configuration.
enable_time_sync() (
    [ "$(id -u)" = 0 ] || fail '配置宿主校时需要 root。'
    command -v flock >/dev/null && command -v ps >/dev/null || fail '校时检查需要 flock 和 ps。'
    [ ! -L /run/hopaxis-clock.lock ] || fail '校时锁文件异常。'
    exec 8>>/run/hopaxis-clock.lock
    flock -n 8 || fail '已有校时操作。'
    running=$(ps -e -o comm=) || fail '无法核对宿主校时进程。'
    if printf '%s\n' "$running" | grep -Eq '^[[:space:]]*(chronyd|ntpd|ntpsec|openntpd|systemd-timesyn[^ ]*|ptp4l|phc2sys|timemaster|ntpdate|sntp|busybox ntpd)[[:space:]]*$'; then
        printf '%s\n' '已有校时进程，保留当前策略。'; exit 0
    fi
    providers='chronyd chrony ntpd ntp ntpsec openntpd systemd-timesyncd ptp4l phc2sys timemaster'
    candidate=
    if [ -d /run/systemd/system ]; then
        if command -v timedatectl >/dev/null; then
            enabled=$(timedatectl show --property=NTP --value) || fail '无法核对 NTP 策略。'
            case "$enabled" in yes) printf '%s\n' 'NTP 已启用，保留当前策略。'; exit 0 ;;
                no) ;; *) fail '无法确认 NTP 状态。' ;; esac
        fi
        for name in $providers; do
            unit=$name.service
            loaded=$(systemctl --system show "$unit" --property=LoadState --value) || fail '无法核对时钟服务。'
            case "$loaded" in not-found) continue ;; loaded) ;; *) fail "时钟服务 $unit 状态不明或已屏蔽，请人工核对。" ;; esac
            active=$(systemctl --system show "$unit" --property=ActiveState --value) || exit 1
            policy=$(systemctl --system show "$unit" --property=UnitFileState --value) || exit 1
            case "$active/$policy" in
                active/*|*/enabled|*/enabled-runtime) printf '保留现有时钟服务 %s (%s)，请核实同步状态。\n' "$unit" "$active"; exit 0 ;;
                inactive/disabled) case "$name" in ptp4l|phc2sys|timemaster) ;; *) candidate=${candidate:-$unit} ;; esac ;;
                inactive/alias|inactive/static) ;;
                *) fail "时钟服务 $unit 状态不明，请人工核对。" ;;
            esac
        done
        [ -n "$candidate" ] || fail '没有可安全启用的校时服务，请先准备 chrony 或 systemd-timesyncd。'
        systemctl --system enable --now "$candidate"
        systemctl --system is-active --quiet "$candidate"
    else
        for name in $providers; do
            for link in /etc/runlevels/*/"$name" /etc/rc?.d/S[0-9][0-9]"$name"; do
                if [ -e "$link" ] || [ -L "$link" ]; then printf '保留已注册的时钟服务 %s。\n' "$name"; exit 0; fi
            done
            case "$name" in ptp4l|phc2sys|timemaster) continue ;; esac
            if [ -x "/etc/init.d/$name" ]; then candidate=${candidate:-$name}; fi
        done
        [ -n "$candidate" ] || fail '请先通过可信系统源准备 chrony 或 ntpd。'
        if command -v rc-service >/dev/null && command -v rc-update >/dev/null; then
            rc-update add "$candidate" default
            rc-service "$candidate" start
            rc-service "$candidate" status
        else
            update-rc.d "$candidate" defaults
            update-rc.d "$candidate" enable
            "/etc/init.d/$candidate" start
            "/etc/init.d/$candidate" status
        fi
    fi
    printf '校时服务 %s 已启动。请再核实同步结果和时间偏差。\n' "$candidate"
)
# End shared opt-in time sync.
if [ "$manage_only" = 1 ] || [ "$tools_only" = 1 ]; then
    [ -z "$roles" ] && [ "$manage_only$tools_only" != 11 ] || fail '独立维护不能同时选择服务或其他独立操作。'
fi
if [ "$manage_only" = 1 ]; then [ -z "$tools$fxp" ] && [ "$drivers$packages" = 00 ] || fail '仅安装管理命令。'; fi
if [ "$tools_only" = 1 ]; then [ -n "$tools" ] || fail '请指定 --tools。'; fi
if [ -n "$roles" ] || [ "$tools_only" = 1 ]; then
    select_init
    if [ "$init" != systemd ] && [ -n "$roles" ]; then manage=1; fi
fi
case "$tools" in *[!a-z,]*|,*|*,|*,,*) fail '工具名用英文逗号分隔。' ;; esac
selected() { case ",$tools," in *",$1,"*) return 0 ;; *) return 1 ;; esac; }
for tool in $(printf '%s' "$tools" | tr , ' '); do
    case "$tool" in realm|gost) drivers=1 ;; nginx|socat|fxp|forwardxwg) ;; *) fail "未知工具 $tool" ;; esac
done
if selected fxp; then
    [ "$fxp_trust" = 1 ] || fail '仅与可信对端通信时才能注明 --trusted-fxp-peers。'
    if [ "$fxp_release" = 1 ]; then
        [ -z "$fxp$fxp_sha" ] || fail '不能同时使用 --fxp 和 --fxp-release。'
        # Independent pins for upstream v2.3.314. Never trust a mirror to select an executable.
        case "$arch" in
            arm64) fxp_sha=03b13cb9cb921a2db3e80a5131571f18b26042365a16f2540b334a6ab9e92116 ;;
            amd64) fxp_sha=1f9a7e658b0d54f3e119b046e32afff90e20cf7fa4879c544c8d157583e3740a ;;
            *) fail '本版上游 FXP 仅提供 amd64 和 arm64 程序。' ;;
        esac
    else
        case "$fxp" in /*) ;; *) fail '请提供授权程序绝对路径或选择 --fxp-release。' ;; esac
        [ -f "$fxp" ] && [ ! -L "$fxp" ] && [ "${#fxp_sha}" = 64 ] ||
            fail '请提供 FXP 常规文件和独立核验的摘要。'
    fi
else
    [ -z "$fxp$fxp_sha" ] && [ "$fxp_trust$fxp_release" = 00 ] || fail '请指定 --tools fxp。'
fi
if selected forwardxwg; then
    [ "$allow_fxwg" = 1 ] || fail '请在核对适配器来源后明确 --allow-forwardxwg。'
else
    [ "$allow_fxwg" = 0 ] || fail '请指定 --tools forwardxwg。'
fi
transport_tools() { selected fxp || selected forwardxwg; }
if [ "$packages" = 1 ]; then
    [ -z "$offline$mirrors" ] && [ "$mirror_only" = 0 ] && { selected nginx || selected socat; } ||
        fail '仅普通在线模式可明确授权安装系统包。镜像或离线请预装 Nginx Stream 和 socat。'
fi
if [ "$sync_time" = 1 ]; then enable_time_sync; fi
binary=hopaxis-linux-$arch
if [ "$lite" = 1 ]; then
    [ "$roles" = controller ] && [ -z "$tools" ] && [ "$drivers$manage_only$tools_only" = 000 ] || fail '--lite 仅适用于独立 controller 角色。'
    for item in /etc/systemd/system/hopaxis-node.service /etc/init.d/hopaxis-node /etc/hopaxis/.installed-hopaxis-node.service /etc/hopaxis/.installed-hopaxis-node; do
        [ ! -e "$item" ] && [ ! -L "$item" ] || fail '已检测到本机 Node，请保留标准版或在独立主机上安装精简控制器。'
    done
    binary=hopaxis-lite-linux-$arch
fi
work=$(mktemp -d /tmp/hopaxis-install.XXXXXXXX)
staged=
trap 'rm -rf "$work"; if [ -n "$staged" ]; then rm -f "$staged"; fi' EXIT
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
# A valid checksum alone says nothing about a publisher accidentally mixing
# architectures. Check the little-endian Linux ELF header before changing PATH.
check_elf() {
    od -An -tu1 -N20 <"$1" | awk -v arch="$arch" '
        {for(i=1;i<=NF;i++) b[++n]=$i}
        END {
            machine = arch=="amd64" ? 62 : arch=="arm64" ? 183 : 40
            if(n!=20 || b[1]!=127 || b[2]!=69 || b[3]!=76 || b[4]!=70 ||
               b[5]!=(arch=="armv7" ? 1 : 2) || b[6]!=1 || b[7]!=1 ||
               (b[17]!=2 && b[17]!=3) || b[18]!=0 || b[19]!=machine || b[20]!=0) exit 1
        }' || fail "无效的 Linux $arch 程序 ${1##*/}，请重新核对发布包架构。"
}
# Shared host CLI. Never overwrite a native launcher or an unrelated program.
install_host_command() (
    src=$1 expected=$2
    command_digest() {
        if command -v sha256sum >/dev/null 2>&1; then result=$(sha256sum <"$1") || return 1
        else result=$(shasum -a 256 <"$1") || return 1; fi
        printf '%s\n' "${result%% *}"
    }
    safe_cli_dir() {
        [ -d "$1" ] && [ ! -L "$1" ] && [ "$(stat -c %u "$1")" = 0 ] &&
            [ "$((0$(stat -c %a "$1") & 022))" = 0 ]
    }
    out=/usr/local/bin
    records=/etc/hopaxis
    [ -n "$expected" ] && [ -f "$src" ] && [ ! -L "$src" ] && [ "$(command_digest "$src")" = "$expected" ] || exit 1
    safe_cli_dir /etc && safe_cli_dir /usr && safe_cli_dir /usr/local || exit 1
    if [ ! -e "$out" ] && [ ! -L "$out" ]; then mkdir -m 0755 "$out" || exit 1; fi
    if [ ! -e "$records" ] && [ ! -L "$records" ]; then mkdir -m 0700 "$records" || exit 1; fi
    safe_cli_dir "$out" && safe_cli_dir "$records" && [ "$(stat -c %a "$records")" = 700 ] || exit 1
    for name in hopaxis hopaxis-cli; do
        dst=$out/$name
        record=$records/.installed-$name
        if [ -e "$dst" ] || [ -L "$dst" ] || [ -e "$record" ] || [ -L "$record" ]; then
            [ -f "$dst" ] && [ ! -L "$dst" ] && [ -f "$record" ] && [ ! -L "$record" ] &&
                [ -x "$dst" ] && [ "$(cat "$record")" = "$expected" ] &&
                [ "$(command_digest "$dst")" = "$expected" ] || continue
        else
            tmpbin=$(mktemp "$out/.hopaxis-command.XXXXXXXX") || exit 1
            tmpsum=
            trap 'rm -f "$tmpbin"; if [ -n "$tmpsum" ]; then rm -f "$tmpsum"; fi' EXIT
            tmpsum=$(mktemp "$records/.command.XXXXXXXX") || exit 1
            install -m 0755 "$src" "$tmpbin" && [ "$(command_digest "$tmpbin")" = "$expected" ] || exit 1
            printf '%s\n' "$expected" >"$tmpsum" || exit 1
            ln "$tmpsum" "$record" || exit 1
            if ! ln "$tmpbin" "$dst"; then
                if [ "$record" -ef "$tmpsum" ]; then rm -f "$record"; fi
                exit 1
            fi
        fi
        printf '本机维护命令  %s update  ·  %s uninstall --help\n' "$name" "$name"
        exit 0
    done
    exit 1
)
# End shared host CLI.

# One-time enrollment for an older default Docker installation without a
# supervisor. Only the explicitly requested panel upgrade can enable it.
enroll_old_panel() (
    service=hopaxis-update-hopaxis-panel-controller.service
    home=/var/lib/hopaxis-updates/hopaxis-panel/controller
    file=/opt/hopaxis/compose.yaml
    for dir in /opt /opt/hopaxis /var/lib /var/lib/hopaxis-updates /var/lib/hopaxis-updates/hopaxis-panel; do
        [ ! -L "$dir" ] && { [ ! -e "$dir" ] || { [ -d "$dir" ] && [ "$(stat -c %u "$dir")" = 0 ] &&
          [ "$((0$(stat -c %a "$dir") & 022))" = 0 ]; }; } || fail "宿主路径不安全 $dir"
    done
    [ -d /run/systemd/system ] && [ -S /var/run/docker.sock ] && [ ! -e "$home" ] && [ ! -L "$home" ] &&
        [ ! -e /opt/hopaxis/.env ] && [ ! -L /opt/hopaxis/.env ] &&
        [ "$(systemctl --system show "$service" --property=LoadState --value)" = not-found ] &&
        [ -z "$(systemctl --system show "$service" --property=DropInPaths --value)" ] ||
        fail '仅自动接入标准 systemd 一键面板。已有自定义服务或配置时请先核对，未修改。'
    (checked setup-updates.sh 4194304)
    grep -Fq 'panel_root/supervisor.sha256' "$work/setup-updates.sh" || fail '此发行包不支持独立监管服务。'
    enroll() {
        env -i PATH="$PATH" HOME="$work" sh "$work/setup-updates.sh" docker controller \
            --project hopaxis-panel --file "$file" "$@" </dev/null
    }
    printf '首次接入宿主监管服务需要重建面板容器，将保留数据卷。请确认已核实备份，输入 yes 继续：' >&2
    read -r answer </dev/tty
    [ "$answer" = yes ] || fail '未授权，保留现有面板。'
    mkdir -p "${home%/*}"
    mkdir -m 700 "$home"
    install -m 700 "$work/$binary" "$home/supervisor"
    [ "$(hash "$home/supervisor")" = "$expected" ] || fail '监管程序校验失败。'
    printf '%s\n' "$expected" > "$home/supervisor.sha256"
    enroll --apply
)
verify_release
if [ "$cleanup" = 1 ]; then
    command -v python3 >/dev/null || missing_tool python3
    checked hopaxis-manage-linux.py 4194304
    grep -q '^def cleanup_only(' "$work/hopaxis-manage-linux.py" || fail '请选择支持清理的新版发行包。'
    if [ "$preview" = 1 ]; then
        python3 -I -B "$work/hopaxis-manage-linux.py" cleanup /opt/hopaxis check
    else
        python3 -I -B "$work/hopaxis-manage-linux.py" cleanup /opt/hopaxis </dev/tty
    fi
    exit 0
fi
if [ "$upgrade_panel" = 1 ]; then
    [ -f /opt/hopaxis/.install ] && [ ! -L /opt/hopaxis/.install ] &&
        [ -f /opt/hopaxis/compose.yaml ] && [ ! -L /opt/hopaxis/compose.yaml ] &&
        [ "$(stat -c '%u:%a' /opt/hopaxis)" = 0:700 ] && [ ! -L /opt/hopaxis ] &&
        [ "$(hash /opt/hopaxis/compose.yaml)" = "$(awk 'NF==10{print $10}' /opt/hopaxis/.install)" ] ||
        fail '未发现默认目录的完整一键面板记录。'
    [ -c /dev/tty ] && ( : </dev/tty ) || fail '统一升级需在交互式 SSH 终端复核。'
fi
if [ "$manage_only$tools_only" = 00 ]; then
    checked "$binary" 134217728
    check_elf "$work/$binary"
    if [ "$commands_only" = 1 ]; then
        expected=$(checksum "$binary")
        if [ "$repair_host" = 1 ]; then
            chmod 0700 "$work/$binary"
            # The verified release checks the existing receipt and native
            # service ownership before replacing an older standalone CLI.
            for name in hopaxis hopaxis-cli; do
                dst=/usr/local/bin/$name
                if [ -f "$dst" ] && [ ! -L "$dst" ]; then
                    if [ "$(hash "$dst")" = "$expected" ] && [ -f "/etc/hopaxis/.installed-$name" ]; then break; fi
                    if "$work/$binary" refresh-host-command "$name" </dev/null; then break; fi
                fi
            done
        fi
        install_host_command "$work/$binary" "$expected" ||
            fail '宿主机目录或已有两个命令需人工核对，未覆盖已有程序。'
        if [ "$repair_host" = 1 ]; then
            for name in hopaxis hopaxis-cli; do
                dst=/usr/local/bin/$name
                [ -f "$dst" ] && [ ! -L "$dst" ] && [ -f "/etc/hopaxis/.installed-$name" ] &&
                    [ "$(hash "$dst")" = "$expected" ] && [ "$(cat "/etc/hopaxis/.installed-$name")" = "$expected" ] || continue
                if [ -f /var/lib/hopaxis-updates/hopaxis-panel/controller/supervisor.sha256 ]; then
                    "$dst" update controller --supervisor --yes --version "$version" </dev/null
                elif [ "$upgrade_panel" = 1 ] && [ ! -e /var/lib/hopaxis-updates/hopaxis-panel/controller ]; then
                    enroll_old_panel
                else
                    printf '%s\n' '未检测到独立面板监管服务，已保留现有部署。请参考 docs/update-center.md 核对接入。'
                fi
                "$dst" status
                if [ "$upgrade_panel" = 1 ]; then
                    [ -f /var/lib/hopaxis-updates/hopaxis-panel/controller/supervisor.sha256 ] ||
                        fail '请先迁移原有共享监管服务，未替换原服务或容器。'
                    "$dst" update controller --docker --version "$version" </dev/tty
                fi
                break
            done
        fi
        exit 0
    fi
    mv "$work/$binary" "$work/hopaxis"
fi
if [ "$manage" = 1 ]; then
    command -v python3 >/dev/null || missing_tool python3
    python3 -I -B -c 'import sys; sys.exit(sys.version_info < (3,9))' || fail '管理助手需要 Python 3.9 或更新版本。'
    for file in hopaxis-manage.sh hopaxis-manage-linux.py join-node.sh install.sh install-panel-docker.sh; do
        checked "$file" 4194304
    done
    mv "$work/hopaxis-manage.sh" "$work/hopaxis-manage"
fi
case "$roles" in
    both) roles='controller node' ;;
esac
bbr_unit=0 runtime_files=
for role in $roles; do
    if [ "$role" = node ]; then
        runtime=hopaxis-tools-linux-$arch.tar.gz
        runtime_sum=$(checksum "$runtime") || exit 1
        if [ -n "$runtime_sum" ]; then
            checked "$runtime" 33554432
            runtime_files='ha-musl ha-nginx ha-forwardxwg libcrypto.so.3 libpcre2-8.so.0 libssl.so.3 libz.so.1 NOTICE-runtime'
            tar -xzOf "$work/$runtime" runtime.sha256 >"$work/runtime.sha256"
            for tool in $runtime_files; do
                tar -xzOf "$work/$runtime" "$tool" >"$work/$tool"
                want=$(awk -v n="$tool" '$2==n {if(++i>1 || NF!=2)exit 1;print $1}' "$work/runtime.sha256")
                [ "$(hash "$work/$tool")" = "$want" ] || fail "节点运行组件校验失败 $tool"
                case "$tool" in ha-*) check_elf "$work/$tool" ;; esac
            done
        fi
    fi
    if [ "$init" = systemd ]; then
        if [ "$role" = node ] && [ -n "$(checksum setup-bbr.sh)" ]; then
            checked setup-bbr.sh 262144
            sh "$work/setup-bbr.sh" render-native >"$work/hopaxis-bbr.service"
            bbr_unit=1
        fi
        [ ! -e "/etc/init.d/hopaxis-$role" ] && [ ! -L "/etc/init.d/hopaxis-$role" ] || fail '已有同名 init.d 服务。'
        checked "hopaxis-$role.service"
    else
        python3 -I -B "$work/hopaxis-manage-linux.py" render "$role" "$init" >"$work/hopaxis-$role"
    fi
done
if [ "$drivers" = 1 ]; then
    small=hopaxis-drivers-linux-$arch.tar.gz
    small_sum=$(checksum "$small")
    bundle=hopaxis-offline-linux.tar.gz
    if [ "$version" = dev ]; then bundle=hopaxis-dev-linux.tar.gz; fi
    realm_sum=$(checksum "drivers/$arch/realm")
    bundle_sum=$(checksum "$bundle")
    if [ -n "$small_sum" ] && { [ -z "$offline" ] || [ -f "$offline/$small" ]; } && checked "$small" 134217728; then
        for file in realm gost LICENSE.realm LICENSE.gost; do
            tar -xzOf "$work/$small" "$file" >"$work/$file"
            [ -s "$work/$file" ] || fail "Empty driver file $file"
        done
    elif [ -n "$realm_sum" ]; then
        # Extracted offline tree, or a mirror with a separately trusted file list.
        mkdir -p "$work/drivers/$arch"
        for file in realm gost LICENSE.realm LICENSE.gost; do
            checked "drivers/$arch/$file"
            mv "$work/drivers/$arch/$file" "$work/$file"
        done
    elif { [ -n "$offline" ] || [ -n "$mirrors" ]; } && [ -n "$bundle_sum" ] && checked "$bundle" 536870912; then
        # Original v2 releases list the complete offline archive, not its members.
        for file in realm gost LICENSE.realm LICENSE.gost; do
            tar -xzOf "$work/$bundle" "hopaxis/drivers/$arch/$file" >"$work/$file"
            [ -s "$work/$file" ] || fail "Empty driver file $file"
        done
    else
        [ -z "$offline" ] || fail 'No verified offline drivers found.'
        checked fetch-drivers.sh
        if [ "$mirror_only" = 1 ]; then
            # Older releases have a direct-only helper. Never launch it in this mode.
            grep -Fq -e '--mirror-only' "$work/fetch-drivers.sh" ||
                fail 'Legacy driver helper. Mirror hopaxis-offline-linux.tar.gz for this release.'
            sh "$work/fetch-drivers.sh" "$arch" "$work" --mirror-only </dev/null
        else
            sh "$work/fetch-drivers.sh" "$arch" "$work" </dev/null
        fi
    fi
    check_elf "$work/realm"
    check_elf "$work/gost"
fi

if transport_tools; then
    [ "$roles" = node ] || [ "$roles" = 'controller node' ] || [ "$tools_only" = 1 ] || fail '安装传输组件需选择 node、both 或 --tools-only。'
    if [ "$tools_only" = 1 ]; then
        if [ "$init" = systemd ]; then service_path=/etc/systemd/system/hopaxis-node.service
        else service_path=/etc/init.d/hopaxis-node; fi
        marker=/etc/hopaxis/.installed-${service_path##*/}
        [ -f "$service_path" ] && [ ! -L "$service_path" ] && [ -f "$marker" ] && [ ! -L "$marker" ] &&
            [ "$(hash "$service_path")" = "$(cat "$marker")" ] || fail '请先安装受管 Node 服务或随 node 一起安装 FXP。'
    fi
fi
if selected forwardxwg; then
    bundle_wg=hopaxis-forwardxwg-linux.tar.gz
    checked "$bundle_wg" 33554432
    tar -xzOf "$work/$bundle_wg" "forwardxwg/bin/forwardxwg-$arch" >"$work/forwardxwg"
    check_elf "$work/forwardxwg"
    wg_sha=$(hash "$work/forwardxwg")
    tar -xzOf "$work/$bundle_wg" forwardxwg/SHA256SUMS >"$work/wg-sums"
    [ "$wg_sha" = "$(awk -v n="bin/forwardxwg-$arch" '$2==n{print $1}' "$work/wg-sums")" ] ||
        fail '独立适配器与组件内层摘要不一致。'
    printf '%s\n' HOPAXIS_FORWARDXWG=/usr/local/lib/hopaxis/forwardxwg "HOPAXIS_FORWARDXWG_SHA256=$wg_sha" HOPAXIS_ALLOW_FORWARDXWG=1 >"$work/forwardxwg.env"
    printf '%s\n' '[Service]' 'EnvironmentFile=/etc/hopaxis/forwardxwg.env' >"$work/61-forwardxwg.conf"
fi
if selected fxp; then
    if [ "$fxp_release" = 1 ]; then
        source_fxp=forwardx-fxp-linux-$arch
        if [ -n "$offline" ]; then
            [ -f "$offline/$source_fxp" ] && [ ! -L "$offline/$source_fxp" ] || fail "离线目录缺少 $source_fxp"
            cp -- "$offline/$source_fxp" "$work/fxp"
        else
            download "forwardx/v2.3.314/$source_fxp" "https://github.com/poouo/Forwardx/releases/download/v2.3.314/$source_fxp" "$fxp_sha" "$work/fxp" 16777216
        fi
    else
        cp -- "$fxp" "$work/fxp"
    fi
    [ "$(hash "$work/fxp")" = "$fxp_sha" ] || fail 'FXP 摘要不符。'
    check_elf "$work/fxp"
    printf '%s\n' HOPAXIS_FXP=/usr/local/lib/hopaxis/fxp "HOPAXIS_FXP_SHA256=$fxp_sha" HOPAXIS_FXP_TRUSTED_PEERS=yes >"$work/fxp.env"
    printf '%s\n' '[Service]' 'EnvironmentFile=/etc/hopaxis/fxp.env' >"$work/60-fxp.conf"
fi
install_packages() (
    set --
    if command -v apt-get >/dev/null; then
        if selected nginx; then set -- nginx libnginx-mod-stream; fi
        if selected socat; then set -- "$@" socat; fi
        DEBIAN_FRONTEND=noninteractive apt-get -y --no-remove install "$@" </dev/null
    elif command -v apk >/dev/null; then
        if selected nginx; then set -- nginx nginx-mod-stream; fi
        if selected socat; then set -- "$@" socat; fi
        apk add "$@" </dev/null
    elif command -v dnf >/dev/null; then
        if selected nginx; then set -- nginx nginx-mod-stream; fi
        if selected socat; then set -- "$@" socat; fi
        dnf -y install "$@" </dev/null
    else fail '请用本机可信软件源预装对应工具后重试。'; fi
)
# Shared systemd ownership check. A missing /etc unit may still be supplied
# by a package, a generator or another unit search path. Never mask it.
guard_unit() (
    service=hopaxis-$1.service
    target=/etc/systemd/system/$service
    record=/etc/hopaxis/.installed-$service
    [ ! -L "$target" ] && [ ! -L "$record" ] && [ ! -L "$target.d" ] ||
        fail "$service 存在链接、屏蔽或异常安装记录，请先核实。"
    if [ -e "$target" ]; then
        [ -f "$target" ] && [ -f "$record" ] && [ "$(hash "$target")" = "$(cat "$record")" ] ||
            fail "$service 未由本安装器管理或已被修改，拒绝覆盖。"
    else
        for place in /etc/systemd/system.control /etc/systemd/system.attached \
            /run/systemd/system.control /run/systemd/transient /run/systemd/system /run/systemd/system.attached \
            /run/systemd/generator.early /run/systemd/generator /run/systemd/generator.late \
            /usr/local/lib/systemd/system /usr/lib/systemd/system /lib/systemd/system; do
            for existing in "$place/$service" "$place/$service.d"; do
                [ ! -e "$existing" ] && [ ! -L "$existing" ] || fail "已有同名服务或覆盖项 $existing，拒绝遮蔽。"
            done
        done
        if [ -e "$target.d" ] && [ ! -f "$record" ]; then
            fail "$service 存在无安装记录的覆盖目录，拒绝接管。"
        fi
    fi
    [ -d /run/systemd/system ] || exit 0
    loaded=$(systemctl --system show "$service" --property=LoadState --value) || fail "无法核对 $service 状态。"
    fragment=$(systemctl --system show "$service" --property=FragmentPath --value) || fail "无法核对 $service 来源。"
    case "$loaded" in
        not-found) [ -z "$fragment" ] || fail "$service 来源不明，拒绝接管。" ;;
        loaded) [ "$fragment" = "$target" ] && [ -f "$record" ] || fail "$service 已从其他位置加载，拒绝遮蔽。" ;;
        *) fail "$service 已屏蔽、加载失败或状态不明，拒绝覆盖。" ;;
    esac
    if [ ! -e "$target" ]; then
        state=$(systemctl --system show "$service" --property=ActiveState --value) || fail "无法确认 $service 是否停止。"
        case "$state" in inactive|failed) ;; *) fail "$service 仍在运行，请保留原机服务并人工核对。" ;; esac
    fi
)
# End shared systemd ownership check.

# Validate the entire update before replacing any file. A local edit must
# never be silently overwritten, even when --upgrade is explicitly supplied.
config=/etc/hopaxis
[ ! -L "$config" ] || fail "$config is a symlink."
if [ "$init" = systemd ]; then
    for role in $roles; do guard_unit "$role"; done
    if [ "$bbr_unit" = 1 ]; then guard_unit bbr; fi
    if [ "$tools_only" = 1 ] && transport_tools; then guard_unit node; fi
fi
if [ ! -d "$config" ]; then install -d -m 0700 "$config"; fi
[ "$(stat -c '%u:%a' "$config")" = 0:700 ] || fail "$config must be root-owned, mode 0700."
mkdir "$work/checks" "$work/previous"
change=0
component() {
    src=$1
    target=$2/$1
    record=$config/.installed-$1
    if [ "$stage" = check ]; then
        [ ! -L "$2" ] && [ ! -L "$target" ] && [ ! -L "$record" ] || fail "Refusing symlink $target or its installation metadata."
        digest=$(hash "$work/$src")
        [ "${#digest}" -eq 64 ] || fail "Cannot checksum $src"
        if [ -e "$target" ]; then
            [ -f "$target" ] && [ -f "$record" ] && [ "$(hash "$target")" = "$(cat "$record")" ] || fail "Unmanaged or edited file $target. Review before installing."
            if [ "$(cat "$record")" = "$digest" ]; then return; fi
            [ "$upgrade" = 1 ] || fail "$target differs from this release. Stop both HopAxis roles and use --upgrade."
            cp "$record" "$work/previous/$src"
            change=1
        elif [ -e "$record" ]; then
            [ -f "$record" ] || fail "Invalid installation metadata for $target"
            [ "$(cat "$record")" = "$digest" ] || [ "$upgrade" = 1 ] ||
                fail "Missing $target belongs to another release. Repair from the original release."
        fi
        printf '%s\n' "$digest" >"$work/checks/$src"
    elif [ -e "$work/checks/$src" ]; then
        if [ ! -d "$2" ]; then install -d -m 0755 "$2"; fi
        staged=$(mktemp "$2/.hopaxis-XXXXXXXX")
        install -m "$3" "$work/$src" "$staged"
        if [ -f "$work/previous/$src" ]; then
            [ -f "$target" ] && [ ! -L "$target" ] && [ "$(hash "$target")" = "$(cat "$work/previous/$src")" ] ||
                fail "Installation target changed during upgrade: $target"
            mv -f "$staged" "$target"
        else
            # Never clobber a new file that appeared after preflight.
            [ ! -e "$target" ] && [ ! -L "$target" ] && ln "$staged" "$target" ||
                fail "Installation target appeared after preflight: $target"
            rm -f "$staged"
        fi
        staged=$(mktemp "$config/.record-XXXXXXXX")
        install -m 0600 "$work/checks/$src" "$staged"
        mv -f "$staged" "$record"
        staged=
        printf 'Installed %s\n' "$target"
    fi
}
components() {
    if [ "$manage_only$tools_only" = 00 ]; then component hopaxis /usr/local/bin 0755; fi
    if [ "$manage" = 1 ]; then
        component hopaxis-manage /usr/local/bin 0755
        for file in hopaxis-manage-linux.py join-node.sh install.sh install-panel-docker.sh; do
            component "$file" /usr/local/lib/hopaxis 0755
        done
    fi
    if [ -n "$runtime_files" ]; then
        [ ! -L /usr/local/lib/hopaxis ] && [ ! -L /usr/local/lib ] || fail '运行组件父目录不能为符号链接。'
        for tool in $runtime_files runtime.sha256; do
            case "$tool" in ha-*) perm=0755 ;; *) perm=0644 ;; esac
            component "$tool" /usr/local/lib/hopaxis/runtime "$perm"
        done
    fi
    if [ "$bbr_unit" = 1 ]; then component hopaxis-bbr.service /etc/systemd/system 0644; fi
    for role in $roles; do
        if [ "$init" = systemd ]; then component "hopaxis-$role.service" /etc/systemd/system 0644
        else component "hopaxis-$role" /etc/init.d 0755; fi
    done
    if selected forwardxwg; then
        component forwardxwg /usr/local/lib/hopaxis 0755
        component hopaxis-forwardxwg-linux.tar.gz /usr/local/lib/hopaxis 0644
        component forwardxwg.env /etc/hopaxis 0600
        if [ "$init" = systemd ]; then component 61-forwardxwg.conf /etc/systemd/system/hopaxis-node.service.d 0644; fi
    fi
    if selected fxp; then
        component fxp /usr/local/lib/hopaxis 0755
        component fxp.env /etc/hopaxis 0600
        if [ "$init" = systemd ]; then component 60-fxp.conf /etc/systemd/system/hopaxis-node.service.d 0644; fi
    fi
    if [ "$drivers" = 1 ]; then
        for file in realm gost; do
            component "$file" /usr/local/lib/hopaxis 0755
            component "LICENSE.$file" /usr/local/lib/hopaxis 0644
        done
    fi
}
stage=check
components
# A supervisor can pin the installed launcher as its running or rollback
# version. Replacing it behind the supervisor breaks its startup proof.
if [ -f "$work/checks/hopaxis" ] && { [ ! -f "$config/.installed-hopaxis" ] ||
    [ "$(cat "$config/.installed-hopaxis")" != "$(cat "$work/checks/hopaxis")" ]; }; then
    for state_dir in /var/lib/hopaxis /var/lib/private/hopaxis; do
        for journal in "$state_dir/node/update.json" "$state_dir/controller/controller-updates/private/journal.json"; do
            [ ! -e "$journal" ] && [ ! -L "$journal" ] || fail '发现原生受管更新记录，请使用更新中心或按受管恢复流程核对引导程序。'
        done
    done
fi
if [ "$change" = 1 ]; then
    for proc in /proc/[0-9]*/exe; do
        if [ "$proc" -ef /usr/local/bin/hopaxis ]; then fail 'Stop the running HopAxis processes before upgrading.'; fi
    done
    if [ -d /run/systemd/system ]; then
        for unit in hopaxis-controller.service hopaxis-node.service; do
            state=$(systemctl show "$unit" --property=ActiveState --value)
            case "$state" in inactive|failed) ;; *) fail "Stop $unit before upgrading." ;; esac
        done
    fi
fi
if [ "$init" = systemd ]; then
    for role in $roles; do guard_unit "$role"; done
    if [ "$bbr_unit" = 1 ]; then guard_unit bbr; fi
    if [ "$tools_only" = 1 ] && transport_tools; then guard_unit node; fi
fi
if [ "$packages" = 1 ]; then install_packages; fi
if selected nginx; then
    command -v nginx >/dev/null || missing_tool nginx
    flags=$(nginx -V 2>&1) || fail '缺少 nginx，请预装或授权 --packages。'
    case " $flags " in
        *' --with-stream '*) ;;
        *' --with-stream=dynamic '*)
            found=0
            for module in /usr/lib/nginx/modules /usr/lib64/nginx/modules /usr/local/nginx/modules; do
                if [ -f "$module/ngx_stream_module.so" ]; then found=1; fi
            done
            [ "$found" = 1 ] || fail 'Nginx 缺少 ngx_stream_module.so。' ;;
        *) fail 'Nginx 未编入 Stream。' ;;
    esac
    printf 'Nginx Stream 可用 %s\n' "$(command -v nginx)"
fi
if selected socat; then
    command -v socat >/dev/null || missing_tool socat
    flags=$(socat -V 2>&1) || fail '缺少 socat，请预装或授权 --packages。'
    printf '%s\n' "$flags" | grep -Fq 'define WITH_TCP 1' || fail 'socat 缺少 TCP 支持。'
    printf 'socat 可用 %s\n' "$(command -v socat)"
fi

if [ "$init" = openrc ] || [ "$init" = sysv ]; then
    for role in $roles; do python3 -I -B "$work/hopaxis-manage-linux.py" prepare "$role" "$init"; done
fi
# Only a fresh standard controller can receive the default grant. An
# existing env, an HA configuration, an opt-out or any override wins.
grant_controller=0
controller_unit=/etc/systemd/system/hopaxis-controller.service
case " $roles " in
    *" controller "*)
        if [ "$init" = systemd ] && [ "$lite" = 0 ] && [ "$auto_update" = 1 ] &&
           [ -z "${HOPAXIS_HA_ID:-}${HOPAXIS_UPDATE_BRIDGE:-}" ] &&
           [ ! -e "$controller_unit" ] && [ ! -e "$controller_unit.d" ] &&
           [ ! -e "$config/.installed-hopaxis-controller.service" ] &&
           [ ! -e "$config/controller.env" ] && [ ! -L "$config/controller.env" ] &&
           [ ! -e /var/lib/hopaxis/controller ] && [ ! -L /var/lib/hopaxis/controller ] &&
           [ ! -e /var/lib/private/hopaxis/controller ]; then
            grant_controller=1
        fi ;;
esac
stage=install
components
if [ "$grant_controller" = 1 ]; then
    mkdir -m 0755 "$controller_unit.d"
    staged=$(mktemp "$controller_unit.d/.updates.XXXXXXXX")
    printf '%s\n' '[Service]' 'Environment=HOPAXIS_ALLOW_UPDATES=1' 'KillMode=mixed' >"$staged"
    chmod 0644 "$staged"
    ln "$staged" "$controller_unit.d/90-hopaxis-updates.conf"
    rm -f "$staged"
    staged=
    printf '%s\n' '已启用面板更新服务，仅在管理员确认后升级或回滚。'
fi
if [ "$manage" = 1 ]; then printf '%s\n' '已安装全局命令 hopaxis-manage menu。'; fi
if [ -d /run/systemd/system ] && { [ -n "$roles" ] || transport_tools; }; then systemctl daemon-reload; fi
if [ "$manage_only$tools_only" != 00 ]; then printf '%s\n' '所选维护已完成，不自动重启服务。'; exit 0; fi
printf '已安装 HopAxis %s (%s)，服务尚未启动。手动配置请参阅离线包 docs/linux.md。\n' "$version" "$arch"
