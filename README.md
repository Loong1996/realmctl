# realmctl

这台机器上的 realm 转发控制。程序留在安装目录里，不往系统目录里拷贝。

```
来源 → 这台机器（realmctl + realm）→ 下一跳
```

每台转发机各放一份。下一跳只是转发目标，不在这里配置。

白名单是防火墙：

- 来源 IP、网段直接放行。0.0.0.0/0 表示全部 IPv4 来源，::/0 表示全部 IPv6 来源
- 来源域名按间隔解析，默认 60 秒，解析到的 IP 才放行。解析失败时继续放行上次成功的地址，直到下一次解析成功
- 转发端口就是规则里的监听端口，不用再单独加一份端口白名单
- 这些监听端口上来源不在名单里的新连接会被丢掉
- 名单为空时，这些端口拒绝所有新连接
- SSH（22）、面板端口和本机控制端口 8687 不会被写进这套规则

下一跳可以是 IP 或域名。域名交给 realm 自己解析。来源域名的变化只改防火墙，不重启 realm。增删转发才会重写 `realm.toml` 并重启 realm。

## 一键安装

在 Linux 上执行。脚本下载当前版本的 realmctl（amd64、arm64 或 armv7），核对 SHA256，放进 `~/realmctl/`，并下载配套的 realm。

```bash
curl -fsSL https://raw.githubusercontent.com/Loong1996/realmctl/main/install.sh | sh
```

指定版本或目录：

```bash
REALMCTL_VERSION=v0.1.0 REALMCTL_HOME=$HOME/realmctl \
  curl -fsSL https://raw.githubusercontent.com/Loong1996/realmctl/main/install.sh | sh
```

校验文件优先从 GitHub 下载。安装包默认先走 `gh-proxy.com`、`ghfast.top`、`api.gitproxy.dev`，用这份 SHA256 核对，对不上就换下一个，最后才直连 GitHub。GitHub 校验文件下不到时，才改从这些镜像取。只要官方源：`REALMCTL_MIRROR=direct`。换一个镜像前缀：`REALMCTL_MIRROR=https://example.com/`。`realm install` 和 `update` 用同一套地址。

这些文件由发版 workflow 编译，安装脚本按文件名直接下载：

- `realmctl-linux-amd64`
- `realmctl-linux-arm64`
- `realmctl-linux-armv7`
- `SHA256SUMS`

## 目录

```
~/realmctl/
  realmctl     # 这个程序
  realm        # 官方 realm，可由 realmctl realm install 下载
  data/        # 第一次运行生成
    state.json
    realm.toml
    realm.log
```

无论在哪个目录执行，数据都在可执行文件旁边的 `data/`。要用别的位置：`--data` 或环境变量 `REALMCTL_DATA`。

## 在服务器上

改防火墙、监听 443 这类端口时用 root。下面假设程序在 `~/realmctl/realmctl`。

`sudo ./realmctl serve` 在前台跑，占着这个终端，不会自己进后台。按 Ctrl+C 会停掉转发。关掉这个终端或断开 SSH，这个进程也会停。关了之后 realm 可能还留在那里转发，但 realmctl 已经不在了：来源域名不再刷新，再改规则也联系不上。不要靠开着一个窗口长期跑。

要断线还在、开机还在，装成 systemd 服务。它马上启动，指向当前这个文件，不搬动程序：

```bash
cd ~/realmctl
sudo ./realmctl service install
```

取消是 `sudo ./realmctl service uninstall`。数据还留在 `data/`。

服务起来之后再加规则：

```bash
sudo ./realmctl allow add domain home.example.com
sudo ./realmctl allow add ip 203.0.113.10
sudo ./realmctl rule add --listen 0.0.0.0:443 --remote 10.0.0.8:8443
```

只在当前终端里临时看，可以用 `sudo ./realmctl serve`。这个窗口不能关。

面板要另外手动打开，用完关掉：

```bash
sudo ./realmctl panel
```

终端会打印这次的地址和密码。按 Ctrl+C 后面板端口关闭，这次的密码失效。下次再开又是一个新密码。

要只在本机开面板：`sudo ./realmctl panel --listen 127.0.0.1:8686`。

## 串两台

每台都是同一套：放行来源，把监听端口转到下一跳。

第一台放行来源，下一跳指向第二台：

```bash
sudo ./realmctl allow add domain home.example.com
sudo ./realmctl rule add --listen 0.0.0.0:443 --remote 第二台公网IP:443
```

第二台只放行第一台，下一跳指向目标机器：

```bash
sudo ./realmctl allow add ip 第一台公网IP
sudo ./realmctl rule add --listen 0.0.0.0:443 --remote 目标IP:目标端口
```

## 防火墙

默认自动选择：有 `nft` 用 nftables，否则用 iptables。有 ipset 时来源地址放进集合。可以在设置里改成 `nft`、`iptables` 或 `off`。

机器上如果开着 firewalld 或 ufw，来源过滤仍由 realmctl 做，同时会把转发端口在 firewalld / ufw 里放开，避免后面再被丢掉。不会清空原来的防火墙规则。

Debian、Ubuntu、CentOS 8 及以后的 Rocky / Alma 走 nftables。更老的、只有 iptables 的系统走 iptables。iptables 路径需要同时有 `ip6tables`。

## 命令

```
realmctl version
realmctl serve
realmctl panel [--listen 0.0.0.0:8686]
realmctl status
realmctl sync
realmctl rule list
realmctl rule add --listen 0.0.0.0:443 --remote 10.0.0.2:8443
realmctl rule rm 规则ID
realmctl allow list
realmctl allow add ip 203.0.113.8
realmctl allow add cidr 203.0.113.0/24
realmctl allow add domain home.example.com
realmctl dns
realmctl dns set 119.29.29.29 223.5.5.5
realmctl dns interval 60
realmctl update
realmctl completion install
realmctl realm install
realmctl service install
```

`version` 打印当前这个程序的版本。`status` 也会带上。面板侧栏和登录页同样显示。程序文件和服务里的版本不一样时，`status` 把两行都打出来。

`dns set` 换成这台机器能问到的 DNS。来源域名和 realm 的下一跳域名都用这份名单。默认是腾讯 `119.29.29.29` 和阿里 `223.5.5.5`。面板的「设置」里也能改。

`update` 下载最新的 realmctl 并换掉当前这个程序。`data/` 不动。已经装了 systemd 服务时，会询问是否马上重启，直接回车就是重启。没装服务时，前台的 `serve` 要自己重新开。

`completion install` 给 bash 加上 Tab 补全。装好后执行 `source ~/.bashrc`，或重新登录。`realmctl` 和 `./realmctl` 后面按 Tab。

`realm install` 下载官方 realm v2.9.6 的 musl 包到程序目录，CentOS 7 和较新的 Debian 都能跑。已经有 realm 时，在设置里填它的路径。

`serve` 在前台跑。长期运行用 `service install`。

服务没在跑时，命令仍会把规则写进 `data/state.json`，下次 `serve` 或 systemd 服务起来再应用到 realm 和防火墙。

## 自己编译

```bash
ver=$(git describe --tags --always --dirty 2>/dev/null || echo dev)
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath \
  -ldflags "-X realmctl/internal/version.Version=${ver}" \
  -o realmctl ./cmd/realmctl
```

arm64 把 `GOARCH` 换成 `arm64`。也可以用 `make linux-amd64`、`make linux-arm64`、`make linux-armv7`。

## 发版

推送 `v*` 标签后，GitHub Actions 编译上面三个 Linux 文件和 `SHA256SUMS`，并挂到同名 Release 上。一键安装用的就是这组文件。

```bash
git tag v0.1.0
git push origin v0.1.0
```
