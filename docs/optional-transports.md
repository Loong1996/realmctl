# 可选传输组件

原生 Linux 节点先在「节点运维 → 转发内核管理 → 可选传输组件」查看命令，或使用 `hopaxis-manage node tools`。首次安装可将 `--tools-only` 换成 `node`，与 Node 一起安装。已安装节点要先核对本版 `install.sh` 和安装记录。完成后由本机管理员重启 Node，等待新能力回执，最后在面板预览线路。组件安装不会自动开通业务、重启主机或修改防火墙。

v2.18.1 正式版节点镜像和原生安装包已经提供校验过的 Nginx Stream 与独立 ForwardxWG 组件。使用默认组件无需单独安装。下文的 ForwardxWG 步骤适用于手工指定独立程序或没有随包组件的安装。组件存在不会创建任何专网或线路，授权范围见[节点功能授权](node-permissions.md)。

## FXP

仅在本机隔离、全部参与节点受信且出口限制已核对时启用。阅读 [FXP 风险及部署条件](fxp.md)。指定 `--fxp-release` 将从[上游正式版本](https://github.com/poouo/Forwardx/releases/tag/v2.3.314)取当前架构的独立程序，核验固定 SHA-256 及 ELF 架构。HopAxis 不重新分发该二进制。上游许可见[对应提交](https://github.com/poouo/Forwardx/blob/379e6280278dbf686fe39f28cacbdb06767b091e/LICENSE)。

```sh
sudo sh ./install.sh --tools-only --tools fxp --fxp-release --trusted-fxp-peers
```

| 文件 | SHA-256 |
| --- | --- |
| `forwardx-fxp-linux-amd64` | `1f9a7e658b0d54f3e119b046e32afff90e20cf7fa4879c544c8d157583e3740a` |
| `forwardx-fxp-linux-arm64` | `03b13cb9cb921a2db3e80a5131571f18b26042365a16f2540b334a6ab9e92116` |

可改为 `--fxp /绝对路径 可信摘要` 手动提供。没有显式授予 `--trusted-fxp-peers`、文件已被替换、符号链接或可由组或其他用户写入时，安装或执行会拒绝。V3 明文承载要在本机另行授权。旧版已登记的程序更新时须先停机并指定 `--upgrade`。

## ForwardxWG

独立的 `hopaxis-forwardxwg-linux.tar.gz` 包含 amd64、arm64、armv7 三种架构的适配器、完整构建源码、依赖、许可证和 `SHA256SUMS`。在正式发布页及 Linux 离线整包中均可找到。节点安装器按发布清单核验归档，再核对内层摘要和架构。安装后在 `/usr/local/lib/hopaxis/` 保留归档供核查。

```sh
sudo sh ./install.sh --tools-only --tools forwardxwg --allow-forwardxwg
```

本机授权仅针对该适配器。登录面板前还需要按[受管专网](next-network.md)在每台节点批准组网和相邻对端。密钥保留在 Node 内，独立进程只接触已加密的帧。系统服务为组件分别加载 `fxp.env` 或 `forwardxwg.env`，不包含用户账户或控制器密钥。手动或容器部署应将已核验的程序只读挂载，再按相同的程序路径、独立摘要和授权变量配置。不要挂载主机 Docker 套接字。

适配器按 AGPL-3.0 单独交付，上游来源为 [ForwardX 网络绑定文件](https://github.com/poouo/Forwardx/blob/379e6280278dbf686fe39f28cacbdb06767b091e/agent/forwardx_wireguard_bind.go)。使用或再分发时完整保留许可、上游标注和对应源码，向网络用户提供源码获取方式。在空目录解压后使用 `source/go.mod` 指定的 Go 版本，可断网重建。先确认 `go version` 对应正确工具链。

```sh
cd forwardxwg
sha256sum -c SHA256SUMS
sh source/build.sh
sha256sum -c SHA256SUMS
```

维护者在完整源码树运行 `python3 -B scripts/package_forwardxwg.py --input /可信目录 --out /输出目录`，目录中需有原始 `forwardx_wireguard_bind.go`、`LICENSE`，且已通过 `go mod verify` 的依赖在本地缓存中。只有指定 `--download` 才按脚本固定的提交和摘要取得这两个文件。普通编译不会下载上游的源文件。

## 国内镜像和离线

- 同时安装时用 `--tools fxp,forwardxwg --fxp-release --trusted-fxp-peers --allow-forwardxwg`。使用 `--offline /可信发布目录` 时不联网。目录内需要已独立核验的 `SHA256SUMS`、所选组件和本版其他必需文件。FXP 需另备上表中对应架构的文件，放在该目录根目录。
- 使用国内镜像时按[国内安装说明](china-install.md)同时提供可信的清单摘要和 HTTPS 直达地址。ForwardxWG 包存放在镜像根目录下的 HopAxis 版本目录。单独授权的 FXP 制品应放在镜像根目录下的 `forwardx/v2.3.314/`。FXP 摘要独立固定，镜像不能指定其他版本。启用禁回源后缺少任一文件即停止。
- 面板缓存选择原生及驱动后，可缓存同版 ForwardxWG 归档。缓存不会自动下载或启用上游 FXP。变更组件前先停用相关线路，确认入口和中转回执后再操作。
