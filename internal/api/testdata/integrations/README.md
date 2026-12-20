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

## 六节点多跳实验

使用上一步建立的临时目录、测试程序和 Realm。脚本在隔离 Docker 网络中另建 A 管理端、B 和 C 两个前置、D 和 E 两个中转及 F 回显服务。所有容器按当前实验名称清理。

```sh
python3 "$suite/three_nodes.py" --realmctl "$work/realmctl" --realm "$REALM_BIN" --paths --trace "$work/multihop.json"
```

先验证不同前置使用相同入口端口、共用中转、审批前零写入和 TCP/UDP 回显。随后停止并重启 A，确认业务继续、原回执可查。移除一个入口，迁移到三跳，停止 F 后定位最后一跳并核实恢复阈值。最后删除剩余线路并核对托管监听。另有[SSH 跳板离线试装与升级回滚](../../../sshlink/testdata/jump/README.md)。

## 校验实际响应与嵌入契约

```sh
python3 -m venv "$work/venv"
"$work/venv/bin/python" -m pip install -r "$suite/requirements.txt"
"$work/venv/bin/python" "$suite/contract.py" "$work/sdk.json" "$work/direct.json" "$work/ssh.json" "$work/reverse.json" "$work/multihop.json"
```

校验器覆盖所有 `/api/v1` 业务操作的成功样本和测试中出现的错误。它核对路径参数、响应内容类型、响应头、JSON 主体、SSE 的 data 结构及请求 ID。OAuth 与签名的语义由独立集成测试覆盖。

## 多跳和申请回执

`TestSDKs` 还会建立一个独立的 mTLS 对端，使用与管理端分开的应用凭据运行 `work.py`、`work.mts`。传入 `REALMCTL_TEST_PHP=1` 时增加 PHP 8.2+ 与 ext-curl。若要验证 Laravel 绑定，可在临时目录安装 Illuminate 12 的 container、config、support，将 Composer 生成的自动加载文件绝对路径放入 `REALMCTL_TEST_ILLUMINATE`。只测试 PHP 客户端时省略它。服务端不依赖这些组件。

```sh
work=$(mktemp -d)
mkdir -p "$work/previous"
git archive v0.3.0 | tar -x -C "$work/previous"
REALMCTL_TEST_PREVIOUS_SOURCE="$work/previous" REALMCTL_TEST_PHP=1 \
  REALMCTL_TEST_SDK=1 REALMCTL_TEST_TRACE="$work/sdk.json" \
  go test -count=1 -v -run '^TestSDKs$' ./internal/api
go test -count=1 -run '^TestHandoffExample$' ./internal/api
REALMCTL_TEST_BROWSER=chrome go test -count=1 -run '^TestWorkBrowser$' ./internal/panel
```

`REALMCTL_TEST_PREVIOUS_SOURCE` 必须指向可信旧版源码，会执行其中的测试程序。`TestHandoffExample` 直接解析交接文档中的混合授权和两条双跳线路，验证三次真实配置写入、同端口复用、NAT 和最小权限。`TestWorkBrowser` 使用临时认证、独立面板、两台配对节点和独立 HTTPS 应用接口。可选 `REALMCTL_TEST_AXE` 指向 axe-core 脚本。`contract.py` 会对照契约检查成功请求的查询参数、条件头、请求体、实际响应和三种传输的 SSE。测试痕迹只保留模拟数据，请仍按内部测试文件处理。
