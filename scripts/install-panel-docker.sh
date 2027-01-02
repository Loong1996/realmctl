#!/usr/bin/env bash
# HopAxis one-shot controller bootstrap. All work starts at the last line, so
# an incomplete piped script cannot start an installation. No eval or sourcing.
set -Eeuo pipefail
umask 077
unset DBUS_SYSTEM_BUS_ADDRESS SYSTEMD_BUS_ADDRESS SYSTEMD_HOST SYSTEMD_MACHINE SYSTEMD_OFFLINE SYSTEMD_UNIT_PATH
export LC_ALL=C
language=zh-CN
show() { if [[ $language == en-US ]]; then printf '%s\n' "$2"; else printf '%s\n' "$1"; fi; }
fail() { show "$1" "${2:-$1}" >&2; exit 1; }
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
help_panel() {
    cat <<'HELP'
HopAxis Controller · Linux + Docker Engine + Compose
  bash install-panel-docker.sh install --language zh-CN
  bash install-panel-docker.sh status [--dir /opt/hopaxis] [--language en-US]
  bash install-panel-docker.sh uninstall   Remove panel, keep settings, volumes and image for reinstall
  bash install-panel-docker.sh reinstall   Recreate the same version with retained data
  bash install-panel-docker.sh purge       Delete panel, dedicated volumes and unused managed images after confirmation
  --bind IPv4 | [IPv6]   Default 127.0.0.1
  --port PORT            Default 9800
  --advertise https://panel.example.org:9800   Required for remote access
  --profile light|full   Initial applications before setup, default full. The wizard starts with Personal use.
  --dir /absolute/path   Default /opt/hopaxis or $HOME/hopaxis for non-root
  --version v2.x.y       Default v2.18.0. Other releases may require --sha256
  --sha256 HEX           SHA-256 of SHA256SUMS, not of the image
  --mirror https://mirror.example.org/releases     Repeat for fallback
  --offline DIRECTORY    SHA256SUMS and Docker image tar.gz, no downloads
  --install-docker       Allow Linux package manager to install missing Docker tools
  --time-sync            Opt in to a preinstalled host time service (root)
  --manage               Install the verified global hopaxis-manage command (root)
  --mirror-only          Never fall back to the official source
  --node-cache           Use a separate volume for verified Node packages (default)
  --no-node-cache        Disable the writable Node package cache
  --no-auto-check        Skip automatic release checks on a new online install
  --no-updates           Do not enable the host update service for this installation
  在线新装默认以全量模式建库并开启版本检查。首次向导默认「个人自用」，完成时应用所选场景。标准 Linux root + systemd 自动接入专用更新服务。
  uninstall 保留配置、卷和原镜像。reinstall 用原版本重建。purge 会永久删除本面板专属数据并清理闲置的受管镜像，必须核实备份并手动确认。
  --check                Preflight only. New maintenance tools preview uninstall and purge targets
  安装 --manage 后使用 hopaxis-manage menu 查看状态、持续日志、离线改密、保留重装或卸载。
  仅显式 --time-sync 会启用可用的宿主校时服务。已有策略保持原样。
支持中文和英文。只安装控制器，不覆盖已有项目，不更改防火墙。旧版升级请查阅迁移说明。
HELP
}
valid_ip() {
    local ip=$1 piece
    if [[ $ip =~ ^\[([a-fA-F0-9:]+)\]$ ]]; then
        # The daemon validates IPv6 syntax, including abbreviated groups.
        [[ $ip == *:* && ${#ip} -le 41 ]]
        return
    fi
    [[ $ip =~ ^([0-9]{1,3}\.){3}[0-9]{1,3}$ ]] || return 1
    for piece in ${ip//./ }; do
        [[ $piece == 0 || $piece != 0* ]] && ((10#$piece<=255)) || return 1
    done
}
valid_https() {
    local regex='^https://([A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?|\[[A-Fa-f0-9:]+\])(:([0-9]{1,5}))?(/[A-Za-z0-9._~/-]*)?$'
    [[ $1 =~ $regex && ${#1} -le 2000 && $1 != *..* && $1 != */./* && $1 != */. ]] || return 1
    local n=${BASH_REMATCH[4]:-443}
    ((10#$n>0 && 10#$n<=65535))
}
check_dir() {
    local p=$1 owner mode
    [[ $p =~ ^/([A-Za-z0-9_.-]+/)*[A-Za-z0-9_.-]+$ && "$p/" != */../* && "$p/" != */./* ]] ||
        fail '请选择专用绝对路径。' 'Choose a dedicated absolute directory.'
    # Reject links, foreign owners or a writable ancestor before creating any file.
    while [[ $p != / ]]; do
        [[ ! -L $p ]] || fail "拒绝路径中的符号链接 $p" "Symlink in path: $p"
        if [[ -e $p ]]; then
            [[ -d $p ]] || fail "目录不可用 $p" "Not a directory: $p"
            owner=$(stat -c '%u' "$p"); mode=$(stat -c '%a' "$p")
            [[ $owner == 0 || $owner == "$EUID" ]] && (( (8#$mode & 0022)==0 )) ||
                fail "目录所有者或权限不安全 $p" "Unsafe parent permissions: $p"
        fi
        p=${p%/*}; p=${p:-/}
    done
}
sha() { local line; line=$(sha256sum <"$1") || return 1; printf '%s' "${line%% *}"; }
file_ok() {
    [[ -f $1 && ! -L $1 && -s $1 && $(stat -c %s "$1") -le $2 && $(sha "$1") == "$3" ]]
}
fetch() {
    local name=$1 limit=$2 digest=$3 root source host tries rc partial="$stage/$1.part"
    local -a opts
    if [[ -n $offline ]]; then
        [[ -f $offline/$name && ! -L $offline/$name && $(stat -c %s "$offline/$name") -le $limit ]] ||
            fail "离线包缺少普通文件或文件过大 $name" "Missing or oversized offline file: $name"
        cp -- "$offline/$name" "$partial"
        file_ok "$partial" "$limit" "$digest" || fail "校验失败 $name" "Checksum mismatch: $name"
        mv "$partial" "$stage/$name"
        return
    fi
    for root in "${roots[@]}"; do
        source="$root/$version/$name"
        opts=(-q -fsSL --proto '=https' --proto-redir '=https' --globoff --connect-timeout 12 --max-time 300 --max-filesize "$limit")
        if [[ $root == "$official" ]]; then
            opts+=(--max-redirs 8)
        else
            opts+=(--max-redirs 0)
            if [[ -n $ca ]]; then opts+=(--cacert "$ca"); fi
        fi
        rm -f -- "$partial"
        for tries in 1 2 3; do
            show "下载 $source （$tries/3）" "Downloading $source ($tries/3)"
            if (ulimit -f $(((limit+511)/512)); curl "${opts[@]}" -o "$partial" "$source" </dev/null); then
                if file_ok "$partial" "$limit" "$digest"; then mv "$partial" "$stage/$name"; return; fi
                show "摘要或大小不符，拒绝 $name" "Rejected size or checksum: $name" >&2
                break
            else
                rc=$?
                case $rc in
                    5|6|7|16|18|28|35|52|55|56|92) if [[ -s $partial ]]; then opts+=(--continue-at -); fi ;;
                    33) rm -f -- "$partial" ;;
                    *) break ;;
                esac
            fi
        done
    done
    fail "未取得已核验的 $name。检查 HTTPS、版本和清单，或指定 --offline。" "No verified $name. Check TLS, version and manifest or use --offline."
}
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
docker_tools() {
    if command -v docker >/dev/null && docker compose version >/dev/null 2>&1; then return; fi
    if (( !allow_docker )); then
        show '需要 Docker Engine 和 Compose v2+，也可以追加 --install-docker 使用已配置的软件源。' 'Docker Engine and Compose v2+ required. You can add --install-docker for configured OS repositories.' >&2
        missing_tool docker
    fi
    [[ $EUID == 0 && $action == install && -z $offline && ${#mirrors[@]} == 0 && $check == 0 ]] ||
        fail '自动安装 Docker 仅支持 root 在线新装，离线及镜像模式须预装依赖。' 'Install Docker separately in offline, mirror or non-root mode.'
    local -a pkgs=()
    if command -v apt-get >/dev/null; then
        apt-get update </dev/null
        if ! command -v docker >/dev/null; then
            if apt-cache show docker-ce >/dev/null 2>&1; then pkgs+=(docker-ce docker-ce-cli containerd.io); else pkgs+=(docker.io); fi
        fi
        if apt-cache show docker-compose-plugin >/dev/null 2>&1; then pkgs+=(docker-compose-plugin)
        elif apt-cache show docker-compose-v2 >/dev/null 2>&1; then pkgs+=(docker-compose-v2)
        elif apt-cache show docker-compose 2>/dev/null | grep -E '^Version: ([0-9]+:)?[2-9]\.' >/dev/null; then pkgs+=(docker-compose)
        else fail '软件源缺少 Compose v2，请先配置 Docker 官方软件源。' 'Configure a repository with Docker Compose v2.'; fi
        DEBIAN_FRONTEND=noninteractive apt-get -y --no-remove install "${pkgs[@]}" </dev/null
    elif command -v dnf >/dev/null; then
        if ! command -v docker >/dev/null; then pkgs+=(docker-ce docker-ce-cli containerd.io); fi
        dnf -y install "${pkgs[@]}" docker-compose-plugin </dev/null
    else fail '请先安装 Docker 和 Compose v2。' 'Install Docker Engine and Compose v2 first.'; fi
    if [[ -d /run/systemd/system ]]; then systemctl enable --now docker
    elif command -v rc-update >/dev/null; then rc-update add docker default; rc-service docker start
    else update-rc.d docker defaults; /etc/init.d/docker start; fi
}
# Confine Compose to a fixed local daemon, empty environment and our own file.
engine() { env -i PATH="$PATH" LC_ALL=C HOME="$stage" DOCKER_CONFIG="$stage" DOCKER_HOST="unix://$socket" COMPOSE_DISABLE_ENV_FILE=1 docker "$@" </dev/null; }
compose() { engine compose --project-directory "$dir" -p "$project" -f "$dir/compose.yaml" "$@"; }
generate() {
    cat <<EOF
name: $project
services:
  controller:
    image: $tag
    command: ["controller", "--listen", ":9800"]
    restart: unless-stopped
    read_only: true
    cap_drop: [ALL]
    security_opt: [no-new-privileges:true]
    stop_grace_period: 30s
    ports: ["$bind:$port:9800"]
    labels:
      io.hopaxis.install: "$marker"
    environment:
      HOPAXIS_PROFILE: "$profile"
      HOPAXIS_ADVERTISE: "$advertise"
EOF
    if ((cache)); then
        printf '      HOPAXIS_NODE_PACKAGE_DIR: "/node-packages"\n'
    else
        # The empty environment setting is understood by earlier controllers, too.
        printf '      HOPAXIS_NODE_PACKAGE_DIR: ""\n'
    fi
    # Keep offline and mirror installations isolated even without a cache.
    # Only the ordinary online installation checks public release metadata.
    if [[ -n $offline || $version == dev || ${#mirrors[@]} != 0 || $mode == 1 ]]; then
        printf '      HOPAXIS_MIRROR_ONLY: "1"\n'
    elif ((auto_check)); then
        printf '      HOPAXIS_AUTO_CHECK: "1"\n'
    fi
    if [[ -n ${HOPAXIS_ALLOW_OFFICIAL_PACKAGES:-} && ${HOPAXIS_ALLOW_OFFICIAL_PACKAGES:-} != 1 ]]; then
        printf '      HOPAXIS_ALLOW_OFFICIAL_PACKAGES: "0"\n'
    fi
    printf '      HOPAXIS_SUMS_SHA256: "%s"\n      HOPAXIS_SUMS_VERSION: "%s"\n' "$pin" "$version"
    printf '    volumes:\n      - controller:/data\n'
    if ((cache)); then printf '      - packages:/node-packages\n'; fi
    printf 'volumes:\n  controller:\n    name: %s-data\n    labels:\n      io.hopaxis.install: "%s"\n' "$project" "$marker"
    if ((cache)); then printf '  packages:\n    name: %s-packages\n    labels:\n      io.hopaxis.install: "%s"\n' "$project" "$marker"; fi
}
container_id() {
    engine container ls -a --quiet --no-trunc --filter "label=com.docker.compose.project=$project" --filter label=com.docker.compose.service=controller
}
verify_container() {
    local record role volume meta users
    [[ $cid =~ ^[a-f0-9]{64}$ ]] || fail '控制器容器缺失或重复。' 'Expected exactly one controller.'
    record=$(engine container inspect --format '{{.Image}} {{.Config.User}} {{index .Config.Labels "io.hopaxis.install"}} {{index .Config.Labels "com.docker.compose.project.config_files"}}
{{.HostConfig.Privileged}} {{.HostConfig.ReadonlyRootfs}} {{.HostConfig.RestartPolicy.Name}} {{.HostConfig.CapDrop}} {{len .Mounts}}
{{range .Mounts}}{{if eq .Destination "/data"}}{{.Type}} {{.Name}} {{.RW}}{{end}}{{end}}
{{range .Mounts}}{{if eq .Destination "/node-packages"}}{{.Type}} {{.Name}} {{.RW}}{{end}}{{end}}' "$cid")
    local want="$image 65532:65532 $marker $dir/compose.yaml
false true unless-stopped [ALL] $((1+cache))
volume $project-data true"
    if ((cache)); then want+=$'\n'"volume $project-packages true"; fi
    [[ $record == "$want" ]] || fail '容器身份、镜像、挂载或权限已变，请按维护流程核实。' 'Controller identity, image, mounts or permissions differ. Check the existing deployment.'
    for role in data packages; do
        if [[ $role == packages && $cache == 0 ]]; then continue; fi
        volume=$project-$role
        meta=$(engine volume inspect --format '{{.Driver}} {{.Scope}} {{if .Options}}custom{{else}}default{{end}} {{index .Labels "io.hopaxis.install"}}' "$volume")
        users=$(engine container ls --all --quiet --no-trunc --filter "volume=$volume")
        [[ $meta == "local local default $marker" && $users == "$cid" ]] ||
            fail '数据卷归属不符，禁止复用。' 'Unexpected volume ownership or other volume users.'
    done
}
health() {
    local dest=$bind i output
    case "$dest" in 0.0.0.0) dest=127.0.0.1;; '[::]') dest='[::1]';; esac
    for i in {1..35}; do
        if engine cp "$cid:/data/controller-ca.pem" "$stage/controller-ca.pem" 2>/dev/null &&
            [[ -s $stage/controller-ca.pem && ! -L $stage/controller-ca.pem ]] &&
            output=$(curl -q --noproxy '*' -fsS --connect-to "127.0.0.1:$port:$dest:$port" --connect-timeout 2 --max-time 4 \
                --cacert "$stage/controller-ca.pem" "https://127.0.0.1:$port/healthz" 2>/dev/null) &&
            [[ $output == '{"ok":true}' ]]; then
            if [[ -L $dir/controller-ca.pem ]]; then fail 'CA 文件不能为符号链接' 'Refusing symlinked CA.'; fi
            if [[ -e $dir/controller-ca.pem ]]; then
                cmp -s "$stage/controller-ca.pem" "$dir/controller-ca.pem" || fail '控制器证书已改变，请核对数据卷。' 'Unexpected controller CA. Check your data volume.'
            else
                install -m 600 "$stage/controller-ca.pem" "$dir/controller-ca.pem"
            fi
            return
        fi
        sleep 1
    done
    fail "HTTPS 健康检查未通过。保留数据卷，检查 docker logs --tail 20 $cid 后重试。" "HTTPS check failed. Data retained. Check docker logs --tail 20 $cid."
}
# Use only a unique asset from the manifest already pinned by the installer.
panel_digest() {
    local value
    value=$(awk -v n="$1" '$2==n {if(++i!=1||NF!=2)exit 1;print $1}' "${2:-$stage/SHA256SUMS}") || return 1
    [[ $value =~ ^[a-f0-9]{64}$ ]] || return 1
    printf '%s' "$value"
}
panel_action() {
    local task=$1 helper=hopaxis-manage-linux.py digest original
    ((EUID==0)) || fail '请在面板宿主机使用 root。' 'Linux root required.'
    command -v python3 >/dev/null || missing_tool python3
    [[ -f $dir/.install && ! -L $dir/.install ]] || fail '没有此面板的安装记录，未执行。' 'Installation record missing.'
    if [[ -e $dir/hopaxis-panel.py || -L $dir/hopaxis-panel.py ]]; then
        original=$(awk 'NF==10 {print $7}' "$dir/.install")
        [[ $original =~ ^[a-f0-9]{64}$ ]] && file_ok "$dir/.panel-sums" 1048576 "$original" &&
            digest=$(panel_digest "$helper" "$dir/.panel-sums") && file_ok "$dir/hopaxis-panel.py" 4194304 "$digest" ||
            fail '本机维护程序或校验记录已改变。' 'Local maintenance tool or manifest changed.'
        cp -- "$dir/hopaxis-panel.py" "$stage/$helper"
        file_ok "$stage/$helper" 4194304 "$digest" || fail '维护程序校验失败。'
    else
        [[ $task != status ]] || fail '缺少本机维护程序。' 'Local maintenance tool missing.'
        fetch SHA256SUMS 1048576 "$pin"
        digest=$(panel_digest "$helper") || fail '此版没有面板维护程序。' 'Panel maintenance tool missing.'
        fetch "$helper" 4194304 "$digest"
    fi
    grep -Fq 'task == "panel"' "$stage/$helper" || fail '所选旧版本不支持该维护命令，请使用新版安装脚本。' 'Select a release with panel maintenance support.'
    if [[ $task == status && $check == 1 && ( $action == uninstall || $action == purge ) ]]; then
        # Never pass a destructive panel action to an older saved helper.
        if grep -Fq 'def preview_images(' "$stage/$helper"; then
            local -a opts=(lifecycle controller "$dir" docker check)
            if [[ $action == purge ]]; then opts+=(purge); fi
            env -i PATH="$PATH" python3 -I -B "$stage/$helper" "${opts[@]}"
            return
        fi
        show '旧维护工具仅显示当前状态。请用新版宿主机命令预检卸载范围。' 'Older helper, showing current status only. Use an updated host CLI to preview removal.'
    fi
    env -i PATH="$PATH" python3 -I -B "$stage/$helper" panel controller "$task" "$dir" "$project"
}
prepare_panel_tools() {
    local digest helper=hopaxis-manage-linux.py
    # Keep offline installs self-contained, including minimal image-only media.
    if ((EUID==0)) && { ((manage)) || [[ -z $offline && ${#mirrors[@]} == 0 ]] || [[ -n $offline && -f $offline/$helper ]]; } &&
            digest=$(panel_digest "$helper"); then
        if ! file_ok "$stage/$helper" 4194304 "$digest"; then fetch "$helper" 4194304 "$digest"; fi
    fi
    if (( !updates || EUID!=0 )) || [[ -n $offline || $version == dev || ${#mirrors[@]} != 0 || $mode == 1 ||
            ! -d /run/systemd/system || $socket != /var/run/docker.sock ]] ||
            ! command -v systemctl >/dev/null || ! systemctl is-active --quiet docker.service ||
            ! digest=$(panel_digest setup-updates.sh) || ! supervisor_pin=$(panel_digest "hopaxis-linux-$arch"); then
        updates=0
        return
    fi
    if [[ -e $update_base || -L $update_base || -e /etc/systemd/system/$unit || -L /etc/systemd/system/$unit ||
          -e /etc/systemd/system/$unit.d || -L /etc/systemd/system/$unit.d ]] ||
          [[ $(systemctl show "$unit" --property=LoadState --value) != not-found ]] ||
          [[ -n $(systemctl show "$unit" --property=DropInPaths --value) ]]; then
        fail '已有更新服务或专用目录，请核实现有部署，未覆盖。' 'Existing update service or state, nothing overwritten.'
    fi
    check_dir "$update_base"
    fetch setup-updates.sh 4194304 "$digest"
    if ! grep -Fq 'panel_root/supervisor.sha256' "$stage/setup-updates.sh"; then
        updates=0  # Older enrollment tools require a shared host installation.
    fi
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

enroll_panel_updates() {
    # Copy only the verified release binary. Do not overwrite the shared CLI
    # or expose the host Docker socket to the application container.
    show '正在接入本面板专用的宿主更新服务。升级或回滚前须在面板确认。' 'Enrolling the dedicated host service. Upgrades and rollbacks require approval.'
    engine cp "$cid:/usr/local/bin/hopaxis" "$stage/supervisor"
    file_ok "$stage/supervisor" 536870912 "$supervisor_pin" || fail '宿主程序与发行清单不符。' 'Supervisor checksum mismatch.'
    # A supported new panel gets the command from the same verified image
    # before systemd starts its supervisor. Keep an unrelated launcher intact.
    install_host_command "$stage/supervisor" "$supervisor_pin" ||
        fail '两个维护命令位置都不可用。请核对原文件后使用 install.sh --upgrade-panel 接续安装。' 'Cannot install the host CLI. Check existing files before resuming.'
    mkdir -p -- "${update_base%/*}"
    check_dir "$update_base"
    mkdir -m 700 -- "$update_base"
    install -m 700 "$stage/supervisor" "$update_base/supervisor"
    printf '%s\n' "$supervisor_pin" >"$update_base/supervisor.sha256"
    env -i PATH="$PATH" HOME="$stage" sh "$stage/setup-updates.sh" docker controller \
        --project "$project" --file "$dir/compose.yaml" --apply </dev/null
    cid=$(container_id)
    [[ $cid =~ ^[a-f0-9]{64}$ ]] || fail '接入更新服务后未找到唯一容器。' 'Missing controller after enrollment.'
    health
}
panel_main() {
    action=${1:-help}; if (($#)); then shift; fi
    case $action in install|status|uninstall|reinstall|purge) ;; help|--help|-h) help_panel;return;; *) help_panel >&2;exit 2;; esac
    dir=${HOME:-/opt}/hopaxis; if ((EUID==0)); then dir=/opt/hopaxis; fi
    bind=127.0.0.1 port=9800 advertise= profile=${HOPAXIS_PROFILE:-full} cache=1 allow_docker=0 check=0 offline=
    local port_set=0 cache_set=0 profile_set=0 auto_check=${HOPAXIS_AUTO_CHECK:-1}
    if [[ -n ${HOPAXIS_PROFILE:-} ]]; then profile_set=1; fi
    project=hopaxis-panel sync_time=0 manage=0
    local updates=1 unit=hopaxis-update-hopaxis-panel-controller.service update_base=/var/lib/hopaxis-updates/hopaxis-panel/controller
    if [[ ${HOPAXIS_ALLOW_UPDATES-1} != 1 ]]; then updates=0; fi
    version=${HOPAXIS_VERSION:-v2.18.0}
    pin=${HOPAXIS_SUMS_SHA256:-}
    ca=${HOPAXIS_CA_FILE:-}
    official=https://github.com/Loong1996/HopAxis/releases/download
    local -a mirrors=() roots=()
    if [[ -n ${HOPAXIS_MIRRORS:-} ]]; then
        [[ $HOPAXIS_MIRRORS != *$'\n'* && $HOPAXIS_MIRRORS != *, ]] || fail '镜像格式无效' 'Invalid mirror list.'
        IFS=, read -ra mirrors <<<"$HOPAXIS_MIRRORS"
    fi
    while (($#)); do
        case $1 in
            --help|-h) help_panel;return;;
            --install-docker) allow_docker=1;shift;continue;;
            --check) check=1;shift;continue;;
            --time-sync) sync_time=1;shift;continue;;
            --manage) manage=1;shift;continue;;
            --no-updates) updates=0;shift;continue;;
            --no-auto-check) auto_check=0;shift;continue;;
            --mirror-only) HOPAXIS_MIRROR_ONLY=1;shift;continue;;
            --node-cache) cache=1;cache_set=1;shift;continue;;
            --no-node-cache) cache=0;cache_set=1;shift;continue;;
        esac
        (($#>=2)) || fail "缺少参数 $1" "Missing argument for $1"
        case $1 in
            --language) language=$2;;
            --bind) bind=$2;; --port) port=$2; port_set=1;; --profile) profile=$2; profile_set=1;;
            --advertise) advertise=${2%/};; --dir) dir=${2%/};;
            --version) version=$2;; --sha256) pin=${2,,};;
            --offline) [[ -n $2 ]] || fail '离线目录不能为空。' 'Offline directory cannot be empty.'; offline=$2;;
            --mirror) mirrors+=("$2");;
            *) fail "未知选项 $1" "Unknown option: $1";;
        esac
        shift 2
    done
    [[ $language == en-US || $language == zh-CN ]] || fail '选择 --language zh-CN 或 en-US。' 'Use --language zh-CN or en-US.'
    [[ $version == dev || $version =~ ^v2\.(0|[1-9][0-9]{0,3})\.(0|[1-9][0-9]{0,3})$ ]] || fail '无效版本' 'Invalid release version.'
    if [[ -z $pin && $version == v2.2.0 ]]; then pin=2dbae5106962dc7d7e854239e0b5e4a6e9ba31803e61f6c841be926f59539d39; fi
    valid_ip "$bind" || fail '监听地址需为 IPv4 或带方括号的 IPv6。' 'Expected IPv4 or bracketed IPv6.'
    [[ $port =~ ^[1-9][0-9]{0,4}$ ]] && ((port<=65535)) || fail '端口范围 1–65535。' 'Port must be 1–65535.'
    [[ $auto_check == 0 || $auto_check == 1 ]] || fail 'HOPAXIS_AUTO_CHECK 参数无效。' 'Invalid update check policy.'
    [[ $profile == light || $profile == full ]] || fail '可选模式 light、full。' 'Use light or full.'
    if [[ -n $advertise ]]; then
        valid_https "$advertise" && [[ ${advertise#https://} != */* ]] || fail '公告地址仅支持 HTTPS 主机及可选端口。' 'Expected an HTTPS origin.'
    elif [[ $bind != 127.0.0.1 && $bind != '[::1]' ]]; then
        fail '对外监听请显式设置 --advertise https://域名:端口。' 'Set --advertise for non-loopback access.'
    fi
    [[ -z $ca || ( $ca == /* && -s $ca && -f $ca ) ]] || fail '私有 CA 文件无效。' 'Invalid CA file.'
    local mode=${HOPAXIS_MIRROR_ONLY:-} root host
    [[ -z $mode || $mode == 1 || $mode == 0 ]] || fail 'HOPAXIS_MIRROR_ONLY 参数无效。' 'Invalid mirror policy.'
    if [[ $action != install ]]; then
        ((sync_time==0 && manage==0 && allow_docker==0)) || fail '维护命令不能安装依赖或修改校时。'
    fi
    if [[ $action == status || ( $action != install && -f $dir/hopaxis-panel.py ) ]]; then
        : # Inspect or maintain this recorded deployment without a network source.
    elif [[ -n $offline ]]; then
        [[ -d $offline && ${#mirrors[@]} == 0 ]] || fail '离线目录无效或同时设置了镜像。' 'Choose either a valid offline directory or a mirror.'
        offline=$(cd -P -- "$offline" && pwd -P)
    else
        [[ ${#mirrors[@]} -le 16 ]] || fail '镜像上限为 16。' 'At most 16 mirrors.'
        for root in "${mirrors[@]}"; do
            root=${root%/}; valid_https "$root" || fail '下载镜像需要可信 HTTPS 根地址。' 'Invalid HTTPS mirror.'
            host=${root#https://};host=${host%%/*};host=${host%%:*};host=${host,,}
            [[ ! $host =~ (^|\.)(github\.com|githubusercontent\.com|ghcr\.io|docker\.io|docker\.com|githubassets\.com)$ ]] || fail '镜像不能指向公共回源站。' 'Disallowed mirror host.'
            roots+=("$root")
        done
        if [[ $version != dev && ( $mode == 0 || ( -z $mode && ${#roots[@]} == 0 ) ) ]]; then roots+=("$official"); fi
        ((${#roots[@]})) || fail '禁用回源时请设置镜像或离线目录。' 'Set an HTTPS mirror or use --offline.'
    fi
    [[ $(uname -s) == Linux ]] || fail '请在目标 Linux 主机上运行。' 'Run on the target Linux host.'
    export PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
    for tool in curl stat flock sha256sum tar awk install grep gzip mktemp; do command -v "$tool" >/dev/null || missing_tool "$tool"; done
    check_dir "$dir"
    if [[ -z $pin && $version == v2.3.0 ]]; then pin=de52ef54317b0ba1785a9cb72ac30bc181ba21f7364f5dee622f471389dc4b5e; fi
    if [[ -z $pin && $version == v2.4.0 ]]; then pin=ae58c70f8ce81c101383dd3ea32e756d1319ed51782945c35027d98ddeaf33cb; fi
    if [[ -z $pin && $version == v2.5.1 ]]; then pin=0867b52c0fc3e5d99a162529a2c5ea8514504cd172fc8fed3d71ae56d2f87322; fi
    if [[ -z $pin && $version == v2.6.0 ]]; then pin=44d780a4c43071e9a334c330d385a3caf160256ec3c0b0b9fa3cc50c8eeb272e; fi
    if [[ -z $pin && $version == v2.6.1 ]]; then pin=628575f21acab9838fb5b1724533a50f0e86fa358226774429bf56fc0ca5dcae; fi
    if [[ -z $pin && $version == v2.6.3 ]]; then pin=b3124571597b9e18ec6fb557613d6bf00dbea74635265b7c6eb612bb663b10e5; fi
    if [[ -z $pin && $version == v2.7.0 ]]; then pin=aa1ece90377c784434e4fb327fcfc557de24e54a7709ee0622f1577c7f71eb38; fi
    if [[ -z $pin && $version == v2.7.1 ]]; then pin=2195273b9a1da40e12bec0ed029a06bd3f098f5ca9b013d606b6b78ee9ef0cf5; fi
    if [[ -z $pin && $version == v2.8.0 ]]; then pin=0bdc67876c06dd0b4d1f135fae6377cd1f030bd6153629a3e565e64116f0ca57; fi
    if [[ -z $pin && $version == v2.9.1 ]]; then pin=b0d8dbe920bbab5775c28548b333cccf45cb8089c29bf032e3394450d9bc8ff0; fi
    if [[ -z $pin && $version == v2.10.0 ]]; then pin=1bcf1e2c691f973e2f87db8ce6d33d226ad3ac80c9d05c917c5a1e77ee720920; fi
    if [[ -z $pin && $version == v2.11.0 ]]; then pin=71d8ed20f27ecef69220d214153c3463410da874ab316b7a51242010cb0f9f60; fi
    if [[ -z $pin && $version == v2.12.0 ]]; then pin=d0d40807e346be6ca516436d412d30ed6258af20e2a7cdfc1813dfd6ede6e51e; fi
    if [[ -z $pin && $version == v2.13.0 ]]; then pin=34089c0bdfadcd6a8f7514e39d1e25c2ea4ddcc4497dae0b84410e01c00a742d; fi
    if [[ -z $pin && $version == v2.14.0 ]]; then pin=aadfeb6f0eef1002e96d1272ce5714ff173118ef0ddd9a8604f4d3c802c44799; fi
    if [[ -z $pin && $version == v2.15.0 ]]; then pin=4b6aeff0fc3245063977db27a4264f07fc1736758fcb43cb3933986a8ab65293; fi
    if [[ -z $pin && $version == v2.16.0 ]]; then pin=53dc00dd0e7b484d7b7f94664ddadd0b7ab7135a983550223bc52f1e0dfbc4fa; fi
    if [[ -z $pin && $version == v2.17.0 ]]; then pin=350a6510348eb60e0505139980b80b208b840951a7b247f78e4294f1943d2fdc; fi
    if [[ -z $pin && $version == v2.18.0 && $action == install && $check == 0 &&
          -z $offline && ${#mirrors[@]} == 0 && $mode != 1 ]]; then
        pin=$(curl -q -fsS --proto '=https' --max-redirs 0 --connect-timeout 12 --max-time 40 \
            --max-filesize 128 --retry 2 \
            "https://raw.githubusercontent.com/Loong1996/HopAxis/main/scripts/release-pins/$version.sha256" </dev/null) ||
            fail '未获得正式清单指纹，请核对下载源或使用 --sha256。' 'Official manifest pin unavailable. Check your source or use --sha256.'
    fi
    # Preflight has no downloads. Status uses the saved installation record.
    pin=${pin,,}
    if [[ $pin || ( $action != status && $check == 0 && ( $action == install || ! -f $dir/hopaxis-panel.py ) ) ]]; then
        [[ $pin =~ ^[a-f0-9]{64}$ ]] || fail '请指定可信的 SHA256SUMS 文件摘要 --sha256。' 'Specify a trusted SHA256SUMS digest with --sha256.'
    fi
    if ((manage || sync_time)); then ((EUID==0)) || fail '安装全局管理命令或配置校时需要 root。'; fi
    if ((sync_time && !check)); then enable_time_sync; fi
    docker_tools
    socket=/var/run/docker.sock
    if ((EUID!=0)) && [[ -S /run/user/$EUID/docker.sock ]]; then socket=/run/user/$EUID/docker.sock; fi
    [[ -S $socket ]] || fail '本机 Docker 尚未启动。' 'Local Docker is not running.'
    stage=$(mktemp -d /tmp/hopaxis-panel.XXXXXXXXXX)
    trap 'rm -rf -- "$stage"' EXIT
    trap 'exit 1' HUP INT TERM
    engine compose version >/dev/null || fail '缺少系统级 Compose v2。' 'System Compose v2 is required.'
    case $(engine info --format '{{.Architecture}}') in
        amd64|x86_64) arch=amd64;; arm64|aarch64) arch=arm64;; armv7|armv7l) arch=armv7;;
        *) fail '请核对本机 Docker 权限和处理器架构。' 'Check Docker privileges and platform.';;
    esac
    tag="ghcr.io/loong1996/hopaxis:${version#v}"
    if [[ $version == dev ]]; then tag=hopaxis:dev; fi
    if ((check)); then
        if [[ $action == uninstall || $action == purge || $action == reinstall ]]; then
            [[ -f $dir/hopaxis-panel.py ]] || fail '预检不下载工具，请先检查本机项目或使用同版维护工具。'
            panel_action status
            return
        fi
        show "环境检查通过 $arch $tag" "Preflight passed $arch $tag"
        return
    fi
    if [[ ! -d $dir ]]; then
        [[ $action == install ]] || fail '未找到本机安装。' 'Installation not found.'
        mkdir -m 700 -p -- "$dir"
    fi
    [[ $(stat -c '%u:%a' "$dir") == "$EUID:700" ]] || fail '安装目录须由当前用户持有且权限为 0700。' 'Expected a private 0700 directory owned by the caller.'
    if [[ $action == uninstall || $action == reinstall || $action == purge ]]; then
        panel_action "$action"
        return
    fi
    exec 7<"$dir"
    flock -n 7 || fail '已有安装正在进行。' 'Another installation is active.'
    if ((manage)); then
        # Verify all companions against this exact manifest, even on a retry.
        fetch SHA256SUMS 1048576 "$pin"
        local tool_name tool_sum
        for tool_name in install.sh hopaxis-manage.sh hopaxis-manage-linux.py join-node.sh install-panel-docker.sh; do
            tool_sum=$(awk -v n="$tool_name" '$2==n {if(++i!=1||NF!=2)exit 1;print $1}' "$stage/SHA256SUMS")
            [[ $tool_sum =~ ^[a-f0-9]{64}$ ]] || fail '清单缺少管理工具，请准备同版完整发行目录。'
            fetch "$tool_name" 4194304 "$tool_sum"
        done
        env -i PATH="$PATH" HOPAXIS_VERSION="$version" HOPAXIS_SUMS_SHA256="$pin" \
            sh "$stage/install.sh" --offline "$stage" --manage-only
    fi
    local journal=$dir/.install fresh=0
    if [[ -e $journal || -L $journal ]]; then
        [[ -f $journal && ! -L $journal ]] || fail '安装记录异常。' 'Invalid installation record.'
        local installed profile0 addr0 port0 url0 pin0 cache0 checksum
        read -r marker installed profile0 addr0 port0 url0 pin0 cache0 image checksum <"$journal"
        [[ $marker =~ ^[0-9a-f]{32}$ && $image =~ ^sha256:[0-9a-f]{64}$ && $checksum =~ ^[a-f0-9]{64}$ &&
            ( $cache0 == 0 || $cache0 == 1 ) && -f $dir/compose.yaml && ! -L $dir/compose.yaml &&
            $(sha "$dir/compose.yaml") == "$checksum" ]] || fail '安装记录或 Compose 设置已更改，不会覆盖。' 'Installation or Compose file changed. Nothing overwritten.'
        # A re-run with defaults must respect the original port and cache choice.
        if (( !port_set )); then port=$port0; fi
        if (( !cache_set )); then cache=$cache0; fi
        if (( !profile_set )); then profile=$profile0; fi
        if [[ $action == install && "$version $profile $bind $port ${advertise:--} $pin $cache" != "$installed $profile0 $addr0 $port0 $url0 $pin0 $cache0" ]]; then
            fail '本机已有其他安装参数，未改动。请用原参数或按升级指南维护。' 'Existing deployment differs. Use original arguments or the upgrade guide.'
        fi
        if [[ -f $dir/hopaxis-panel.py && ( -e $update_base/bridge.json || -f $dir/.removed ) ]]; then
            # Revalidate the full binding including any pinned update overlay
            # under the tool's own installation lock, without a network fetch.
            exec 7<&-
            panel_action status
            show '已有安装，未改动。请通过更新中心切换版本，保留卸载后使用 reinstall。' 'Existing deployment unchanged. Use Update Center or reinstall after removal.'
            return
        fi
        cache=$cache0;version=$installed;bind=$addr0;port=$port0;advertise=$url0;pin=$pin0
        [[ $advertise != - ]] || advertise=
        valid_ip "$bind" && [[ $port =~ ^[1-9][0-9]{0,4}$ && $pin =~ ^[a-f0-9]{64}$ ]] || fail '安装记录无效。' 'Invalid installation record.'
    else
        [[ $action == install && -z $(ls -A "$dir") ]] || fail '仅支持本脚本创建的项目或空目录。' 'Use an empty directory or a deployment created by this installer.'
        local service filter="label=com.docker.compose.project=$project"
        for service in container network volume; do
            local result
            if [[ $service == container ]]; then result=$(engine container ls -aq --filter "$filter"); else result=$(engine "$service" ls -q --filter "$filter"); fi
            [[ -z $result ]] || fail '已存在同名 Compose 项目，拒绝接管。' 'Compose project already exists.'
        done
        local volumes; volumes=$(engine volume ls -q --filter "name=^$project-(data|packages|mysql|postgres)$")
        [[ -z $volumes ]] || fail '已有同名卷，拒绝接管。' 'Existing panel volume found.'
        show "正在核验 $version ($arch)" "Verifying $version ($arch)"
        fetch SHA256SUMS 1048576 "$pin"
        local name="hopaxis-docker-linux-$arch.tar.gz" digest expected old manifest
        digest=$(awk -v n="$name" '$2==n {if(++i!=1||NF!=2)exit 1;print $1}' "$stage/SHA256SUMS")
        [[ $digest =~ ^[a-f0-9]{64}$ ]] || fail '清单没有匹配的镜像。' 'Missing or invalid image checksum.'
        fetch "$name" 1073741824 "$digest"
        expected=$(tar -xOzf "$stage/$name" manifest.json | sed -nE 's@.*"Config"[[:space:]]*:[[:space:]]*"blobs/sha256/([a-f0-9]{64})".*@sha256:\1@p')
        [[ $expected =~ ^sha256:[a-f0-9]{64}$ ]] || fail '镜像元数据无效。' 'Invalid Docker image archive.'
        # Classic Docker reports the config digest. The containerd image store
        # reports the manifest digest. Both come from the same pinned archive.
        manifest=$(tar -xOzf "$stage/$name" index.json | sed -nE 's@.*"digest"[[:space:]]*:[[:space:]]*"(sha256:[a-f0-9]{64})".*@\1@p')
        [[ $manifest =~ ^sha256:[a-f0-9]{64}$ ]] || fail '镜像索引无效。' 'Invalid Docker index.'
        old=$(engine image ls --no-trunc --quiet "$tag")
        if [[ -n $old ]]; then
            old=$(engine image inspect --format '{{.Id}}' "$tag")
            [[ $old == "$expected" || $old == "$manifest" ]] || fail '本机已有不同的同名镜像，拒绝替换。' 'Conflicting local image. Nothing overwritten.'
        else
            engine load -i "$stage/$name" >/dev/null
        fi
        image=$(engine image inspect --format '{{.Id}}' "$tag")
        local actual
        actual=$(engine image inspect --format '{{.Os}}/{{.Architecture}} {{.Config.User}} {{.Config.Entrypoint}} {{index .Config.Labels "org.opencontainers.image.version"}}' "$tag")
        [[ ( $image == "$expected" || $image == "$manifest" ) && $actual == "linux/${arch%v7} 65532:65532 [/usr/local/bin/hopaxis] $version" ]] ||
            fail '镜像身份或运行用户不符。' 'Image identity or user mismatch.'
        prepare_panel_tools
        marker=$(tr -d - </proc/sys/kernel/random/uuid)
        generate >"$stage/compose.yaml"
        install -m 600 "$stage/compose.yaml" "$dir/compose.yaml"
        compose config --quiet
        printf '%s %s %s %s %s %s %s %s %s %s\n' "$marker" "$version" "$profile" "$bind" "$port" "${advertise:--}" "$pin" "$cache" "$image" "$(sha "$dir/compose.yaml")" >"$dir/.pending"
        mv "$dir/.pending" "$journal"
        if [[ -f $stage/hopaxis-manage-linux.py ]] && grep -Fq 'task == "panel"' "$stage/hopaxis-manage-linux.py"; then
            install -m 600 "$stage/SHA256SUMS" "$dir/.panel-sums"
            install -m 700 "$stage/hopaxis-manage-linux.py" "$dir/hopaxis-panel.py"
        fi
        fresh=1
    fi
    cid=$(container_id)
    if [[ -z $cid ]]; then
        [[ $action == install && ! -e $dir/controller-ca.pem && ! -L $dir/controller-ca.pem ]] || fail '找不到原容器，请保留原卷并按维护流程恢复。' 'Original container missing. Restore the existing volume explicitly.'
        if ((!fresh)); then
            # Only resume before the first launch, never adopt a foreign volume.
            for role in data packages; do
                if engine volume inspect "$project-$role" >/dev/null 2>&1; then
                    [[ $(engine volume inspect -f '{{index .Labels "io.hopaxis.install"}}' "$project-$role") == "$marker" ]] ||
                        fail '卷归属异常。' 'Volume owner mismatch.'
                fi
            done
        fi
        compose create --pull never --no-build --no-recreate controller
        cid=$(container_id)
    fi
    verify_container
    if [[ $(engine container inspect --format '{{.State.Running}}' "$cid") != true ]]; then
        [[ $action == install && ! -e $dir/controller-ca.pem ]] ||
            fail '控制器已停止，请核对维护状态。' 'Controller stopped. Check its maintenance status.'
        engine start "$cid" >/dev/null
    fi
    health
    if [[ $action == install && ! -e $dir/.ready && ! -L $dir/.ready ]]; then
        [[ ! -e $dir/admin-password && ! -L $dir/admin-password ]] || fail '初始密码文件已存在，拒绝覆盖。' 'Existing password file will not be overwritten.'
        engine cp "$cid:/data/admin-password" "$stage/admin-password"
        [[ -s $stage/admin-password && ! -L $stage/admin-password ]] || fail '缺少初始密码。' 'Initial password is not available.'
        install -m 600 "$stage/admin-password" "$dir/admin-password"
        : >"$dir/.ready"
    fi
    if ((fresh)); then
        if ((updates)); then
            enroll_panel_updates
        else
            show '未接入宿主更新服务。可在更新中心查看本机启用条件。' 'Host update service not enrolled. See Update Center for prerequisites.'
        fi
        if ((EUID == 0 && !updates)) && [[ $socket == /var/run/docker.sock ]]; then
            case "$version" in dev|v2.1[1-9].*|v2.[2-9][0-9].*|v2.[0-9][0-9][0-9]*.*)
                if supervisor_pin=$(panel_digest "hopaxis-linux-$arch") &&
                   { [[ -f $stage/supervisor ]] || engine cp "$cid:/usr/local/bin/hopaxis" "$stage/supervisor"; } &&
                   file_ok "$stage/supervisor" 536870912 "$supervisor_pin" &&
                   install_host_command "$stage/supervisor" "$supervisor_pin"; then :
                else
                    show '未改动宿主机命令。可使用 install.sh --commands-only 补装。' 'Use install.sh --commands-only to install host commands.' >&2
                fi ;;
            esac
        fi
        if ((updates)); then
            show "面板、维护命令和独立监管服务已按同一版本安装。后续升级默认同步。" "Panel, CLI and supervisor installed together. Future upgrades include the host tools."
        elif [[ -f $dir/hopaxis-panel.py ]]; then
            show "保留数据卸载  python3 -I $dir/hopaxis-panel.py uninstall" "Remove panel and keep data  python3 -I $dir/hopaxis-panel.py uninstall"
        fi
    fi
    show "HopAxis $version 控制器已就绪，HTTPS 检查通过。" "HopAxis $version controller ready. HTTPS check passed."
    printf 'HTTPS   %s\n' "${advertise:-https://$bind:$port}"
    show "管理后台  ${advertise:-https://$bind:$port}/admin" "Admin  ${advertise:-https://$bind:$port}/admin"
    show "面板 CA 公共证书  $dir/controller-ca.pem" "Panel CA certificate  $dir/controller-ca.pem"
    show "初始密码仅保存在受限文件，请登录后改密。查看命令" "Initial password is private. Change it after login. To view"
    if [[ -s $dir/admin-password ]]; then printf '  cat %q\n' "$dir/admin-password"; fi
    if [[ $bind == 127.0.0.1 || $bind == '[::1]' ]]; then
        show '仅本机可访问。远程使用请在管理电脑执行 SSH 转发，替换 user@server。' 'Loopback only. Forward over SSH from your workstation. Replace user@server.'
        printf '  ssh -N -L 127.0.0.1:%s:%s:%s user@server\n' "$port" "$bind" "$port"
    fi
    printf 'SHA256SUMS  %s\n' "$pin"
}
panel_main "$@"
