# HopAxis

[English](README.md) · **简体中文** · [在线手册](https://loong1996.github.io/HopAxis/) · [正式版 v2.18.1](https://github.com/Loong1996/HopAxis/releases/tag/v2.18.1) · [离线手册](https://loong1996.github.io/HopAxis/HopAxis-handbook.zip)

HopAxis 让你用一个面板管理多台 Linux 主机的 **TCP 和 UDP 转发**。在模板中配置入口端口池、固定 IX 中转和访问规则。新建线路时选择落地，预览完整路径，提交后逐台核对节点回执。

<p align="center">
  <img src="docs/images/classic-desktop-zh-CN.png" width="73%" alt="经典主题下的双入口拓扑，广州、上海两个入口共用香港 IX 中转">
  <img src="docs/images/classic-mobile-zh-CN.png" width="22%" alt="经典主题手机版，五条测试线路按模板分组">
</p>

**v2.18.1 安装与换机**　新装默认 SQLite。一键 Docker 面板可以自动部署 MySQL 8.4 或 PostgreSQL 17，各用独立数据卷，也能连接自备空库。保留数据重装后可直接复用。换机前在「数据库与备份」导出整站迁移包，另存口令、SHA-256 和原控制器公钥指纹。在同版新面板的[安装引导](docs/panel-setup.md)中核验，停用旧面板后再导入。[数据库与迁移](docs/databases.md) · [完整卸载范围](docs/install-panel.md)

主管理员在日常操作中无需重复输入密码。登录或验证后 10 分钟内，同一浏览器会话执行高风险操作免重复验证。退出或更改安全凭据后失效。

**仅找回旧节点时**　 先升级面板并用主管理员登录，再升级 Node。进入「节点管理 → 认领旧节点 → 查看详情」，逐台确认已同步。启用两步验证时，请在「数据库与备份」另行导出加密灾备包，保存在主机外并与密码分开。认领默认关闭。[节点恢复指南](docs/node-recovery.md) · [发布说明](docs/releases/v2.18.1.md)

首次向导可选七种经典配色和 Windows 显示方式。绑定验证器只需一次动态码，专用 TCP 监听和 Docker 端口发布在「完成设置」时统一应用。

**v2.18.1 默认使用经典主题**。图中是同一组本地测试线路。桌面端展示双入口拓扑，手机端按模板列出五条线路。升级保留已发布主题和个人配色。Windows 桌面端默认适配显示缩放，可在「语言与外观」关闭。

桌面左下角可快速切换中英文。悬停或点击版本号查看更新，绿色表示最近检查为最新，黄色表示可升级，红色表示重要更新，灰色表示状态待确认。新装向导默认使用 English 和「个人自用」，可切换为「简体中文」或选择「商业运营」。个人自用包含 IX 中转，常用菜单预置入口与出口组、端口池和节点调度额度。展开「自定义应用」可调整推荐应用。

### 已有 Docker 面板升级

标准 Linux 一键面板会统一安装和升级控制器、宿主机命令与监管服务。v2.14.0 用户可勾选同步宿主组件后在更新中心升级。旧版缺少命令或独立监管服务时，在默认安装的宿主机核实发行来源和备份后运行下方命令。首次接入会提示确认重建。

```sh
curl -fsSL https://github.com/Loong1996/HopAxis/releases/download/v2.18.1/install.sh | sudo sh -s -- --upgrade-panel
sudo hopaxis status
```

如提示 `hopaxis-cli`，后续使用该命令。打开「节点运维 → 节点管理通道 → 修改监听」，可按需发布 TCP 9801 等端口。确认重建时面板短暂中断。请限制来源并检查安全组，看到「已发布」后再切换节点。[宿主机维护](docs/manage.md) · [管理通道](docs/secure-channels.md)

运行 `sudo hopaxis uninstall` 可选保留数据和重装镜像、彻底卸载或清理残留。用 `sudo hopaxis uninstall controller --purge --check` 预览清单。彻底卸载会删除本机面板数据并回收确认闲置的受管镜像，请先验证备份。最后一个角色移除后会清理可核实的旧版命令，包括 `hopaxis-cli`。

## 一键安装 Docker 面板

在已安装 Docker Engine 和 Compose v2 的 Linux 新机上，以 root 身份执行。命令会直接运行[安装脚本](https://github.com/Loong1996/HopAxis/blob/main/scripts/install-panel-docker.sh)。有远端节点时，请先[规划可达的管理地址](docs/install-panel.md)。

```bash
curl -fsSL https://raw.githubusercontent.com/Loong1996/HopAxis/main/scripts/install-panel-docker.sh | bash -s -- install --language zh-CN
```

面板默认仅监听本机 `127.0.0.1:9800`。如果面板在远程服务器，请在自己的电脑上建立 SSH 隧道，保持该终端打开。

```sh
ssh -N -L 127.0.0.1:9800:127.0.0.1:9800 user@server
```

1. 按安装器打印的路径核对证书、读取初始密码，登录[管理台](https://127.0.0.1:9800/admin)，按[六步向导](docs/panel-setup.md)完成初始化。可保留默认 mTLS，稍后再配置[专用 TCP 和管理中继](docs/secure-channels.md)。[连接审计](docs/connection-audit.md)在插件中心按需安装。
2. 登录[管理台](https://127.0.0.1:9800/admin)，进入「节点管理 → 接入节点」，保存后复制一键接入命令，在转发主机上粘贴一次。命令含临时凭据，请勿转发。
3. [建立第一条线路](https://loong1996.github.io/HopAxis/route.html)，用实际应用验证收发。如需客户门户，先在「应用中心 → 内置应用」启用「用户与套餐」。客户可以从[根地址](https://127.0.0.1:9800/)或 `/portal` 进入用户中心。

控制器负责管理配置，Node 承载转发流量。管理机也要转发时，请单独接入一个 Node。远端节点需要能直接访问管理地址或使用[管理中继](docs/management-relay.md)。

[节点管理通道](docs/secure-channels.md)支持按节点指定独立安全地址。[审计中心](docs/connection-audit.md)可按授权记录入口、IX 和指定落地的连接与端口归属，默认关闭。

## 常用指南

- [原生 Linux 部署](docs/linux.md) · [国内镜像与离线安装](docs/china-install.md) · [升级与回滚](docs/update-center.md) · [排障](https://loong1996.github.io/HopAxis/diagnose.html)
- [统一访问控制](docs/access-control.md) · [自助转发套餐](docs/selfservice.md) · [应用中心与主题](https://loong1996.github.io/HopAxis/extensions.html)
- [功能开关](docs/console-settings.md) · [API 与 SDK](sdk/README.md) · [从 realmctl 迁移](docs/migration.md) · [第三方许可](licenses/)

## 从源码构建

仓库已包含构建好的面板资源，可以用 Go 1.26.12 直接编译。

```sh
go build -trimpath -o bin/hopaxis ./cmd/hopaxis
```

修改 [React 前端](https://github.com/Loong1996/HopAxis/blob/main/frontend/README.md) 后，先重新生成并核对产物，再回到仓库根目录运行上面的 Go 命令。

```sh
cd frontend && npm ci --ignore-scripts && npm run build && npm run check
```
