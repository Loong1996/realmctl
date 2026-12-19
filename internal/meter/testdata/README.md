# Linux 计量回归

在本机 Docker 使用两个临时容器和独立内部网络。只赋予测试转发容器 `NET_ADMIN`、`NET_RAW`，不发布宿主端口。测试不会读取生产配置、SSH 密钥或管理令牌。请勿在宿主机直接执行 `gateway.py`。

在项目根目录运行，`LAB` 是只含 `realmctl` 和 `realm` 两个测试程序的临时目录。Docker 服务端与这两个 Linux 程序的架构需要一致。以下适用于 amd64 和 arm64。构建镜像与取得官方 Realm 2.9.6 需要网络，流量测试自身在隔离网络内完成。

```sh
LAB=$(mktemp -d)
ARCH=$(docker version --format '{{.Server.Arch}}')
CGO_ENABLED=0 GOOS=linux GOARCH="$ARCH" go build -o "$LAB/realmctl" ./cmd/realmctl
docker build --target regular -t realmctl-meter-test:local - < internal/meter/testdata/Dockerfile
docker build --target legacy -t realmctl-meter-test:legacy - < internal/meter/testdata/Dockerfile
docker run --rm --user "$(id -u):$(id -g)" -v "$LAB:/lab" realmctl-meter-test:local /lab/realmctl realm install
python3 internal/meter/testdata/run.py "$LAB" --switch --during-edits
python3 internal/meter/testdata/run.py "$LAB" --ipv6 --switch
python3 internal/meter/testdata/run.py "$LAB" --image realmctl-meter-test:legacy
python3 internal/meter/testdata/run.py "$LAB" --image realmctl-meter-test:legacy --ipv6
```

- 脚本按客户端和下一跳两侧分别核对 32 个 1,024 字节 UDP 数据报。IPv4 每方向应为 33,664 字节，IPv6 每方向应为 34,304 字节。TCP 单独核对上下行数据下界和回包内容。
- 测试还覆盖增添规则、正常重启、强制终止、网卡范围、历史、预警、配额暂停和解除、重叠限制、共享下一跳、CLI 和空链修复。`--switch` 额外验证两种计量后端之间的切换。
- `--during-edits` 在连续发送 4,096 个 UDP 数据报时添加 8 条规则，分别按实际发出和收到的包数检查 RX 和 TX。重启 Realm 时可能收不到个别回包。
- `--legacy` 专用于在旧提交 `e8bfbc3` 上复现漏计。测试没有 nft 命令的 iptables 使用 `--image realmctl-meter-test:legacy`。
- 另可用 `--image` 指定装有 Python 3 和对应网络工具的发行版镜像，用 `--client-image realmctl-meter-test:local` 指定回显端。
