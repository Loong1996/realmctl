#!/bin/sh
# Public GitHub bootstrap for a new node. The final call is deliberately last:
# a truncated curl pipe must not start installation or consume credentials.
hopaxis_install_node() (
    set +x +v +a
    set -efu
    umask 077
    PATH=/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin
    LC_ALL=C
    export PATH LC_ALL
    unset CDPATH BASH_ENV ENV HOPAXIS_PANEL_CA HOPAXIS_PANEL_ORIGIN
    fail() { printf '%s\n' "$*" >&2; exit 1; }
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
    usage() {
        printf '%s\n' \
          'sh install-node.sh native|docker [--controller https://面板:9800] [--id 节点ID] [--fingerprint 公钥指纹]' \
          '默认原生安装。docker 默认使用 Compose，可加 --standalone 改为独立容器。' \
          '仅用于可访问 GitHub 的 Linux 新机，自动检测架构、核对发行清单。' \
          '可选 --drivers（原生）、--proxy（管理代理）。令牌只能在终端隐藏输入。'
    }
    mode=native
    case ${1:-} in
        native|docker) mode=$1; shift ;;
        -h|--help) usage; exit 0 ;;
    esac
    controller= id= fingerprint= drivers=0 proxy=0 standalone=0 seen=
    while [ "$#" -gt 0 ]; do
        case " $seen " in *" $1 "*) fail '请勿重复指定选项。' ;; esac
        seen="$seen $1"
        case "$1" in
            --controller|--id|--fingerprint)
                [ "$#" -ge 2 ] && [ -n "$2" ] || fail '选项缺少值。'
                case "$1" in
                    --controller) controller=$2 ;;
                    --id) id=$2 ;;
                    --fingerprint) fingerprint=$2 ;;
                esac
                shift ;;
            --drivers) drivers=1 ;;
            --proxy) proxy=1 ;;
            --standalone) standalone=1 ;;
            *) usage >&2; exit 2 ;;
        esac
        shift
    done
    [ "$mode" = docker ] || [ "$standalone" = 0 ] || fail '--standalone 只适用于 Docker。'
    [ "$mode" = native ] || [ "$drivers" = 0 ] || fail 'Docker 镜像已内置驱动。'
    [ "${HOPAXIS_MIRROR_ONLY:-0}" = 0 ] && [ -z "${HOPAXIS_MIRRORS:-}${HOPAXIS_SUMS_FILE:-}" ] ||
        fail '本机指定了镜像、离线清单或禁用回源。请用面板生成对应的镜像或离线接入命令。'
    for tool in curl sha256sum mktemp awk grep uname id cat rm rmdir; do command -v "$tool" >/dev/null || missing_tool "$tool"; done
    version=${HOPAXIS_VERSION:-v2.18.1}
    pin=${HOPAXIS_SUMS_SHA256:-}
    case "$version" in *[!v0-9.]*) fail '发布版本无效。' ;; esac
    printf '%s\n' "$version" | grep -Eq '^v2\.(0|[1-9][0-9]{0,3})\.(0|[1-9][0-9]{0,3})$' || fail '需要 v2.x.y 正式版。'
    digest() {
        case "$1" in ''|*[!a-f0-9]*) return 1 ;; esac
        [ "${#1}" = 64 ]
    }
    [ -z "$pin" ] || digest "$pin" || fail '指定的清单摘要无效。'
    [ "$(uname -s)" = Linux ] && [ "$(id -u)" = 0 ] || fail '请在 Linux 新节点上用 root 运行。'
    case $(uname -m) in x86_64|amd64|aarch64|arm64|armv7l|armv7) ;; *) fail '仅支持 amd64、arm64、armv7。' ;; esac
    [ -t 2 ] && ( : </dev/tty ) 2>/dev/null || fail '请在交互式 SSH 终端运行，不要把令牌通过管道传入。'
    exec </dev/tty
    if [ -z "$controller" ]; then printf '节点可达的面板地址（如 https://panel.example.com:9800） ' >&2; IFS= read -r controller; fi
    if [ -z "$id" ]; then printf '面板中的节点 ID ' >&2; IFS= read -r id; fi
    if [ -z "$fingerprint" ]; then printf '接入向导中的控制器公钥指纹（完整 64 位） ' >&2; IFS= read -r fingerprint; fi
    controller=${controller%/}
    case "$controller" in *[!A-Za-z0-9.:/\[\]-]*) fail '管理地址只能包含 HTTPS 主机和端口。' ;; esac
    case "$controller" in https://?*) ;; *) fail '管理地址需以 https:// 开头。' ;; esac
    case "$id" in ''|[-_.]*|*[!A-Za-z0-9_.-]*) fail '节点 ID 无效。' ;; esac
    [ "${#id}" -le 64 ] && digest "$fingerprint" || fail '请核对节点 ID 与完整公钥指纹。'
    set -- "$mode" --controller "$controller" --id "$id" --fingerprint "$fingerprint"
    if [ "$mode" = docker ] && [ "$standalone" = 0 ]; then set -- "$@" --compose; fi
    if [ "$drivers" = 1 ]; then set -- "$@" --drivers; fi
    if [ "$proxy" = 1 ]; then set -- "$@" --proxy; fi

    work=$(mktemp -d /tmp/hopaxis-join.XXXXXXXX)
    trap 'rm -f "$work/pin" "$work/SHA256SUMS" "$work/join-node.sh"; rmdir "$work" 2>/dev/null || :' EXIT
    trap 'exit 1' INT HUP TERM
    cd "$work"
    download() {
        curl -q -fsSL --globoff --proto '=https' --proto-redir '=https' --max-redirs "$4" \
            --retry 2 --connect-timeout 10 --max-time 60 --max-filesize "$3" "$1" -o "$2" ||
            fail "无法从 GitHub 获取 $2，请检查网络或改用面板缓存。"
    }
    printf '正在核验 HopAxis %s · %s\n' "$version" "$mode" >&2
    if [ -z "$pin" ]; then
        download "https://raw.githubusercontent.com/Loong1996/HopAxis/main/scripts/release-pins/$version.sha256" pin 128 0
        pin=$(cat pin)
        digest "$pin" || fail '官方尚未发布有效的同版清单摘要，请稍后重试。'
    fi
    base=https://github.com/Loong1996/HopAxis/releases/download/$version
    download "$base/SHA256SUMS" SHA256SUMS 1048576 4
    printf '%s  SHA256SUMS\n' "$pin" | sha256sum -c - >/dev/null || fail '发行清单摘要不符，已停止。'
    script=$(awk '$2=="join-node.sh"{if(++n>1||NF!=2)exit 1;print $1}END{if(n!=1)exit 1}' SHA256SUMS) &&
        digest "$script" || fail '发行清单缺少唯一有效的接入脚本。'
    download "$base/join-node.sh" join-node.sh 1048576 4
    printf '%s  join-node.sh\n' "$script" | sha256sum -c - >/dev/null || fail '接入脚本摘要不符，已停止。'
    export HOPAXIS_VERSION="$version" HOPAXIS_SUMS_SHA256="$pin" HOPAXIS_SUMS_FILE="$work/SHA256SUMS"
    export HOPAXIS_MIRROR_ONLY=0 HOPAXIS_MIRRORS=
    sh ./join-node.sh "$@"
)

hopaxis_install_node "$@"
