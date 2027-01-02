# B09　来源分析和本地地址库

## 范围和授权

主管理员在「监控与用量 → 来源分析」操作。轻量模式如未启用此应用，先在「应用中心」启用。安装、启用应用或查看页面不会自动开启采集。选择「地区与保留时间」，配置最长 168 小时的保留时间和最多 512 条自定义 CIDR。启动时确认已获采集客户端 IP 的授权。停止后清除内存数据。控制器重启或应用停用也会停止采集，重新启用应用不会恢复上一次的采集授权。

- 支持的用户态入口与[经双重授权的内核入口](host-protection-v24.md)报告有流量的样本，以服务端收到的 UTC 小时归档。Node 每次最多发送 512 行，只在内存中保存，按会话和一次性票据校验。控制器最多保留 32,768 个小时、来源、主机、线路和账户的组合。过期整点清理，缩短期限立即生效。无活动、旧版节点、内核缺少计数、重连和限量丢弃都可能留下采样空白。过期或跨版本的票据会被丢弃并标记缺口。来源统计用于诊断，不参与账单、配额或入站放行。
- 选择起止 UTC 日期、入口节点、账户 ID、线路、国家、省份及自定义标签可查看区间内的地址数、共享地址数、覆盖率和收发量。用户筛选按采集当时的订阅、按量订单或自助授权归属记录，不给随后采用相同线路 ID 的账户追加旧数据。未经核验的归属不进入该账户筛选。共用 NAT 的不同客户端可能记为同一地址，汇总中的 IP 数不能用来推断实际人数。
- 仅主管理员登录会话可使用。普通客户、其他账户、受限员工和 API 密钥不能调用。默认界面只读取按 IPv4 /24 或 IPv6 /48 分组的前 200 项，每个地域分别统计。查看完整来源须额外确认，会记录审计，弹窗切至后台或 60 秒后关闭。原有管理员 `GET /api/v2/sources` 保留兼容的完整排行，调用者应按照敏感明细规范处理。
- 本机自定义 CIDR 按最长前缀优先，包括明确配置的私网。其余地址先标识私网、环回及保留地址，再按离线库匹配。省级标签在地图和列表中展示，其他国家或地区另行汇总。地图各分区可用鼠标、触摸或键盘选择。「本地查找地址」按同一优先级校验单个地址，不计入采样。默认聚合保留国家或地区、省级标签。实际位置、隧道和动态路由可能导致误差。覆盖率分子为命中自定义网段或内置地区的不同 IP，分母是筛选后所有不同 IP。未识别和缺少库会独立标注。

## 单地址补充信息

本地查询和经确认的完整来源明细可显示城市、ASN、AS 名称和已知运营商。内置展示索引在中国大陆、香港、澳门和台湾地区保留城市字段，自治系统名称按全球路由表补充。名称保留来源拼写。主机清单自动识别的国家或地区附带城市信息，在修正标记弹窗可查看网络名称。访问规则的单个 IP 匹配预览也会显示相关提示。

- 自定义网段标签优先，脱敏排行不展开城市和 AS。切换观测库后，主库摘要不匹配时仅采用该库自身的区域和 ASN 信息，以及已知运营商映射。自动结果不修改手工标记、转发目标、入站判定或计费。
- 例如本次内置快照中 `223.5.5.5` 和 `2400:3200::1` 均匹配 Hangzhou、AS45102 和 ALIBABA-CN-NET。结果是网络归属提示，不能由此推断设备的实时位置。运营商可能跨省，Anycast、漫游和共享出口也会造成偏差。
- 对自有网段可使用本地 CIDR 标签校正。若要评估其他数据库，请用具备已知归属的样本分别核对城市命中、误判和无结果比例。不要把完整客户来源发给外部查询接口。

## 数据许可、验证、更新与回退

[IP Geolocation by DB-IP](https://db-ip.com) · [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)。地域主索引保留区间、国家或地区、省级标签。展示索引保留部分城市名称和 [IPtoASN](https://iptoasn.com/) 网络标记。详见[数据来源及重建](../internal/geodata/README.md)。[Natural Earth 5.1.2](https://www.naturalearthdata.com/about/terms-of-use/) 地图仅作统计示意。完整表、原始来源许可和校验值见[地址库与地图来源](../internal/geodata/README.md)。查询和绘制均在本地完成，不请求在线地图或向供应方发送客户地址。

1. 按来源文档离线生成相同结构的新版压缩库。核对数据来源、发布日期、许可及可靠渠道提供的独立 SHA-256。
2. 在来源分析页选择「导入离线库」，提供文件和摘要，确认许可。文件上限 5.75 MiB，解压上限 32 MiB。浏览器先比对摘要，控制器再次校验摘要、版本、头部、区间排序、区域代码和容量。仅允许日期更新的版本。完整校验和持久化均成功后再切换。自定义 CIDR 不变，保留样本会按当前库重新归类。
3. 「回退地址库」恢复上一版本。「恢复内置库」切回随二进制提供的版本。库缺失或损坏时，保留自定义 CIDR、地址类别和明确故障提示，禁止无声回退到不同数据。入站插件拥有独立授权和服务端摘要，不受观测库切换影响。

控制器利用现有 KV 的 `sources/geo-v1` 索引和两个分块槽。每块至多 256 KiB 原始压缩字节，连同版本记录进入控制器备份。历史地址明细保持在内存，未写入地址库或备份。旧程序忽略附加观测键。回退前先停止采集，再处理其他升级检查事项。

## 管理接口

沿用同源主管理员会话和 `/api/v2` 前缀。敏感筛选不放进 URL。变更采用 JSON POST。

| 路径 | 用途 |
| --- | --- |
| GET /sources?summary=1 | 读取开关、保留时间、自定义 CIDR 和限量标记，省略完整地址 |
| POST /sources | 沿用 `action=enable/configure/stop`，启用需明确 `confirm:true`，可设置 `hours`、`days`、`duration_hours`、`kernel` 及 `regions` |
| POST /sources/geography | 空对象查询全部授权区间。可带 `from`、`until`、`owner`、`service`、`node`、`country`、`province`、`custom` 或 `lookup`。日期为 YYYY-MM-DD，含首尾，默认小时记录最多跨八个 UTC 日期。`history:true` 查询已授权的日历史，最长 90 天，`daily` 返回每日去重数和双向字节。完整地址另需 `exact:true,confirm:true` |
| POST /sources/geography/index | 提交上一步 `manifest.revision` 对应的 `revision`、`action` 和 `confirm:true`。上传用 `upload`，另带 `licensed:true`、`sha256`、Base64 的 `body`。回退用 `rollback`，切回随附库用 `builtin` |

## 隔离验证

```sh
GOMAXPROCS=2 go test -p 2 ./internal/control ./internal/geodata -run '^Test(SourceStats|SourceGeo|OfflineIndex|OfflineTamper|OfflineSelection)'
python3 -B scripts/bench_management/build.py --out bin/next-release/traffic/geo next agent
python3 -B scripts/bench_management/geography.py --out bin/next-release/traffic/geo/recheck
```

2026-12-30 在本地隔离 Docker 内网、实际 Linux ARM64 Controller 和 Node、Chromium 管理端执行。两名测试用户使用不同线路，实验室回显流量共用同一入口来源 IP。各方向分别为 3,584 B 和 1,536 B，合计各 5,120 B。账户与对方线路交叉筛选结果为空，同一 IP 计一次。「完整来源」复核后可见，撤销采集后无残留。已知 IPv4 和 IPv6 在本地按固定版本查询，不连接对应网络。覆盖 UTC 日期、历史清理、缺少索引、未知、私网、CIDR 覆盖、采样缺失、多账户和复用线路。测试还包括真实上传相同数据、改为次日日期的专用合成升级夹具，错误摘要保持原版本，校验后升级并回退，不把该夹具当作供应方新版。

首轮实测发现服务内部归属键含业务类型前缀，直接按账户编号筛选时无结果。改为核对业务授权后记录当时账户 ID。复测见本机 `bin/next-release/traffic/geo/core1.log`、`browser3.log`、`browser3/result.json` 及中文桌面、手机和英文深色截图。跨分区精度仅按本版测试样本核对，没有验证所有网络位置或真实公网客户。

[只读管理示例](../sdk/examples/administrative_observations.py)可用经过 TLS 和登录校验的主管理员连接调用 `Observations(connection, session_cookie).geography(account=account_id)`，仅读取脱敏聚合。服务器端保管当前会话，不把 Cookie 写入脚本、URL、环境日志或浏览器跨站请求。

另用十条固定的内存诊断样本测试真实 Chromium 省级着色、键盘选择、境外国家或地区、私网、保留地址和移动版。七个 IPv4、三个 IPv6 样本中八个按区域或自定义网段匹配。没有向样本 IP 或第三方地图站点发请求。此测试验证展示和筛选，不代表真实公网数据或总体地址库覆盖率。结果为 `verified/geo-samples/{sample-map,sample-mobile}.png` 及 `verified/geo-samples.log`。测试控制器日志记录了浏览器关闭预建回环 TLS 连接时的 EOF，页面请求及离线断言通过。

```sh
HOPAXIS_TEST_GEO_UI=chromium HOPAXIS_GEO_SCREENSHOTS="$PWD/bin/next-release/traffic/verified/geo-samples" \
  GOMAXPROCS=2 go test -count=1 -p 2 -v ./internal/control -run '^TestSourceGeoOfflineBrowser$'
```

## 授权到期、恢复与通信开销

来源采集仅在已确认授权、具备受支持入口的节点生效。授权由有效控制器回复续期，单次 15 秒。节点活动时通常最多 5 秒核对，连续空闲后最多 8 秒，实时订阅时通常不超过 3 秒，更紧的安全或管理员策略优先。授权失效会清除节点内存，不能因新的业务流量自行重新授权。停用采集时，已建立的业务仍可继续转发。诊断来源可能因连接中断、超出容量或缺少确认而缺失，绝不写入计量重传队列。

2026-12-30 在受限 Linux 网络以真实节点验证。首次从空闲唤醒并观察到 512 B 双向回显。撤权后继续转发，再次启动采集只见之后的 1,024 B。随后控制器停止 16.519 秒，停机期间每个方向仍成功回显 3,072 B。重启默认没有恢复采集，普通回显未生成来源。再次明确授权后每向只见新产生的 512 B，额外观察 6 秒未出现断线旧记录。整个过程每向 7,168 B 都进入正常计量。先前重启复测发现延迟到来的驱动状态摘要引用了过期清单，第一次来源样本随快照重置被丢弃。修复后两轮均通过，详情见[管理通信验证](next-traffic.md)。

```sh
S=bin/next-release/traffic/geo/restart
python3 -B scripts/bench_management/build.py --out "$S/bin" next agent
python3 -B scripts/bench_management/source_lease.py --bin "$S/bin" --out "$S/observed.json"
HOPAXIS_TEST_SOURCE_DEADLINE=1 GOMAXPROCS=2 go test -p 2 -race -count=1 -v ./internal/driver -run '^TestSourceStats'
```
