# Open API 接入测试

在仓库根目录执行。默认 Go 测试使用临时数据目录、回环 HTTP 和受控的进程与防火墙替身。SDK、浏览器和真实三节点测试按需开启。

## Go、SDK 与浏览器

```sh
go vet ./...
go test -count=1 -race ./...
work=$(mktemp -d)
REALMCTL_TEST_SDK=1 REALMCTL_TEST_TRACE="$work/sdk.json" go test -count=1 -run '^TestSDKs$' ./internal/api
REALMCTL_TEST_BROWSER=chrome go test -count=1 ./internal/panel
```

SDK 测试需要 Python 3.9+ 和 Node.js 24+。它启动隔离 HTTPS 服务，为测试实例生成应用密钥和 OAuth 客户端，验证两个 SDK 的查询、增删改、启停、预览、冲突、回执、SSE、授权码、刷新、设备码和撤销。示例脚本也会运行。测试不使用用户自己的 realmctl 账号，记录的契约样本不含授权凭据。

浏览器测试另需 Python Playwright 和相应浏览器，支持 `chrome`、`chromium`、`webkit`、`firefox`。`TestIntegrationBrowser` 检查桌面、手机、深浅主题、OAuth 回调和真实令牌权限。指定 `REALMCTL_TEST_AXE` 为本地 axe.min.js 的路径可额外运行可访问性检查。真实 HTTPS 服务、客户端与授权逻辑不依赖这些测试工具。

## 在 Docker 内启动三台机器

需要 macOS 或 Linux、Docker 和受信任的 Linux 版 Realm 二进制。端口测试只在容器内运行，不发布主机端口。测试使用独立网络和临时文件系统，不挂载用户 SSH 密钥、数据目录或 Docker 套接字。SSH 测试镜像首次构建需要访问 Debian 软件源。

```sh
suite=internal/api/testdata/integrations
arch=$(docker version --format '{{.Server.Arch}}')
CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -o "$work/realmctl" ./cmd/realmctl
export REALM_BIN=/path/to/verified/linux/realm
docker pull node:24-bookworm-slim
docker build -t realmctl-openapi-test:ssh - < "$suite/Dockerfile.ssh"
python3 "$suite/three_nodes.py" --realmctl "$work/realmctl" --realm "$REALM_BIN" --trace "$work/direct.json"
python3 "$suite/three_nodes.py" --realmctl "$work/realmctl" --realm "$REALM_BIN" --ssh-image realmctl-openapi-test:ssh --trace "$work/ssh.json"
python3 "$suite/three_nodes.py" --realmctl "$work/realmctl" --realm "$REALM_BIN" --reverse --trace "$work/reverse.json"
```

脚本让 A、C 分别获得 B 的授权，B 同时获准管理 A、C。三种模式验证真实 TCP 回显、关闭端口、同步失败、版本冲突、幂等写入、非传递访问、降权、撤销与 SSE 失效。直连和 SSH 场景还重启 A 后重新查单。反向场景在操作期间关闭 B 的管理监听。整个流程都不启动面板。

## 校验实际响应与嵌入契约

```sh
python3 -m venv "$work/venv"
"$work/venv/bin/python" -m pip install -r "$suite/requirements.txt"
"$work/venv/bin/python" "$suite/contract.py" "$work/sdk.json" "$work/direct.json" "$work/ssh.json" "$work/reverse.json"
```

校验器覆盖所有 `/api/v1` 业务操作的成功样本和测试中出现的错误。它核对路径参数、响应内容类型、响应头、JSON 主体、SSE 的 data 结构及请求 ID。OAuth 与签名的语义由独立集成测试覆盖。
