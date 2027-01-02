#!/bin/sh
# Start only a verified, fixed Node deployment. Never source user files or
# expose enrollment credentials in arguments, environment or on disk.
set +x +v +a
set -eu
umask 077
PATH=/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin
LC_ALL=C
export PATH LC_ALL
# A caller may narrow the defaults. Never inherit an action list or digest.
kernel_grant=0 relay_grant=0
if [ "${HOPAXIS_ALLOW_KERNELS-1}" = 1 ]; then kernel_grant=1; fi
if [ "${HOPAXIS_ALLOW_MANAGEMENT_RELAYS-1}" = 1 ]; then relay_grant=1; fi
unset CDPATH ENV BASH_ENV DOCKER_CONTEXT DOCKER_HOST DOCKER_CONFIG DOCKER_CERT_PATH DOCKER_TLS_VERIFY DOCKER_TLS \
    DOCKER_API_VERSION DOCKER_DEFAULT_PLATFORM DOCKER_AUTH_CONFIG \
    DBUS_SYSTEM_BUS_ADDRESS SYSTEMD_BUS_ADDRESS SYSTEMD_HOST SYSTEMD_MACHINE \
    SYSTEMD_OFFLINE SYSTEMD_UNIT_PATH SYSTEMD_PAGER SYSTEMD_EDITOR secret join_ticket join_lease \
    HOPAXIS_ALLOW_KERNELS HOPAXIS_KERNEL_ACTIONS HOPAXIS_KERNEL_MANIFEST HOPAXIS_ALLOW_MANAGEMENT_RELAYS
DOCKER_HOST=unix:///var/run/docker.sock
export DOCKER_HOST

fail() { printf '%s\n' "$*" >&2; exit 1; }
usage() {
    printf '%s\n' \
        'sh join-node.sh native|docker --id ID --controller https://主机:端口 --fingerprint SHA256' \
        '已授权的 TCP 管理中继可用 --controller tcp://前置:端口，仅支持单节点令牌。' \
        'sh join-node.sh retry|repair|upgrade' \
        '选项  --compose（仅 Docker 新机）、--proxy（隐藏输入管理代理）' \
        '      --init auto|systemd|openrc|sysv、--manage（同时安装全局管理命令）' \
        '      --tools realm,gost,nginx,socat（原生，系统包预装）、--panel-first（面板优先且禁止回源）' \
        '      --mirror HTTPS根地址[,备用地址]（仅自控镜像，禁回源）' \
        '      --drivers（原生安装 Realm 和 GOST）、--offline 发布目录' \
        '      --announce-address 业务地址 [--name 名称]（仅批量发现）' \
        '      --kernel-actions install,upgrade,remove（只授予所列操作，绑定本次可信清单）' \
        '      --allow-management-relays（授权本机可担任管理中继前置，另需面板批准具体路径）' \
        '      --one-paste auto|direct|wss --scope <安装复核值> 仅限面板生成的私有输入' \
        '      --automated（仅经授权的专用 SSH 管道，禁用交互终端）' \
        '在线指定 HOPAXIS_VERSION、HOPAXIS_SUMS_SHA256、HOPAXIS_MIRRORS（逗号分隔的 HTTPS 根目录）。' \
        '默认仅用指定来源。正式版经授权设置 HOPAXIS_MIRROR_ONLY=0 可回源。' \
        '重新粘贴相同命令可继续本机未完成的登记。retry、repair、upgrade 用于已停机的原生服务。'
}
mode=${1:-}
case "$mode" in
    -h|--help|'') usage; exit 0 ;;
    native|docker|retry|repair|upgrade) shift ;;
    *) usage >&2; exit 2 ;;
esac
one_paste= scope= expected_key= recover_join=0 migrate=0 restoring=0
id= controller= fingerprint= offline= proxy=0 drivers=0 compose=0 automated=0 announce= name=
kernel_actions= allow_relays=0 init=auto tools= manage=0 panel_first=0
allow_bbr=0 persist_bbr=0 bbr_env=0 node_defaults=0 image_bridge=0
if [ "${HOPAXIS_ALLOW_BBR-1}" = 1 ]; then allow_bbr=1; fi
if [ "${HOPAXIS_ALLOW_BBR_PERSIST-1}" = 1 ]; then persist_bbr=1; fi
normalize_actions() {
    case "$1" in ''|,*|*,|*,,*|*[!a-z,]*) return 1 ;; esac
    result=
    for operation in install upgrade remove; do
        case ",$1," in *",$operation,"*) result=${result:+$result,}$operation ;; esac
    done
    # Exactly the known subset must account for the entire input. This also
    # rejects duplicates and pins one unambiguous order for the retry journal.
    [ "${#result}" = "${#1}" ] || return 1
    printf '%s\n' "$result"
}
seen=
while [ "$#" -gt 0 ]; do
    case " $seen " in *" $1 "*) fail '请勿重复指定选项。' ;; esac
    seen="$seen $1"
    case "$1" in
        --one-paste|--scope|--expected-key|--id|--controller|--fingerprint|--offline|--announce-address|--name|--kernel-actions|--init|--tools|--mirror)
            [ "$#" -ge 2 ] && [ -n "$2" ] || fail '选项缺少值。'
            case "$1" in
                --one-paste) one_paste=$2 ;;
                --scope) scope=$2 ;;
                --expected-key) expected_key=$2 ;;
                --id) id=$2 ;;
                --init) init=$2 ;;
                --tools) tools=$2 ;;
                --mirror) HOPAXIS_MIRRORS=$2 HOPAXIS_MIRROR_ONLY=1; export HOPAXIS_MIRRORS ;;
                --controller) controller=$2 ;;
                --fingerprint) fingerprint=$2 ;;
                --announce-address) announce=$2 ;;
                --name) name=$2 ;;
                --kernel-actions) kernel_actions=$(normalize_actions "$2") || fail '内核授权只允许 install、upgrade、remove，以英文逗号分隔且不能重复。' ;;
                --offline)
                    case "$2" in *[[:cntrl:]]*) fail '离线目录不能含控制字符。' ;; esac
                    offline=$(cd -P -- "$2" && pwd -P) || fail '无法打开离线目录。' ;;
            esac
            shift ;;
        --proxy) proxy=1 ;;
        --drivers) drivers=1 ;;
        --panel-first) panel_first=1 ;;
        --manage) manage=1 ;;
        --automated) automated=1 ;;
        --recover-join) recover_join=1 ;;
        --allow-management-relays) allow_relays=1 ;;
        --compose) [ "$mode" = docker ] || fail '--compose 仅限 Docker 新机安装。'; compose=1 ;;
        *) fail '未知选项。令牌和代理只能在提示后输入。' ;;
    esac
    shift
done
hex() { [ "${#1}" -eq 64 ] || return 1; case "$1" in *[!0-9a-fA-F]*) return 1 ;; esac; }
valid_id() {
    case "$1" in ''|[!a-zA-Z0-9]*|*[!a-zA-Z0-9_.-]*) return 1 ;; esac
    [ "${#1}" -le 64 ]
}
feature() {
    if [ "$2" = 1 ]; then printf '%s=1\n' "$1"; else printf '%s=0\n' "$1"; fi
}
# The generated file has a fixed grammar and contains no credentials. An
# interrupted join always reuses the original root-owned permission snapshot.
write_features() {
    if [ "${HOPAXIS_INGRESS_PORTS+x}" = x ]; then
        case $HOPAXIS_INGRESS_PORTS in *[!tcpud0-9/,]*) fail '请按 tcp/端口,udp/端口 填写入站范围。' ;; esac
        [ "${#HOPAXIS_INGRESS_PORTS}" -le 4096 ] || fail '本机入站端口范围过长。'
        printf 'HOPAXIS_INGRESS_PORTS=%s\n' "$HOPAXIS_INGRESS_PORTS"
    fi
    if [ "${HOPAXIS_MANAGED_WG_PEERS+x}" = x ]; then
        case $HOPAXIS_MANAGED_WG_PEERS in *[!0-9a-fA-F.:/,]*) fail '请用逗号分隔 WireGuard 对端的 IP 或 CIDR。' ;; esac
        [ "${#HOPAXIS_MANAGED_WG_PEERS}" -le 4096 ] || fail '本机专网对端范围过长。'
        printf 'HOPAXIS_MANAGED_WG_PEERS=%s\n' "$HOPAXIS_MANAGED_WG_PEERS"
    fi
    feature HOPAXIS_ALLOW_SUPPORT "${HOPAXIS_ALLOW_SUPPORT-1}"
    feature HOPAXIS_ALLOW_STREAM "${HOPAXIS_ALLOW_STREAM-1}"
    feature HOPAXIS_ALLOW_MANAGED_WG "${HOPAXIS_ALLOW_MANAGED_WG-1}"
    feature HOPAXIS_ALLOW_FORWARDXWG "${HOPAXIS_ALLOW_FORWARDXWG-1}"
    feature HOPAXIS_ALLOW_MIMIC "${HOPAXIS_ALLOW_MIMIC-1}"
    feature HOPAXIS_ALLOW_INGRESS "${HOPAXIS_ALLOW_INGRESS-1}"
    feature HOPAXIS_ENABLE_NFT "${HOPAXIS_ENABLE_NFT-1}"
    feature HOPAXIS_ENABLE_IPTABLES "${HOPAXIS_ENABLE_IPTABLES-1}"
    feature HOPAXIS_ALLOW_KERNELS "$kernel_grant"
    feature HOPAXIS_ALLOW_MANAGEMENT_RELAYS "$relay_grant"
    if [ "${HOPAXIS_ALLOW_UPDATES-1}" != 1 ]; then printf '%s\n' 'HOPAXIS_ALLOW_UPDATES=0'; fi
    if [ "$image_bridge" = 1 ]; then printf '%s\n' 'HOPAXIS_UPDATE_BRIDGE=/run/hopaxis-update'; fi
    if [ "$kernel_grant" = 1 ]; then printf 'HOPAXIS_KERNEL_MANIFEST=%s\n' "$HOPAXIS_SUMS_SHA256"; fi
}
verify_features() {
    regular "$journal/features"
    awk -F= -v pin="$(cat "$journal/manifest")" '
      NF!=2 || seen[$1]++ {exit 1}
      /^HOPAXIS_(ALLOW_(SUPPORT|STREAM|MANAGED_WG|FORWARDXWG|MIMIC|INGRESS|KERNELS|MANAGEMENT_RELAYS)|ENABLE_(NFT|IPTABLES))=[01]$/ {
          n++; if($1=="HOPAXIS_ALLOW_KERNELS") k=$2; next}
      $1=="HOPAXIS_INGRESS_PORTS" && length($2)<=4096 && $2~/^[tcpud0-9\/,]*$/ {next}
      $1=="HOPAXIS_MANAGED_WG_PEERS" && length($2)<=4096 && $2~/^[0-9a-fA-F.:\/,]*$/ {next}
      /^HOPAXIS_ALLOW_UPDATES=0$/ {disabled=1;next}
      $0=="HOPAXIS_UPDATE_BRIDGE=/run/hopaxis-update" {bridge=1;next}
      $1=="HOPAXIS_KERNEL_MANIFEST" && $2==pin && length(pin)==64 && pin~/^[0-9a-f]+$/ {digest=1;next}
      {exit 1}
      END{if(n!=10 || digest+0!=k+0 || (bridge && disabled))exit 1}
    ' "$journal/features" || fail '节点本机授权记录不完整或与清单不符。'
    node_defaults=1
    if grep -Fxq 'HOPAXIS_UPDATE_BRIDGE=/run/hopaxis-update' "$journal/features"; then
        [ "$mode" = docker ] && [ "$compose" = 1 ] && [ "$version" != dev ] || fail '更新服务与安装角色不符。'
        image_bridge=1
    fi
}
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
for tool in awk cat cp cut date df flock grep install ln mkdir mktemp mv od rm sed sh sleep stat tr wc; do
    command -v "$tool" >/dev/null 2>&1 || missing_tool "$tool"
done
command -v sha256sum >/dev/null 2>&1 || command -v shasum >/dev/null 2>&1 || missing_tool sha256sum

# Business addresses have no brackets or ports. Management IPv6 hosts use
# brackets. Reject malformed literals and shell / config delimiters locally.
valid_host() {
    case "$1" in ''|*[!a-zA-Z0-9.:-]*) return 1 ;; esac
    printf '%s\n' "$1" | awk '
        /:/ {
            if ($0 ~ /^[0:]+$/ || $0 ~ /[^a-fA-F0-9:]/ || $0 ~ /:::/ || $0 ~ /^:[^:]/ || $0 ~ /[^:]:$/) exit 1
            n=split($0,a,":")
            for(i=1;i<=n;i++) {if(length(a[i])>4) exit 1; if(a[i]!="") groups++}
            if (gsub(/::/,"!") ? (index(substr($0,index($0,"!")+1),"!") || groups>=8) : groups!=8) exit 1
            next
        }
        /^[0-9.]+$/ {
            if (split($0,a,".")!=4 || $0=="0.0.0.0" || $0=="255.255.255.255") exit 1
            for(i=1;i<=4;i++) if(a[i]=="" || a[i] ~ /^0[0-9]/ || a[i]+0>255) exit 1
            next
        }
        {
            sub(/\.$/,"")
            if (length($0)>253) exit 1
            n=split($0,a,".")
            for(i=1;i<=n;i++) if(!length(a[i]) || length(a[i])>63 || a[i] ~ /^-|-$/) exit 1
        }'
}
valid_origin() (
    case "$1" in https://*) endpoint=${1#https://} ;; *) exit 1 ;; esac
    case "$endpoint" in *[[:space:][:cntrl:]]*) exit 1 ;; esac
    case "$endpoint" in
        \[*\]) ;;
        *:*)
            port=${endpoint##*:}
            case "$port" in ''|*[!0-9]*) exit 1 ;; esac
            [ "${#port}" -le 5 ] && [ "$port" -ge 1 ] && [ "$port" -le 65535 ] || exit 1
            endpoint=${endpoint%:*} ;;
    esac
    case "$endpoint" in
        \[*:*\]) endpoint=${endpoint#\[}; endpoint=${endpoint%\]} ;;
        *:*) exit 1 ;;
    esac
    valid_host "$endpoint"
)
case "$mode" in
    native|docker)
        valid_id "$id" || fail '节点 ID 无效。'
        case "$controller" in
            tcp://*:*)
                valid_origin "https://${controller#tcp://}" || fail '请提供管理中继分配的 TCP 主机和端口。'
                case "${controller##*:}" in ''|*[!0-9]*) fail 'TCP 管理中继需要明确的端口。' ;; esac
                [ -z "$announce$one_paste" ] && [ "$proxy$panel_first$allow_relays" = 000 ] ||
                    fail 'TCP 管理中继请使用单节点令牌，不能作为下载站、管理代理或中继前置。'
                HOPAXIS_ALLOW_MANAGEMENT_RELAYS=0
                export HOPAXIS_ALLOW_MANAGEMENT_RELAYS ;;
            *) valid_origin "$controller" || fail '请只提供 HTTPS 管理地址和端口，不含路径、账号或查询参数。' ;;
        esac
        hex "$fingerprint" || fail '指纹须为 64 位十六进制。'
        if [ -n "$announce" ]; then valid_host "$announce" || fail '批量发现需要有效的业务 IP 或域名，不含端口。'; fi
        if [ -n "$name" ]; then
            [ -n "$announce" ] || fail '--name 仅用于批量发现。'
            case "$name" in *[[:cntrl:]]*|' '*|*' ') fail '名称不能包含控制字符或首尾空格。' ;; esac
            [ "${#name}" -le 512 ] && [ "$(printf '%s' "$name" | tr -d '\200-\277' | wc -c)" -le 128 ] ||
                fail '名称超过 128 字。'
        fi
        [ "$mode" != docker ] || [ "$drivers" = 0 ] || fail '镜像已内置驱动。' ;;
    *)
        [ -z "$id$controller$fingerprint$announce$name$kernel_actions" ] && [ "$automated$allow_relays" = 00 ] ||
            fail '维护仅允许在原机交互确认并复用原配置，不能增加授权。'
        [ "$mode" != upgrade ] || [ "$proxy" = 0 ] || fail '升级不修改管理连接。' ;;
esac
if [ "$panel_first" = 1 ]; then
    [ -n "$controller" ] && [ -z "$offline" ] || fail '--panel-first 仅适用于在线新机。'
    hex "${HOPAXIS_SUMS_SHA256:-}" || fail '面板优先需要独立核验的清单摘要。'
    cache_pin=$(printf '%s' "$HOPAXIS_SUMS_SHA256" | tr A-F a-f)
    HOPAXIS_MIRRORS=$controller/node-packages/$cache_pin,$controller/releases${HOPAXIS_MIRRORS:+,$HOPAXIS_MIRRORS}
    HOPAXIS_PANEL_ORIGIN=$controller HOPAXIS_MIRROR_ONLY=1
    export HOPAXIS_MIRRORS HOPAXIS_PANEL_ORIGIN
fi
if [ "$mode" = docker ]; then [ "$init" = auto ] && [ -z "$tools" ] || fail 'Docker 模式自动选择 BBR 宿主机服务，不能指定原生工具或服务管理器。'; fi
if [ "$mode" = retry ]; then [ "$manage" = 0 ] && [ -z "$tools" ] || fail 'retry 不安装工具。'; fi
case ",$tools," in *,realm,*|*,gost,*) drivers=1 ;; esac
if [ -n "$one_paste" ]; then
    case "$one_paste" in auto|direct|wss) ;; *) fail '无效的节点管理方式。' ;; esac
    case "$mode" in native|docker) ;; *) fail '一次粘贴仅用于接入节点。' ;; esac
    [ "$automated$proxy$manage$panel_first" = 0000 ] && [ -z "$tools$announce$name" ] && hex "$scope" ||
        fail '一次粘贴不能混用其他部署凭据、批量密钥、代理或工具选项。'
    if [ -n "$expected_key" ]; then
        [ "$recover_join" = 1 ] && hex "$expected_key" || fail '绑定公钥仅用于原机恢复。'
    fi
    [ ! -t 3 ] && IFS= read -r join_ticket <&3 && [ "${#join_ticket}" -eq 52 ] || fail '请从面板重新复制完整命令。'
    exec 3<&-
    case "$join_ticket" in *[!A-Za-z0-9]*) fail '一次粘贴凭据无效。' ;; esac
    exec </dev/null
elif [ -n "$scope$expected_key" ] || [ "$recover_join" = 1 ]; then
    fail '恢复接入需要面板签发的专用命令。'
elif [ "$automated" = 1 ]; then
    [ ! -t 0 ] && { [ -p /dev/stdin ] || [ -S /dev/stdin ]; } || fail '自动部署只接受受保护的标准输入管道。'
else
    [ -t 0 ] && [ -t 2 ] || fail '需要交互式 SSH 终端。'
fi
[ "$(uname -s)" = Linux ] && [ "$(id -u)" = 0 ] || fail '请在 Linux 上以 root 运行。'
case "$(uname -m)" in
    x86_64|amd64) arch=amd64 ;;
    arm64|aarch64) arch=arm64 ;;
    armv7|armv7l) arch=armv7 ;;
    *) fail '支持 Linux amd64、arm64、armv7。' ;;
esac
if [ "$mode" = retry ]; then
    unset HOPAXIS_VERSION HOPAXIS_MIRRORS HOPAXIS_SUMS_FILE
    HOPAXIS_MIRROR_ONLY=0
else
    [ -n "${HOPAXIS_VERSION:-}" ] || fail '请指定 HOPAXIS_VERSION。'
    if [ -z "$offline" ]; then
        hex "${HOPAXIS_SUMS_SHA256:-}" || fail '在线下载需要可信 SHA256SUMS 摘要。'
    elif [ -n "$kernel_actions" ] || [ "$allow_relays" = 1 ]; then
        if [ -z "${HOPAXIS_SUMS_SHA256:-}" ] && [ "$automated" = 0 ]; then
            case ${HOPAXIS_SUMS_FILE:-} in
                /*) [ -f "$HOPAXIS_SUMS_FILE" ] && [ ! -L "$HOPAXIS_SUMS_FILE" ] || fail '请指定独立核对的清单常规文件。' ;;
                *) fail '离线授权也需要独立核验的 HOPAXIS_SUMS_SHA256 或 HOPAXIS_SUMS_FILE 绝对路径。' ;;
            esac
        else
            hex "${HOPAXIS_SUMS_SHA256:-}" || fail '授予维护权限需要可信的 HOPAXIS_SUMS_SHA256。'
        fi
    elif [ -z "${HOPAXIS_SUMS_SHA256:-}" ]; then
        unset HOPAXIS_SUMS_FILE
    fi
    HOPAXIS_MIRROR_ONLY=${HOPAXIS_MIRROR_ONLY:-1}
fi
export HOPAXIS_MIRROR_ONLY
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
config=/etc/hopaxis
journal=$config/.node-install
project=hopaxis-node
folder=$config/compose-node
file=$folder/compose.yaml
volume=$project-data
update_root=/var/lib/hopaxis-updates/$project/node
update_unit=hopaxis-update-$project-node.service
unit=hopaxis-node.service
drop=/etc/systemd/system/$unit.d
unit_file=/etc/systemd/system/$unit
program=/usr/local/bin/hopaxis
data=/var/lib/hopaxis/node
restore_tty= pending_dir= trace= phase= resume=0 failure=failed
if [ -n "$kernel_actions" ] || [ "$allow_relays" = 1 ]; then
    if [ -z "${HOPAXIS_SUMS_SHA256:-}" ]; then HOPAXIS_SUMS_SHA256=$(hash "$HOPAXIS_SUMS_FILE"); fi
    hex "$HOPAXIS_SUMS_SHA256" || fail '清单授权摘要无效。'
    HOPAXIS_SUMS_SHA256=$(printf '%s' "$HOPAXIS_SUMS_SHA256" | tr A-F a-f)
    export HOPAXIS_SUMS_SHA256
fi
if [ "$automated" = 0 ] && [ -z "$one_paste" ]; then command -v stty >/dev/null 2>&1 || missing_tool stty; fi
if [ "$drivers" = 1 ]; then
    for tool in tar gzip; do command -v "$tool" >/dev/null 2>&1 || missing_tool "$tool"; done
fi
if [ -z "$offline" ] && [ "$mode" != retry ]; then check_downloader; fi
if [ "$mode" = docker ]; then
    command -v docker >/dev/null 2>&1 || missing_tool docker
    [ -S /var/run/docker.sock ] || fail '请确认本机 Docker 已启动，使用标准本机套接字。'
else
    select_init
    if [ "$init" = systemd ]; then
        [ -d /run/systemd/system ] || fail '需要运行中的 systemd。'
    else
        unit_file=/etc/init.d/hopaxis-node
    fi
fi
now=$(date +%s)
[ "$now" -ge 1704067200 ] && [ "$now" -lt 4102444800 ] || fail '系统时间异常，请校准日期和时间后重试。'
if command -v timedatectl >/dev/null 2>&1 && [ "$(timedatectl show -p NTPSynchronized --value 2>/dev/null || :)" = no ]; then
    printf '%s\n' '系统尚未确认时间同步，请核对时钟。时间偏差会使 TLS 或登记失败。' >&2
fi
# A kernel-held lock is released on disconnect. Never delete another job's lock.
[ ! -L /run/hopaxis-join.lock ] || fail '本机接入锁异常。'
exec 9>>/run/hopaxis-join.lock
flock -n 9 || fail '本机已有接入或维护操作，请等待完成。'
work=$(mktemp -d /tmp/hopaxis-join.XXXXXXXX)
stage() {
    phase=$1
    if [ "$automated" = 1 ]; then
        printf 'HOPAXIS_STAGE %s\n' "$phase"
    elif [ -n "$trace" ] && [ "$phase" != online ]; then
        # This optional anonymous hint is not evidence of enrollment. Do not
        # trust responses, redirect, send credentials or turn off TLS checks.
        set --
        if [ -n "${HOPAXIS_PANEL_CA:-}" ] && [ "${HOPAXIS_PANEL_ORIGIN:-}" = "$controller" ]; then
            if [ "$client" = curl ]; then set -- --cacert "$HOPAXIS_PANEL_CA"
            else set -- --ca-certificate="$HOPAXIS_PANEL_CA"; fi
        fi
        if [ "$client" = curl ]; then
            printf '%s %s' "$trace" "$phase" | curl -q -fsS "$@" --globoff --proto '=https' --max-redirs 0 \
                --connect-timeout 2 --max-time 2 -H 'Content-Type: text/plain' --data-binary @- \
                -o /dev/null "$controller/api/v2/installation-stage" >/dev/null 2>&1 || :
        else
            timeout 2 wget --no-config --no-netrc --no-hsts "$@" --https-only --max-redirect=0 --timeout=2 --tries=1 \
                --header='Content-Type: text/plain' --post-data="$trace $phase" -q -O /dev/null \
                "$controller/api/v2/installation-stage" </dev/null >/dev/null 2>&1 || :
        fi
    fi
}
cleanup() {
    rc=$?
    trap - EXIT HUP TERM INT
    if [ -n "$restore_tty" ]; then stty "$restore_tty" || :; fi
    unset secret join_ticket join_lease
    if [ "$restoring" = 1 ]; then
        if undo_migration; then printf '%s\n' '新程序就绪检查未完成，已恢复原程序和原安装记录。' >&2
        else printf '请保留当前身份，核对本机备份 %s 和服务状态。\n' "$backup" >&2; fi
    fi
    rm -rf "$work"
    if [ -n "$pending_dir" ]; then rm -rf "$pending_dir"; fi
    if [ "$rc" != 0 ] && [ "$phase" != online ]; then stage "$failure"; fi
    exit "$rc"
}
trap cleanup EXIT
trap 'exit 1' INT TERM HUP
if [ "$automated" = 0 ] && [ "$proxy" = 0 ] && [ -z "$offline" ] && [ "$controller" != "${controller#https://}" ]; then
    case ${HOPAXIS_INSTALL_TRACE:-} in
        ''|*[!0-9a-f]*) ;;
        *) if [ "${#HOPAXIS_INSTALL_TRACE}" = 32 ]; then trace=$HOPAXIS_INSTALL_TRACE; fi ;;
    esac
fi
if [ -S /var/run/docker.sock ]; then
    DOCKER_CONFIG=$work/docker
    mkdir "$DOCKER_CONFIG"
    export DOCKER_CONFIG
fi
check_space() {
    available=$(df -Pk "$1" | awk 'NR==2 {print $4}')
    [ "$available" -ge "$2" ] || fail "磁盘空间不足，请为 $1 至少留出 $2 KiB。"
}
confirm() {
    printf '请输入 %s 确认，其他输入取消\n' "$1" >&2
    IFS= read -r answer && [ "$answer" = "$1" ] || fail '已取消。'
}
confirm_fingerprint() {
    printf '接入 %s · %s · Linux %s · %s · %s\n控制器公钥指纹 %s\n' "$mode" "$version" "$arch" "$id" "$controller" "$fingerprint" >&2
    printf '%s\n' '新版节点默认允许面板按需管理组件、专网、诊断、更新和宿主机网络。安装不会自动创建业务、修改防火墙或开机参数。' >&2
    printf 'BBR 宿主机授权 %s · 启动配置 %s。实际写入仍需在面板确认。\n' "$allow_bbr" "$persist_bbr" >&2
    if [ -n "$kernel_actions" ]; then printf '本机内核授权 %s · 清单 %s\n' "$kernel_actions" "$HOPAXIS_SUMS_SHA256" >&2; fi
    if [ "$allow_relays" = 1 ]; then printf '%s\n' '本次授权本机成为管理中继。' >&2; fi
    if [ "$automated" = 1 ]; then
        printf '%s\n' 'HOPAXIS_INPUT fingerprint'
        IFS= read -r check && [ "$check" = "$fingerprint" ] || fail '完整控制器指纹不匹配。'
    else
        printf '%s\n' '请用可信的控制器启动日志核对完整指纹，然后输入指纹末 8 位。' >&2
        suffix=$(printf '%s' "$fingerprint" | cut -c57-64)
        IFS= read -r check && [ "$check" = "$suffix" ] || fail '指纹未确认。'
    fi
}
read_private() {
    unset secret
    if [ "$automated" = 1 ]; then
        printf 'HOPAXIS_INPUT %s\n' "$1"
        IFS= read -r secret || fail '已取消。'
    else
        restore_tty=$(stty -g)
        stty -echo
        printf '%s\n' "$2" >&2
        IFS= read -r secret || fail '已取消。'
        stty "$restore_tty"
        restore_tty=
        printf '\n' >&2
    fi
    case "$secret" in ''|*[[:space:][:cntrl:]]*) fail '隐藏输入不能为空或带空白字符。' ;; esac
}
read_proxy() {
    read_private proxy '请输入管理代理（HTTP、HTTPS、SOCKS5、SOCKS5H 的无凭据地址和端口，或 direct、system）'
    case "$secret" in
        system|direct) ;;
        http://*|https://*|socks5://*|socks5h://*)
            printf '%s\n' "$secret" | grep -Eq ':[0-9]+$' || fail '代理地址必须包含端口。'
            valid_origin "https://${secret#*://}" || fail '管理代理地址无效，请勿包含账号或密码。' ;;
        *) fail '不支持的管理代理。' ;;
    esac
    printf '%s\n' "$secret" >"$work/proxy"
    unset secret
}
read_token() {
    if [ -n "$announce" ]; then
        read_private token '请现在签发并粘贴批量发现密钥（隐藏输入）'
        case "$secret" in join_*) ;; *) fail '请使用批量发现密钥。' ;; esac
    else
        read_private token '请现在签发并粘贴一次性登记令牌（隐藏输入）'
        case "$secret" in join_*) fail '请使用单机登记令牌。' ;; esac
    fi
    case ${secret#join_} in *[!A-Za-z0-9]*) fail '登记凭据格式无效。' ;; esac
    if [ -n "$announce" ]; then
        [ "${#secret}" -ge 30 ] && [ "${#secret}" -le 133 ] || fail '发现密钥长度无效。'
    else
        [ "${#secret}" -ge 20 ] && [ "${#secret}" -le 128 ] || fail '登记令牌长度无效。'
    fi
}
claim_install() {
    failure=check-files
    stage download
    printf '%s\n' '验证节点安装版本和一次性授权…'
    verify_release
    [ -n "$(checksum setup-bbr.sh)" ] && [ -n "$(checksum "hopaxis-claim-linux-$arch")" ] ||
        fail '安装包版本过旧，请选择支持一次粘贴的正式版本。'
    checked "hopaxis-claim-linux-$arch" 16777216
    loader=$work/hopaxis-claim-linux-$arch
    chmod 0700 "$loader"
    [ "$("$loader" version)" = "$version" ] || fail '认领程序版本不符，请核对发行包。'
    bits=
    for bit in "${HOPAXIS_ALLOW_SUPPORT-1}" "${HOPAXIS_ALLOW_UPDATES-1}" "${HOPAXIS_ALLOW_STREAM-1}" \
        "${HOPAXIS_ALLOW_MANAGED_WG-1}" "${HOPAXIS_ALLOW_FORWARDXWG-1}" "${HOPAXIS_ALLOW_MIMIC-1}" \
        "${HOPAXIS_ALLOW_INGRESS-1}" "${HOPAXIS_ENABLE_NFT-1}" "${HOPAXIS_ENABLE_IPTABLES-1}" \
        "$allow_bbr" "$persist_bbr" "$relay_grant"; do
        if [ "$bit" = 1 ]; then bits=${bits}1; else bits=${bits}0; fi
    done
    for op in install upgrade remove; do
        if [ "$kernel_grant" != 1 ]; then bits=${bits}0
        else case ",${kernel_actions:-install,upgrade,remove}," in *",$op,"*) bits=${bits}1;; *) bits=${bits}0;; esac; fi
    done
    kind=$mode
    [ "$compose" = 0 ] || kind=compose
    set -- --id "$id" --controller "$controller" --fingerprint "$fingerprint" --scope "$scope" \
        --mode "$one_paste" --deploy "$kind" --grants "$bits" --digest "$HOPAXIS_SUMS_SHA256"
    if [ "$drivers" = 1 ]; then set -- "$@" --drivers; fi
    if [ "$recover_join" = 1 ]; then set -- "$@" --recovery; fi
    if [ -n "$expected_key" ]; then set -- "$@" --expected-key "$expected_key"; fi
    join_lease=$(printf '%s\n' "$join_ticket" | "$loader" "$@") || {
        case "$?" in
            20) failure=outer-tls ;; 21) failure=ws-403 ;; 22) failure=ws-404 ;;
            23) failure=ws-502 ;; 24) failure=ws-upgrade ;; 25) failure=inner-pin ;;
            26) failure=inner-validity ;; 27) failure=claim-expired ;;
            28) failure=claim-denied ;; 29) failure=claim-conflict ;; 30) failure=version ;;
            *) failure=connection ;;
        esac
        fail '未完成可信认领，未交付登记凭据。'
    }
    unset join_ticket
    case "$join_lease" in lease.*) ;; *) fail '本机认领回执无效。' ;; esac
    printf '%s\n' '已验证控制器并绑定本机，45 分钟内可继续安装。'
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

install_release() {
    printf '%s\n' '1/3　校验发行清单与安装器'
    stage download
    verify_release
    stage verify
    HOPAXIS_SUMS_FILE=$sums
    HOPAXIS_SUMS_SHA256=$(hash "$sums")
    export HOPAXIS_SUMS_FILE HOPAXIS_SUMS_SHA256
    helper_sha=$(checksum setup-bbr.sh) || exit 1
    if [ -n "$helper_sha" ] && { [ "$mode" = docker ] || [ "$mode" = native ]; }; then
        node_defaults=1
        if [ "$kernel_grant" != 1 ] && [ -n "$kernel_actions" ]; then fail '本地禁止了内核维护，不能同时申请维护操作。'; fi
        if [ "$relay_grant" != 1 ] && [ "$allow_relays" = 1 ]; then fail '本地禁止了管理中继，不能同时申请前置。'; fi
        if [ "$mode" = docker ] && [ "$compose" = 1 ] && [ "$version" != dev ] && [ -d /run/systemd/system ] && [ "${HOPAXIS_ALLOW_UPDATES-1}" = 1 ]; then
            guard_unit update-hopaxis-node-node
            image_bridge=1
        fi
        write_features >"$work/features"
    fi
    if [ "$mode" = docker ]; then
        script=load-image.sh
        if [ "$node_defaults" = 1 ]; then
            bbr_env=1
            checked setup-bbr.sh 262144
            checked "hopaxis-linux-$arch" 134217728
        fi
        set --
    else
        script=install.sh
        set -- node
        if [ "$init" != systemd ]; then set -- "$@" --init "$init"; fi
        if [ "$manage" = 1 ]; then set -- "$@" --manage; fi
        if [ -n "$tools" ]; then set -- "$@" --tools "$tools"; fi
        if [ "$drivers" = 1 ]; then set -- "$@" --drivers; fi
        if [ "$mode" = upgrade ]; then set -- "$@" --upgrade; fi
    fi
    if [ -n "$offline" ]; then set -- "$@" --offline "$offline"; fi
    checked "$script" 4194304
    grep -Fq HOPAXIS_MIRROR_ONLY "$work/$script" && grep -Fq HOPAXIS_SUMS_SHA256 "$work/$script" ||
        fail '需要支持清单校验与镜像隔离的新版安装器。'
    printf '%s\n' '2/3　逐项核验并安装'
    stage install
    if [ "$mode" != docker ]; then native_guard; stopped
    elif [ "$manage" = 1 ]; then
        checked install.sh 4194304
        if [ -n "$offline" ]; then sh "$work/install.sh" --manage-only --offline "$offline" </dev/null
        else sh "$work/install.sh" --manage-only </dev/null; fi
    fi
    sh "$work/$script" "$@" </dev/null
}
absent() { [ ! -e "$1" ] && [ ! -L "$1" ] || fail '发现已有配置、服务或数据，禁止覆盖。重装面板后，请在节点管理选择「已有节点重新接入」。原机维护可选择修复或升级。'; }
regular() { [ -f "$1" ] && [ ! -L "$1" ] || fail '本机文件缺失或类型不符，已停止操作。'; }
private_dir() {
    [ -d "$1" ] && [ ! -L "$1" ] && [ "$(stat -c '%u:%a' "$1")" = 0:700 ] ||
        fail "请确认 $1 为 root 所有且权限为 0700。"
}
managed() {
    regular "$1"
    regular "$config/.installed-${1##*/}"
    [ "$(hash "$1")" = "$(cat "$config/.installed-${1##*/}")" ] || fail '安装文件已更改或缺少校验记录。'
}
check_grants() {
    [ -n "$kernel_actions" ] || [ "$allow_relays" = 1 ] || return 0
    if [ "$mode" = docker ]; then
        docker run --pull never --rm --network none --read-only --cap-drop ALL --security-opt no-new-privileges \
            "$image" node --help </dev/null >"$work/node-help" 2>&1 || fail '无法核对镜像授权选项。'
    else
        managed "$program"
        "$program" node --help </dev/null >"$work/node-help" 2>&1 || fail '无法核对 Node 授权选项。'
    fi
    if [ -n "$kernel_actions" ]; then
        grep -Fq -e '-kernel-actions' "$work/node-help" && grep -Fq -e '-kernel-manifest' "$work/node-help" ||
            fail '当前 Node 不支持限定内核授权，请准备兼容版本。'
    fi
    if [ "$allow_relays" = 1 ]; then
        grep -Fq -e '-allow-management-relays' "$work/node-help" || fail '当前 Node 不支持管理中继授权。'
    fi
}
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
native_guard() {
    if [ "$init" = systemd ]; then
        absent /etc/init.d/hopaxis-node
        guard_unit node
    else
        absent "/etc/systemd/system/$unit"
        if [ -e "$unit_file" ] || [ -L "$unit_file" ]; then
            managed "$unit_file"
            managed /usr/local/lib/hopaxis/hopaxis-manage-linux.py
            grep -Fxq "# HopAxis $init" "$unit_file" || fail '原生服务类型不符。'
        fi
    fi
}
native_state() {
    if [ "$init" = systemd ]; then systemctl --system show "$unit" --property=ActiveState --value
    elif [ ! -e "$unit_file" ]; then printf '%s\n' inactive
    else python3 -I -B /usr/local/lib/hopaxis/hopaxis-manage-linux.py init node state; fi
}
native_active() {
    if [ "$init" = systemd ]; then systemctl --system is-active --quiet "$unit"
    else [ "$(native_state)" = active ]; fi
}
stopped() {
    state=$(native_state)
    case "$state" in inactive|failed) ;; *) fail '请先确认本机 Node 已停止。' ;; esac
}
transport_overrides() {
    extra_drop=
    for tool in fxp forwardxwg; do
        case "$tool" in fxp) file=60-fxp.conf ;; forwardxwg) file=61-forwardxwg.conf ;; esac
        if [ -e "$drop/$file" ] || [ -L "$drop/$file" ]; then
            managed "$drop/$file"
            managed "$config/$tool.env"
            managed "/usr/local/lib/hopaxis/$tool"
            if [ "$tool" = forwardxwg ]; then managed /usr/local/lib/hopaxis/hopaxis-forwardxwg-linux.tar.gz; fi
            extra_drop="${extra_drop:+$extra_drop }$drop/$file"
        fi
    done
}
fresh() {
    for path in "$config/node.env" "$config/node-proxy" "$config/enrollment-token" "$config/node.token" \
        "$data" /var/lib/private/hopaxis/node "$folder" "$config"/docker-node.* "$journal"; do absent "$path"; done
    if [ "$mode" != docker ] && [ "$init" = systemd ] && [ -d "$drop" ] && [ ! -L "$drop" ]; then
        transport_overrides
        [ -n "$extra_drop" ] || fail '未发现已登记的传输组件。'
        absent "$drop/30-onboarding.conf"
    else absent "$drop"; fi
    if [ "$mode" = docker ]; then
        for path in /etc/init.d/hopaxis-node "$unit_file" "/run/systemd/system/$unit" "/lib/systemd/system/$unit" "/usr/lib/systemd/system/$unit" \
            "/usr/local/lib/systemd/system/$unit" "/var/lib/hopaxis-updates/$project" "/etc/systemd/system/hopaxis-update-$project-node.service"; do
            absent "$path"
        done
        existing=$(docker container ls --all --quiet --filter 'name=^/hopaxis-node$')
        [ -z "$existing" ] || fail '发现同名容器，请先核对原服务与数据卷。'
        label="label=com.docker.compose.project=$project"
        containers=$(docker container ls --all --quiet --filter "$label")
        networks=$(docker network ls --quiet --filter "$label")
        volumes=$(docker volume ls --quiet --filter "$label")
        named=$(docker volume ls --quiet --filter "name=^$volume$")
        [ -z "$containers$networks$volumes$named" ] || fail 'Compose 项目或数据卷已存在，禁止复用。'
    else
        if [ -S /var/run/docker.sock ] && command -v docker >/dev/null 2>&1; then
            existing=$(docker container ls --all --quiet --filter 'name=^/hopaxis-node$')
            named=$(docker volume ls --quiet --filter "name=^$volume$")
            [ -z "$existing$named" ] || fail '发现已有 Docker Node 或数据卷，拒绝重复部署。'
        fi
        # A partial file-only install can be continued only with its original
        # management hashes. A foreign unit, overrides or active service wins.
        if [ -e "$program" ] || [ -L "$program" ]; then managed "$program"; fi
        native_guard
        stopped
        if [ "$init" = systemd ]; then
            overrides=$(systemctl --system show "$unit" --property=DropInPaths --value)
            if [ -d "$drop" ]; then
                [ "$overrides" = "$extra_drop" ] || fail '非预期的 systemd 覆盖项。'
            else [ -z "$overrides" ] || fail '发现已有 systemd 覆盖项。'; fi
        fi
    fi
}
# Record only public deployment parameters and the original file digests in a
# root-private directory. Never interpret the journal as shell code.
begin_install() {
    fresh
    pending_dir=$(mktemp -d "$config/.node-install.XXXXXXXX")
    cp "$work/request" "$pending_dir/request"
    printf '%s\n' "$HOPAXIS_SUMS_SHA256" >"$pending_dir/manifest"
    cp "$work/proxy" "$pending_dir/proxy"
    printf '%s\n' "${work##*.}" >"$pending_dir/marker"
    if [ "$mode" = docker ]; then printf '%s\n' "$image" >"$pending_dir/image"; fi
    if [ "$mode" = native ]; then bbr_env=1; fi
    if [ "$node_defaults" = 1 ]; then cp "$work/features" "$pending_dir/features"; fi
    if [ "$bbr_env" = 1 ]; then printf '%s:%s\n' "$allow_bbr" "$persist_bbr" >"$pending_dir/bbr"; fi
    mv "$pending_dir" "$journal"
    pending_dir=
}
resume_install() {
    private_dir "$journal"
    for item in request manifest marker proxy; do regular "$journal/$item"; done
    [ "$(hash "$work/request")" = "$(hash "$journal/request")" ] || fail '已有接入记录与本次命令不符。请保留原身份，用原命令继续，或走维护流程。'
    if [ -n "${HOPAXIS_SUMS_SHA256:-}" ]; then
        [ "$(cat "$journal/manifest")" = "$(printf '%s' "$HOPAXIS_SUMS_SHA256" | tr A-F a-f)" ] ||
            fail '已有安装与本次发布摘要不同。请核实版本后使用升级入口。'
    fi
    if [ -e "$journal/bbr" ] || [ -L "$journal/bbr" ]; then
        regular "$journal/bbr"
        case "$(cat "$journal/bbr")" in
            0:0|0:1|1:0|1:1) ;;
            *) fail 'BBR 安装授权记录有误。' ;;
        esac
        bbr_env=1
        allow_bbr=$(cut -c1 "$journal/bbr")
        persist_bbr=$(cut -c3 "$journal/bbr")
    fi
    if [ -e "$journal/features" ] || [ -L "$journal/features" ]; then verify_features; fi
    resume=1
    printf '%s\n' '识别到本脚本的原机安装，核对身份和实际运行状态。'
}
# Only complete files still missing from this installation. Once the service
# was prepared, missing or changed files require explicit maintenance.
owned_file() {
    src=$1 dst=$2 perms=$3
    shift 3
    if [ ! -e "$dst" ] && [ ! -L "$dst" ] && [ ! -e "$journal/ready" ]; then
        install -m "$perms" "$@" "$src" "$dst"
    fi
    regular "$dst"
    [ "$(hash "$src")" = "$(hash "$dst")" ] || fail '本机安装配置被更改，拒绝覆盖。'
}
compose_cli() (
    # Do not read a caller's .env, COMPOSE_* options or alternate Docker context.
    cd "$1" || exit 1
    shift
    exec env -i PATH="$PATH" LC_ALL=C HOME="$work" DOCKER_CONFIG="$DOCKER_CONFIG" \
        DOCKER_HOST="$DOCKER_HOST" COMPOSE_DISABLE_ENV_FILE=1 docker compose "$@"
)
dc() { compose_cli "$folder" -p "$project" -f "$file" "$@"; }
check_volume() {
    # create is idempotent by name. Only accept the local volume with this install's marker.
    found=$(docker volume inspect --format '{{.Name}} {{.Driver}} {{.Scope}} {{if .Options}}custom{{else}}default{{end}} {{index .Labels "io.hopaxis.install"}}' "$volume")
    [ "$found" = "$volume local local default $marker" ] || fail '数据卷来源不符，禁止复用。'
}
check_defaults() {
    defaults=$(docker "$1" inspect --format '{{range .Config.Env}}{{println .}}{{end}}' "$2")
    if [ "$1" = container ] && [ "$node_defaults" = 1 ]; then
        printf '%s\n' "$defaults" | awk 'NR==FNR{need[$0]=1; next} ($0 in need) && need[$0]==1{need[$0]=0;next} {print}
           END{for(k in need)if(need[k])exit 1}' "$journal/features" - >"$work/container.env" ||
            fail '容器的节点授权与接入记录不符。'
        defaults=$(cat "$work/container.env")
    fi
    with_bbr=0
    if [ "$1" = container ]; then with_bbr=$bbr_env; fi
    printf '%s\n' "$defaults" | awk -v b="$with_bbr" -v write="$allow_bbr" -v persist="$persist_bbr" '
        /^HOPAXIS_DATA=\/data$/ {n++;next}
        $0=="HOPAXIS_BBR_HOST=1" {h++;next}
        $0=="HOPAXIS_ALLOW_BBR=" write {w++;next}
        $0=="HOPAXIS_ALLOW_BBR_PERSIST=" persist {p++;next}
        /^HOPAXIS_/ {exit 1}
        END{if(n!=1 || h+0!=b || w+0!=b || p+0!=b) exit 1}' ||
        fail '镜像或容器的数据目录或权限选项不符。'
}
check_image() {
    [ "$image" != "${image#sha256:}" ] && hex "${image#sha256:}" || fail 'Docker 镜像 ID 无效。'
    platform=$arch
    if [ "$arch" = armv7 ]; then platform=arm; fi
    meta=$(docker image inspect --format '{{.Os}}/{{.Architecture}} {{.Config.User}} {{len .Config.Entrypoint}} {{index .Config.Entrypoint 0}} {{index .Config.Labels "org.opencontainers.image.source"}} {{index .Config.Labels "org.opencontainers.image.version"}}' "$image")
    [ "$meta" = "linux/$platform 65532:65532 1 /usr/local/bin/hopaxis https://github.com/Loong1996/HopAxis $version" ] ||
        fail 'Docker 镜像架构、来源、版本或入口不匹配。'
    check_defaults image "$image"
}
check_container() {
    check_volume
    owner=$marker
    if [ "$compose" = 1 ]; then
        regular "$file"
        [ "$(hash "$file")" = "$original" ] || fail 'Compose 配置已改变。'
        owner="$project node $folder $file"
    fi
    # Inspect immutable IDs and bounded fields only. Never log a Docker inspect
    # dump or use a user-provided Compose file or command.
    found=$(docker container inspect --format '{{.Id}} {{.State.Status}} {{.Image}} {{.Config.User}}
{{if index .Config.Labels "com.docker.compose.project"}}{{index .Config.Labels "com.docker.compose.project"}} {{index .Config.Labels "com.docker.compose.service"}} {{index .Config.Labels "com.docker.compose.project.working_dir"}} {{index .Config.Labels "com.docker.compose.project.config_files"}}{{else}}{{index .Config.Labels "io.hopaxis.install"}}{{end}}
{{.HostConfig.Privileged}} {{.HostConfig.ReadonlyRootfs}} {{.HostConfig.NetworkMode}} {{.HostConfig.RestartPolicy.Name}}
{{len .Config.Entrypoint}} {{index .Config.Entrypoint 0}} {{len .Config.Cmd}}{{range .Config.Cmd}} {{.}}{{end}}
{{len .Mounts}} {{range .Mounts}}{{if eq .Destination "/data"}}{{.Type}} {{.Name}} {{.RW}}{{end}}{{end}}
{{range .Mounts}}{{if eq .Destination "/run/secrets/token"}}{{.Type}} {{.Source}} {{.RW}}{{end}}{{end}}
{{range .Mounts}}{{if eq .Destination "/run/secrets/proxy"}}{{.Type}} {{.Source}} {{.RW}}{{end}}{{end}}' "$cid")
    mounts=3
    if [ "$image_bridge" = 1 ]; then
        mounts=4
        mailbox=$(docker container inspect --format '{{range .Mounts}}{{if eq .Destination "/run/hopaxis-update"}}{{.Type}} {{.Source}} {{.RW}}{{end}}{{end}}' "$cid")
        [ "$mailbox" = "bind $update_root/mailbox true" ] || fail '节点更新通信目录未正确挂载。'
    fi
    [ "$found" = "$cid $1 $image 65532:65532
$owner
false true host unless-stopped
1 /usr/local/bin/hopaxis $cmd_count $node_cmd
$mounts volume $volume true
bind $token false
bind $secrets/proxy false" ] || fail '容器状态、来源、镜像、角色或挂载与本机安装记录不符。'
    check_defaults container "$cid"
    users=$(docker container ls --all --quiet --no-trunc --filter "volume=$volume")
    [ "$users" = "$cid" ] || fail '数据卷没有由 Node 容器独占。'
}
render_compose() (
    file=$work/compose.yaml
    # JSON is a subset of YAML. All substitutions below use validated public
    # values or fixed paths. Never put a token, proxy or socket in the config.
    cat >"$file" <<EOF
{
  "services": {
    "node": {
      "image": "$tag", "pull_policy": "never", "container_name": "$project",
      "command": ["node", "--data", "/data", "--id", "$id", "--controller", "$controller",
                  "--fingerprint", "$fingerprint", "--token-file", "/run/secrets/token",
                  "--proxy-file", "/run/secrets/proxy"],
      "restart": "unless-stopped", "network_mode": "host", "stop_grace_period": "30s",
      "read_only": true, "cap_drop": ["ALL"], "security_opt": ["no-new-privileges:true"],
      "volumes": [
        {"type": "volume", "source": "data", "target": "/data"},
        {"type": "bind", "source": "$token", "target": "/run/secrets/token", "read_only": true, "bind": {"create_host_path": false}},
        {"type": "bind", "source": "$folder/proxy", "target": "/run/secrets/proxy", "read_only": true, "bind": {"create_host_path": false}}
      ]
    }
  },
  "volumes": {"data": {"external": true, "name": "$volume"}}
}
EOF
    if [ "$bbr_env" = 1 ]; then
        sed '/^      "restart":/i\
      "environment": {"HOPAXIS_BBR_HOST": "1", "HOPAXIS_ALLOW_BBR": "'"$allow_bbr"'", "HOPAXIS_ALLOW_BBR_PERSIST": "'"$persist_bbr"'"},' "$file" >"$work/with-bbr"
        mv "$work/with-bbr" "$file"
    fi
    if [ "$node_defaults" = 1 ]; then
        awk -F= 'NR==FNR {settings=settings ", \""$1"\": \""$2"\""; next}
            /"environment":/ {sub(/},$/,settings "},")} {print}' "$journal/features" "$file" >"$work/with-grants"
        mv "$work/with-grants" "$file"
    fi
    if [ "$image_bridge" = 1 ]; then
        awk -v src="$update_root/mailbox" '{print}
          /"volumes": \[/ {print "        {\"type\":\"bind\",\"source\":\"" src "\",\"target\":\"/run/hopaxis-update\",\"bind\":{\"create_host_path\":false}},"}' \
            "$file" >"$work/with-bridge"
        mv "$work/with-bridge" "$file"
    fi
    extra=
    if [ -n "$announce" ]; then
        # JSON-escape quotes and backslashes. Compose treats $$ as a literal $.
        extra=', "--announce-address", "'"$announce"'"'
        if [ -n "$name" ]; then
            escaped=$(printf '%s' "$name" | sed 's/["\\]/\\&/g;s/[$]/$$/g')
            extra="$extra"', "--name", "'"$escaped"'"'
        fi
    fi
    if [ -n "$kernel_actions" ]; then
        extra="$extra"', "--kernel-actions", "'"$kernel_actions"'", "--kernel-manifest", "'"$HOPAXIS_SUMS_SHA256"'"'
    fi
    if [ "$allow_relays" = 1 ]; then extra="$extra"', "--allow-management-relays"'; fi
    if [ -n "$extra" ]; then
        EXTRA="$extra" awk '
            /"--proxy-file"/ {sub(/\],$/, ""); print $0 ENVIRON["EXTRA"] "],";next}
            {print}' "$file" >"$work/batch"
        mv "$work/batch" "$file"
    fi
)
# The mailbox contains data, never arguments to Docker. The host program,
# project, files and image-selection journal stay in root-only locations.
prepare_image_host() (
    for dir in /var/lib/hopaxis-updates /var/lib/hopaxis-updates/hopaxis-node "$update_root" "$update_root/private"; do
        if [ ! -e "$dir" ] && [ ! -L "$dir" ]; then install -d -m 0700 "$dir"; fi
        [ ! -L "$dir" ] && [ -d "$dir" ] && [ "$(stat -c %u "$dir")" = 0 ] &&
          [ $((0$(stat -c %a "$dir") & 022)) = 0 ] || fail '更新程序目录须由 root 管理。'
    done
    private_dir "$update_root"
    private_dir "$update_root/private"
    if [ ! -e "$update_root/mailbox" ] && [ ! -e "$journal/ready" ]; then
        absent "$update_root/mailbox"
        install -d -m 0700 -o 65532 -g 65532 "$update_root/mailbox"
    fi
    [ -d "$update_root/mailbox" ] && [ ! -L "$update_root/mailbox" ] &&
        [ "$(stat -c '%u:%a' "$update_root/mailbox")" = 65532:700 ] || fail '更新通信目录权限异常。'
    program=/usr/local/lib/hopaxis/hopaxis-bbr-host
    managed "$program"
    if [ -e "$work/hopaxis-linux-$arch" ]; then
        [ "$(hash "$program")" = "$(hash "$work/hopaxis-linux-$arch")" ] || fail '更新程序与同版宿主机程序不符。'
    fi
    owned_file "$program" "$update_root/supervisor" 0755
    hash "$program" >"$work/supervisor.digest"
    owned_file "$work/supervisor.digest" "$config/.installed-hopaxis-update-node-supervisor" 0600
    [ "$("$update_root/supervisor" version)" = "$version" ] || fail '请先核对更新程序版本。'
    unit_path=/etc/systemd/system/$update_unit
    record=$config/.installed-$update_unit
    guard_unit update-hopaxis-node-node
    absent "$unit_path.d"
    printf '%s\n' '[Unit]' 'Description=HopAxis managed node image updates' 'After=docker.service' 'Requires=docker.service' \
        '[Service]' 'Type=exec' 'UMask=0077' 'Environment=DOCKER_HOST=unix:///var/run/docker.sock' \
        'Environment=COMPOSE_DISABLE_ENV_FILE=1' "Environment=DOCKER_CONFIG=$update_root/private" \
        "EnvironmentFile=-$update_root/source.env" "WorkingDirectory=$folder" \
        "ExecStart=$update_root/supervisor update-host --project $project --service node --file $file --state $update_root/private --bridge $update_root/mailbox" \
        'Restart=on-failure' 'RestartSec=10s' 'PrivateTmp=true' 'NoNewPrivileges=true' \
        '[Install]' 'WantedBy=multi-user.target' >"$work/unit"
    hash "$work/unit" >"$work/unit.digest"
    owned_file "$work/unit.digest" "$record" 0600
    owned_file "$work/unit" "$unit_path" 0644
)
start_image_host() (
    guard_unit update-hopaxis-node-node
    [ -z "$(systemctl --system show "$update_unit" --property=DropInPaths --value)" ] || fail '检测到额外的更新服务覆盖文件。'
    "$update_root/supervisor" update-host --check-setup --project "$project" --service node --file "$file" \
        --state "$update_root/private" --bridge "$update_root/mailbox" || fail '镜像更新服务预检失败，请核对启动参数和挂载。'
    systemctl --system daemon-reload
    guard_unit update-hopaxis-node-node
    systemctl --system enable --now "$update_unit"
    systemctl --system is-active --quiet "$update_unit" || fail '宿主机镜像更新服务启动失败。'
)
start_docker() {
    marker=$(cat "$journal/marker")
    case "$marker" in ''|*[!A-Za-z0-9]*) fail '本机安装标识异常。' ;; esac
    secrets=$config/docker-node.$marker
    if [ "$compose" = 1 ]; then secrets=$folder; fi
    if [ ! -e "$secrets" ] && [ ! -e "$journal/ready" ]; then mkdir -m 0700 "$secrets"; fi
    private_dir "$secrets"
    token=$secrets/token
    owned_file "$work/empty" "$token" 0600 -o 65532 -g 65532
    owned_file "$journal/proxy" "$secrets/proxy" 0400 -o 65532 -g 65532
    set -- node --data /data --id "$id" --controller "$controller" --fingerprint "$fingerprint" \
        --token-file /run/secrets/token --proxy-file /run/secrets/proxy
    if [ -n "$announce" ]; then set -- "$@" --announce-address "$announce"; fi
    if [ -n "$name" ]; then set -- "$@" --name "$name"; fi
    if [ -n "$kernel_actions" ]; then set -- "$@" --kernel-actions "$kernel_actions" --kernel-manifest "$HOPAXIS_SUMS_SHA256"; fi
    if [ "$allow_relays" = 1 ]; then set -- "$@" --allow-management-relays; fi
    cmd_count=$# node_cmd=$*
    if [ "$compose" = 1 ]; then
        render_compose
        original=$(hash "$work/compose.yaml")
        owned_file "$work/compose.yaml" "$file" 0600
        if [ ! -e "$journal/compose.sha256" ]; then
            absent "$journal/compose.sha256"
            printf '%s\n' "$original" >"$journal/compose.sha256"
        fi
        [ "$(cat "$journal/compose.sha256")" = "$original" ] || fail 'Compose 摘要记录不符。'
        dc config -q
        if [ "$image_bridge" = 1 ]; then prepare_image_host; fi
    fi
    if [ ! -e "$journal/ready" ]; then
        created=$(docker volume create --driver local --label "io.hopaxis.install=$marker" "$volume")
        [ "$created" = "$volume" ] || fail '未能新建独立数据卷。'
        check_volume
        : >"$journal/ready"
    fi
    check_volume
    cid=$(docker container ls --all --quiet --no-trunc --filter 'name=^/hopaxis-node$')
    if [ -e "$journal/cid" ] || [ -L "$journal/cid" ]; then
        regular "$journal/cid"
        hex "$cid" && [ "$cid" = "$(cat "$journal/cid")" ] || fail '原容器已删除或更换，不能自动恢复。'
    elif [ -z "$cid" ]; then
        if [ "$compose" = 1 ]; then
            dc create --no-recreate --no-build --pull never node
            cid=$(dc ps --all -q node)
        else
            if [ "$bbr_env" = 1 ]; then
                set -- --env HOPAXIS_BBR_HOST=1 --env "HOPAXIS_ALLOW_BBR=$allow_bbr" --env "HOPAXIS_ALLOW_BBR_PERSIST=$persist_bbr" "$image" "$@"
            else
                set -- "$image" "$@"
            fi
            if [ "$node_defaults" = 1 ]; then set -- --env-file "$journal/features" "$@"; fi
            cid=$(docker run --pull never -d --name hopaxis-node --restart unless-stopped --network host \
                --read-only --cap-drop ALL --security-opt no-new-privileges --mount "type=volume,dst=/data,src=$volume" \
                --mount "type=bind,src=$token,dst=/run/secrets/token,readonly" \
                --mount "type=bind,src=$secrets/proxy,dst=/run/secrets/proxy,readonly" \
                --label "io.hopaxis.install=$marker" "$@")
        fi
    fi
    hex "$cid" || fail '请核实只有一个与本机配置匹配的 Node 容器。'
    status=$(docker container inspect "$cid" --format '{{.State.Status}}')
    case "$status" in
        created|exited|running) check_container "$status" ;;
        *) fail '容器不在可安全启动的状态，请先人工核查。' ;;
    esac
    if [ ! -e "$journal/cid" ]; then printf '%s\n' "$cid" >"$journal/cid"; fi
    if [ "$status" != running ]; then
        absent "$journal/online"
        docker container start "$cid" >/dev/null
    fi
    if [ "$compose" = 1 ]; then
        [ "$(dc ps -q node)" = "$cid" ] || fail '未找到唯一运行的新建 Node 容器。'
    fi
    check_container running
    if [ "$image_bridge" = 1 ]; then start_image_host; fi
    printf '%s\n' '容器已运行，正在验证登记和认证心跳。' >&2
}
update_hint() {
    if [ "$image_bridge" = 1 ]; then
        printf '%s\n' '已接入本机 Compose 镜像更新服务。升级与回滚仅在主管理员发起时执行。'
        return
    fi
    if [ "$node_defaults" = 1 ] && [ "$version" != dev ]; then
        if grep -Fxq 'HOPAXIS_ALLOW_UPDATES=0' "$journal/features"; then
            printf '%s\n' '节点更新已在本机关闭。'
        else printf '%s\n' '允许面板按需更新和回滚数据卷内的 Node 程序，保留基础镜像。'; fi
        return
    fi
    printf '项目 %s，服务 node，数据卷 %s，配置 %s。默认未授权更新。\n' "$project" "$volume" "$file"
    if [ "$version" = dev ]; then
        printf '%s\n' '开发版仅用于测试。换到支持更新中心的正式版后再授权。'
    else
        printf '%s\n' '如需授权更新，请确认心跳并备份。宿主机需要 systemd。' \
            '用干净的 root 终端进入已核验的同版正式 Linux 离线包目录。缺少宿主机程序时先运行 sh ./install.sh --offline .' \
            '先执行下方预检命令。' \
            "sh ./setup-updates.sh docker node --project $project --file $file" \
            '仅在维护窗口确认授权后，对预检命令追加 --apply。首次授权会重建节点，断开现有连接。'
    fi
}
native_files() {
    printf 'HOPAXIS_NODE_ID=%s\nHOPAXIS_CONTROLLER=%s\nHOPAXIS_FINGERPRINT=%s\n' \
        "$id" "$controller" "$fingerprint" >"$work/node.env"
    if [ "$bbr_env" = 1 ]; then
        printf 'HOPAXIS_ALLOW_BBR=%s\nHOPAXIS_ALLOW_BBR_PERSIST=%s\n' "$allow_bbr" "$persist_bbr" >>"$work/node.env"
    fi
    if [ "$node_defaults" = 1 ]; then cat "$journal/features" >>"$work/node.env"; fi
    if [ -n "$announce" ]; then printf 'HOPAXIS_ANNOUNCE_ADDRESS=%s\n' "$announce" >>"$work/node.env"; fi
    if [ -n "$name" ]; then
        escaped=$(printf '%s' "$name" | sed 's/["\\]/\\&/g')
        printf 'HOPAXIS_NODE_NAME="%s"\n' "$escaped" >>"$work/node.env"
    fi
    if [ -n "$kernel_actions" ]; then
        printf 'HOPAXIS_KERNEL_ACTIONS=%s\n' "$kernel_actions" >>"$work/node.env"
        if [ "$node_defaults" = 0 ]; then printf 'HOPAXIS_KERNEL_MANIFEST=%s\n' "$HOPAXIS_SUMS_SHA256" >>"$work/node.env"; fi
    fi
    if [ "$node_defaults" = 0 ] && [ "$allow_relays" = 1 ]; then printf '%s\n' 'HOPAXIS_ALLOW_MANAGEMENT_RELAYS=1' >>"$work/node.env"; fi
    printf '%s\n' '[Service]' 'LoadCredential=manager-proxy:/etc/hopaxis/node-proxy' \
        'Environment=HOPAXIS_PROXY_FILE=%d/manager-proxy' >"$work/proxy.conf"
}
start_native() {
    native_guard
    managed "$program"
    managed "$unit_file"
    actual=$("$program" version </dev/null)
    if [ "$mode" = retry ]; then version=$actual; fi
    [ "$actual" = "$version" ] || fail '已安装的程序版本与发布版本不符。'
    if [ "$mode" = native ]; then
        if [ "$drivers" = 1 ]; then
            for driver in realm gost; do managed "/usr/local/lib/hopaxis/$driver"; done
        fi
        if [ ! -e "$journal/ready" ]; then
            stopped
            absent "$data"
            absent /var/lib/private/hopaxis/node
            if [ "$init" = systemd ] && [ ! -e "$drop" ]; then install -d -m 0755 "$drop"; fi
        fi
        [ "$init" != systemd ] || { [ -d "$drop" ] && [ ! -L "$drop" ]; } || fail 'systemd 覆盖目录缺失或不是普通目录。'
        native_files
        if [ "$init" = systemd ]; then owned_file "$work/proxy.conf" "$drop/30-onboarding.conf" 0644; fi
        owned_file "$work/node.env" "$config/node.env" 0600
        owned_file "$journal/proxy" "$config/node-proxy" 0600
        owned_file "$work/empty" "$config/enrollment-token" 0600
        if [ ! -e "$journal/ready" ]; then
            if [ "$init" = systemd ]; then systemctl --system daemon-reload; fi
            : >"$journal/ready"
        fi
        if [ "$init" = systemd ]; then
            overrides=$(systemctl --system show "$unit" --property=DropInPaths --value)
            expected_drop=$drop/30-onboarding.conf
            transport_overrides
            if [ -n "$extra_drop" ]; then expected_drop="$expected_drop $extra_drop"; fi
            [ "$overrides" = "$expected_drop" ] || fail '发现非预期的 systemd 覆盖项，请先人工核实。'
        fi
    elif [ "$proxy" = 1 ]; then
        if [ "$init" = systemd ]; then regular "$drop/30-onboarding.conf"; fi
        regular "$config/node-proxy"
        install -m 0600 "$work/proxy" "$config/node-proxy"
        if [ -d "$journal" ]; then
            private_dir "$journal"
            regular "$journal/proxy"
            install -m 0600 "$work/proxy" "$journal/proxy"
        fi
    fi
    if [ "$init" != systemd ]; then
        state=$(native_state)
        if [ "$state" = active ]; then [ "$resume" = 1 ] || fail 'Node 已运行。'
        else
            if [ "$mode" = native ]; then absent "$journal/online"; fi
            if [ "$init" = openrc ]; then
                if [ "$mode" = native ]; then rc-update add hopaxis-node default; fi
                rc-service hopaxis-node start
            else
                if [ "$mode" = native ]; then update-rc.d hopaxis-node defaults; update-rc.d hopaxis-node enable; fi
                "$unit_file" start
            fi
        fi
        native_active || fail '服务未启动。'
        return
    fi
    [ "$(systemctl --system show "$unit" --property=FragmentPath --value)" = "$unit_file" ] ||
        fail 'systemd 加载的单元与已核验文件不同。'
    state=$(systemctl --system show "$unit" --property=ActiveState --value)
    case "$state" in
        active) [ "$resume" = 1 ] || fail 'Node 已运行，拒绝重复启动。' ;;
        inactive|failed)
            if [ "$mode" = native ]; then
                [ ! -e "$journal/online" ] || fail '已有上线记录且服务已停止，请通过维护入口确认是否启动。'
                systemctl --system enable "$unit"
            fi
            systemctl --system start "$unit" ;;
        *) fail '服务状态正在变化，请稍后重试。' ;;
    esac
    if [ "$mode" = native ]; then
        [ "$(systemctl --system is-enabled "$unit")" = enabled ] || fail '尚未确认 Node 已设为开机自启。'
    fi
    systemctl --system is-active --quiet "$unit" || fail '服务尚未运行，请检查本机状态。'
}
node_status() {
    retry_token=$1
    location=$data
    if [ "$mode" = docker ]; then location=/data; fi
    set -- node-status --data "$location" --id "$id" --fingerprint "$fingerprint" --version "$version" --since "$since"
    if [ "$drivers" = 1 ] || [ "$mode" = docker ]; then set -- "$@" --drivers; fi
    if [ "$retry_token" = 1 ]; then set -- "$@" --retry-token; fi
    if [ "$retry_token" = 2 ]; then set -- "$@" --retry-claim; fi
    if [ -n "$one_paste" ] && [ "$retry_token" = 0 ]; then set -- "$@" --diagnose; fi
    if [ "$mode" = docker ]; then
        if [ "$retry_token" != 0 ]; then docker exec -i "$cid" /usr/local/bin/hopaxis "$@"
        else docker exec "$cid" /usr/local/bin/hopaxis "$@"; fi
    else
        "$program" "$@"
    fi
}
wait_for_heartbeat() {
    # CLI success *and* an online response are required. The response is based
    # on a successful authenticated exchange after this invocation began.
    tries=0 ticks=0
    while [ "$ticks" -lt 75 ]; do
        if answer=$(node_status 0 </dev/null 2>/dev/null); then
            [ "$answer" = online ] || fail '本机 Node 未返回有效的在线证明。'
            if [ "$mode" = docker ]; then check_container running
            else native_active || fail 'Node 服务已停止。'; fi
            return 0
        fi
        # After a lost first response, the panel may already have the
        # public key. Never substitute a new identity for a local certificate.
        if [ -n "$expected_key" ] && [ "$tries" = 0 ]; then
            case "$answer" in enrolled|inner-pin|inner-validity|ws-*|outer-tls|node-cert) answer=pending ;; esac
        fi
        case "$answer" in
            rejected|pending)
                if [ -e "$journal/online" ] || [ "$mode" = upgrade ] || [ "$mode" = repair ]; then
                    fail '原身份尚未就绪，拒绝重新登记。请核对原数据目录和证书。'
                fi
                if [ -n "$one_paste" ]; then
                    if [ "$tries" = 0 ]; then
                        [ -n "${join_lease:-}" ] || fail '缺少本机续办资料，请核对服务和原身份。'
                        response=$(printf '%s\n' "$join_lease" | node_status 2 2>/dev/null) ||
                            fail '节点拒绝续办资料，请核对版本、指纹和本机身份。'
                        unset join_lease
                        [ "$response" = pending ] || fail '未收到节点续办确认。'
                        tries=1
                        continue
                    fi
                    if [ "$answer" = rejected ]; then
                        failure=node-cert
                        fail '节点证书申请被拒绝。请核对续办期限、面板身份、安装参数和撤销状态。'
                    fi
                elif [ "$tries" = 0 ] || [ "$answer" = rejected ]; then
                    [ "$tries" -lt 3 ] || fail '登记连续失败，请核对登记授权并重新执行原命令。'
                    if [ "$answer" = rejected ]; then printf '%s\n' '控制器拒绝登记。请核对节点 ID 和授权期限，重新签发凭据。' >&2; fi
                    read_token
                    # printf is a sh builtin. The verified CLI consumes the
                    # secret from a pipe; the empty service files stay empty.
                    response=$(printf '%s\n' "$secret" | node_status 1 2>/dev/null) || fail '原节点拒绝更新登记凭据，请核对本机身份和版本。'
                    unset secret
                    [ "$response" = pending ] || fail '未收到登记重试确认。'
                    tries=$((tries + 1)) ticks=0
                    continue
                fi ;;
            enrolled|offline) ;;
            drivers) failure=drivers; fail '已收到心跳，但缺少 Realm 或 GOST。请检查 Node 的转发内核。' ;;
            node-cert) failure=node-cert; fail '控制器拒绝节点证书。请核对节点授权与原机密钥。' ;;
            outer-tls) failure=outer-tls; fail '外层 HTTPS 验证失败。请检查站点域名、证书链和系统时间。' ;;
            ws-403|ws-404|ws-502|ws-upgrade) failure=$answer; fail "/api/v2/node/channel 升级失败 ($answer)。请检查反代路径、认证拦截和上游。" ;;
            inner-pin|inner-validity) failure=$answer; fail '内层控制器公钥或证书有效期不符。请先核实控制器，禁止更换原身份。' ;;
            incompatible|version) if [ -n "$one_paste" ]; then failure=version; fi; fail '节点身份、版本或已上报驱动与预期不符。未修改已有身份，请检查服务和驱动。' ;;
            *) fail '无法读取本机状态，请确认同版 Node 支持 node-status 并检查服务日志。' ;;
        esac
        ticks=$((ticks + 1))
        if [ "$ticks" = 1 ]; then printf '%s\n' '等待控制器接受本机认证心跳和驱动上报…'; fi
        sleep 1
    done
    if [ -n "$one_paste" ]; then failure=heartbeat; fi
    fail '尚未收到认证心跳，请核对控制器地址、网络、代理和时钟后重新执行原命令。现有服务与身份已保留。'
}
# Only a pristine, still unregistered official v2.6.3 systemd install is
# eligible for this migration. No user-provided file is sourced or evaluated.
prepare_recovery() {
    [ "$mode" = native ] && [ "$init" = systemd ] && [ -n "$one_paste" ] && [ "$recover_join" = 1 ] ||
        fail '原版 v2.6.3 未登记节点请使用面板的原机恢复命令。'
    private_dir "$journal"
    for part in request features proxy ready marker bbr manifest; do regular "$journal/$part"; done
    absent "$journal/online"
    absent "$config/controller.env"
    absent /etc/systemd/system/hopaxis-controller.service
    absent "$data/update.json"
    [ "$(readlink -f "$data")" = /var/lib/private/hopaxis/node ] &&
        [ "$(stat -c '%u' "$data")" = 0 ] && [ "$(stat -Lc '%a' "$data")" = 700 ] ||
        fail '数据目录不是原生节点的 systemd 私有目录。'
    old_pin=b3124571597b9e18ec6fb557613d6bf00dbea74635265b7c6eb612bb663b10e5
    case "$arch" in
        amd64) old_code=cd2123dc6205e90aa515209dd57f229c4d417182e87c613f39b3de50e2b481bf ;;
        arm64) old_code=ebd0452ca11403045cf3bfea154d553aa1a037cc1d11facf583d301bcce292bf ;;
        armv7) old_code=f02ce4e44491fe14c55ac9d587b8229cc189b617cbcb737f169262d7d2c33e44 ;;
    esac
    native_guard
    managed "$program"
    managed "$unit_file"
    [ "$(hash "$program")" = "$old_code" ] && [ "$(cat "$journal/manifest")" = "$old_pin" ] &&
        [ "$(hash "$unit_file")" = 7a4b755c75582174e8e9a9c67f205c161601cea990a87866f07e4ad989c54b57 ] ||
        fail '原程序、服务或清单不属于官方 v2.6.3，未变更。'
    sed '3s/^.*$/v2.6.3/' "$work/request" > "$work/original.request"
    [ "$(hash "$work/original.request")" = "$(hash "$journal/request")" ] ||
        fail '原节点 ID、控制器指纹、地址或授权不同，未更换原身份。'
    [ "$(cat "$journal/bbr")" = "$allow_bbr:$persist_bbr" ] && [ "$(cat "$journal/proxy")" = system ] ||
        fail '原节点 BBR 权限或代理与当前选择不同，未变更。'
    verify_features
    write_features > "$work/features"
    sed "s/^HOPAXIS_KERNEL_MANIFEST=$old_pin$/HOPAXIS_KERNEL_MANIFEST=$HOPAXIS_SUMS_SHA256/" "$journal/features" > "$work/expected.features"
    [ "$(hash "$work/features")" = "$(hash "$work/expected.features")" ] || fail '本机授权变化。请按原权限重新生成命令。'
    bbr_env=1
    native_files
    for part in node.env node-proxy enrollment-token; do regular "$config/$part"; done
    regular "$drop/30-onboarding.conf"
    [ "$(hash "$work/node.env")" = "$(hash "$config/node.env")" ] &&
        [ "$(hash "$work/proxy.conf")" = "$(hash "$drop/30-onboarding.conf")" ] &&
        [ "$(hash "$journal/proxy")" = "$(hash "$config/node-proxy")" ] && [ ! -s "$config/enrollment-token" ] ||
        fail '原安装配置已手工更改或登记文件不为空。'
    [ "$(systemctl --system show "$unit" -p DropInPaths --value)" = "$drop/30-onboarding.conf" ] &&
        [ "$(systemctl --system show "$unit" -p NeedDaemonReload --value)" = no ] &&
        [ "$(systemctl --system is-enabled "$unit")" = enabled ] && native_active ||
        fail '需要原机已运行的标准 systemd 服务，请先核对服务来源。'
    old_pid=$(systemctl --system show "$unit" -p MainPID --value)
    case "$old_pid" in ''|0|*[!0-9]*) fail '原节点服务进程不可用。' ;; esac
    [ "/proc/$old_pid/exe" -ef "$program" ] || fail '正在运行的服务与原程序不符。'
    old_phase=$("$program" node-status --data "$data" --id "$id" --fingerprint "$fingerprint" --version v2.6.3 2>/dev/null || :)
    case "$old_phase" in
        pending|rejected) ;;
        enrolled) hex "$expected_key" || fail '面板没有原机公钥记录，已保留本机证书。' ;;
        *) fail '本机已有心跳记录或无法核实状态，未替换原程序。' ;;
    esac
    for driver in realm gost; do
        if [ "$drivers" = 1 ]; then managed "/usr/local/lib/hopaxis/$driver"; fi
    done
    resume=1
    migrate=1
}
pending_key() {
    set -- node-status --data "$data" --id "$id" --fingerprint "$fingerprint" --pending-key
    if [ -n "$expected_key" ]; then set -- "$@" --expected-key "$expected_key"; fi
    "$work/hopaxis-linux-$arch" "$@" </dev/null
}
replace_private() {
    private_tmp=$(mktemp "$2.XXXXXXXX") || return 1
    if ! install -m "$3" "$1" "$private_tmp" || ! mv -f "$private_tmp" "$2"; then rm -f "$private_tmp"; return 1; fi
}
undo_migration() {
    # The live identity is never replaced, even on rollback.
    systemctl --system stop "$unit" || return 1
    replace_private "$backup/hopaxis" "$program" 0755 || return 1
    replace_private "$backup/.installed-hopaxis" "$config/.installed-hopaxis" 0600 || return 1
    replace_private "$backup/node.env" "$config/node.env" 0600 || return 1
    for part in request manifest features; do replace_private "$backup/$part" "$journal/$part" 0600 || return 1; done
    exec 8>&-
    systemctl --system start "$unit"
}
migrate_pending() {
    printf '%s\n' '核对原机私钥绑定、待登记状态和未确认用量…'
    checked "hopaxis-linux-$arch" 134217728
    candidate=$work/hopaxis-linux-$arch
    chmod 0700 "$candidate"
    [ "$("$candidate" version)" = "$version" ] || fail '新版本不符合原机恢复条件。'
    # The private state directory gained one executable exception. A pending
    # v2.6.3 install retains its original unit and approval record.
    if [ "$(checksum hopaxis-node.service)" != "$(hash "$unit_file")" ]; then
        checked hopaxis-node.service 1048576
        sed '/^# DynamicUser can mount its private state noexec\./d; /^# directory need the staged, verified Node/d; /^ExecPaths=-\/var\/lib\/private\/hopaxis\/node$/d' "$work/hopaxis-node.service" >"$work/legacy-node.service"
        cmp -s "$unit_file" "$work/legacy-node.service" || fail '服务定义不符合原机恢复条件。'
    fi
    key_before=$(pending_key) || fail '无法证明原机未登记且无业务，未停止服务。'
    hex "$key_before" || fail '本机公钥无效。'
    [ -z "$expected_key" ] || [ "$expected_key" = "$key_before" ] || fail '原机公钥与面板已绑定的身份不符。'
    prepare_recovery
    check_space /usr/local 65536
    check_space "$config" 65536
    backup=$(mktemp -d "$config/recovery-2.6.3.XXXXXXXX")
    cp "$program" "$config/.installed-hopaxis" "$config/node.env" "$journal/request" "$journal/manifest" "$journal/features" "$backup/"
    [ "$(hash "$backup/hopaxis")" = "$old_code" ] || fail '原版程序备份不符。'
    restoring=1
    systemctl --system stop "$unit"
    stopped
    regular "$data/node.db.lock"
    exec 8<"$data/node.db.lock"
    flock -n 8 || fail '原身份仍在使用。'
    [ "$(pending_key)" = "$key_before" ] || fail '停机期间节点身份或业务已变化。'
    for part in node.db node.db-wal node.db-shm; do
        if [ -f "$data/$part" ]; then
            regular "$data/$part"
            install -m 0600 "$data/$part" "$backup/$part"
            [ "$(hash "$data/$part")" = "$(hash "$backup/$part")" ] || fail '节点数据备份核验失败。'
        fi
    done
    printf '%s\n' "$HOPAXIS_SUMS_SHA256" >"$work/manifest"
    hash "$candidate" >"$work/.installed-hopaxis"
    sed "s/^HOPAXIS_KERNEL_MANIFEST=$old_pin$/HOPAXIS_KERNEL_MANIFEST=$HOPAXIS_SUMS_SHA256/" "$backup/node.env" >"$work/new.env"
    replace_private "$candidate" "$program" 0755
    replace_private "$work/.installed-hopaxis" "$config/.installed-hopaxis" 0600
    replace_private "$work/new.env" "$config/node.env" 0600
    for part in request manifest features; do replace_private "$work/$part" "$journal/$part" 0600; done
    exec 8>&-
    printf '原程序和身份已备份到 %s，继续使用同一密钥。\n' "$backup"
}
read_binding() {
    # Legacy wizard files have unquoted IDs and pins. Do not eval or source
    # EnvironmentFile contents (even for explicitly confirmed maintenance).
    awk -v key="$1" 'index($0,key "=")==1 {if(++n>1) exit 1; print substr($0,length(key)+2)}' "$config/node.env"
}
: >"$work/empty"
if [ "$mode" = native ] || [ "$mode" = docker ]; then
    if [ -e "$config" ] || [ -L "$config" ]; then private_dir "$config"; fi
    if [ "$compose" = 1 ]; then compose_cli "$work" version >/dev/null || missing_tool compose; fi
    printf '%s\n' "$mode" "$compose" "$version" "$arch" "$id" "$controller" "$fingerprint" "$announce" "$name" "$drivers" "$proxy" >"$work/request"
    # Omit absent grants entirely to retain byte-for-byte compatibility with
    # existing journals. SSH preflight uses the exact same canonical order.
    if [ -n "$kernel_actions" ]; then printf 'kernel-actions=%s\n' "$kernel_actions" >>"$work/request"; fi
    if [ "$allow_relays" = 1 ]; then printf '%s\n' 'allow-management-relays=1' >>"$work/request"; fi
    if [ -e "$journal" ] || [ -L "$journal" ]; then
        private_dir "$journal"
        regular "$journal/request"
        if [ "$recover_join" = 1 ] && [ "$(sed -n '3p' "$journal/request")" = v2.6.3 ]; then failure=identity; prepare_recovery
        else resume_install; fi
    else
        [ "$recover_join" = 0 ] || fail '没有找到可恢复的原机接入记录。新机请重新签发安装命令。'
        fresh
    fi
    if [ -n "$one_paste" ]; then
        if [ "$resume" = 0 ] || [ ! -f "$journal/online" ]; then claim_install; else unset join_ticket; fi
        if [ "$migrate" = 1 ]; then failure=identity; migrate_pending; fi
    else
        confirm_fingerprint
    fi
else
    private_dir "$config"
    regular "$config/node.env"
    regular "$config/enrollment-token"
    [ ! -s "$config/enrollment-token" ] || fail '请先核查旧登记文件，保留 0600 的空文件。'
    id=$(read_binding HOPAXIS_NODE_ID)
    fingerprint=$(read_binding HOPAXIS_FINGERPRINT)
    announce=$(read_binding HOPAXIS_ANNOUNCE_ADDRESS)
    valid_id "$id" && hex "$fingerprint" || fail '无法安全读取原节点 ID 或指纹，请人工核对原配置。'
    native_guard
    stopped
    printf '保留原节点配置和私有数据，执行 %s。操作完成后启动 Node。\n' "$mode" >&2
    confirm "$mode $unit"
fi
if [ "$mode" = docker ]; then
    tag=ghcr.io/loong1996/hopaxis:${version#v}
    if [ "$version" = dev ]; then tag=hopaxis:dev; fi
fi
if [ "$resume" = 0 ]; then
    if [ "$mode" != retry ]; then
        required=98304
        if [ "$drivers" = 1 ] || [ "$mode" = docker ]; then required=262144; fi
        check_space "$work" "$required"
        if [ "$mode" != docker ]; then check_space /usr/local 65536; fi
        install_release
    fi
    if [ "$mode" = docker ]; then
        image=$(docker image inspect "$tag" --format '{{.Id}}')
        check_image
        actual=$(docker run --pull never --rm --network none --read-only --cap-drop ALL --security-opt no-new-privileges "$image" version)
        [ "$actual" = "$version" ] || fail 'Docker 镜像版本不匹配。'
        if [ ! -d "$config" ]; then absent "$config"; install -d -m 0700 "$config"; fi
    fi
    private_dir "$config"
    check_grants
    printf '%s\n' system >"$work/proxy"
    if [ "$proxy" = 1 ]; then read_proxy; fi
    if [ "$mode" = docker ] && [ -f "$work/setup-bbr.sh" ]; then
        if [ -d /run/systemd/system ] || command -v rc-update >/dev/null || command -v update-rc.d >/dev/null; then
            HOPAXIS_ALLOW_BBR=$allow_bbr HOPAXIS_ALLOW_BBR_PERSIST=$persist_bbr HOPAXIS_CONTROLLER=$controller sh "$work/setup-bbr.sh" install --id "$id" \
                --fingerprint "$fingerprint" --program "$work/hopaxis-linux-$arch" \
                --sha256 "$(checksum "hopaxis-linux-$arch")" </dev/null
        else
            printf '%s\n' '未检测到支持的服务管理器，请在宿主机配置 hopaxis bbr-host 后再使用 BBR。' >&2
        fi
    fi
    if [ "$mode" = docker ] && [ -f "$work/hopaxis-linux-$arch" ]; then
        case "$version" in dev|v2.1[1-9].*|v2.[2-9][0-9].*|v2.[0-9][0-9][0-9]*.*)
            install_host_command "$work/hopaxis-linux-$arch" "$(checksum "hopaxis-linux-$arch")" ||
                printf '%s\n' '未覆盖宿主机程序，可在核对目录后用 install.sh --commands-only 补装命令。' >&2 ;;
        esac
    fi
    if [ "$mode" = native ] || [ "$mode" = docker ]; then begin_install; fi
elif [ "$mode" = docker ]; then
    regular "$journal/image"
    image=$(cat "$journal/image")
    check_image
fi
if [ "$resume" = 1 ]; then check_grants; fi
printf '%s\n' '3/3　检查程序版本、启动状态、登记和认证心跳'
if [ -n "$one_paste" ]; then failure=service; fi
stage start
since=$(date +%s)
if [ "$mode" = docker ]; then start_docker </dev/null; else start_native </dev/null; fi
if [ "$migrate" = 1 ]; then
    ready=0
    while [ "$ready" -lt 15 ]; do
        phase_now=$(node_status 0 </dev/null 2>/dev/null || :)
        if [ -n "$expected_key" ]; then
            case "$phase_now" in enrolled|inner-pin|inner-validity|node-cert|online) phase_now=bound; break ;; esac
        fi
        if [ "$phase_now" = pending ]; then break; fi
        ready=$((ready+1))
        sleep 1
    done
    { [ "$phase_now" = pending ] || [ "$phase_now" = bound ]; } && [ "$(pending_key)" = "$key_before" ] ||
        fail '新程序未能确认原公钥及待登记状态。'
    restoring=0
fi
if [ -n "$one_paste" ]; then failure=node-cert; fi
stage enroll
wait_for_heartbeat
if [ "$mode" = native ] || [ "$mode" = docker ]; then : >"$journal/online"; fi
if [ -n "$one_paste" ] && [ -n "${loader:-}" ] && [ "$loader" = "$work/hopaxis-claim-linux-$arch" ]; then
    "$loader" finish "$scope" || :
fi
# Inspect the running mount namespace. The host can show different flags.
# Never undo a successful registration when an update permission is missing.
if [ "$mode" != docker ] && [ "$init" = systemd ]; then
    node_pid=$(systemctl --system show "$unit" -p MainPID --value 2>/dev/null || :)
    case "$node_pid" in ''|0|*[!0-9]*) ;; *)
        if [ -r "/proc/$node_pid/mountinfo" ] && awk '
            $5=="/var/lib/private/hopaxis/node" || $5=="/var/lib/hopaxis/node" {
                found=1; blocked=($6 ~ /(^|,)noexec(,|$)/)
            }
            END {exit !(found && blocked)}
        ' "/proc/$node_pid/mountinfo"; then
            printf '%s\n' '节点数据目录禁止执行程序（noexec），不影响已接入身份。请到节点维护 → 升级预检修复。' >&2
        fi ;;
    esac
fi
stage online
printf '节点 %s 已上线，%s 认证心跳与所需驱动已确认。\n' "$id" "$version"
if [ "$compose" = 1 ]; then update_hint; fi
