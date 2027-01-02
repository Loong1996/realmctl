# 控制器运行主库与加密快照

默认配置将控制器状态保存在本机 SQLite。也可在「系统运维 → 数据库与备份」检查、复制并切换主库。新部署可显式选择 MySQL 8.4 或 PostgreSQL 17 作为**运行主库**，直接读写原生业务表。使用 SQLite 的控制器还可以将[加密快照](#sqlite-控制器的加密快照)保存到独立的 MySQL 或 PostgreSQL 库。两种用法使用不同的表和恢复流程。Node 始终使用本机 SQLite。

如需在面板故障时自动接管，请参阅[管理面板主备](ha.md)。主备模式共用一个已初始化的外部主库，独立数据目录，严禁多个可写主库。

## 在安装引导中选数据库

新面板先在本机生成初始身份。主管理员登录后选择「全新安装」，可直接使用默认 SQLite，或在继续设置前把初始身份迁至所选空库。首次复制切库成功后，只有发起操作的登录会话可以在同一进程内继续。升级已完成设置的面板不会重新进入向导。

| 选择 | 存储位置 | 连接方式 |
| --- | --- | --- |
| SQLite | `hopaxis-panel-data` 中的 `/data/controller.db` | 面板进程直接读写 |
| 托管 MySQL 8.4 | `hopaxis-panel-mysql` → `/var/lib/mysql` | 独立容器，本地套接字 |
| 托管 PostgreSQL 17 | `hopaxis-panel-postgres` → `/var/lib/postgresql/data` | 独立容器，本地套接字 |
| 自备 MySQL 或 PostgreSQL | 自备服务器上的专用空库 | 远程连接校验证书与主机名 |

自动部署只在新版一键 Docker 面板和配套宿主监管服务都就绪时出现。请准备支持 [volume-subpath](https://docs.docker.com/engine/storage/volumes/#mount-a-volume-subdirectory) 的 Docker Engine 和客户端，以及可用的官方数据库镜像。镜像分别是 `mysql:8.4` 和 `postgres:17-alpine`。建议准备至少 2 GB 内存，另留足快照、旧库和目标库所需空间。两个托管容器均关闭网络，只挂载各自数据库卷和 `/data/managed` 下各自的套接字与初始化凭据目录。MySQL 是单机配置，关闭二进制日志。需要自管复制或按时间点恢复时请选择外部数据库。

面板卷还保存运行绑定、加密密钥、证书与本机设置。即使换成托管数据库，也要保留面板卷。`hopaxis-panel-packages` 是可选安装包缓存。切换主库不会清空上一库，已用过的库不能直接当作空库再覆盖。数据库页显示的外部容量来自数据库自身统计，MySQL 表和索引大小为估算值。

![一键安装时选择自动部署 MySQL](images/setup-database-zh-CN.png)

## 查看本机数据

主管理员打开「系统运维 → 数据库与备份 → 当前数据库」。先看**运行主库**，再按下面的方法核对。若之前切过库或保留数据重装，旧文件可能仍在磁盘上。以当前主库和页面所示路径为准。

- **SQLite** 显示面板进程实际使用的 `controller.db` 路径。保留数据后另建的面板可能在 `/data/installations/<编号>/controller.db`。原生 systemd 部署通常在 `/var/lib/hopaxis/controller/controller.db`，直接运行程序时默认在工作目录的 `data/controller/controller.db`，可通过 `--data` 或 `HOPAXIS_DATA` 覆盖。Node 有独立的 `node.db`，原生服务默认在 `/var/lib/hopaxis/node/`。
- **托管 MySQL 或 PostgreSQL** 分别显示主库数据卷、数据库容器目录和面板目录。数据库名为 `hopaxis`。查看卷能确认文件放在哪里，查业务表请使用数据库客户端。保留含密钥和证书的面板卷。
- **自备数据库** 的表由所连接的服务器保存。可在「管理备用连接」核对网页登记的库名，部署时指定的连接请问维护该库的管理员。面板本地目录保留绑定、密钥等文件。向他人提供支持信息时请使用页面的脱敏复制功能。

### 查 Docker 卷和挂载点

[Docker Desktop 的 Volumes 视图](https://docs.docker.com/desktop/use-desktop/volumes/)可按名称搜索卷，点击卷名，在 **Stored data** 中查看文件和大小。在 [macOS](https://docs.docker.com/desktop/troubleshoot-and-support/faqs/macfaqs/) 上，Docker 引擎返回的 Linux 挂载点位于虚拟机内，Finder 无法用该路径直接打开。

使用一键 Docker 面板时，可展开「如何查看数据位置」复制当前卷的只读查询命令。对于源码 Compose、多套测试环境或自定义项目，先按端口确认具体容器，依次执行以下命令。将两处示例名称改成前一步输出的实际值。

```sh
docker container ls -a --format '{{.Names}}  {{.Ports}}'
docker container inspect --format '{{range .Mounts}}{{println .Type .Name .Source "->" .Destination}}{{end}}' 面板容器名
docker volume inspect --format '{{.Name}} {{.Mountpoint}}' 卷名
```

在第二条输出中找到指向 `/data` 的挂载。类型为 `volume` 时用第三条查[卷挂载点](https://docs.docker.com/reference/cli/docker/volume/inspect/)。类型为 `bind` 时来源列已经是宿主机路径。托管数据库可用同样的方法核对相应数据库容器。不要直接改写或复制[运行中的卷文件](https://docs.docker.com/engine/storage/)。

### 只读查看表结构

日常查客户、线路和订单优先用面板。排查 SQLite 表结构，可在「系统设置 → 备份与恢复」生成一致的 SQLite 副本，在受信任的本机对副本运行 [SQLite 命令行](https://sqlite.org/cli.html)。明文副本包含密钥，请妥善保管，用完后安全清理。下例只列出表名。

```sh
sqlite3 -readonly /secure/controller-copy.db '.tables'
```

自备数据库可在现有的只读连接中查询。MySQL 执行 `SELECT DATABASE(), @@datadir;` 和 `SHOW TABLES;`。PostgreSQL 在 psql 中执行 `SELECT current_database();` 和 `\dt public.*`。有权限时还能用 `SHOW data_directory;` 查看数据库服务器上的目录。具体含义见 [MySQL 数据目录](https://dev.mysql.com/doc/refman/8.4/en/server-system-variables.html#sysvar_datadir) 和 [PostgreSQL 文件位置](https://www.postgresql.org/docs/17/runtime-config-file-locations.html)。托管库可通过本地套接字使用已授权的数据库客户端。不要为查看数据在公网开放数据库端口，也不要复制连接密码到工单。

## 整站迁移到新主机

1. 停止新增业务写入，核实源端没有未完成的下发或维护任务。进入「数据库与备份 → 导出整站迁移包」。使用 16 至 1024 字节的独立口令。需要迁移默认目录中的本地审计库时勾选归档。下载后分别保存文件、密文 SHA-256、控制器公钥指纹和口令。
2. 在新主机部署同版本面板，以新机初始凭据登录，选「导入完整备份」。选择目标空库，上传迁移包，填写原指纹、摘要和口令。预览核对版本、节点数、监听地址和要发布的端口。保留原控制器的可达管理地址，按需要准备 DNS、代理、防火墙和管理中继。
3. 停止原控制器及备用写入端，确认已经隔离，再批准导入。新面板先备份初始库，逐表回读后切换。重开后使用**原管理员密码和原两步验证**登录。控制器恢复原身份，浏览器可能要求重新核对原 CA。宿主机命令保存的初始信任文件不会自动替换。用原指纹核验新端，必要时给 `hopaxis update` 传入 `--fingerprint`。
4. 对照切换回执、端口发布结果、节点上报、转发、订阅、订单、余额和用量。确认成功前保留原机备份。若需退回，先隔离新面板，核对切换后的新增写入，再启动原机。

包内含控制器 CA、令牌与密钥、主库业务表、套餐订单和用量、站点主题、插件设置、面板上传的证书和看板素材、面板配置的节点监听与受管端口。主机上的外置证书私钥、外部审计服务、节点本地记录、可执行程序、安装包缓存和普通运行日志应按各自方式管理。使用启动参数指定证书时，请按下方离线流程处理。

网页上限 2 GiB。首次导入也支持内置证书的旧加密主库快照，缺少的本机附件与端口要重新设置。原始 SQLite 文件、节点认领灾备包与整站迁移包用途不同。原始库请参考[离线恢复](operations.md#备份与恢复)，只剩节点时请参考[旧节点认领](node-recovery.md)。整站包只通过新面板引导恢复，下面的 `restore --primary` 接受加密主库快照。


## 网页迁移与统一加密备份

首次启动后，由主管理员登录「系统运维 → 数据库与备份」。如已有合适的主库，确认当前引擎、目录版本与连接状态即可继续配置。新安装可先在本机 SQLite 建立管理员，再连同身份、应用选择、节点、账户、订单和历史一起迁到专用空库。员工、API 密钥和匿名请求没有切换、导出或读取任务进度的权限。

### 准备与测试目标

- SQLite 使用控制器数据目录下自动创建的新文件。无需指定路径，系统不会向已有数据库合并数据。
- 网页登记外库时，在向导的「备用连接」或「数据库与备份 → 管理备用连接」中添加目标。可保存最多 16 项。填写别名、引擎、主机、端口、数据库名和专用账号。主机只填域名或 IP。端口留空时，MySQL 使用 3306，PostgreSQL 使用 5432。远端强制校验证书和主机名。只有明确选中本机明文选项并填写数字回环 IP 才允许明文。
- 主管理员复核后，数据库密码加密保存，重新编辑时留空保留原值。更换主机、端口、别名、账号或其他连接字段后须重新输入密码。保存操作不连接外部数据库。回到向导选择形如 `web:east.mysql` 的目标，明确测试并另行批准迁移。已测试目标如有变动，请重新测试。正在运行的连接不能直接改写或删除。
- 也可继续使用由运维人员预先批准的本机连接文件。将连接文件放在数据目录下的 `database-targets/`，目录由服务账号管理，权限设为 `0700`。文件是私有普通文件，权限设为 `0600`，禁止符号链接。文件名前缀限 1 至 48 位英文字母、数字、下划线和短横线，后接 `.mysql.dsn` 或 `.postgres.dsn`。网页只显示这些文件的名称，不接受自定义连接串、套接字或文件路径。
- 示例为 `east.mysql.dsn`、`west.postgres.dsn`，按下文[连接示例](#准备连接)填写独立的运行库名和账号。MySQL 使用 TCP、`tls=true` 和受信证书，PostgreSQL 使用 URL 和 `sslmode=verify-full`。只有数字回环地址允许明文 TCP 连接。连接代理、自动切主和读写分离不适用。
- 点击「测试与切换」选择目标。外库测试核对版本、可写状态、会话写锁以及 MySQL 当前库或 PostgreSQL public 模式是否为空，不在外库建表。SQLite 测试使用临时空目录建表并检查完整性。为迁移保留源库、密文、目标库和事务日志空间。测试通过不代表账号已有全部建表权限，尤其要确认 MySQL 触发器、ALTER 和 PostgreSQL 函数权限。

### 批准与切换

1. 先导出一份加密备份。暂停外部写入，确认付款和撤权状态，等待线路作业、安装、维护及版本更新结束。节点按已应用配置继续工作。
2. 核对源指纹、目录版本和目标连接文件名。目标测试票据有效期为 5 分钟。主管理员登录或再次验证后，同一浏览器会话 10 分钟内免重复验证。**勾选批准并提交**后才会开始操作。换会话、换目标、修改连接文件或目录版本变化均需重测。
3. 控制器暂停请求和后台写入，自动加密备份并回读。系统重新验证空目标，在写锁保护下建表，按内置结构复制数据。逐表核对行数、SHA-256、身份和目录版本，保留当前行号和作业编号上界。SQLite 无独立生成器的隐式行号沿用 SQLite 规则，已删除的末尾行号可能被重新分配。
4. 全部通过后，控制器持久化切换记录，停用旧库并在原地址重开服务。重新登录，核对「任务与回执」、节点执行版本、余额、用量、订单和撤销状态。启动配置、自有 TLS 文件与节点本地数据由运维人员另行备份。

网页切换完成后使用 `controller.db.primary` 记录目标和安装标识，外库还需 `controller.db.external`。文件连接须保留选定的私有连接文件。网页登记的外库使用 `controller.db.primary` 内的加密连接和独立的 `database-private/active.key` 解锁冷启动。请将该密钥按 0600 权限单独安全备份，不要公开、手工改写或清理。切换尚未结束时还须保留 `controller.db.switch`。保留原启动环境或移除旧的两个数据库变量，改成其他值会拒绝启动。连接文件可在停服后轮换凭据，仍须指向同一安装标识。不要删除目录绑定、复制运行中的数据文件或用旧版控制器打开切换中的目录。

### 导出与恢复

- 「导出加密备份」暂停写入，使用独立的 16 至 1024 字节口令生成 age 快照并回读。快照包含管理私钥与业务凭据。完成后立即在原会话下载，另行保管完整密文 SHA-256、口令和控制器公钥指纹。下载仅限当前导出任务，开始后一小时内有效。请在启动下一项任务前保存。
- 「恢复备份」只接受当前身份和相同证书配置的主库快照，最大 2 GiB。选择空目标、上传密文并核对可信摘要，输入原备份口令并核对影响后批准。网页同站恢复保留当前主管理员密码、两步验证状态、已消耗的恢复码和当前 API 密钥清单。备份后撤销的 API 密钥不会重新生效。网页恢复和整站导入后客户必须重新登录，正常在线换库不影响客户会话。整站导入和离线恢复无法取得原站最新的密钥清单，请先隔离恢复环境，开放访问前复查并重新撤销必要的旧密钥。业务数据回到备份时点。请隔离潜在过期授权，重新核实付款、令牌、撤权及已下发任务。原「系统设置」下的 SQLite 文件备份请继续使用 [原恢复命令](operations.md#备份与恢复)。
- 切换前自动快照在 `database-history/<任务编号>/source.age`，解密使用数据目录下的私有 `update-backup.key`。主动导出使用用户输入的独立口令。目录中可能保留已停用的原 SQLite 文件 `old.db`、中断的暂存文件和校验回执，请按含私钥的数据保护整个目录，确认恢复能力后按保留策略离线清理。不要把密钥和密文放在一起异地保存。

原面板不可用或备份大于网页上传限制时，在**已经隔离所有原写入端和副本**后，使用同版本程序将任一引擎的可信加密主库快照离线恢复到新 SQLite 空目录。替换示例路径和单独保管的摘要及指纹。原面板使用自有 TLS 时，另加 `--tls-cert` 和 `--tls-key` 提供匹配的证书和私钥。

```sh
unset HOPAXIS_DB_DRIVER HOPAXIS_DB_DSN_FILE
hopaxis restore --primary --source-isolated \
  --from /secure/controller.age --data /var/lib/hopaxis/recovered \
  --sha256 "$BACKUP_SHA256" --fingerprint "$CONTROLLER_PIN" \
  --passphrase-file /secure/passphrase
```

该命令不会启动服务。核对快照时的管理员凭据、两步验证和旧账户授权，保留原 TLS 与监听配置，确认唯一写入端后再启动。需要外库时，可从恢复后的隔离面板重新测试并迁移。不同控制器的接管和已有数据合并分别使用[交接](handoff.md)与[增量合并](next-merge.md)。

### 故障与中断恢复

主管理员可在页面刷新状态，或使用当前浏览器会话访问 `GET /api/v2/database/health`。切换期间用 `GET /api/v2/database/job` 查看内存进度。无会话只可使用原有 `/healthz` 检查服务可用性。使用「复制脱敏支持信息」提取故障类别、时间、引擎、版本和进度，切勿外发连接串、口令、原始备份或私钥。

| 状态 | 处理 |
| --- | --- |
| `profile`、`access` | 检查文件权限、TLS、库名、账号、读写与建表权限。 |
| `capacity`、`timeout` | 检查磁盘空间、连接数、长事务及负载。 |
| `connection`、`writer` | 核实直连地址和唯一写入端。已失去会话时先隔离原进程、核对最后事务，再重启。 |
| `schema`、`nonempty`、`integrity` | 核对版本、目标空库、摘要、触发器、列类型及指纹。失败时外库可能已经部分建表，请重新准备专用空库。 |
| `switch` 或重开中断 | 保留整个数据目录和原连接文件。核实源端已隔离后重启同版控制器，让程序在目录锁下重放切换记录。 |

写入切换记录之前的错误会恢复原写入端。记录已持久化时，重新启动将核对 `controller.db.switch` 和旧外库退役状态。旧外库尚未退役就回到源库，已退役则只续接已验证的目标。记录损坏、凭据缺失、目标不符或状态不明时停止启动，禁止盲目回切。确实无法恢复时，按上文离线灾备流程处理。

## 选择运行主库

| 模式 | 启用条件 | 备份与恢复 |
| --- | --- | --- |
| 本机 SQLite | 不设置下列两个环境变量 | 管理面板、`hopaxis admin`、`hopaxis restore` 或加密快照命令 |
| MySQL 8.4 | `HOPAXIS_DB_DRIVER=mysql` 和 `HOPAXIS_DB_DSN_FILE` | MySQL 原生工具，保留 InnoDB 表、约束、触发器和自增状态 |
| PostgreSQL 17 及以上 | `HOPAXIS_DB_DRIVER=postgres` 和 `HOPAXIS_DB_DSN_FILE` | PostgreSQL 原生工具，保留 public 模式、序列、函数与触发器 |

请先创建专用空库和专用账号，允许初始化表、约束、索引、触发器和 PostgreSQL 函数，允许后续读写。请使用直连、可写、持久的单一主实例，并启用 TLS 验证。数据库保存控制器的管理 CA 私钥、凭证、配置和账单，应限制访问权限并为存储和备份配置加密。下文有 [DSN 文件示例](#准备连接)，运行库请换用独立库名，例如 `hopaxis_runtime`。服务器、文件路径及初始管理员密码需按部署环境设置。

```sh
export HOPAXIS_DB_DRIVER=mysql
export HOPAXIS_DB_DSN_FILE=/secure/mysql-primary.dsn
hopaxis controller --data /var/lib/hopaxis/mysql-controller --password-file /secure/admin
```

PostgreSQL 示例使用独立数据目录和 DSN。

```sh
export HOPAXIS_DB_DRIVER=postgres
export HOPAXIS_DB_DSN_FILE=/secure/pg-primary.dsn
hopaxis controller --data /var/lib/hopaxis/pg-controller --password-file /secure/admin
```

确保服务重启时仍提供同一组变量、同一个数据目录和对应 DSN。只配置一个变量、驱动不支持、主库不可用或目录中已有 `controller.db` 时，启动会失败。首次连接会创建原生表，并将数据库中的安装标识绑定到本机 `controller.db.external`。标识不含 DSN。已绑定的目录拒绝切换到其他库、空库或因缺少环境变量而创建 SQLite 库。保留本机目录和自有 TLS 证书。更换机器时须先隔离旧实例，再使用已完整恢复的对应主库及新的专用目录。

外部主库首次初始化请指定 `--password-file` 或 `HOPAXIS_ADMIN_PASSWORD_FILE`。程序不会生成本地 `admin-password`。重置管理员密码前停止控制器，保留相同的两个主库环境变量，在已绑定的原数据目录运行 `hopaxis passwd --data /var/lib/hopaxis/pg-controller < /secure/new-password`。该命令只更新 HopAxis 管理员密码，不修改数据库账号。原控制器仍在运行、绑定文件缺失或主库不匹配时会拒绝操作。

### 单写和兼容性

- 控制器在本地加文件锁，在同一条业务连接上持有 MySQL `GET_LOCK` 或 PostgreSQL 会话级 advisory lock。第二个控制器即使换目录也不能取得同一主库的写锁。连接丢失后不自动重连。检查 `/healthz`、确认旧实例已退出并检查最近一次事务结果后再重启。请勿使用事务池、读写分离代理、多主集群、自动切主或多个活跃控制器。控制器无法识别所有中间代理。数据库锁不能跨两个独立实例隔离写入。
- MySQL 使用 8.4 系列、InnoDB 和 `utf8mb4_0900_bin`，要求正常启用自动提交、外键和唯一检查。请为大目录调高服务端和驱动的单包上限。PostgreSQL 要求 17 或以上、UTF8、可写主库和专用 public 模式。容器已验证 MySQL 8.4、PostgreSQL 17。不要混用快照表、旧 SQLite 导出的 SQL 或其他应用表。MySQL 建表过程中断后若标识缺失，程序拒绝自动续建，请核对原因并重新准备专用空库。
- 业务表、主外键、唯一限制与触发器在两个后端分别定义。行号排序使用显式自增列，PostgreSQL 作业编号使用 `RETURNING revision`。业务值通过参数绑定。启动时检查已知模块结构和登记过的语句，未登记语句或参数数量不符会被拒绝。升级涉及结构变化时请先在隔离副本预演，暂不提供自动跨版本表结构迁移。

### 订单账单索引

首次打开新库、升级旧库或恢复备份后，控制器会尝试为 `commerce_orders` 补建非唯一索引 `commerce_orders_account`。MySQL 和 PostgreSQL 按 `(account,rowid)` 排序。SQLite 的普通索引自带行号，只需索引 `account`，另用部分索引 `commerce_orders_pending_account` 加速翻页时的待处理订单计数。已有同名索引会保留。索引不改变订单、行号、v2.1.0 结构签名或外部归档格式，回滚无需删索引。MySQL 可能自动用新复合索引承担原先单列索引的外键检查。

首次建索引会读取订单表并占用额外磁盘，订单较多时请预留启动时间，避开备份窗口。已有主库的运行账号缺少建索引权限或遇到锁冲突时，控制器会记录告警并继续使用原查询，下次启动再试。MySQL 仅尝试原地在线建索引。MySQL 的元数据锁和 PostgreSQL 的表锁在此次建索引时单次最多等待 1 秒，实际构建时间另计。连接中断、主库身份或结构校验失败仍会阻止启动。

### 外部运行主库的备份

外部主库可使用上文的网页加密主库快照。原 SQLite 文件备份与快照命令只支持本机 SQLite。运维人员也可使用原生一致性备份，例如 MySQL `mysqldump --single-transaction --triggers` 或 PostgreSQL `pg_dump -Fc`。保留整个应用库、安装标识和编号生成器，另行保管启动配置、自有 TLS 凭据与数据目录。备份期间避免 DDL。恢复到独立库时先隔离原控制器，按原厂工具流程完整还原，核对身份指纹、目录版本、作业、节点状态和账户余额后再切换。原生库不执行 SQLite 的 `VACUUM`。跨引擎转换请使用「数据库与备份」。切换环境变量不会迁移历史数据。

## SQLite 控制器的加密快照

以下命令用于 SQLite 控制器。确保执行备份或恢复的进程未设置外部运行主库变量。两种外部快照库都支持列出、核验、跨库复制和恢复快照。MySQL 用 `MEDIUMBLOB`，PostgreSQL 用 `BYTEA` 保存分块密文。备份时可以继续处理业务，恢复时只能写入新目录。两次备份之间的变更不会自动同步。

## 准备连接

1. 在可信数据库服务器上建一个专用空库，例如 `hopaxis_backup`。为每个独立控制器使用独立的库或 PostgreSQL 模式。写入端需要建表、创建外键、查询和插入权限，读端只需查询两张表。首次 `backup` 或复制到目标库时自动建表。只读命令不会初始化空库。
2. 将 DSN 和独立的 age 备份口令分别放在仅运行用户可读的文件中，例如权限 `0600`。口令须为 16 至 1024 字节，建议使用随机生成的长口令，异地保管。文件末尾的换行会被移除。不要把口令、DSN 或私钥写进命令行和日志。
3. 在能访问本机控制器目录的环境执行命令。配置可信的临时目录 `TMPDIR`，备份期间为 SQLite 明文副本和 age 密文各留一份磁盘空间。正常退出会删除临时目录。若主机崩溃，检查并妥善处理遗留的 `hopaxis-database-*` 目录。使用容器时，在与控制器相同的主机上挂载数据卷和凭据，确保可以访问 SQLite 的 WAL 与共享内存文件。

以下示例使用 TLS。请替换用户名、密码、主机、证书路径和数据库名，按相应驱动格式转义。MySQL 示例要求系统信任数据库证书。

`/secure/mysql.dsn` 使用 Go MySQL 驱动格式。

```text
archive:PASSWORD@tcp(mysql.example.org:3306)/hopaxis_backup?tls=true&timeout=10s
```

`/secure/pg.dsn` 使用 PostgreSQL 连接 URL。

```text
postgres://archive:PASSWORD@postgres.example.org:5432/hopaxis_backup?sslmode=verify-full&sslrootcert=/secure/pg-ca.pem&connect_timeout=10
```

## 在线备份与跨库复制

在控制器所在主机上执行以下命令。示例中的 `jq` 只用于读取 JSON，也可手动复制完整的 `id`。

```sh
set -eu
umask 077
result=$(hopaxis database backup --backend mysql --dsn-file /secure/mysql.dsn \
  --data /var/lib/hopaxis/controller --passphrase-file /secure/backup-key)
printf '%s\n' "$result"
id=$(printf '%s\n' "$result" | jq -er .id)

hopaxis database list --backend mysql --dsn-file /secure/mysql.dsn --limit 20
hopaxis database verify --backend mysql --dsn-file /secure/mysql.dsn --id "$id"
hopaxis database copy --backend mysql --dsn-file /secure/mysql.dsn --id "$id" \
  --target-backend postgres --target-dsn-file /secure/pg.dsn
hopaxis database verify --backend postgres --dsn-file /secure/pg.dsn --id "$id"
```

可直接使用 `--backend postgres --dsn-file /secure/pg.dsn` 备份。反向复制时交换来源和目标。复制只传输密文，保留 ID 和元数据，不需要口令，也不会删除源记录。所有操作支持 `--timeout 15m` 设置数据库操作超时，默认 15 分钟。大库需根据磁盘和网络速度适当调大。

- `id` 是完整 age 密文的 SHA-256，用 64 个小写十六进制字符表示。应将可信 ID 单独保存，恢复时必须指定，不能自动选择最近的一份。独立加密的两次备份会产生不同的 ID。
- `created_ms` 是备份开始时的 Unix 毫秒时间，`revision` 是快照中的目录版本，`bytes` 是密文字节数。清单中的元数据可明文查询，目录版本相同的两次备份可能包含不同的账单、用量和审计记录。`list` 默认显示最近 50 项，可指定 1 至 1000 项。
- `verify` 检查分块序号、长度和完整密文摘要，不需要口令。它无法确认口令可用或元数据可信。请定期在隔离环境实际恢复并核对控制器身份与业务数据。

## 恢复与迁移

需要尽量缩小迁移缺口时，暂停配置变更和其他写入，停止旧控制器后再执行最后一次 `backup`。在线快照只包含读取时已提交的事务。迁移完成前保留原数据库和最后一份可信备份。

```sh
hopaxis database restore --backend postgres --dsn-file /secure/pg.dsn \
  --id "$id" --passphrase-file /secure/backup-key --data /var/lib/hopaxis/controller-new
```

程序先验证密文，再复用 `hopaxis restore` 的 age 解密、SQLite 完整性、身份、目录和作业检查。只向新的空目录发布 `controller.db`，拒绝覆盖原库。恢复命令不会启动服务。核对版本和证书指纹，另行还原自有 TLS 证书、私钥和启动配置，确认旧实例已隔离后再切换数据目录。节点私钥及尚未上报的用量不在快照中。检查备份之后发生的撤销、付款、用量与任务回执，详见[备份与恢复](operations.md#备份与恢复)。

## 事务与容量

备份通过独立的 SQLite 只读事务固定视图，用在线备份 API 逐页复制，保留隐式行号并包含已提交的 WAL 数据。快照复制完成后立即释放读事务，再做完整性检查和加密。复制期间 WAL 可能增大。不要直接复制运行中的 `controller.db`。

建表与上传事务分开。每次上传把 `hopaxis_snapshots_v1` 中的一条清单和 `hopaxis_blocks_v1` 中的全部 256 KiB 分块写入同一事务，最后一块可较短。提交前回读整份密文校验，重复 ID 会报错。读取使用可重复读事务。跨库复制先完整下载、校验，再在目标库提交，两个数据库间没有分布式事务。若提交时断网，请在目标库按报错中的 ID 运行 `verify` 确认结果。

每次备份都是全量快照，上传时还要回读一次。为源库、临时目录、外部库和数据库事务日志预留空间。命令不自动定时或清理历史，可用系统定时任务调用并监控退出状态。制定保留策略前先确认另一处可信副本能够恢复。

## 本地验证

主库网页迁移可运行 `scripts/test_database_switch.sh`。请先在本机 Docker 准备 `mysql:8.4`、`postgres:17-alpine`，脚本不拉取镜像，仅随机映射到本机回环地址，验证网页登记后从 SQLite 到 MySQL、PostgreSQL 再回到 SQLite 的切换，以及本机文件连接下的六个切换方向、退役与单写拒绝、空库条件、加密导出和恢复。


需要 Go、Docker 和 OpenSSL。以下脚本使用临时 MySQL 8.4 和 PostgreSQL 17 容器，共用隔离的回环网络，不发布宿主端口。退出时清理测试容器与匿名卷。

- `scripts/test_database_runtime.sh` 对每个引擎使用独立的新库，验证控制器登录、单写锁、目录与作业、重启、节点交换和去重、账户结算、双因素、插件与探测。
- `scripts/test_database.sh` 验证在线 WAL、分块上传、跨库复制、错误口令、拒绝覆盖、事务回滚、损坏检测、恢复后的指纹和二进制数据。


## 在隔离环境验证业务

已有 `mysql:8.4` 和 `postgres:17-alpine` 本地镜像时，可在源码根目录执行 `sh scripts/test_database_runtime.sh v24`。脚本只用本机 Docker，创建禁外网的临时容器、随机测试口令及每项独占的空库，结束时销毁。它不连接运维人员提供的主库。

每个引擎测试 41 项，包含客户目录检索、移动端摘要、工单生命周期与附件、支付策略和抵扣、套餐库存、按量价格、自助选号、资源历史、助手和账单导出。脚本核实实际主库中的目录版本表和订单索引。被跳过的用例、未建立表或错误回退到 SQLite 均判为失败。线上 TLS、实际支付机构和高延迟主从环境需要另行验证。
