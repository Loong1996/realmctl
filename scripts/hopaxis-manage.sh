#!/bin/sh
# Manage one HopAxis role on this host. Never source project files.
set +x +v +a
set -eu
umask 077
PATH=/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin
export PATH
unset CDPATH ENV BASH_ENV DOCKER_API_VERSION DOCKER_DEFAULT_PLATFORM DOCKER_AUTH_CONFIG DOCKER_CONTEXT DOCKER_HOST DOCKER_CONFIG DOCKER_TLS_VERIFY DOCKER_TLS \
    DBUS_SYSTEM_BUS_ADDRESS SYSTEMD_BUS_ADDRESS SYSTEMD_HOST SYSTEMD_MACHINE
export LC_ALL=C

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
        '用法  hopaxis-manage.sh [--compose 目录 --project 项目名] controller|node [操作]' \
        '全局入口 hopaxis-manage menu，所有角色清理后可选 cleanup，独立 Docker Node 用 --docker-node node [操作]' \
        '查看  status（默认）、logs 或 follow [行数 1–200]、version' \
        '维护  start、stop、restart，必须在交互终端确认具体服务。' \
        'Node 向导  node menu，可选 install、retry、repair、upgrade、uninstall（保留配置与数据）。' \
        '面板/Node  reinstall、uninstall（保留数据和原镜像）、purge（永久删除并清理闲置的受管镜像）、controller passwd、node tools|inventory|proxy' \
        '默认使用本机 systemd、OpenRC 或 SysV。容器清理仅支持安装器登记的部署。'
}

sha() { result=$(sha256sum <"$1") || exit 1; printf '%s\n' "${result%% *}"; }
prompt() { printf '%s\n' "$1" >&2; IFS= read -r answer || fail '已取消。'; }
terminal() { [ -t 0 ] && [ -t 2 ] || fail '请从交互式 SSH 终端运行向导。'; }
managed_file() {
    record=/etc/hopaxis/.installed-${1##*/}
    [ -f "$1" ] && [ ! -L "$1" ] && [ ! -L "$record" ] && [ -f "$record" ] &&
        [ "$(sha "$1")" = "$(cat "$record")" ] || fail '缺少校验记录或已被手工修改，拒绝操作。'
}
# Installed companions are pinned by the root-only installation records.
# Portable copies must have a verified release manifest next to the manager.
companion() {
    case "$0" in
        /usr/local/bin/hopaxis-manage)
            [ ! -L /etc/hopaxis ] && [ "$(stat -c '%u:%a' /etc/hopaxis)" = 0:700 ] || fail '配置目录权限异常。'
            managed_file "$0"
            helper=/usr/local/lib/hopaxis/$1
            managed_file "$helper" ;;
        *)
            here=$(cd -P -- "$(dirname -- "$0")" && pwd -P)
            helper=$here/$1
            [ -f "$helper" ] && [ ! -L "$helper" ] && [ -f "$here/SHA256SUMS" ] && [ ! -L "$here/SHA256SUMS" ] ||
                fail '请在经核验的完整发行目录使用，或先安装全局命令。'
            expected=$(awk -v file="$1" '{sub(/^\*/, "", $2); sub(/^\.\//,"",$2)}
              $2==file {if(++n>1||NF!=2)exit 1;print tolower($1)} END{if(n!=1)exit 1}' "$here/SHA256SUMS")
            [ "$(sha "$helper")" = "$expected" ] || fail '管理组件摘要不符。' ;;
    esac
}
linux_helper() (
    companion hopaxis-manage-linux.py
    command -v python3 >/dev/null || missing_tool python3
    exec python3 -I -B "$helper" "$@"
)
choose_action() {
    printf '%s\n' '1 状态  2 版本  3 日志摘要  4 持续日志（Ctrl+C 结束）' \
        '5 启动  6 停止  7 重启  8 保留数据重装  9 保留数据和原镜像卸载  10 彻底清理' >&2
    if [ "$role" = controller ]; then printf '%s\n' '11 离线改密（保留两步验证）' >&2; fi
    if [ -z "$directory" ]; then
        printf '%s\n' '12 安装  13 修复  14 从发行包升级' >&2
        if [ "$role" = node ]; then printf '%s\n' '15 首次接入代理  16 安装或更新转发工具  17 工具清单  18 重试登记' >&2; fi
    fi
    prompt '选择操作，回车退出'
    case "$answer" in
        1) action=status ;; 2) action=version ;; 3) action=logs ;; 4) action=follow ;;
        5) action=start ;; 6) action=stop ;; 7) action=restart ;; 8) action=reinstall ;;
        9) action=uninstall ;; 10) action=purge ;; 11) action=passwd ;; 12) action=install ;;
        13) action=repair ;; 14) action=upgrade ;; 15) action=proxy ;; 16) action=tools ;;
        17) action=inventory ;; 18) action=retry ;; ''|0) exit 0 ;; *) fail '无效操作。' ;;
    esac
}
main_menu() {
    terminal
    printf '%s\n' 'HopAxis · 本机管理' '1 原生面板  2 原生 Node  3 一键 Docker 面板' \
        '4 Compose Node  5 独立 Docker Node  6 其他 Compose 项目' \
        '7 自控下载镜像（本次会话禁回源）  8 一键安装 Docker 面板  9 清理共享程序和历史镜像  0 退出' >&2
    prompt '请选择部署方式'
    case "$answer" in
        1) role=controller ;;
        2) role=node ;;
        3) prompt '安装目录（默认 /opt/hopaxis）'; directory=${answer:-/opt/hopaxis}; project=hopaxis-panel; role=controller ;;
        4) role=node; directory=/etc/hopaxis/compose-node; project=hopaxis-node ;;
        5) role=node; directory=/etc/hopaxis; project=hopaxis-node; standalone=1 ;;
        6) prompt 'Compose 项目绝对路径'; directory=$answer; prompt '项目名'; project=$answer
           prompt '角色 controller 或 node'; role=$answer ;;
        7) prompt '受控 HTTPS 镜像根地址，英文逗号分隔'
           [ -n "$answer" ] || fail '未设置镜像。'
           HOPAXIS_MIRRORS=$answer HOPAXIS_MIRROR_ONLY=1
           prompt '从独立可信渠道取得的 SHA256SUMS 摘要'
           HOPAXIS_SUMS_SHA256=$answer
           [ "${#answer}" = 64 ] || fail '需要 64 位摘要。'
           export HOPAXIS_MIRRORS HOPAXIS_MIRROR_ONLY HOPAXIS_SUMS_SHA256
           exec /bin/sh "$0" menu ;;
        9) linux_helper cleanup; exit 0 ;;
        8) companion install-panel-docker.sh
           prompt '已核验的发布版本（v2.x.y 或 dev）'
           set -- install --version "$answer"
           if [ -z "${HOPAXIS_SUMS_SHA256:-}" ]; then
               prompt '独立核验的清单摘要'; set -- "$@" --sha256 "$answer"
               prompt '离线目录（回车使用官方来源）'; if [ -n "$answer" ]; then set -- "$@" --offline "$answer"; fi
           fi
           prompt '默认只监听本机。输入 install controller 确认'
           [ "$answer" = 'install controller' ] || fail '已取消。'
           exec bash "$helper" "$@" ;;
        ''|0) exit 0 ;; *) fail '无效部署方式。' ;;
    esac
    choose_action
    if [ "$standalone" = 1 ]; then exec /bin/sh "$0" --docker-node node "$action"; fi
    if [ -n "$directory" ]; then exec /bin/sh "$0" --compose "$directory" --project "$project" "$role" "$action"; fi
    exec /bin/sh "$0" "$role" "$action"
}
release_wizard() {
    terminal
    companion install.sh
    if [ "$action" = tools ]; then
        prompt '选择工具（英文逗号分隔 realm,gost,nginx,socat,fxp,forwardxwg，Realm 与 GOST 成对安装）'
        list=$answer
        set -- --tools-only --tools "$list"
        case ",$list," in
            *,fxp,*) prompt '输入 release 使用固定上游 v2.3.314，或输入获授权的本机 FXP 绝对路径'
                if [ "$answer" = release ]; then set -- "$@" --fxp-release
                else
                    set -- "$@" --fxp "$answer"
                    prompt 'FXP 的独立可信 SHA-256'; set -- "$@" "$answer"
                fi
                prompt '仅与可信对端通信，输入 trusted peers 明确授权'
                [ "$answer" = 'trusted peers' ] || fail '已取消。'
                set -- "$@" --trusted-fxp-peers ;;
        esac
        case ",$list," in
            *,forwardxwg,*) prompt '安装并授权独立适配器请输入 forwardxwg'
                [ "$answer" = forwardxwg ] || fail '已取消。'
                set -- "$@" --allow-forwardxwg ;;
        esac
        prompt '升级已安装的受管工具？输入 upgrade 开启，其他输入仅新增'
        if [ "$answer" = upgrade ]; then set -- "$@" --upgrade; fi
    else
        set -- "$role"
        if [ "$action" = upgrade ]; then set -- "$@" --upgrade; fi
    fi
    if [ -z "${HOPAXIS_VERSION:-}" ]; then
        prompt '发布版本（v2.x.y 或 dev）'
        HOPAXIS_VERSION=$answer; export HOPAXIS_VERSION
    fi
    if [ -z "${HOPAXIS_SUMS_SHA256:-}" ]; then
        prompt '已核验的离线发布目录（回车改用在线清单摘要）'
        if [ -n "$answer" ]; then set -- "$@" --offline "$answer"
        else
            prompt '独立核验的清单 SHA-256'
            [ "${#answer}" = 64 ] || fail '需输入有效的清单摘要。'
            HOPAXIS_SUMS_SHA256=$answer; export HOPAXIS_SUMS_SHA256
        fi
    fi
    if [ "$action" = tools ] && [ -n "${HOPAXIS_SUMS_SHA256:-}" ] && [ -z "${HOPAXIS_MIRRORS:-}" ]; then
        case ",$list," in *,nginx,*|*,socat,*)
            prompt '允许从已配置系统源安装选中软件包？可能启动 Nginx。输入 packages 开启'
            if [ "$answer" = packages ]; then set -- "$@" --packages; fi ;;
        esac
    fi
    prompt "保留本机数据和配置。请先停机并备份，输入 $action $role 确认"
    [ "$answer" = "$action $role" ] || fail '已取消。'
    exec /bin/sh "$helper" "$@"
}

directory=
standalone=0 proxy_only=0
project=
case ${1:-} in
    ''|-h|--help) usage; exit 0 ;;
    cleanup) [ "$#" = 1 ] || fail '多余参数。'; terminal; linux_helper cleanup; exit 0 ;;
    menu) [ "$#" = 1 ] || fail '多余参数。'; main_menu ;;
    --docker-node)
        [ "${2:-}" = node ] || fail '仅适用于独立 Docker Node。'
        standalone=1 directory=/etc/hopaxis project=hopaxis-node
        shift ;;
    --compose)
        [ "$#" -ge 5 ] && [ "$3" = --project ] && [ -n "$2" ] || fail '请同时指定 Compose 目录和项目名。'
        project=$4
        case $project in ''|[-_]*|*[!a-z0-9_-]*) fail 'Compose 项目名无效。' ;; esac
        case $2 in -*) fail '请提供明确的 Compose 目录路径。' ;; esac
        # Keep a trailing newline in a directory name until it can be rejected.
        directory=$(cd -P "$2" 2>/dev/null && printf '%s.' "$PWD") || fail '无法打开 Compose 目录。'
        directory=${directory%.}
        case $directory in *[[:cntrl:]]*) fail '路径包含控制字符。' ;; esac
        shift 4 ;;
esac
role=${1:-}
case $role in controller|node) ;; *) usage >&2; exit 2 ;; esac
action=${2:-status}
if [ "$action" = menu ] && { [ -n "$directory" ] || [ "$role" = controller ]; }; then
    terminal
    [ "$#" = 2 ] || fail '多余参数。'
    choose_action
fi
if [ -n "$directory" ]; then
    case "$action" in
        uninstall|purge|reinstall|passwd)
            [ "$#" = 2 ] || fail '多余参数。'
            terminal
            linux_helper docker "$role" "$action" "$directory" "$project"; exit 0 ;;
        status|version|logs|follow|start|stop|restart) ;;
        *) fail '该操作不适用于容器。' ;;
    esac
fi
init_file=/etc/init.d/hopaxis-$role
init=systemd
if [ -z "$directory" ] && { [ -e "$init_file" ] || [ -L "$init_file" ]; }; then
    managed_file "$init_file"
    if grep -Fxq '# HopAxis openrc' "$init_file"; then init=openrc
    elif grep -Fxq '# HopAxis sysv' "$init_file"; then init=sysv
    else fail '不支持的 init.d 服务。'; fi
fi
if [ -z "$directory" ]; then
    case "$action" in
        purge|passwd|uninstall|install|repair|upgrade|reinstall|proxy|tools|inventory)
            [ "$#" = 2 ] || fail '多余参数。'
            if [ "$action" != inventory ]; then terminal; fi ;;
    esac
    case "$role/$action" in
        node/purge|controller/purge|controller/passwd|controller/uninstall)
            linux_helper native "$role" "$action"; exit 0 ;;
        node/uninstall) if [ "$init" != systemd ]; then linux_helper native node uninstall; exit 0; fi ;;
        node/reinstall) action=repair ;;
        node/proxy)
            printf '%s\n' '仅调整首次接入文件。已在线配置优先，请在节点维护 → 管理代理中验证并切换。' >&2
            action=retry; proxy_only=1 ;;
        controller/install|controller/repair|controller/upgrade|controller/reinstall|node/tools) release_wizard ;;
        node/inventory)
            for item in /usr/local/lib/hopaxis/realm /usr/local/lib/hopaxis/gost /usr/local/lib/hopaxis/fxp /usr/local/lib/hopaxis/forwardxwg nginx socat; do
                path=$(command -v "$item" || :)
                if [ -n "$path" ] && [ -x "$path" ]; then
                    printf '%s  %s  SHA-256 %s\n' "${item##*/}" "$path" "$(sha "$path")"
                else printf '%s  未安装\n' "${item##*/}"; fi
            done
            exit 0 ;;
    esac
fi
case $action in
    menu|install|retry|repair|upgrade|uninstall)
        [ "$role" = node ] && [ -z "$directory" ] && [ "$#" -eq 2 ] ||
            fail '本机向导仅适用于 node，不能操作 Compose 项目。'
        [ -t 0 ] && [ -t 2 ] || fail '请从交互式 SSH 终端运行向导。'
        if [ "$action" = menu ]; then
            printf '%s\n' 'HopAxis Node · 本机维护' \
                '1  安装并登记新机      2  原机重试登记' \
                '3  修复并启动          4  从发布包升级' \
                '5  卸载服务并保留数据  6  查看状态' \
                '7  日志摘要            8  停止' \
                '9  启动               10  持续日志' \
                '11 工具清单           12  安装工具' \
                '13 彻底清理           14  首次接入代理    0 退出' >&2
            IFS= read -r choice || exit 1
            case "$choice" in
                1) action=install ;; 2) action=retry ;; 3) action=repair ;;
                4) action=upgrade ;; 5) exec /bin/sh "$0" node uninstall ;; 6) action=status ;;
                7) action=logs ;; 8) action=stop ;; 9) action=start ;;
                10) action=follow ;; 11) exec /bin/sh "$0" node inventory ;; 12) action=tools; release_wizard ;;
                13) exec /bin/sh "$0" node purge ;; 14) exec /bin/sh "$0" node proxy ;;
                0|'') exit 0 ;; *) fail '无效选项。' ;;
            esac
        fi ;;
esac
case $action in
    logs|follow)
        [ "$#" -le 3 ] || fail '请只提供一个行数。'
        lines=${3:-30}
        case $lines in [1-9]|[1-9][0-9]|1[0-9][0-9]|200) ;; *) fail '行数须为 1 到 200。' ;; esac ;;
    status|version|start|stop|restart|install|retry|repair|upgrade|uninstall) [ "$#" -le 2 ] || fail '多余的参数。' ;;
    *) usage >&2; exit 2 ;;
esac

unit=hopaxis-$role.service
system_unit() { systemctl --system --no-pager --no-ask-password "$@" "$unit" 2>/dev/null; }
local_docker() { docker --host unix:///var/run/docker.sock "$@"; }
inspect_field() { local_docker container inspect --format "$1" "$id" 2>/dev/null; }
resolve() {
    if [ "$init" != systemd ]; then
        managed_file "$init_file"
        state=$(linux_helper init "$role" state) || fail '无法核实进程状态。'
        target=$init/hopaxis-$role
    elif [ -z "$directory" ]; then
        [ "$(system_unit show --property=LoadState --value)" = loaded ] || fail '单元未加载，请确认已安装且有访问权限。'
        state=$(system_unit show --property=ActiveState --value) || fail '无法读取服务状态。'
        target=$unit
    else
        # Direct Docker queries avoid parsing untrusted Compose files, using
        # remote contexts, resolving dependencies or creating any resources.
        if [ "$standalone" = 1 ]; then
            id=$(linux_helper docker node identify "$directory" "$project")
        else
            id=$(local_docker container ls --all --quiet --no-trunc \
            --filter "label=com.docker.compose.project=$project" \
            --filter "label=com.docker.compose.project.working_dir=$directory" \
            --filter "label=com.docker.compose.service=$role" \
            --filter 'label=com.docker.compose.oneoff=False' 2>/dev/null) || fail '无法连接本机 Docker。'
        fi
        case $id in ''|*[!0-9a-f]*) fail '未找到唯一的现有服务容器，请核对目录、项目名和角色。' ;; esac
        [ "${#id}" -eq 64 ] || fail '容器 ID 不完整。'
        [ "$(inspect_field '{{index .Config.Entrypoint 0}}')" = /usr/local/bin/hopaxis ] &&
            [ "$(inspect_field '{{index .Config.Cmd 0}}')" = "$role" ] || fail '容器入口与 HopAxis 服务角色不符。'
        state=$(inspect_field '{{.State.Status}}') || fail '无法读取容器状态。'
        target=$project/$role
    fi
    case $state in
        active|inactive|activating|deactivating|failed|reloading|maintenance|refreshing|running|exited|created|paused|restarting|removing|dead) ;;
        *) fail '无法识别服务状态。' ;;
    esac
}

show_status() {
    if [ -n "$directory" ]; then
        printf 'Compose 目录 %s\n容器 %s\n' "$directory" "$id"
    fi
    printf '服务 %s  状态 %s\n' "$target" "$state"
}

# Output only fixed event descriptions and an ISO timestamp. Free-form error
# strings, command lines, URLs, connection details and credentials stay local.
log_source() {
    set --
    if [ "$action" = follow ]; then set -- -f; fi
    if [ -n "$directory" ]; then
        local_docker container logs --timestamps --tail "$lines" "$@" "$id" 2>&1
    elif [ "$init" != systemd ]; then
        tail "$@" -n "$lines" "/var/log/hopaxis-$role.log" 2>/dev/null
    else
        journalctl --system --no-pager --output=short-iso -u "$unit" -n "$lines" "$@" 2>/dev/null
    fi
}
recent_logs() {
    if [ "$action" = follow ]; then
        # Keep the filter streaming. Never expose raw errors, even on failure.
        { log_source || printf '\n%s\n' 'HOPAXIS_STREAM_FAILED'; } | filter_events
    else
        records=$(log_source) || fail '无法读取服务日志。'
        printf '%s\n' "$records" | filter_events
    fi
}
filter_events() {
    awk '
    /^HOPAXIS_STREAM_FAILED$/ {failed=1; exit 1}
    NF {
        event=""
        if (/HopAxis .* Controller https:/) event="控制器开始监听"
        else if (/已启动，可用驱动/) event="Node 已启动"
        else if (/应用版本 [0-9]+ 失败/) event="应用配置失败"
        else if (/版本 [0-9]+ 已生效/) event="配置已生效"
        else if (/管理连接异常/) event="管理连接异常，保留已确认版本"
        else if (/证书续期失败/) event="证书续期失败"
        else if (/采样失败/) event="采样失败"
        else if (/插件任务处理失败/) event="插件任务处理失败"
        else if (/通知状态检查失败/) event="通知检查失败"
        else if (/TLS handshake error/) event="TLS 握手失败"
        else if (/address already in use/) event="地址或端口已占用"
        else if (/permission denied/) event="权限不足"
        else if (/Started HopAxis/) event="服务已启动"
        else if (/Stopped HopAxis/) event="服务已停止"
        else if (/Failed to start|Failed with result|Main process exited/) event="服务异常退出或启动失败"
        if (event=="") { hidden++; next }
        stamp=substr($1,1,19)
        if (stamp !~ /^[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]$/) stamp="--"
        print stamp, event
        fflush()
        shown++
    }
    END {
        if (failed) exit 1
        if (!shown) print "暂无可显示的标准事件。"
        if (hidden) print "已隐藏其他日志行数", hidden
    }'
}

# Execute only a verified companion, never a script discovered via PATH.
node_wizard() {
    [ "$(id -u)" = 0 ] && [ "$(uname -s)" = Linux ] || fail '请在 Linux 上以 root 运行。'
    pinned=
    here=$(cd -P -- "$(dirname -- "$0")" && pwd -P)
    if [ "$0" = /usr/local/bin/hopaxis-manage ]; then
        companion join-node.sh
        pinned=$(sha "$helper")
        here=/usr/local/lib/hopaxis
    fi
    helper=$here/join-node.sh
    [ -f "$helper" ] && [ ! -L "$helper" ] || fail '请在同一目录准备经核验的 join-node.sh。'
    work=$(mktemp -d /tmp/hopaxis-manage.XXXXXXXX)
    trap 'rm -rf "$work"' EXIT
    trap 'exit 1' INT TERM HUP
    cp "$helper" "$work/join-node.sh"
    helper=$work/join-node.sh
    if [ -n "${pinned:-}" ]; then
        expected=$pinned
    elif [ -f "$here/SHA256SUMS" ] && [ ! -L "$here/SHA256SUMS" ]; then
        expected=$(awk '
            {sub(/^\*/, "", $2); sub(/^\.\//,"",$2)}
            $2=="join-node.sh" {if(++n>1 || NF!=2)exit 1;print tolower($1)}
            END{if(n!=1)exit 1}' "$here/SHA256SUMS") || fail '请核对发布包清单。'
    else
        prompt '请输入从可信渠道取得的 join-node.sh SHA-256 摘要'
        expected=$answer
    fi
    [ "${#expected}" -eq 64 ] && [ "$(sha "$helper")" = "$expected" ] || fail '接入脚本校验失败。'
    set -- "$action"
    if [ "$action" = install ]; then
        prompt '部署方式（回车为 native，或输入 docker、compose）'
        deployment=${answer:-native}
        case "$deployment" in native|docker|compose) ;; *) fail '部署方式无效。' ;; esac
        prompt '节点 ID'
        node_id=$answer
        prompt '管理地址（https://主机:端口）'
        address=$answer
        case "$address" in *[[:space:][:cntrl:]]*) fail '管理地址包含空白或控制字符。' ;; esac
        printf '%s\n' "$address" | grep -Eq '^https://([a-zA-Z0-9_.-]+|\[[a-fA-F0-9:]+\])(:[0-9]+)?$' ||
            fail '管理地址仅允许 HTTPS 主机和端口，不得包含凭据。'
        prompt '控制器公钥指纹（64 位十六进制）'
        if [ "$deployment" = compose ]; then set -- docker --compose; else set -- "$deployment"; fi
        set -- "$@" --id "$node_id" --controller "$address" --fingerprint "$answer"
    fi
    if [ "$action" != retry ]; then
        if [ -z "${HOPAXIS_VERSION:-}" ]; then
            prompt '发布版本（v2.x.y，开发包输入 dev）'
            HOPAXIS_VERSION=$answer
            export HOPAXIS_VERSION
        fi
        if [ -z "${HOPAXIS_SUMS_SHA256:-}" ]; then
            if [ -n "$pinned" ]; then
                prompt '已核验的离线发布目录（请填写完整路径）'
                [ -n "$answer" ] || fail '缺少离线目录，请先指定镜像和清单摘要或准备离线包。'
            else
                prompt '已核验的离线发布目录（回车为脚本所在目录）'
            fi
            set -- "$@" --offline "${answer:-$here}"
        fi
        if [ "$action" = install ] && [ -n "${HOPAXIS_SUMS_SHA256:-}" ]; then
            prompt '从面板缓存优先下载并禁回源？输入 yes 开启'
            if [ "$answer" = yes ]; then set -- "$@" --panel-first; fi
        fi
        if [ "$1" != docker ]; then
            prompt '同时安装外置 Realm 和 GOST？输入 yes 开启，回车跳过'
            if [ "$answer" = yes ]; then set -- "$@" --drivers; fi
        fi
    fi
    if [ "${proxy_only:-0}" = 1 ]; then set -- "$@" --proxy
    elif [ "$action" != upgrade ]; then
        prompt '设置首次接入管理代理？输入 yes 开启，回车跳过'
        if [ "$answer" = yes ]; then set -- "$@" --proxy; fi
    fi
    /bin/sh "$helper" "$@"
    exit 0
}

can_remove_binary() {
    [ "$(systemctl --system show hopaxis-controller.service --property=LoadState --value)" = not-found ] || return 1
    [ ! -e /etc/systemd/system/hopaxis-controller.service ] && [ ! -e /etc/hopaxis/.installed-hopaxis-controller.service ] || return 1
    [ -d /proc/self ] || return 1
    for process in /proc/[0-9]*/exe; do
        if [ "$process" -ef /usr/local/bin/hopaxis ]; then return 1; fi
    done
    return 0
}
uninstall_node() {
    [ "$(id -u)" = 0 ] && [ "$(uname -s)" = Linux ] || fail '请在 Linux 上以 root 运行。'
    file=/etc/systemd/system/$unit
    [ ! -L /etc/hopaxis ] && [ "$(stat -c '%u:%a' /etc/hopaxis)" = 0:700 ] || fail '请核实本机配置目录权限。'
    resolve
    show_status
    case "$state" in inactive|failed) ;; *) fail '请先用 node stop 停止服务。' ;; esac
    managed_file "$file"
    printf '%s\n' '仅卸载 Node 单元。保留私有数据、代理、配置、覆盖项和驱动。请在控制器单独撤销不再使用的身份。' >&2
    prompt "请输入 uninstall $unit 确认"
    [ "$answer" = "uninstall $unit" ] || fail '操作已取消。'
    original=$state
    resolve
    [ "$state" = "$original" ] && [ "$(system_unit show --property=FragmentPath --value)" = "$file" ] ||
        fail '服务目标或状态已变化。'
    managed_file "$file"
    system_unit disable >/dev/null || fail '无法禁用服务。'
    managed_file "$file"
    # Keep the digest for a same-release repair with preserved drop-ins.
    rm "$file"
    systemctl --system daemon-reload
    printf '%s\n' '已卸载 Node 服务，保留节点数据。'
    if [ -f /usr/local/bin/hopaxis ] && can_remove_binary; then
        prompt '如确认没有其他使用者，输入 remove hopaxis 删除共享主程序，回车保留'
        if [ "$answer" = 'remove hopaxis' ]; then
            can_remove_binary || fail '主程序仍有其他使用者，已保留。'
            managed_file /usr/local/bin/hopaxis
            rm /usr/local/bin/hopaxis "$record"
            printf '%s\n' '已删除主程序。'
        fi
    fi
}
case "$action" in
    install|retry|repair|upgrade) node_wizard ;;
    uninstall) uninstall_node; exit 0 ;;
esac

id=
resolve
show_status
case $action in
    status) exit 0 ;;
    logs|follow) recent_logs; exit 0 ;;
    version)
        if [ -n "$directory" ]; then
            version=$(inspect_field '{{index .Config.Labels "org.opencontainers.image.version"}}') || fail '无法获取镜像版本。'
        else
            version=$(hopaxis version 2>/dev/null) || fail '无法获取已安装程序版本。'
        fi
        case $version in
            dev) ;;
            ''|*[!0-9v.]*) fail '缺少可识别的版本。' ;;
            *) printf '%s\n' "$version" | grep -Eq '^v?[0-9]+\.[0-9]+\.[0-9]+$' || fail '无法识别版本格式。' ;;
        esac
        printf '部署版本 %s\n' "$version"
        exit 0 ;;
esac

case $action/$state in
    start/inactive|start/failed|start/exited|start/created|stop/active|stop/running|restart/active|restart/running) ;;
    *) fail '当前状态不适合执行此操作。' ;;
esac
[ -t 0 ] && [ -t 2 ] || fail '请从交互终端运行维护命令。'
printf '即将执行 %s %s。可能中断管理连接或转发业务。\n请输入「%s %s」确认，其他输入取消\n' \
    "$action" "$target" "$action" "$target" >&2
IFS= read -r answer && [ "$answer" = "$action $target" ] || fail '操作已取消。'
original=$id:$state
resolve
[ "$id:$state" = "$original" ] || fail '服务或状态已变更，请重新核对。'
if [ -n "$directory" ]; then
    local_docker container "$action" "$id" >/dev/null 2>&1 || fail '容器操作失败，请查看本机日志。'
    if [ "$action" = start ] && [ "$role" = node ] && [ "$project" = hopaxis-node ] &&
       [ "$directory" = /etc/hopaxis/compose-node ] && [ -f /etc/hopaxis/.installed-hopaxis-update-node-supervisor ]; then
        linux_helper docker node resume-updates "$directory" "$project"
    fi
else
    if [ "$init" = openrc ]; then rc-service "hopaxis-$role" "$action"
    elif [ "$init" = sysv ]; then "$init_file" "$action"
    else system_unit "$action" >/dev/null; fi || fail '服务操作失败，请检查权限和本机日志。'
fi
original=$id
resolve
[ "$id" = "$original" ] || fail '操作后目标已更换，请重新核对。'
show_status
case $action/$state in
    stop/inactive|stop/exited|start/active|start/running|restart/active|restart/running) printf '%s\n' '已确认目标状态。' ;;
    *) fail '尚未达到预期状态，请查看最近日志。' ;;
esac
