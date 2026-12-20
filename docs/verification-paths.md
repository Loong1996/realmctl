# 多跳线路与第三方接入验证记录

2026-12-20 对 v0.4.0 的多跳线路与集成功能进行发布前验证，升级基线为 v0.3.0（`acebda3`）。范围为 realmctl、嵌入式管理界面、Open API v1 修订 1.2.0 和三个服务端 SDK。仅使用临时数据、虚构账号、回环服务、Docker 内部网络和一次性虚拟机。未连接生产服务器，未运行 Xboard 插件。

- [功能清单、隔离试装、升级与回退](releases/v0.4.0-upgrade.md)
- [管理员操作和容量边界](paths.md)
- [NodeInject 4.0 接入步骤与请求样例](xboard-integration.md)
- [接口契约](../internal/web/openapi.yaml) · [SDK](../sdk/README.md)

## 实际网络与管理场景

| 验证环境 | 结果 |
|---|---|
| 六个隔离 Linux 节点，实际 Realm 2.9.6 转发 | A 管理，B、C 均监听 20001，共用 D 的 30001，F 做 TCP 和 UDP 回显。混合授权在独立审批前没有写入。A 停机后两个入口继续回显，重启后原回执可查。删除一个入口后另一条仍通 |
| 从两跳迁移到三跳 | 为剩余线路增加中转 E，保留线路 ID。新下游先写入，实际 TCP 和 UDP 均通过。停止 F 后连续 3 次失败定位到第 3 跳，恢复后连续 2 次成功。最后解除业务时只清理无引用的托管规则 |
| 三节点多对多管理 | 直连 mTLS、SSH 自定义 2222 端口、被控端反向连接分别通过 15、16、15 组检查。覆盖互管、多控制端、禁止传递授权、降权与撤销、SSE 断开、过期版本、未同步和回执查询 |
| 前置 SSH 跳板，Debian 12 ARM64、systemd、QEMU | 管理端无法直达 IX。通过前置 2222 和内侧 2223，使用不同账号和密钥完成离线安装、配对、检查、启停、升级和手动回滚。两段任一主机身份缺失均会被阻止。撤销前置授权后不会自动直连 |
| v0.3.0 升级 | 使用原版管理端和目标机建立配对、只读应用、规则及配额。升级管理端和 IX 后，配对、旧应用权限、规则及配额保持，实际 TCP 回显通过。旧版生成的流量主文件与近期增量另做重复读写测试，核对累计值及计量周期 |

多跳实验的 TCP 与 UDP 由独立回显程序验证。日常自动健康检测通过已登记的 TCP 目标或可选的 HTTPS HEAD 获取证据，缺少 UDP 业务回包时仍返回 `unverified`。只失去管理连接时返回 `unknown`，不据此指示接入方切换。

## 权限、故障和恢复

以下为自动化测试的主要入口，命令可在源码目录按测试名使用 `go test -run` 复现。

| 场景 | 验证内容与入口 |
|---|---|
| 只读、申请、直接、混合 | `TestRulePolicyIsSharedAcrossWriteForms`、`TestEffectiveActionDiscovery`、`TestSharedRelayLifecycleAndMixedApproval` 覆盖资源范围、禁止优先、不同端口使用不同模式、整条线路审批、共享清理 |
| 授权缩小与身份隔离 | `TestReviewerScopeAndRevocationBeforeExecution`、`TestDelegatedAppCannotSelfReviewOrOutliveAuthorization`、`TestReadOnlyPathEventsRequireEveryHopAndTenant` 验证审批范围、禁止本人审批 OAuth 委托、会话失效、只读跨应用授权和跨租户隔离 |
| 防止其他入口超权 | `TestUpdateRequiresToggleForStateChange`、`TestRestrictedGrantAfterOwningRules`、`TestConnectorSubmissionCannotApprove`、`TestQueuedProbesReauthorizeAndTestPointsStayPublic` 覆盖更换目标、启停、已拥有规则、签名连接器、撤权后排队探测和测速点地址保护 |
| 端口、复用与回环 | `TestAutoAllocateBatchAndProtectManualRule` 建立 50 条线路，其中复用一条手工规则。`TestRejectLoopBetweenRegisteredPaths`、`TestConcurrentRoutesCannotCloseCycleOrClaimSameID` 核对跨线路 NAT 回环、不同协议及并发 ID 冲突 |
| 迁移、漂移、失联 | `TestSwitchBeforeRemovingOriginalRelayPort`、`TestMidflightDisconnectAndConditionalRollback` 验证新建下游、切换、退役顺序，断线后继续，已被人工修改的结果拒绝补偿 |
| 异常退出与幂等 | `TestReceiptRecoveryAfterLostReply`、`TestWorkerRestartAndStop`、`TestUnknownKeyOutlivesReplayWindow`、`TestDirectReceiptReviewPreservesEvidenceAfterRevocation` 验证丢失应答后查原回执，未核实的结果跨重启并超过普通保护期仍保留 |
| 并发、磁盘和清理 | `TestWorkerContinuesOnIndependentServer`、`TestActiveStorageLimitsAndProtectedHistory`、`TestCatalogRejectsSilentCorruption`、`TestReclaimLeavesIndexedSnapshotsAndUnrelatedBackups` 覆盖独立设备并行、注入 2 MiB 剩余空间拒写、文件损坏和清理边界 |
| 监测与登录 | `TestFreshEvidenceForRepeatedChecks`、`TestHealthSignalsAndStaleSamples`、`TestIdleHealthCheckpointsAndCorruption` 验证同一跳共享探测、同一路径不能重复累计缓存结果、过期和漂移、停止检测后清理。`TestTOTPAndPersistentSingleUse` 核对一次性验证码及跨重启防重放 |

## 容量和长期运行

- 默认配置实填 256 份待审申请。第 33 份单应用、第 129 份单租户和第 257 份全局申请按各自边界拒绝。满载时手动清理保留待审任务，拒绝一单后其他应用能使用释放的名额。另测 128 个动作执行成功，129 个动作、51 条线路、13 台设备及超长请求体拒绝。并发、加权限流、端口预留、密钥轮换及重复申请合并有独立测试。
- `TestHundredDaysBounded` 用模拟时间在真实临时目录写入 6,000 份意图、重复查单 18,000 次、重开存储 100 次。为频繁触发轮转，历史限制缩为每应用 24、全局 90、12 天、64 KiB，待审期 300 秒、预留 60 秒。每日采样最多 61 个文件，任务与精简回执合计峰值 71,427 字节。第 11 和第 100 天垃圾回收后测试进程活跃堆分别为 699,040 和 703,120 字节。推进到第 140 天后账本为空。此项是加速测试，未实际运行 100 天。
- 1,000 条线路各生成 24 个检测样本。普通数据保留 16,000 个，约 6.02 MiB。增大每个样本后容量先到上限，保留 8,856 个、16,774,841 字节。两次都保留每条线路最近一次结果。
- 8 个并发写入方累计产生 96 MiB 转发日志，最终保留 64 MiB。1,000 条规则、1,000 个独立目标、93 个记录日、24 个记录月及最新增量约 37.22 MiB。构造 158,472,093 字节以上的计量数据时，裁剪后保留 63 天和 24,000 个累计项，主文件 109,057,092 字节。实际限制和旧文件处理见[长期运行说明](operations.md)。
- Linux 上分别验证 nftables 和传统 iptables 的 IPv4 与 IPv6，共 4 组。边改规则边发包，每组发送 4,096 个、收到 4,096 个。IPv4 此阶段收发各 4,308,992 字节，IPv6 各 4,390,912 字节。还验证持续 TCP、进程重启、后端切换与配额触发。不同接口、封装或计费口径需另行对账。

## 工具与复测

macOS ARM64 使用 Go 1.26.12 运行 `go vet`、Staticcheck（业务源码）和竞态测试。Go 1.22.1 交叉构建 Linux amd64、arm64、armv7 静态程序，三个架构都在 Linux 容器内启动程序并通过全部 24 个包含测试的包。宿主为 ARM64，amd64、armv7 通过 Docker 跨架构兼容层运行，此次没有在这两类实体主机上做网络性能测试。

```sh
go vet ./...
go test -count=1 -race -timeout=320s ./...
REALMCTL_TEST_SIZES=1 go test -count=1 -v -timeout=700s \
  -run 'Test(HundredDaysBounded|DefaultQueueBoundariesAndDrain|SharedWorkerLogBudget|FullRetentionSizes|TrafficPhysicalLimit|CombinedHealthHistoryBounds)' \
  ./internal/workflow ./internal/supervise ./internal/meter
go test -count=1 -run '^TestHandoffExample$' ./internal/api
```

- Chrome、WebKit、Firefox 各运行面板、设备、第三方应用、流量、更新和线路审批 6 组场景。包含窄屏、深浅模式、表单与确认、真实本地 HTTPS 接口和 axe-core 检查。浏览器模拟不能覆盖全部实体手机或辅助设备。
- 包含 Python、TypeScript、PHP 8.2，加载 Illuminate 12 的 container、config、support 验证 Laravel 服务绑定。另运行 v0.3.0 原始 Python、TypeScript 客户端。OpenAPI 校验覆盖全部 38 个业务操作、52 类操作与响应状态组合及 6 个 SSE 快照。一次完整校验记录 389 份 HTTP 响应，多次运行的数量会因轮询次数变化。`TestHandoffExample` 直接提取交接文档中的 JSON，替换为本次设备 ID 后执行两条双跳线路。
- 分项复现见[客户端、契约、浏览器及多机](../internal/api/testdata/integrations/README.md)、[Linux 流量](../internal/meter/testdata/README.md)、[离线跳板](../internal/sshlink/testdata/jump/README.md)。这些实验需要相应工具及可信程序，生产环境不要直接运行测试脚本。

## 上线前需要保留的边界

1. 一个服务器的同一端口号仍只对应一条规则。同端口可用于不同机器。多台管理端之间没有共享的线路归属数据库，同一业务端口应明确由哪个控制端编排。
2. 每条线路最多 8 个转发设备，图形化 SSH 关系支持一层跳板。系统无法根据已登记资料推断全部外部 NAT、代理和 DNS 别名。管理员应维护准确的地址和下游白名单。
3. 跨机写入没有全局原子提交。若存在结果未知、已删除规则或后续人工修改，需要按回执人工核对。事件可能合并、丢失或乱序，必须定期全量同步。
4. 转发日志、流量、健康样本、回执、快照分别计量。系统日志、自定义输出、旧备份和原子替换临时空间另计。低空间测试使用可用空间注入，没有填满宿主磁盘。
5. 验证范围包括权限、认证、撤销、凭据隔离、损坏恢复和限流。生产主机权限、真实第三方部署、DNS、证书、外部审计与浏览器测试站点仍取决于实际部署。测试未涉及生产部署或独立第三方安全审计。
