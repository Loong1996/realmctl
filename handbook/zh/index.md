# 安装 HopAxis 面板

先在一台 Linux 主机上安装控制器。它负责管理线路、账户和版本。实际转发流量的机器运行独立的 Node，两者可以在同一台主机上。

## 用 Docker 安装

准备 Bash 4.4 或更高版本、curl、tar、sha256sum、flock、Docker Engine 和 Compose v2。在新机受信任的管理终端中以 root 身份执行。命令会运行从项目仓库获取的[安装脚本](../../scripts/install-panel-docker.sh)，可先下载审阅。

```bash
curl -fsSL https://raw.githubusercontent.com/Loong1996/HopAxis/main/scripts/install-panel-docker.sh | bash -s -- install --language zh-CN
```

默认仅在本机开放 HTTPS 9800。需要远程接入节点时，安装前请规划[管理地址](connect.md)，设置 `--bind` 和 `--advertise`。标准版建库时启用全部 13 个内置应用，加 `--profile light` 可只启动核心功能。完成初始化后按向导中选择的场景启用应用。普通在线新装默认检查正式版，升级需管理员确认。节点安装包缓存默认开启。无需缓存时可加 `--no-node-cache`。

> 已有控制器请使用[升级与回滚](maintenance.md)。重复安装前先确定原项目和数据卷，不要创建第二份正在运行的控制器身份。

## 打开首次设置

1. 记下安装器给出的地址、CA 文件和初始口令文件位置。通过受信渠道核对证书后再登录，不要公开口令或将它写入工单。
2. 远程部署时，先在自己的电脑上建立 SSH 转发。把 `user@server` 替换为你的登录地址，保持终端开启。

```sh
ssh -N -L 127.0.0.1:9800:127.0.0.1:9800 user@server
```

3. 登录 `https://127.0.0.1:9800/admin`，新安装的控制器会自动进入[初始化向导](../../docs/panel-setup.md)。全新安装默认选中「English」，点击「简体中文」即可切换。修改初始密码，核对面板设置和通信方式。可以保留 SQLite 和默认 mTLS。第 5 步默认选中「个人自用」，支持线路转发、节点管理、IX 中转和链路监控。入口与出口组、端口池和节点调度额度默认列在「常用」。展开「自定义应用」可按需增减应用。

### 选择安装方式和数据库

- **全新安装**　SQLite 直接写入面板卷。配套监管服务就绪后还可以自动部署 MySQL 8.4 或 PostgreSQL 17，或连接空的外部数据库。托管数据库通过本机套接字通信，数据库端口不对外开放。建议至少 2 GB 内存，Docker 需支持 `volume-subpath`。
- **复用本机数据**　保留数据卸载后重装，用原管理账号登录，默认推荐复用。已有数据时选择全新安装会在独立目录创建新身份，原数据保留。若发现卷归属或主库绑定异常，先核对安装记录和原机备份。
- **导入完整备份**　在同版空面板选择整站包或旧加密主库快照。先核验，再停用原面板并确认导入。详见[备份与换机](maintenance.md)。

![安装时选择由宿主机自动部署 MySQL](../../docs/images/setup-database-zh-CN.png)

[查看识别到保留数据时的页面](../../docs/images/setup-reuse-zh-CN.png)

首次设置可在经典主题下选择七种配色，或使用青岚渡。Windows 默认使用原始大小，可切换跟随系统，安装后在「系统设置 → 语言与外观」调整。验证器可稍后绑定，扫码时只需输入一次动态码。配置专用 TCP 时先核对来源限制，点击「完成设置」后才发布端口。若同时更新 Docker 映射，等待面板重启并确认管理监听。

重装后想接回旧节点，可在「面板设置」[导入节点认领灾备包](recovery.md)，完成初始化后再开启接收。

![欢迎页的经典主题、七种配色和 Windows 显示缩放选项](../../docs/images/setup-welcome-zh-CN.png)

[查看第 5 步的功能预设](../../docs/images/first-setup.png)

4. 到 `/admin` 重新登录，打开「节点管理」。若 Node 在其他主机，需先配置可达的管理地址与相应的 HTTPS 证书。SSH 隧道仅供当前电脑访问。

需要客户门户时，第 5 步选「商业运营」，或在「应用中心」启用「用户与套餐」。用户可访问根地址 `/` 或 `/portal`。若已发布公开首页，根地址继续显示首页。未启用「用户与套餐」时，`/portal` 返回 404，管理台仍从 `/admin` 登录。节点接入时填写不带路径的 HTTPS 地址。

## 国内镜像和离线包

若目标机无法连接 GitHub，从可信设备取得同一版本的 `install-panel-docker.sh`、`SHA256SUMS` 和相应架构的 `hopaxis-docker-linux-架构.tar.gz`。通过独立渠道核对脚本和清单摘要后，设置 `TRUSTED_SUMS_SHA256`，在归档目录运行。

```bash
bash ./install-panel-docker.sh install --offline "$PWD" --language zh-CN \
  --version {{version}} --sha256 "$TRUSTED_SUMS_SHA256"
```

可用 `--mirror` 指向自建 HTTPS 镜像，使用 `--mirror-only` 禁止回源。详见[国内安装](../../docs/china-install.md)和[面板安装](../../docs/install-panel.md)。

## 选择原生部署

标准 Linux 发布包同时包含控制器和节点角色。独立的[精简控制器](../../docs/lite.md)可按需补装 DNS、通知和模型连接组件。部署前按[原生安装](../../docs/linux.md)核对架构、初始化系统和数据路径。
