# realmctl

前置机和中转机上的 realm 转发控制。程序留在你下载的目录里，不往系统目录里装。

```
用户 → 前置机（realmctl + realm）→ 中转机（realmctl + realm）→ 落地机（你自己的代理）
```

每台转发机各放一份。落地机只作为下一跳，不在这里配置。

白名单是防火墙：

- 来源 IP、网段直接放行
- 来源域名按间隔解析，解析到的 IP 才放行
- 监听端口要先写进端口白名单，才能建转发
- 转发端口上来源不在名单里的新连接会被丢掉
- 名单为空时，这些端口拒绝所有新连接
- SSH 和面板端口不会被写进这套规则

下一跳可以是 IP 或域名。域名交给 realm 自己解析。来源域名的变化只改防火墙，不重启 realm。增删转发才会重写 `realm.toml` 并重启 realm。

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

## 编译

在开发机上：

```
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o realmctl ./cmd/realmctl
```

arm64 把 `GOARCH` 换成 `arm64`。把生成的文件放到服务器的 `~/realmctl/realmctl`，然后 `chmod +x`。

## 在服务器上

改防火墙、监听 443 这类端口时用 root。下面假设程序在 `~/realmctl/realmctl`。

```
cd ~/realmctl
sudo ./realmctl realm install
sudo ./realmctl allow add port 443
sudo ./realmctl serve
```

另一个终端：

```
sudo ./realmctl allow add domain home.example.com
sudo ./realmctl allow add ip 203.0.113.10
sudo ./realmctl rule add --listen 0.0.0.0:443 --remote 10.0.0.8:8443
```

转发服务用 `realmctl serve` 一直跑。面板要另外手动打开，用完关掉：

```
sudo ./realmctl panel
```

终端会打印这次的地址和密码。按 Ctrl+C 后面板端口关闭，这次的密码失效。下次再开又是一个新密码。

要只在本机开面板：`sudo ./realmctl panel --listen 127.0.0.1:8686`。

开机自启只写一条 systemd 服务，指向当前这个文件，不搬动程序：

```
sudo ./realmctl service install
```

取消则是 `sudo ./realmctl service uninstall`。数据还留在 `data/`。

## 两台机器怎么配

前置机放行用户，下一跳指向中转机：

```
sudo ./realmctl allow add port 443
sudo ./realmctl allow add domain home.example.com
sudo ./realmctl rule add --listen 0.0.0.0:443 --remote 中转机公网IP:443
```

中转机只放行前置机，下一跳指向落地机：

```
sudo ./realmctl allow add port 443
sudo ./realmctl allow add ip 前置机公网IP
sudo ./realmctl rule add --listen 0.0.0.0:443 --remote 落地机IP:真实端口
```

设置里把角色选成前置机或中转机，方便自己认。转发行为相同。

## 防火墙

默认自动选择：有 `nft` 用 nftables，否则用 iptables。有 ipset 时来源地址放进集合。可以在设置里改成 `nft`、`iptables` 或 `off`。

机器上如果开着 firewalld 或 ufw，来源过滤仍由 realmctl 做，同时会把转发端口在 firewalld / ufw 里放开，避免后面再被丢掉。不会清空你原来的防火墙规则。

Debian、Ubuntu、CentOS 8 及以后的 Rocky / Alma 走 nftables。更老的、只有 iptables 的系统走 iptables。

## 命令

```
realmctl serve
realmctl panel [--listen 0.0.0.0:8686]
realmctl status
realmctl sync
realmctl panel
realmctl rule list
realmctl rule add --listen 0.0.0.0:443 --remote 10.0.0.2:8443
realmctl rule rm 规则ID
realmctl allow list
realmctl allow add ip 203.0.113.8
realmctl allow add cidr 203.0.113.0/24
realmctl allow add domain home.example.com
realmctl allow add port 443
realmctl allow add port 20000-20010
realmctl realm install
realmctl service install
```

`realm install` 下载官方 realm v2.9.6 的 musl 包到程序目录，CentOS 7 和较新的 Debian 都能跑。已经有 realm 时，在设置里填它的路径。

守护进程没在跑时，命令仍会把规则写进 `data/state.json`，下次 `serve` 再应用到 realm 和防火墙。
