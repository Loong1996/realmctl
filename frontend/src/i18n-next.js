// Additional console labels. Theme, market, stock and portal dictionaries
// are registered by their own modules. Keep this file free of DOM dependencies.
export const nextEnglish = {
  添加服务商: 'Add provider',
  保存并填写记录: 'Save and set up record',
  '保存服务商凭据后，即可为域名创建同步记录。': 'Save a provider profile to start configuring DNS records.',
  '先接入提供地址的节点，再创建同步记录。': 'Connect a node to provide the address for your DNS record.',
  通过控制器文件配置: 'Configure with a controller file',
  '也可在控制器配置 HOPAXIS_DNS_FILE。Webhook 的目标地址需要先在文件中授权。':
    'You can also set HOPAXIS_DNS_FILE on the controller. Webhook destinations must be authorized in that file.',
  '升级或回退时可选择一次提交或分波执行。': 'Deploy upgrades and rollbacks together or in waves.',
  一次提交: 'All at once',
  分波执行: 'In waves',
  预计波次: 'Estimated waves',
  更多接入方式与更新说明: 'More enrollment options and update details',
  '暂无可升级的在线节点，请检查节点版本、任务和更新授权。':
    'No online nodes are ready for updates. Check their versions, tasks and permissions.',
  '接入后可管理版本、代理和主机更换。': 'Add a node to manage versions, proxies and host replacements.',
  '分波执行仅列出已上报版本的节点。': 'Only nodes with a reported version can join a wave.',
  '所选节点的版本不可用，请刷新后重选。':
    'The selected node version is unavailable. Refresh and select again.',
  服务商配置: 'Provider profiles',
  面板配置: 'Controller profiles',
  本机授权: 'Local authorization',
  更换凭据: 'Replace credentials',
  '新建 DNS 配置': 'New DNS profile',
  '更换 DNS 凭据': 'Change DNS credentials',
  '移除 DNS 配置': 'Remove DNS profile',
  服务商配置已保存: 'Provider profile saved',
  '服务区域（可选）': 'Region (optional)',
  '密钥或 API Token': 'Secret or API token',
  已授权的目标: 'Authorized endpoint',
  请求方式: 'Request method',
  '自定义请求头（可选）': 'Extra headers (optional)',
  'TTL 与解析线路': 'TTL and DNS view',
  'TTL（秒）': 'TTL (seconds)',
  解析线路: 'DNS view',
  '解析线路 ID': 'DNS view ID',
  仅节点在线状态: 'Node availability only',
  '独立发布节点地址，无需绑定线路': 'Publish node addresses independently of services',
  '请使用专用空记录。各地址族独立更新，遇到未知记录或没有可用地址时保留原值。':
    'Start with an empty, dedicated record. Each address family updates separately. Existing values remain when no address is available or ownership is unclear.',
  '仅核对已登记节点的在线与额度状态。支持多值、双栈或入口组。无业务监听证明时不自动清理缺少的地址族。':
    'Use enrolled node status and quota. Supports multiple records, dual stack and entry groups. Missing records will be kept.',
  '请到「服务商配置」添加凭据，或在控制器配置 HOPAXIS_DNS_FILE。':
    'Add a provider profile or set HOPAXIS_DNS_FILE on the controller.',
  '跟随入口组成员和排序，最多 16 个节点。绑定业务线路后会核对实际监听。':
    'Follow entry group membership and priority (up to 16). Linked services require active listeners.',
  // Ticket drafts, attachment checks and retries
  有未发送草稿: 'Unsent draft',
  未发送草稿: 'Unsent draft',
  放弃草稿: 'Discard draft',
  回复: 'Reply',
  '刚处理的工单不在当前页，单独显示在这里。':
    'The ticket you just updated is outside this page. It appears separately here.',
  '文字草稿暂存于当前页面，重新加载或退出后清除。附件需重新选择。请勿粘贴支付密钥、密码或令牌。':
    'This page keeps draft text until you reload or sign out. Select attachments again when reopening a draft. Never paste payment keys, passwords or tokens.',
  '草稿没有保存附件。请重新选择，或确认不带附件发送。':
    'Attachments were not saved with the draft. Select them again or confirm sending without them.',
  不带附件: 'Send without attachments',
  '清除未发送的文字和当前选择的附件？': 'Discard unsent text and selected attachments?',
  '上次提交结果未知。请先核对列表，避免重复提交。':
    'Submission status unknown. Check the list first to avoid sending a duplicate.',
  按主题核对: 'Check by subject',
  '已确认未提交成功，允许重试': 'I checked that submission failed. Allow retry.',
  '上次发送结果未知。保持原内容重试可避免重复提交。':
    'Delivery status unknown. Retry with the same content to avoid sending a duplicate.',
  '一次最多 3 个文件，合计最多 4 MiB。': 'Select up to 3 files totaling no more than 4 MiB.',
  '请检查文件名、类型和大小。': 'Check the file name, type and size.',
  '本次附件名称或内容重复，请移除重复文件。': 'Remove attachments with duplicate names or contents.',
  '请重新选择附件，或确认不带附件发送。': 'Select attachments again or confirm sending without them.',
  筛选快捷回复: 'Filter quick replies',
  '暂无匹配的快捷回复。': 'No matching quick replies.',
  工单详情: 'Ticket details',
  最新消息: 'Latest message',
  写回复: 'Write reply',
  首条消息: 'First message',
  '消息已满，请新建工单继续跟进。': 'Message limit reached. Open a new ticket to continue.',

  // First-time managed enrollment and version selection
  'Docker Compose（推荐）': 'Docker Compose (recommended)',
  'Docker Run（独立）': 'Docker Run (standalone)',
  '仅限新机。使用本机 Compose 插件、独立项目和全新数据卷。更新默认关闭，正式版可由管理员授权接入更新中心。':
    'New hosts only. Use a dedicated Compose project and fresh volume. An administrator can enable updates for release builds.',
  '独立容器使用全新匿名卷。若要接入更新中心，请在新机选择 Docker Compose。':
    'Standalone containers use a new anonymous volume. For managed updates on new hosts, select Docker Compose.',
  '在终端按回车清空令牌。开发版仅用于测试，换到支持更新中心的正式版后再授权。':
    'Press Enter in the terminal to clear the token. Switch to a supported release before enabling managed updates.',
  '可选 · 接入更新中心': 'Optional · Enable managed updates',
  '在终端按回车清空令牌。向导部署的 Compose 默认关闭更新权限。仅支持正式版和本机 systemd。':
    'Press Enter in the terminal to clear the token. Managed updates are off by default and require a release build and local systemd.',
  '管理员备份后，用干净的 root 终端进入已核验的同版 Linux 离线包目录。缺少宿主机程序时先运行':
    'Back up first. In a clean root shell, open the verified Linux bundle for the same version. If the host tool is missing, run',
  '只预检，不重建容器': 'Check only, keep the container running',
  '在维护窗口确认授权后，给预检命令追加 --apply。首次授权会重建该节点并断开连接。':
    'Add --apply during maintenance after reviewing the check. Initial enrollment recreates this node and disconnects clients.',
  尚无上一版: 'No previous version',
  上一版: 'Previous',
  正在切换版本: 'Switching version',
  由旧节点核对上一版: 'Legacy node verifies the previous release',
  '没有可回滚的在线节点。首次成功升级后才会保留上一版。':
    'No online nodes can roll back. A successful upgrade saves the previous release.',
  '每批最多选择 100 个节点。': 'Select up to 100 nodes per batch.',
  // Controller and node updates
  更新中心: 'Update center',
  '管理控制器版本、转发节点和更新记录。': 'Manage controller and node versions and review update history.',
  检查更新: 'Check for updates',
  '正在获取版本…': 'Checking versions…',
  'GitHub 正式发布': 'GitHub releases',
  本机离线目录: 'Local offline directory',
  自建版本索引: 'Custom version index',
  仅手动指定版本: 'Manual versions only',
  镜像优先: 'Prefer mirrors',
  仅使用镜像: 'Mirrors only',
  正在连接更新服务: 'Connecting to the update service',
  获取并校验制品: 'Downloading and verifying artifacts',
  暂停写入并备份: 'Pausing writes and backing up',
  切换版本并检查健康状态: 'Switching versions and checking health',
  '目标版本未就绪，正在恢复': 'New version unavailable, restoring the previous version',
  需要检查宿主机: 'Check the host',
  未执行: 'Not run',
  已自动恢复: 'Restored automatically',
  原生部署: 'Native installation',
  在控制器本机启用: 'On the controller host, set',
  '后重启服务。服务会保留上一版程序。仅支持 Linux 正式版本。':
    'and restart the service. The previous binary is kept. Linux releases only.',
  'Linux 安装目录 · 仅预检': 'Linux installation directory · Dry run',
  '一次性配置控制器专用通信目录和宿主机更新服务。只允许操作明确授权的 Compose 服务。请勿将 Docker 套接字挂载给面板。':
    'Set up a dedicated controller communication directory and host update service once. Authorize only specific Compose services. Never mount the Docker socket in the console.',
  'Linux 宿主机 · 仅预检': 'Linux host · Dry run',
  '先核对安装包和主机配置，替换实际项目名和绝对路径。确认预检通过后，加':
    'Check the package and host settings. Substitute the actual project name and absolute path. After a successful dry run, add',
  '执行首次接入。会短暂重启对应服务。': 'to finish setup. This briefly restarts the service.',
  未配置版本索引: 'No release index',
  当前面板: 'Match panel',
  最新正式版: 'Latest release',
  '默认与面板同版，也可输入其他正式版。仅升级低于目标版本的节点。':
    'The panel version is selected by default. You can enter another release. Only nodes on older versions can be upgraded.',
  '只能升级到更高的 v2.x.y 正式版': 'Choose a newer v2.x.y release.',
  节点未上报正式版本: 'No release reported',
  已是此版本: 'Already on this release',
  节点版本更高: 'Newer release installed',
  '主机限制了 GitHub 访问，暂时无法检查新版本。可在本机启用官方源，或添加离线目录或 HTTPS 版本索引。':
    'The host restricts GitHub access. To check for updates, allow GitHub on this host or add an offline directory or HTTPS release index.',
  '此主机已禁用 GitHub。若允许联网，请在宿主机取消 HOPAXIS_MIRROR_ONLY=1 并重建容器，或保留限制并配置 HTTPS 版本索引。':
    'GitHub is disabled. If permitted, remove HOPAXIS_MIRROR_ONLY=1 on the host and recreate the container, or keep the restriction and configure an HTTPS release index.',
  完整步骤请查看发行包中的: 'For full instructions, see the file in the release package',
  'Linux 原生': 'Native Linux',
  未接入更新服务: 'Update service not configured',
  上次检查未成功: 'Last check failed',
  尚未检查版本: 'Not checked yet',
  开发版本: 'Development build',
  有新版本: 'Update available',
  已是最新版本: 'Up to date',
  更新服务在线: 'Update service online',
  更新服务离线: 'Update service offline',
  仅检查版本: 'Version checks only',
  启用方式: 'Setup instructions',
  '已提交，等待本机接收': 'Submitted, waiting for the host',
  '切换期间面板会短暂断开。恢复后请重新登录，以更新记录为准。':
    'The console will disconnect briefly. Sign in again and check the update history for the result.',
  自动检查: 'Automatic checks',
  '每 12 小时检查一次，有新版本时显示提醒。安装前需要你确认。':
    'Check every 12 hours and show a notification when an update is available. Installation requires confirmation.',
  关闭自动检查: 'Disable automatic checks',
  开启自动检查: 'Enable automatic checks',
  指定版本: 'Specific version',
  '可输入更高的正式版本号。只接受本机配置的可信发布源。':
    'Enter a newer stable version. Only trusted sources configured on this host are accepted.',
  选择版本: 'Choose version',
  回滚控制器: 'Roll back controller',
  '首次成功升级后，此处会保留上一版程序。':
    'The previous binary will be available after the first successful upgrade.',
  回滚到上一版: 'Roll back to previous version',
  维护记录: 'Maintenance history',
  升级节点: 'Upgrade nodes',
  回滚节点: 'Roll back nodes',
  控制器更新记录: 'Controller update history',
  '暂无记录。切换前会自动备份，回滚不会覆盖现有数据库。':
    'No updates yet. A backup runs before switching. Rollback leaves the current database intact.',
  备份文件: 'Backup file',
  发现新版本: 'Update found',
  已完成版本检查: 'Version check complete',
  '关闭后仍可手动检查。': 'You can still check manually.',
  已开启自动检查: 'Automatic checks enabled',
  已关闭自动检查: 'Automatic checks disabled',
  确认回滚控制器: 'Confirm controller rollback',
  确认升级控制器: 'Confirm controller upgrade',
  备份并回滚: 'Back up and roll back',
  备份并升级: 'Back up and upgrade',
  执行方式: 'Execution mode',
  发布制品: 'Release artifact',
  本机上一版: 'Previous local version',
  '切换前自动备份。面板会短暂断开，独立 Node 按已确认的配置继续转发。未通过启动检查时将尝试自动恢复。':
    'A backup runs before switching. The console will disconnect briefly. Standalone nodes keep forwarding with their confirmed configuration. If startup checks fail, the service will attempt automatic recovery.',
  '仅回滚程序，数据库不会还原。请确认上一版本能读取现有数据。':
    'Only the binary will roll back. The database stays as is. Check that the previous version can read the current data.',
  已核对目标版本和切换影响: 'I checked the target version and the impact of switching.',
  '已提交更新任务，正在等待本机确认。': 'Update submitted. Waiting for the host to confirm.',
  指定正式版本: 'Specify a stable release',
  核对版本: 'Review version',
  '输入版本号即可，不接受自定义下载地址。':
    'Enter a version number only. Custom download URLs are unavailable.',
  回滚转发节点: 'Roll back forwarding nodes',
  升级转发节点: 'Upgrade forwarding nodes',
  提交维护任务: 'Submit maintenance job',
  '已选节点上的连接会中断。建议先用一台非关键节点验证。回滚只切换程序版本。':
    'Connections on selected nodes will drop. Test on a noncritical node first. Rollback only switches the binary.',
  已确认选择范围和影响: 'I checked the selection and its impact.',
  '已提交，请查看各节点的维护回执。': 'Submitted. Check each node’s maintenance result.',
  启用一键升级与回滚: 'Set up upgrades and rollbacks',

  // Handoff
  控制器交接: 'Controller handoff',
  '从新机领取加密快照，再切换管理地址。':
    'Retrieve the encrypted snapshot on the new host, then switch the management address.',
  '1 · 核对源控制器': '1 · Verify the source controller',
  重新检查: 'Check again',
  '正在读取主库和作业状态…': 'Checking the primary database and jobs…',
  '2 · 准备新主机': '2 · Prepare the new host',
  '使用相同版本的 HopAxis 和新的空数据目录。准备原管理员密码文件和单独的随机交接口令文件，口令为 16 至 1024 字节。文件只允许运行用户读取。':
    'Use the same HopAxis version and an empty data directory. Prepare the original admin password file and a separate file with a random 16–1024 byte handoff passphrase. Only the service account should be able to read them.',
  '请先备份，暂停外部写入，等待付款、变更和节点维护完成。执行领取命令后，原控制器将停写。已下发的转发仍由各节点执行。':
    'Back up first, pause external writes and wait for payments, changes and node maintenance to finish. The receive command stops writes on the old controller. Nodes keep forwarding traffic.',
  '3 · 切换管理地址': '3 · Switch the management address',
  '新机启动后，核对指纹、目录版本和最近上报。切换管理域名，或在退役的旧机上运行固定地址转交服务。保留旧机的独立 Node。':
    'After startup, check the fingerprint, catalog revision and recent reports. Switch the management domain or run a fixed-address relay on the retired host. Keep its standalone node running.',
  '领取中断时检查旧机 handed-off/receipt.json。有回执就不要重启旧实例，先确认没有接管端在运行，再从封存的加密快照恢复。':
    'If interrupted, check handed-off/receipt.json on the old host. If a receipt exists, do not restart the old instance. Ensure no replacement is running before restoring the archived encrypted snapshot.',
  运行主库: 'Primary database',
  目录版本: 'Catalog revision',
  管理员验证: 'Admin verification',
  密码和动态码: 'Password and one-time code',
  作业: 'Jobs',
  进行中: 'In progress',
  '公钥指纹 · 请与源机启动日志核对': 'Public key fingerprint · Verify against the source startup log',
  '请准备独立的同引擎新空库和专用 DSN 文件。接收端会预建表、获取写锁并逐表回读校验。更新备份的口令文件 update-backup.key 请另行保管。':
    'Prepare a separate empty database with the same engine and a dedicated DSN file. The receiver creates tables, acquires a write lock and reads each table back for verification. Store the backup key file update-backup.key separately.',
  '先将原 TLS 证书链和私钥安全复制到新主机。':
    'Securely copy the original TLS certificate chain and private key to the new host first.',
  '请等待作业结束后重新检查。': 'Wait for jobs to finish, then check again.',
  生成交接命令: 'Generate handoff commands',
  填写新机配置: 'Configure the new host',
  核对命令: 'Review commands',
  '只填写文件路径。请勿在面板中输入密码、动态码或数据库连接串。':
    'Enter file paths only. Keep passwords, one-time codes and database connection strings out of the console.',
  '源控制器 HTTPS 地址': 'Source controller HTTPS URL',
  '切换后继续使用此管理地址。': 'Keep this management address after the switch.',
  新监听地址: 'New listen address',
  '请填写从旧机可达的固定 IP 和端口。': 'Use a fixed IP and port reachable from the old host.',
  新空目录: 'New empty directory',
  原管理员密码文件: 'Original admin password file',
  本次动态码或恢复码文件: 'Current one-time or recovery code file',
  独立加密口令文件: 'Separate encryption passphrase file',
  证书链文件: 'Certificate chain file',
  证书私钥文件: 'Certificate private key file',
  '保留原地址（可选）': 'Keep the original address (optional)',
  原监听地址: 'Original listen address',
  '留空时自行切换域名，不生成旧机转交命令。':
    'Leave blank to switch DNS yourself and omit the relay command.',
  旧机原数据目录: 'Original data directory on the old host',
  '已核对公钥指纹和目录版本，已准备好独立备份':
    'I verified the fingerprint and catalog revision and prepared a separate backup.',
  '已核对公钥指纹和目录版本，已准备好独立备份和同引擎空库':
    'I verified the fingerprint and catalog revision and prepared a separate backup and an empty database with the same engine.',
  按顺序执行交接: 'Run the handoff commands in order',
  '第一条命令会停止旧端写入。请逐条执行，确认成功后再继续。此页也将离线，请先保存全部命令。':
    'Save all commands before starting. The first command stops writes on the old host and this page will go offline. Verify each step before continuing.',
  '确认成功后，关闭旧控制器和自动重启。保留 Node 和交接回执。':
    'After success, stop the old controller and disable automatic restarts. Keep the node and handoff receipt.',
  '新机 · 启动控制器': 'New host · Start controller',
  核对新机指纹: 'Verify the new host fingerprint',
  '旧机 · 保持地址转交服务运行': 'Old host · Keep the relay running',
  '核对新机指纹后切换管理域名。': 'Check the new host fingerprint before switching the management domain.',
  '登录新面板，确认节点重新上报，核对作业、版本、用量和账单。':
    'Sign in to the new console, confirm nodes are reporting and check jobs, versions, usage and bills.',

  // External services and node enrollment
  外置服务: 'External services',
  已上报: 'Reported',
  清单无效: 'Invalid manifest',
  上报已过期: 'Report expired',
  节点版本不一致: 'Node version mismatch',
  等待授权清单: 'Waiting for authorization manifest',
  '本机 TCP 可连接': 'Local TCP reachable',
  '本机 TCP 连接失败': 'Local TCP failed',
  未探测: 'Not probed',
  检查未完成: 'Check incomplete',
  监听端口冲突: 'Listen port conflict',
  接入或恢复: 'Connect or restore',
  重载监听: 'Reload listeners',
  '把入口流量交给节点上已有的本地服务，由它转发到固定目标。这里只控制 HopAxis 入口，不会启停外部进程。':
    'Hand off traffic to an existing service on the node that forwards to a fixed destination. These controls only affect HopAxis listeners. The service runs independently.',
  管理审计: 'Admin audit',
  '正在读取本机授权状态…': 'Checking local authorization…',
  授权不匹配: 'Authorization mismatch',
  未确认授权: 'Authorization unconfirmed',
  受管线路: 'Managed route',
  '· 配置': '· Profile',
  暂无外置服务: 'No external services',
  '请先在入口节点设置 HOPAXIS_TRANSPORT_FILE 并重启 Node，等待授权清单上报。':
    'Set HOPAXIS_TRANSPORT_FILE on the entry node, restart Node and wait for its authorization manifest.',
  入口节点: 'Entry node',
  授权名称: 'Profile name',
  全部配置: 'All profiles',
  '当前没有有效授权状态。请核对节点版本、连接和本机私有文件权限。停用前请检查同节点的其他引用。':
    'No valid authorization. Check the node version, connection and private file permissions. Check other references on the node before disabling.',
  本机授权已变更: 'Local authorization changed',
  查看关联: 'Show linked routes',
  'TCP 仅检查已获本机授权的回环端口，无法确认服务身份或实际落地。UDP 不发送探测报文。':
    'TCP checks only authorized loopback ports. It cannot verify the service identity or actual destination. UDP sends no probes.',
  '在「线路模板」中选择本机传输服务，填写相同的授权名称和协议。沿用固定目标并单独核对允许来源后创建线路。':
    'Select the local transport service in Route templates and use the same profile name and protocol. Keep the fixed target and verify allowed sources before creating the route.',
  '将按现有来源范围开放以下入口。请先在本机核实服务身份和固定出口。':
    'These entries will open to the current allowed sources. Verify the service identity and fixed exit locally first.',
  '将停用这条线路的全部入口并断开现有会话。外置进程仍由本机管理员维护。':
    'All entries on this route will stop and sessions will disconnect. The local administrator retains control of the external process.',
  '将重新读取本机清单并替换这条线路的全部入口监听，现有会话会断开。请核对本机端口变更。':
    'Reloading the local manifest replaces every entry listener on this route and disconnects current sessions. Verify local port changes.',
  固定目标: 'Fixed target',
  确认接入或恢复: 'Confirm connection or recovery',
  确认重载监听: 'Confirm listener reload',
  确认停用线路: 'Confirm route deactivation',
  '已提交变更，请等待节点确认': 'Change submitted. Waiting for node confirmation.',
  安装与接入: 'Install and enroll',
  换机: 'Replace',
  尚未签发: 'Not issued',
  等待登记: 'Awaiting registration',
  安装新节点: 'Install new node',
  '原生 Node 需在本机启用 --allow-updates，Docker Node 需接入宿主机更新服务。凭据、下载源和回滚版本由节点本机保管。':
    'Enable --allow-updates on native nodes. Connect Docker nodes to the host update service. Credentials, download sources and rollback versions stay on the node.',
  '填写这台机器在各上游网络中可达的 IP 或域名。留空时沿用对外地址，端口仍遵循本机 NAT 映射。':
    'Enter the IP or hostname reachable from each upstream network. Leave blank to use the public address. Ports follow local NAT mappings.',
  令牌已过期: 'Token expired',
  '已登记，等待首次上报': 'Registered, waiting for first report',
  '已登记，当前离线': 'Registered, currently offline',
  已收到心跳: 'Heartbeat received',
  上次上报: 'Last report',
  未报告版本: 'Version unavailable',
  '节点上次报告了配置或计量问题，请打开节点详情检查。':
    'The last report flagged configuration or metering issues. Check node details.',
  '凭据或目录已改变，请重新打开向导核对。': 'Credentials or catalog changed. Reopen the wizard to review.',
  '请重新打开向导签发新令牌。': 'Reopen the wizard to issue another token.',
  已核验的本地发布目录: 'Verified local release directory',
  自建国内镜像: 'Custom mirror in China',
  官方发布页: 'Official releases',
  '1　核对管理连接': '1 · Check the management connection',
  'Node 可达的管理地址': 'Management address reachable by Node',
  经代理连接管理端: 'Use a proxy for management',
  '只在 SSH 隐藏提示中输入代理，不影响业务流量。':
    'Enter the proxy only at the hidden SSH prompt. This leaves forwarding traffic unchanged.',
  '安装外置 Realm 和 GOST': 'Install external Realm and GOST',
  'Docker 镜像已内置。': 'Included in the Docker image.',
  '2　在新机的 root 终端运行': '2 · Run as root on the new host',
  部署方式: 'Deployment',
  文件来源: 'File source',
  发布版本: 'Release version',
  镜像根目录: 'Mirror root URL',
  'SHA256SUMS 文件的 SHA-256': 'SHA-256 digest of SHA256SUMS',
  '3　终端提示后单独粘贴令牌': '3 · Paste the token separately when prompted',
  '只显示一次，禁止在命令行输入。等待本页显示真实心跳，关闭向导后可重新查看接入状态。':
    'Shown once. Never put the token on the command line. Wait here for a heartbeat. You can reopen the wizard to check progress.',
  撤销凭据: 'Revoke credentials',
  撤销节点身份: 'Revoke node identity',
  '请先核验发布包并进入含 join-node.sh 与 SHA256SUMS 的目录。Docker 还需同目录的 load-image.sh 和对应架构镜像。':
    'Verify the release and open the directory containing join-node.sh and SHA256SUMS. For Docker, include load-image.sh and the image for your architecture.',
  '核对清单摘要及 HTTPS 下载站。从官方发布页下载。':
    'Check the manifest digest and HTTPS host. Download from the official release page.',
  '核对清单摘要及 HTTPS 下载站。仅使用指定镜像，不回退到 GitHub。':
    'Check the manifest digest and HTTPS host. Use only the selected mirror without GitHub fallback.',
  '安装、校验并启动': 'Install, verify and start',
  '已安装程序或镜像，手动启动': 'Start an installed binary or image manually',
  '先在私有目录创建 0600 的 node.token。Docker 文件属主须为 65532，使用全新数据卷。以下命令只启动已核验的软件，代理另用 --proxy-file 指定私有文件。':
    'Create node.token with mode 0600 in a private directory. For Docker, use owner 65532 and a fresh volume. Run these commands only with verified software. Specify a private proxy file separately with --proxy-file.',
  撤销旧身份并换机: 'Revoke identity and replace node',
  复用配置并签发: 'Reuse settings and issue token',
  作废并重新签发: 'Invalidate and reissue',
  换机恢复: 'Replace and restore',
  接入进度: 'Enrollment progress',
  配置的监听: 'Configured listeners',
  原节点公钥指纹: 'Original node key fingerprint',
  '撤销会立即拒绝旧证书并取消待处理的维护和插件任务。原机转发仍会继续，请先停机或隔离原机。':
    'Revocation immediately rejects the old certificate and cancels pending maintenance and plugin jobs. Stop or isolate the original host first because it will keep forwarding.',
  '新机将继承同一节点 ID、端口和线路配置。请核对新机业务地址、监听、NAT 和驱动。使用全新数据目录，切勿复制原机密钥。':
    'The replacement inherits the node ID, ports and routes. Check its forwarding address, listeners, NAT and drivers. Use a fresh data directory. Never copy the original host keys.',
  '未使用的令牌只显示一次。若已在终端输入，请等待首次上报。作废后原令牌将无法登记。':
    'Unused tokens are shown once. If already entered in the terminal, wait for the first report. Invalidated tokens cannot register.',
  我确认撤销原机身份: 'Revoke the original identity',
  我确认作废旧令牌: 'Invalidate the old token',
  '我确认在新机复用此节点 ID 和现有配置': 'Reuse this node ID and configuration on the replacement',
  只撤销: 'Revoke only',

  // Primary interface addresses and DDNS
  网卡主地址: 'Primary interface addresses',
  暂无可用地址: 'No address available',
  'IPv4 候选': 'IPv4 candidates',
  'IPv6 候选': 'IPv6 candidates',
  'IPv4 / IPv6 主地址': 'Primary IPv4 / IPv6',
  'IPv4 / IPv6 主地址 · 已设首选': 'Primary IPv4 / IPv6 · Preference set',
  '手动填写首选 IP…': 'Enter preferred IP…',
  '首选 IPv4': 'Preferred IPv4',
  '首选 IPv6': 'Preferred IPv6',
  不含端口或掩码: 'No port or subnet mask',
  '用此 IPv4 填写对外地址': 'Use IPv4 as public address',
  '用此 IPv6 填写对外地址': 'Use IPv6 as public address',
  '首选暂时消失时，在同一地址族和网络范围内回退。恢复上报后自动选回。未检测到的手填 IP 只保存偏好。':
    'If a preferred address disappears, a fallback within the same family and scope is used until the address returns. An undetected manual IP is saved only as a preference.',
  '节点接入并上报网卡后可选择候选地址。': 'Candidates appear after the node reports its interfaces.',
  '动态 DNS 可跟随网卡主地址。填入对外地址并确认预览后，入口和模板默认下一跳使用这次选定的值。后续网卡变化不改线路，也不覆盖按上游指定的地址。':
    'Dynamic DNS can follow the primary address. After you fill the public address and confirm the preview, entries and default template next hops use that value. Later interface changes leave routes and upstream overrides intact.',
  须由网卡上报后才能使用: 'The interface must report this IP before use.',
  暂无可用候选: 'No candidate available',
  '已填入对外地址。当前监听与该地址不同族，请先核对监听配置。':
    'Public address filled. The listener uses a different address family. Check its settings.',
  '已填入对外地址，预览前请核对监听地址和实际出站源 IP。':
    'Public address filled. Check the listener and actual outbound IP before previewing.',
  '按优先级发布入口地址。绑定线路后，依据已应用的监听、现有探测结果和额度筛选节点。':
    'Publish entry addresses in priority order. Linked routes filter nodes by active listeners, existing probe results and quotas.',
  仅检查节点在线状态: 'Node connectivity only',
  健康依据: 'Health check',
  每类地址上限: 'Limit per family',
  观察窗口: 'Observation window',
  '保留可用成员，不主动回切': 'Keep healthy members without automatic failback',
  恢复后优先回切: 'Fail back on recovery',
  最近检查: 'Last check',
  取址顺序: 'Address order',
  仅网卡公网候选: 'Public interface candidates only',
  '手填对外 IP 优先，再取网卡公网候选': 'Manual public IP first, then public interface candidates',
  成员地址: 'Member addresses',
  按上限同步全部匹配地址: 'Sync all matches up to the limit',
  每台每族取一个地址: 'One address per node and family',
  双栈策略: 'Dual-stack policy',
  跟随同一活动成员: 'Follow one active member',
  按地址族独立选择: 'Select independently by family',
  最近确认成员: 'Last confirmed member',
  尚未确认: 'Unconfirmed',
  缺族处理: 'Missing family',
  确认新值后清理本任务旧值: 'Remove old values from this task after confirmation',
  保留原记录: 'Keep existing records',
  已清理旧值: 'Old values removed',
  尚无成功记录: 'No successful sync',
  '为专用域名创建单值、双栈或多值同步任务。':
    'Create single-value, dual-stack or multi-value sync tasks for a dedicated domain.',
  '授权跟随入口组的成员和排序。仅已绑定所选线路的入口可发布。最多 16 个成员。':
    'Follow entry group membership and order. Only entries linked to the selected route can publish. Up to 16 members.',
  '双栈 · A + AAAA': 'Dual stack · A + AAAA',
  '填 1 只发布首选。按成员和地址顺序选取，最多 16 个。':
    'Use 1 for the preferred address only. Select up to 16 in member and address order.',
  双栈跟随同一活动成员: 'Use one active member for both families',
  '按节点优先级选择，两个地址族不从不同入口拼接。单族监听只发布匹配的一族。':
    'Select by node priority. Both families use one entry. Single-family listeners publish only that family.',
  清理活动成员缺少的地址族: 'Clear records for a missing family',
  '仅在另一族已确认后，清理本任务登记的旧值。Webhook 须支持条件清理。':
    'Remove old values owned by this task only after confirming the other family. Webhooks must support conditional deletion.',
  仅使用网卡公网候选: 'Use public interface candidates only',
  '勾选后跟随网卡主地址。默认先用手填对外 IP，再从近期网卡采样取值。':
    'Select to follow the primary interface address. By default, the manual public IP takes priority over recent interface samples.',
  同步每台入口的全部匹配地址: 'Sync all matching addresses for each entry',
  '主地址优先，按每类上限去重。默认每台每族最多取一个。':
    'Prefer primary addresses and remove duplicates within each family limit. The default is one per node and family.',
  入口优先级: 'Entry priority',
  绑定线路: 'Linked route',
  已有探测结果: 'Existing probes',
  '双栈、多值和入口组需绑定线路。请先在「监控与测速」为每个入口配置相应探测。DNS 只读取当前路径已有的结果。':
    'Dual stack, multiple values and entry groups require a linked route. Set up probes for each entry under Monitoring and speed tests. DNS reads existing results for the current path.',
  '故障观察（秒）': 'Failure window (s)',
  '恢复观察（秒）': 'Recovery window (s)',
  '默认恢复后按优先级回切。每分钟检查一次，0 秒表示无需等待。':
    'Fail back in priority order by default. Checks run every minute. Use 0 for no delay.',
  'DNS 设置已保存': 'DNS settings saved',
  '授权清理本任务缺少的地址族。先确认活动成员的新值，再校验并删除上一成员的旧记录。所有成员不可用时不清理。':
    'Allow removal for a missing family. Confirm the active member’s new values before verifying and deleting the previous member’s records. Keep all records if no member is available.',
  '双栈只选择一个活动成员。若它只监听一族，另一族会保留旧记录，可能继续指向其他入口。':
    'Both families follow one active member. If it listens on one family only, old records for the other may still point to another entry.',
  '双栈与多值限 Cloudflare 或支持记录集的 HTTPS Webhook。请使用专用空记录。每个地址族独立同步，无可用地址时保留该族原值。':
    'Dual stack and multiple values require Cloudflare or an HTTPS webhook supporting record sets. Use dedicated empty records. Each family syncs independently and keeps existing values when unavailable.',
  '只授权专用单值记录。启用后允许替换对应类型的原地址，无可用地址时保留原值。':
    'Authorize a dedicated single-value record only. Enabling allows replacement of that record type. Existing values remain if no address is available.',
  移除同步任务: 'Remove sync task',
  '这会停止后续同步，已有 DNS 记录保持不变。': 'Stop future syncs and keep existing DNS records.',
  确认移除: 'Confirm removal',
  任务已移除: 'Task removed',
  '同步 DNS': 'Sync DNS',
  确认同步: 'Confirm sync',
  同步检查通过: 'Sync check passed',
  '按当前健康状态和观察窗口选择活动成员。确认新地址后，允许清理该成员未监听地址族的本任务旧记录。':
    'Select the active member by current health and observation windows. After confirming new addresses, allow removal of this task’s old records for the family missing on that member.',
  '按当前健康状态和观察窗口核对已授权的记录。某个地址族无可用地址时会单独保留原值。':
    'Check authorized records against current health and observation windows. Each unavailable family keeps its existing values.',

  // Batch management
  新增线路: 'Add routes',
  成功: 'Succeeded',
  已跳过: 'Skipped',
  '整批下发，失败全部回退': 'Deploy together and roll back on failure',
  '后台逐项执行，保留成功项': 'Run in background and keep successful items',
  '每次最多 5000 条。需要下发时逐条等待回执，纯目录变更可分块保存。会影响其他线路或共享中转的变更将跳过。进度可在「后台任务」查看。':
    'Up to 5,000 routes per task. Deployments wait for each acknowledgement. Catalog-only changes may be saved in chunks. Changes affecting other routes or shared relays are skipped. Check progress under Background tasks.',
  可下发: 'Ready',
  '成功删除的线路不会随其他失败项恢复。': 'Deleted routes stay deleted if another item fails.',
  '停用后对应线路将断开。': 'Disabling routes disconnects their sessions.',
  '重建入口监听可能中断已有连接。': 'Rebuilding entry listeners may interrupt connections.',
  '需要下发的线路逐条提交，成功项保留。回退完成后才继续下一条。':
    'Routes deploy individually. Successful changes remain. Any rollback finishes before the next route starts.',
  '没有可下发项，确认后仅保存预检记录。': 'No routes are ready. Confirm to save the preflight results only.',
  重试预览: 'Retry preview',
  后台任务预览: 'Background task preview',
  仅重试勾选项: 'Retry selected items only',
  按下列顺序执行: 'Run in this order',
  'ny 线路均停用，不预留端口。': 'All ny routes are disabled. No ports are reserved.',
  确认重试: 'Confirm retry',
  确认后台执行: 'Run in background',
  保存记录: 'Save record',
  执行中: 'Running',
  有失败项: 'Some failed',
  处理结束: 'Finished',
  处理进度: 'Progress',
  最近的任务: 'Recent tasks',
  '关闭窗口后继续执行，可从「批量管理 → 后台任务」查看。':
    'The task continues after closing. Check Batch management → Background tasks.',
  转到后台: 'Keep running in background',
  停止剩余项: 'Stop remaining items',
  '仅取消尚未下发的线路。当前作业会继续执行或回退，已成功的线路保持不变。':
    'Only pending routes are canceled. The current job will finish or roll back. Successful routes stay unchanged.',
  确认停止剩余项: 'Confirm stop',
  筛选结果: 'Filter results',
  全选失败项: 'Select all failed',
  预览重试: 'Preview retry',
  后台批量任务: 'Background batch tasks',
  暂无后台任务: 'No background tasks',
  '在批量管理中选择「后台逐项执行」，确认后即可查看每条线路的进度。':
    'Choose background execution in Batch management and confirm to track each route.',
  没有匹配的结果: 'No matching results',
  后台任务: 'Background tasks',
  批量管理线路: 'Manage routes in bulk',
  取回上次输入: 'Restore last input',
  '香港，备用，月付': 'Hong Kong, backup, monthly',
  '多个名称用逗号分隔。每条最多 16 组，每组最多 32 字。替换时留空会清除原分组。':
    'Separate names with commas. Up to 16 groups per route and 32 characters per group. A blank replacement clears existing groups.',
  '副本使用独立线路 ID，保留限速、分组、归属和启停状态。自动分配需要可用端口池。':
    'Copies get new IDs and keep rate limits, groups, ownership and status. Automatic assignment requires an available port pool.',
  导入格式: 'Import format',
  'HopAxis JSON 或 TXT': 'HopAxis JSON or TXT',
  'ny / Nyanpass · 实验性': 'ny / Nyanpass · Experimental',
  '请选择，HopAxis JSON 可沿用原模板': 'Choose a template or keep the one in HopAxis JSON',
  确认协议: 'Confirm protocol',
  '全部停用导入。沿用模板的路径和允许来源。PROXY 收发须与模板完全一致。固定端口相同且设置一致的行合并，保留首个名称。':
    'All imported routes start disabled and use the template path and allowed sources. PROXY settings must match exactly. Identical rows on the same fixed port merge under the first name.',
  '我已核对模板和导入限制，确认全部停用导入':
    'I checked the template and restrictions. Import all routes disabled.',
  '仅 listen_port 为 0 时在启用阶段自动分配。speed_limit 按字节每秒换算为上下行各自的限速。':
    'Only listen_port 0 is assigned on activation. speed_limit in bytes per second applies to each direction separately.',
  选择文件: 'Choose file',
  'UTF-8 文件，最多 4 MiB。单次最多 5000 条，目录上限 12000 条。':
    'UTF-8 up to 4 MiB. Up to 5,000 routes per import and 12,000 per catalog.',
  '支持逐行 JSON、单个对象或数组。多目标（2–11 个，须填 dest_policy）和 TCP PROXY 仅支持 native 直连或 GOST 单 IX。无法转换 UDP PROXY、TLS/SNI、IP 和连接数限制。':
    'Use JSON lines, an object or an array. Multiple destinations (2–11, dest_policy required) and TCP PROXY require native direct or single-IX GOST. UDP PROXY, TLS/SNI, IP and connection limits cannot be converted.',
  '入口支持 10001,10003-10006。落地可以共用同一端口，也可以填写等长的连续端口。IPv6 请加方括号。':
    'Entry ports accept lists and ranges like 10001,10003-10006. Use one destination port or an equally long range. Enclose IPv6 in brackets.',
  'JSON 接受 HopAxis 线路导出文件或线路数组。选择模板会覆盖每行的模板引用。导入始终创建新线路，请先核对归属和访问权限。':
    'Use a HopAxis export or JSON route array. Selecting a template overrides each row’s template. Imports always create new routes. Verify ownership and access first.',
  '导出不包含节点凭据、用量和模板内容。TXT 使用当前入口端口，会丢失限速、状态和其他配置。多目标须用 JSON 导出。':
    'Exports omit credentials, usage and template contents. TXT uses current entry ports and omits limits, status and other settings. Use JSON for multiple destinations.',
  '请先创建线路模板，再批量新增或导入。': 'Create a route template before adding or importing routes.',
  '请选择模板，核对允许来源与 PROXY 设置。':
    'Select a template and check allowed sources and PROXY settings.',
  '已取回上次输入，请核对最新目录和选中范围，重新预览。':
    'Last input restored. Review the catalog and selection, then preview again.',
  '内容已载入，请先核对线路和模板，再预览变更。':
    'Loaded. Check routes and templates before previewing changes.',

  // Speed tests
  '这条路径没有相邻的自管节点。': 'No adjacent managed nodes on this path.',
  '此路径缺少有效监听或使用本机传输服务。':
    'The path lacks a valid listener or uses a local transport service.',
  '请将参与节点升级到支持整链测速的版本。': 'Upgrade participating nodes to support full-path tests.',
  '测试备用路径或出口需要升级全部参与节点。旧节点仅支持主路径和固定负载。':
    'Upgrade all participants to test alternate paths or exits. Older nodes support only the primary path and fixed load.',
  '每方向最多 128 MiB，请降低速率或缩短时长。':
    'Limit of 128 MiB per direction. Reduce the rate or duration.',
  主路径: 'Primary path',
  主出口: 'Primary exit',
  中转路径: 'Relay path',
  测速出口: 'Test exit',
  测试负载: 'Test load',
  默认负载: 'Default load',
  自定义速率和时长: 'Custom rate and duration',
  每方向目标时长: 'Target duration per direction',
  'UDP 速率上限（Mbit/s）': 'UDP rate limit (Mbit/s)',
  'TCP 速率上限（Mbit/s）': 'TCP rate limit (Mbit/s)',
  '旧版节点仅支持默认负载，完成后显示汇总。升级全部参与节点后可调速并查看实时曲线。':
    'Older nodes support only the default load and a final summary. Upgrade all participants to adjust rates and view live charts.',
  线路版本: 'Route revision',
  测速路径: 'Test path',
  负载预算: 'Traffic budget',
  '我已获得所有参与节点的测速授权。先上传再下载，合计用量按各段有效载荷计算，另有协议开销。测试不受业务限速控制，可能影响其他连接并计入主机用量。':
    'I have permission to test all participating nodes. Upload runs before download. Totals include payload on every segment, plus protocol overhead. Tests bypass route rate limits, may affect other connections and may count toward host usage.',
  '按各方向接收时长对齐 · 每段为实测区间速率':
    'Aligned by receive time per direction · Measured rate per interval',
  上传与下载实测速率: 'Measured upload and download rates',
  测速未完成: 'Test incomplete',
  测速完成: 'Test complete',
  正在下载: 'Downloading',
  已收到上传样本: 'Upload samples received',
  等待连接: 'Waiting for connection',
  等待节点就绪: 'Waiting for nodes',
  '上传 · 平均': 'Average upload',
  '下载 · 平均': 'Average download',
  '上传 · 已接收平均': 'Upload average so far',
  '下载 · 已接收平均': 'Download average so far',
  '旧版测试仅提供汇总结果，未采集实时曲线。': 'Older tests provide a summary without a live chart.',
  '仅保留中止前收到的读数。请检查各节点错误后重试。':
    'Only readings received before interruption are shown. Check node errors before retrying.',
  'Traceroute 路由追踪': 'Traceroute',
  'MTR 路由报告': 'MTR report',
  未检测到: 'Not detected',
  'Linux 工具': 'Linux tools',
  '此线路没有相邻的自管节点。': 'No adjacent managed nodes on this route.',
  '多出口策略仅支持固定中转链的第一跳。': 'Multiple exits support only the first hop of a fixed relay chain.',
  '发起节点尚未设置 HOPAXIS_OBSERVE_TRACE。': 'HOPAXIS_OBSERVE_TRACE is unset on the initiating node.',
  '发起节点未检测到对应的 Linux 工具。': 'The initiating node lacks the required Linux tool.',
  '核实下一跳属于自管节点后，在发起节点配置下列授权值。只允许固定 IP，每分钟最多一次。':
    'Confirm you manage the next hop before setting this authorization on the initiating node. Fixed IPs only, once per minute.',
  'WireGuard 监听禁止通过主机网络探测。': 'Host network probes are disabled for WireGuard listeners.',
  '反向隧道不支持正向检测。': 'Reverse tunnels do not support forward probes.',
  '最多 12 跳，运行上限 15 秒。结果仅管理员可见。':
    'Up to 12 hops and 15 seconds. Only administrators can see results.',
  '仅测试所选自管区段，先上传后下载。不经过业务内核、商家内部或最终落地，不切换业务路径。':
    'Test the selected managed segment only, upload first. The test skips the forwarding engine, provider network and final destination. The live path stays unchanged.',
  中继: 'Relay',
  接收端: 'Receiver',
  发起端: 'Sender',
  测速中: 'Testing speed',
  路由诊断报告: 'Route diagnostics',
  测速端口: 'Test port',
  'TCPing 历史': 'TCPing history',
  'Ping 历史': 'Ping history',
  '每轮只计算成功响应的平均延迟。P95 按各轮平均值排序计算。 红点表示整轮无响应。':
    'Latency averages successful replies in each round. P95 uses ranked round averages. Red dots mark rounds without replies.',
  '相邻两轮平均延迟之差的绝对值。中断或整轮失败后重新计算。 红点表示整轮无响应。':
    'Absolute difference between consecutive round averages. Restarts after a gap or failed round. Red dots mark rounds without replies.',
  '每轮响应次数占实际尝试次数的比例。 红点表示整轮无响应。':
    'Replies as a share of attempts per round. Red dots mark rounds without replies.',
  '星号或中间跳丢包可能由限流造成，完成仅表示工具正常退出。':
    'Rate limiting may cause asterisks or intermediate packet loss. Completion means only that the tool exited normally.',
  '暂无测试记录。': 'No test results yet.',
  已提交链路测试: 'Path test submitted',
  确认一次性路由诊断: 'Confirm one-time diagnostics',
  授权并执行: 'Authorize and run',
  确认临时带宽测试: 'Confirm bandwidth test',
  开始测速: 'Start speed test',
  延迟: 'Latency',
  轮间波动: 'Jitter',
  成功率: 'Success rate',
  '读取分段历史中…': 'Loading segment history…',
  '最近 7 天内最多 288 轮。无读数不计入失败，连续三轮各三次均无响应会标记持续失败。':
    'Up to 288 rounds in seven days. Missing readings are excluded. Three consecutive rounds with no response to any probe indicate persistent failure.',
  分段质量: 'Segment quality',
  分段历史指标: 'Segment metrics',
  '最近一轮各段状态不同，请对照下方发起节点与目标查看。各段独立检测。':
    'Segments differed in the last round. Check each source and target below. Segments are probed separately.',
  全部响应: 'All replied',
  部分响应: 'Some replied',
  无响应: 'No reply',
  未完成: 'Incomplete',
  数据已过期: 'Stale data',
  持续失败: 'Persistent failure',
  重新收到响应: 'Replies resumed',
  '立即停止安排后续探测，已启动的测试可在限时内完成。':
    'Stop scheduling new probes. Running tests can finish within their time limits.',
  确认开启周期探测: 'Enable scheduled probes?',
  确认关闭周期探测: 'Disable scheduled probes?',
  已设置周期探测: 'Scheduled probes enabled',
  已关闭周期探测: 'Scheduled probes disabled',

  // Service alert rules and history
  告警规则: 'Alert rules',
  告警历史: 'Alert history',
  通知渠道: 'Notification channels',
  服务告警规则: 'Service alert rules',
  'CPU 使用率': 'CPU usage',
  内存使用率: 'Memory usage',
  磁盘使用率: 'Disk usage',
  下行带宽: 'Inbound bandwidth',
  上行带宽: 'Outbound bandwidth',
  双向合计带宽: 'Total bandwidth',
  管理连接离线: 'Management connection offline',
  仅选中节点: 'Selected nodes only',
  排除选中节点: 'Exclude selected nodes',
  已解除: 'Resolved',
  规则停用: 'Rule disabled',
  规则变更: 'Rule changed',
  规则删除: 'Rule deleted',
  节点移除或注销: 'Node removed or revoked',
  沉默中: 'Silenced',
  查看历史: 'View history',
  沉默: 'Silence',
  解除沉默: 'Unsilence',
  已启用规则: 'Enabled rules',
  未解除告警: 'Open alerts',
  新增规则: 'Add rule',
  '尚未启用通知渠道。规则仍会记录告警历史。':
    'No notification channels enabled. Rules still record alert history.',
  暂无告警规则: 'No alert rules',
  '按节点设置资源使用率、带宽或管理连接离线的触发与恢复时间。':
    'Set per-node trigger and recovery windows for resource usage, bandwidth or lost management connections.',
  '启用的规则接管范围内节点的同一指标。范围外仍按默认设置预警，不同条件的规则分别判断。':
    'Enabled rules override the default alert for the same metric on matching nodes. Defaults apply elsewhere. Separate conditions are evaluated independently.',
  查看全部规则的历史: 'Show history for all rules',
  未解除: 'Open',
  触发时沉默: 'Silenced when triggered',
  暂无符合条件的记录: 'No matching records',
  '启用规则并达到触发条件后，告警将显示在这里。': 'Alerts appear here when enabled rules trigger.',
  告警规则已更新: 'Alert rules updated',
  编辑告警规则: 'Edit alert rule',
  新增告警规则: 'New alert rule',
  保存规则: 'Save rule',
  '名称与节点 ID 将随告警发送，请勿填写地址、凭据等敏感信息。':
    'Alerts include this name and node ID. Omit addresses, credentials and other sensitive details.',
  告警指标: 'Metric',
  触发阈值: 'Threshold',
  '触发阈值（%）': 'Threshold (%)',
  '触发阈值（Mbit/s）': 'Threshold (Mbit/s)',
  '持续时间（秒）': 'Duration (s)',
  '恢复窗口（秒）': 'Recovery window (s)',
  '连续达到或超过阈值后触发，连续恢复正常后解除。填 0 在首次检查时生效。':
    'Trigger after sustained readings at or above the threshold. Resolve after sustained recovery. Use 0 to act on the first check.',
  节点范围: 'Node scope',
  '尚无可选节点，请先添加节点或选择全部。': 'Add a node first or select all nodes.',
  启用规则: 'Enable rule',
  '接管匹配节点的同一默认预警，并使用全部已启用的通知渠道。':
    'Override the default alert for matching nodes and use all enabled notification channels.',
  告警解除时推送: 'Notify on resolution',
  '修改判定条件、范围或停用规则会结束当前事件，保留历史，不发送解除消息。':
    'Changing conditions or scope, or disabling the rule, closes current events without sending recovery notices. History is retained.',
  沉默告警: 'Silence alerts',
  确认沉默: 'Confirm silence',
  '沉默时长（分钟）': 'Silence duration (minutes)',
  '沉默期间继续记录历史，取消本规则的待推送消息。到期后仅推送仍未解除且尚未通知的告警。':
    'Silencing keeps history and cancels pending notifications for the rule. After expiry, only open alerts without a previous notification are sent.',
  停用规则: 'Disable rule',
  '结束当前告警，保留历史。相应的默认预警会恢复。':
    'Close current alerts, keep history and restore default alerts.',
  '开始观察并向已启用的渠道推送告警。': 'Start monitoring and send alerts to enabled channels.',
  '下一次检查时会推送仍未解除且尚未通知的告警。':
    'The next check will send open alerts that have not yet been sent.',
  删除规则: 'Delete rule',
  '本操作无法撤销。结束当前告警，保留告警历史和投递记录，恢复相应的默认预警。':
    'This cannot be undone. Close current alerts, retain alert and delivery history and restore default alerts.',
  删除告警记录: 'Delete alert record',
  '只删除这一条已结束的告警历史，保留规则和投递记录。本操作无法撤销。':
    'Delete only this closed event. The rule and delivery records remain. This cannot be undone.',
  告警记录已删除: 'Alert record deleted',
  '渠道共用默认阈值和日报时间。已启用的告警规则优先于相同节点和指标的默认预警。':
    'Channels share the default threshold and daily report time. Enabled rules take priority for matching nodes and metrics.',

  // Plugin runtime, themes and inventory
  详情: 'Details',
  版本: 'Version',
  数据资源: 'Data resources',
  页面: 'Page',
  扩展入口: 'Extension point',
  控制器最低版本: 'Minimum controller version',
  版本依赖: 'Version dependency',
  已保存: 'Saved',
  '设置 · 开关': 'Setting · Toggle',
  '设置 · 文本': 'Setting · Text',
  '设置 · 整数': 'Setting · Integer',
  '设置 · 单选': 'Setting · Single choice',
  离线包说明和初始数据: 'Offline package guide and initial data',
  打开页面: 'Open page',
  插件设置: 'Plugin settings',
  插件页面: 'Plugin pages',
  '纯文本，最多 192 字节': 'Plain text, up to 192 bytes',
  '数据仅保存在控制器，不会传给节点。请勿填写密码、令牌或其他凭证。':
    'Data stays on the controller. Keep passwords, tokens and other credentials out of these fields.',
  修改设置: 'Edit settings',
  管理数据资源: 'Manage resources',
  插件设置已保存: 'Plugin settings saved',
  数据资源已更新: 'Resources updated',
  '删除后无法恢复。': 'Deletion is permanent.',
  记录标识: 'Record ID',
  清理数据: 'Purge data',
  确认清理数据: 'Confirm purge',
  更新记录: 'Update record',
  预览参数变更: 'Preview parameter changes',
  'UTF-8 清单最多 8 KiB，含说明与数据的 JSON 离线包最多 32 KiB。请使用整个文件的摘要。':
    'UTF-8 manifests can be up to 8 KiB. Offline JSON packages with instructions and data can be up to 32 KiB. Use the digest of the entire file.',
  '重新安装将恢复已保留的数据。': 'Reinstallation restores retained data.',
  '升级会取消待处理任务，清除旧版本方案，并保留启停状态、兼容设置和数据记录。':
    'Upgrading cancels pending jobs and clears old plans. It keeps the current status, compatible settings and data.',
  '从商店移除此离线清单。保留来源绑定、版本和历史记录。':
    'Remove the offline manifest from the store. Keep the source binding, version and history.',
  '永久清理保留的设置和数据记录。商店清单、来源绑定、版本和历史记录仍保留。':
    'Permanently delete retained settings and records. Keep the store manifest, source binding, version and history.',
  同时清理设置和资源记录: 'Also delete settings and resource records',
  核对变更: 'Review changes',
  确认变更: 'Confirm changes',
  所有登录用户: 'All signed-in users',
  仅指定用户: 'Selected users only',
  '附加周期（天）': 'Additional period (days)',
  '周期售价（元）': 'Price per period (CNY)',
  移除此周期: 'Remove period',
  可选周期: 'Optional periods',
  添加周期: 'Add period',
  每单最多购买期数: 'Maximum periods per order',
  '默认仅购 1 期。按天销售可设 1 天一期。多期仅延长同一订阅，赠送和自动续费沿用上方默认周期。':
    'One period per order by default. Use one day per period for daily sales. Multiple periods extend one subscription. Gifts and auto-renewals use the default period.',
  '各项限制填 0 表示不限。每个购买者分配独立线路，模板的来源规则决定谁能实际连接，购买者无法修改目标或权限。':
    'Zero means unlimited. Each buyer gets a dedicated route. The template controls allowed sources. Buyers cannot change destinations or permissions.',
  '用户购买后自动分配入口端口并提交配置。核实来源范围后再发布。':
    'Purchases automatically allocate entry ports and submit configuration. Verify allowed sources before publishing.',

  // Assistant plans. Keep the actual Chinese parser examples in the input.
  '查询运行状态，或在「线路变更」中拟定计划。':
    'Check operational status or draft a plan under Route changes.',
  线路变更: 'Route changes',
  最近计划: 'Recent plans',
  拟定计划: 'Draft plan',
  '用中文描述一条普通线路的变更。控制器本地解析，核对预览并确认后才会提交。':
    'Describe a change to one regular route in Chinese. The controller parses it locally. Review and confirm the preview before submission.',
  拟定线路变更: 'Draft route change',
  生成预览: 'Generate preview',
  变更内容: 'Change request',
  '例如，把线路「香港 01」的限速改为 50 Mbps': 'Choose an example or describe a change in Chinese',
  '使用完整名称或 #ID，含空格的名称请加「」。一次只改一条线路。':
    'Use the full name or #ID. Enclose names containing spaces in 「」. Change one route at a time.',
  '点选示例后，请替换线路、模板或落地信息。':
    'Choose an example and replace its route, template or destination.',
  '限速未写方向时同时调整上行和下行，0 表示不限。新建时使用已有模板和落地，确认后直接启用。入口端口可填「自动」。':
    'Omit the direction to set both rates. Zero means unlimited. New routes use existing templates and destinations and activate on confirmation. Enter 自动 for automatic port assignment.',
  '仅将这条变更描述提交给本控制器。不会调用模型，请勿填写密码或密钥。':
    'Only this request goes to the controller. No model is called. Omit passwords and keys.',
  重启线路: 'Restart route',
  修改固定限速: 'Change fixed rate limit',
  修改入口端口: 'Change entry port',
  更换落地: 'Change destination',
  双向限速: 'Both directions',
  单向限速: 'One direction',
  取消限速: 'Remove limit',
  确认线路变更: 'Confirm route change',
  确认提交: 'Confirm submission',
  落地目标: 'Destination',
  固定限速: 'Fixed rate limit',
  将停止的入口: 'Entries to stop',
  计划入口: 'Planned entries',
  '停用中，无入口': 'Disabled, no entries',
  下发顺序: 'Deployment order',
  仅更新目录: 'Catalog only',
  确认有效至: 'Confirm by',
  '来源包含 /0，将允许该地址族的所有来源访问。请核对暴露范围。':
    'Sources include /0, allowing access from the entire address family. Review the exposure.',
  '更新监听可能中断现有连接。提交时会再次检查配置版本和节点状态。':
    'Listener changes may interrupt connections. The revision and node status will be checked again at submission.',
  '关闭后可在「最近计划」中重新预览。若提交时断网，请先查看作业状态。':
    'Reopen the preview from Recent plans. If disconnected while submitting, check job status first.',
  '我已核对线路、变更内容和影响范围': 'I verified the route, changes and affected services.',
  已失效: 'Expired',
  已放弃: 'Discarded',
  已提交: 'Submitted',
  '控制器保留最近 20 条计划。24 小时内可恢复未提交的计划，配置版本变化后需重新拟定。':
    'The controller keeps the last 20 plans. Resume an unsubmitted plan within 24 hours. Draft a new one if the configuration revision changes.',
  '还没有线路变更计划。': 'No route change plans yet.',
  放弃: 'Discard',
  恢复并预览: 'Resume and preview',
  放弃变更计划: 'Discard change plan',
  '放弃后将无法再确认或恢复该计划。已提交的作业不受影响。':
    'A discarded plan cannot be confirmed or restored. Submitted jobs continue.',
  放弃计划: 'Discard plan',
  '运行诊断、人工确认线路变更和只读 MCP。':
    'Run diagnostics, review and confirm route changes, and use read-only MCP.',
  全部结果: 'All results',
  自动选择: 'Automatic selection',
  业务地址: 'Service address',
  'IPv4 地址': 'IPv4 address',
  'IPv6 地址': 'IPv6 address',
  告警状态: 'Alert status',
  已结束: 'Closed',
  手动选择节点: 'Select nodes manually',
  '仅在线状态（兼容单值）': 'Online status only (single value)',
  '触发阈值（秒）': 'Threshold (s)',
  最近一次变更: 'Last change',
  请选择与模板匹配的协议: 'Choose the protocol matching the template',
  重试联动: 'Retry automatic actions',
  改为人工停用: 'Keep manually disabled',
  手动审核: 'Manual review',
  自动联动普通线路: 'Automatically update regular routes',
  自动联动普通线路和托管线路: 'Automatically update regular and managed routes',
  已失败并回退: 'Failed and rolled back',
  联动已停用: 'Automatically disabled',
  本次跳过: 'Skipped this time',
  最近一次联动: 'Latest automatic changes',
  跳过原因: 'Reasons for skipping',
  查看本次下发: 'Review deployment',
  线路及操作: 'Routes and actions',
  保存时的处理方式: 'On save',
  保存并联动: 'Save and apply',
  清空并联动: 'Clear and apply',
  清空名单: 'Clear list',
  将停用: 'Will disable',
  将恢复: 'Will restore',
  跳过: 'Skip',
  '本次没有可下发的线路。': 'No routes to deploy.',
  已改为人工停用: 'Route kept manually disabled',
  '确认名单变更后按预览下发。重试会重新审核全部仍启用的命中线路和已解除限制的联动停用线路。':
    'Confirm the list changes to deploy the preview. Retrying reviews active matches and automatically disabled routes whose restrictions were lifted.',
  '自动联动会停用新命中的线路。解除最后一项限制时，仅恢复由联动停用、原配置与授权仍有效的线路。切回手动后，已停用的线路保持停用。':
    'Automatically disable new matches. When the last restriction is removed, restore only automatically disabled routes with valid configuration and authorization. Switching to manual mode keeps disabled routes off.',
  '授权托管线路将同时处理订阅、自助和按量线路。暂停期间订阅期限继续计算，计费授权保留。请在下一步核对实际动作。':
    'Managed routes include subscriptions, self-service and metered routes. Subscription time continues and billing authorization remains in effect. Review the actions in the next step.',
  '名单立即生效。下发将中断停用线路的全部入口，恢复会重新开放入口。跳过或回退的线路维持原状，仍可能转发。':
    'The list takes effect immediately. Deployment disconnects all entries on disabled routes. Restoring routes reopens entries. Skipped or rolled-back routes remain unchanged and may still forward traffic.',
  '将取消自动恢复资格。移出名单后该线路仍会保持停用，需在转发线路中手动启用。':
    'This cancels automatic recovery. Removing the restriction leaves the route disabled until you enable it manually.',
}

// A match describes a complete UI string. Only localized enum values go back
// through t(). Addresses, names, numeric readings and IDs are copied literally.
export function formatNext(value, t) {
  let m
  if (/^未发送 · \d+ \/ 4000$/.test(value)) return value.replace('未发送', 'Unsent')
  if (/^已选 \d+ 个 · [\d.]+ [KM]?i?B$/.test(value)) return value.replace(/^已选 (\d+) 个/, '$1 selected')
  if (
    (m = /^(Linux 原生|Docker Compose|未接入更新服务) · (更新服务在线|更新服务离线|仅检查版本)$/.exec(value))
  )
    return t(m[1]) + ' · ' + t(m[2])
  if (
    (m =
      /^(GitHub 正式发布|本机离线目录|自建版本索引|仅手动指定版本|镜像优先|仅使用镜像) · ([\d/: ]+|—)$/.exec(
        value,
      ))
  )
    return t(m[1]) + ' · ' + m[2]
  if (
    (m =
      /^将定期读取(GitHub 正式发布|本机离线目录|自建版本索引|仅手动指定版本|镜像优先|仅使用镜像)。只检查版本，不会自动安装或重启。$/.exec(
        value,
      ))
  )
    return 'Check periodically using ' + t(m[1]) + '. No automatic installation or restart.'
  if (/^升级到 v[\d.]+$/.test(value)) return value.replace('升级到', 'Upgrade to')
  if (/^v[\d.]+　发布说明$/.test(value)) return value.replace('　发布说明', ' · Release notes')
  if (/^可返回 v[\d.]+，保留现有数据。$/.test(value))
    return value.replace(/^可返回 (.+)，.+$/, 'Return to $1 and keep existing data.')
  if (/^\d+ \/ \d+ 个节点在线且已授权升级。更新会短暂中断所选节点的转发。$/.test(value))
    return value.replace(
      / 个节点.+$/,
      ' nodes online and authorized. Updates briefly interrupt forwarding on selected nodes.',
    )
  if (/^另有 \d+ 个节点可在节点维护中查看。$/.test(value))
    return value.replace(/^另有 (\d+).+$/, 'See $1 more in node maintenance.')
  if (/^(MySQL 8.4|PostgreSQL 17\+) 目标空库 DSN 文件$/.test(value))
    return value.replace(' 目标空库 DSN 文件', ' DSN file for empty target database')
  if (/^新机 · 领取目录版本 \d+$/.test(value))
    return value.replace('新机 · 领取目录版本', 'New host · Receive catalog revision')
  if (/^目录版本 \d+ · 预览有效至 [\d/: ]+$/.test(value))
    return value.replace('目录版本', 'Catalog revision').replace('预览有效至', 'Preview expires')
  if (/^接收于 [\d/: —]+$/.test(value)) return value.replace('接收于', 'Received')
  if (/^(授权目录|关联线路) · \d+$/.test(value))
    return value.replace('授权目录', 'Authorized profiles').replace('关联线路', 'Linked routes')
  if (/^运行监听 \d+$/.test(value)) return value.replace('运行监听', 'Active listeners')
  if (/^· (TCP|UDP|TCP \+ UDP) · \d+ 个入口$/.test(value))
    return value.replace(/ · (\d+) 个入口$/, ' · Entries $1')
  if (/^以下线路共用已变更的回环端点，其相关监听也会重载并断开会话。.+$/.test(value))
    return value.replace(
      /^[^。]+。/,
      'These routes share the changed loopback endpoint. Their listeners will also reload and disconnect sessions. ',
    )

  if (/^(令牌有效至|上次上报) [\d/: —]+$/.test(value))
    return value.replace('令牌有效至', 'Token expires').replace('上次上报', 'Last report')
  if (
    (m =
      /^管理连接在线 · ([\w.-]+|未报告版本) · 节点配置版本 (\d+)。请在节点详情核对驱动和线路可用性。$/.exec(
        value,
      ))
  )
    return (
      'Connected · ' +
      t(m[1]) +
      ' · Node revision ' +
      m[2] +
      '. Check drivers and route availability in node details.'
    )
  if (/^控制器国内镜像 · v[\d.]+$/.test(value))
    return value.replace('控制器国内镜像', 'Controller mirror in China')
  if (/^业务地址 \S+ 用于转发。请用可信的控制器日志核对以下公钥指纹。$/.test(value))
    return value.replace(
      /^业务地址 (\S+) .+$/,
      'Forwarding address $1. Check this public key fingerprint against trusted controller logs.',
    )
  if (/^输入节点 ID 确认 · [\w.-]+$/.test(value))
    return value.replace('输入节点 ID 确认', 'Enter node ID to confirm')
  if (/^从 .+ 访问$/.test(value)) return value.replace(/^从 (.+) 访问$/, 'Access from $1')
  if (/^已撤销「.+」的接入凭据$/.test(value))
    return value.replace(/^已撤销「(.+)」的接入凭据$/, 'Revoked credentials for $1')
  if (/^(临时回退至|当前选择) [a-f\d:.]+$/i.test(value))
    return value.replace('临时回退至', 'Temporary fallback').replace('当前选择', 'Selected')
  if ((m = /^([a-f\d:.]+) · (已固定|自动|公网候选|本机|暂未检测到|未检测到，无可用回退)$/i.exec(value)))
    return (
      m[1] +
      ' · ' +
      {
        已固定: 'Pinned',
        自动: 'Automatic',
        公网候选: 'Public candidate',
        本机: 'Local',
        暂未检测到: 'Not detected',
        '未检测到，无可用回退': 'Not detected, no fallback',
      }[m[2]]
    )
  if (/^[a-f\d:.]+ · 临时回退，等待 [a-f\d:.]+ 恢复$/i.test(value))
    return value.replace('临时回退，等待', 'Temporary fallback until').replace(' 恢复', ' returns')
  if (/^采样于 [\d/: —]+　/.test(value))
    return value
      .replace('采样于', 'Sampled')
      .replace(
        /网卡地址不代表公网可达。已下发线路仍使用对外地址和上游覆写。$/,
        'Interface addresses do not guarantee public reachability. Deployed routes keep their public addresses and upstream overrides.',
      )
  if (/^故障 \d+ 秒 · 恢复 \d+ 秒$/.test(value))
    return value.replace('故障', 'Failure').replace('恢复', 'Recovery').replaceAll(' 秒', ' s')
  if (/^(A|AAAA) · (已清理旧值|尚无成功记录)$/.test(value)) return value.replace(/[^ ]+$/, t)
  if (/^最近成功同步 · [\d/: —]+$/.test(value)) return value.replace('最近成功同步', 'Last successful sync')

  if (
    (m =
      /^(新增线路|复制线路|修改模板或落地|调整分组|启用线路|停用线路|重启入口|删除线路) · (\d+) \/ (\d+) 条已处理$/.exec(
        value,
      ))
  )
    return t(m[1]) + ' · ' + m[2] + ' / ' + m[3] + ' processed'
  if (
    (m =
      /^(新增线路|复制线路|修改模板或落地|调整分组|启用线路|停用线路|重启入口|删除线路) · (\d+) 条可下发，(\d+) 条失败，(\d+) 条跳过$/.exec(
        value,
      ))
  )
    return t(m[1]) + ' · ' + m[2] + ' ready, ' + m[3] + ' failed, ' + m[4] + ' skipped'
  if (
    (m =
      /^([\d/: —]+) · (新增线路|复制线路|修改模板或落地|调整分组|启用线路|停用线路|重启入口|删除线路) · (\d+) 条 · ([\w.-]+)$/.exec(
        value,
      ))
  )
    return [m[1], t(m[2]), m[3] + ' routes', m[4]].join(' · ')
  if (/^(等待下发|下发中|回退中|成功|失败|已跳过|已取消) \d+$/.test(value)) return value.replace(/^\S+/, t)
  if (/^(仅重试勾选项|按下列顺序执行) · 版本 \d+$/.test(value))
    return value.replace(/^\S+/, t).replace('版本', 'Revision')
  if (/^第 \d+ 轮 · 审核版本 \d+ · 更新于 [\d/: —]+$/.test(value))
    return value
      .replace(/^第 (\d+) 轮/, 'Run $1')
      .replace('审核版本', 'Reviewed revision')
      .replace('更新于', 'Updated')
  if (/^已尝试 \d+ 次( · 作业版本 \d+( · 节点回执 \d+ \/ \d+)?)?$/.test(value))
    return value
      .replace(/^已尝试 (\d+) 次/, 'Attempts $1')
      .replace('作业版本', 'Job revision')
      .replace('节点回执', 'Node acknowledgements')
  if (/^预览重试（\d+）$/.test(value)) return value.replace(/^预览重试（(\d+)）$/, 'Preview retry ($1)')
  if (/^自动 → .+ · [\w.-]+$/.test(value)) return value.replace(/^自动/, 'Automatic')
  if (/^核对路径与变更 · \d+ 个节点$/.test(value))
    return value.replace('核对路径与变更', 'Review paths and changes').replace(' 个节点', ' nodes')
  if (
    (m =
      /^(成功删除的线路不会随其他失败项恢复。|停用后对应线路将断开。|重建入口监听可能中断已有连接。)(需要下发的线路逐条提交，成功项保留。回退完成后才继续下一条。|没有可下发项，确认后仅保存预检记录。)$/.exec(
        value,
      ))
  )
    return t(m[1]) + ' ' + t(m[2])
  if (/^预览有效至 [\d/: —]+。实际端口或线路配置变化后不会按旧预览下发。$/.test(value))
    return value
      .replace('预览有效至', 'Preview expires')
      .replace(/。.+$/, '. Port or route changes invalidate this preview.')
  if (/^ny 线路均停用，不预留端口。已合并 \d+ 条重复规则。$/.test(value))
    return value.replace(/^(.+。)已合并 (\d+) 条重复规则。$/, (_, a, n) => t(a) + ' Merged duplicates: ' + n)

  if (/^\d+(\.\d+)? 秒$/.test(value)) return value.replace(' 秒', ' s')
  if (/^请输入 1–(50|500) Mbit\/s，最多一位小数。$/.test(value))
    return value.replace('请输入', 'Enter').replace('，最多一位小数。', ' with at most one decimal place.')
  if (/^请确认 .+ 已连接、应用成功且已上报监控能力。$/.test(value))
    return value.replace(
      /^请确认 (.+) 已连接、.+$/,
      'Check that $1 is connected, applied the configuration and reported monitoring support.',
    )
  if (/^请为 .+ 核对测速端口。新版默认启用，显式关闭或旧版节点需检查本机设置。$/.test(value))
    return value.replace(
      /^请为 (.+) 核对测速端口。.+$/,
      'Check test ports for $1. Upgrade older nodes or check for a local override.',
    )
  if (/^请为 .+ 设置 HOPAXIS_OBSERVE_PORT，并放行相邻上游来源。$/.test(value))
    return value.replace(
      /^请为 (.+) 设置 HOPAXIS_OBSERVE_PORT，.+$/,
      'Set HOPAXIS_OBSERVE_PORT on $1 and allow the adjacent upstream source.',
    )
  if (/^请为 .+ 设置与业务监听不同的专用测速端口。$/.test(value))
    return value.replace(
      /^请为 (.+) 设置与业务.+$/,
      'Choose a dedicated test port on $1 that differs from the service listener.',
    )
  if (
    /^(固定负载|每方向目标 \d+ 秒) · [\d.]+ Mbit\/s · 每方向 [\d.]+ [KMG]?i?B(（[\d,]+ 包）)? · \d+ 段双向合计 [\d.]+ [KMG]?i?B$/.test(
      value,
    )
  ) {
    return value
      .replace('固定负载', 'Fixed load')
      .replace(/每方向目标 (\d+) 秒/, 'Target $1 s per direction')
      .replace('每方向', 'Per direction')
      .replace(/（([\d,]+) 包）/, ' ($1 packets)')
      .replace(/(\d+) 段双向合计/, (_, n) => n + (n === '1' ? ' segment' : ' segments') + ', both ways')
  }
  if (/^(上传|下载) · [\d.]+–[\d.]+ 秒 · [\d.]+ Mbit\/s$/.test(value))
    return value.replace(/^\S+/, t).replace(' 秒', ' s')
  if (/^(主路径|备用路径 \d+)( · 出口 .+)? · [\d.]+ Mbit\/s · 每方向 [\d.]+ [KMG]?i?B$/.test(value))
    return value
      .replace(/^主路径/, 'Primary path')
      .replace(/^备用路径/, 'Backup path')
      .replace(' · 出口 ', ' · Exit ')
      .replace(/ · 每方向 ([\d.]+ [KMG]?i?B)$/, ' · Per direction $1')
  if (/^· [\d.]+ [KMG]?i?B · [\d.]+ 秒$/.test(value)) return value.replace(' 秒', ' s')
  if (/^· 丢包 [\d.]+% · 抖动 [\d.]+ ms$/.test(value))
    return value.replace('丢包', 'Loss').replace('抖动', 'Jitter')
  if (/^[\d/: —]+ · (配置)?版本 \d+$/.test(value)) return value.replace(/(配置)?版本/, 'Revision')
  if (/^配置版本 \d+$/.test(value)) return value.replace('配置版本', 'Revision')
  if (/^\d+ 天 \d+ 小时$/.test(value)) return value.replace(' 天', ' d').replace(' 小时', ' h')
  if (/^共 [\d.]+ [KMGT]?i?B$/.test(value)) return value.replace('共', 'Total')
  if (/^负载 [\d.]+ \/ [\d.]+ \/ [\d.]+$/.test(value)) return value.replace('负载', 'Load')
  if (/^Traceroute (已找到|未找到) · MTR (已找到|未找到) · 可用内置诊断$/.test(value))
    return value
      .replaceAll('已找到', 'found')
      .replaceAll('未找到', 'missing')
      .replace('可用内置诊断', 'Built-in diagnostics available')
  if (/^Traceroute (已找到|未找到) · MTR (已找到|未找到)（仅检查本机路径）$/.test(value))
    return value
      .replaceAll('已找到', 'found')
      .replaceAll('未找到', 'missing')
      .replace('（仅检查本机路径）', ' (local path check only)')

  if (/^约每 30 秒检查一次 · 最近检查 [\d/: —]+$/.test(value))
    return value.replace('约每 30 秒检查一次 · 最近检查', 'Checked about every 30 seconds · Last check')
  if (/^共 \d+ 条 · 保留全部未解除告警和最近 1,000 条已结束记录$/.test(value))
    return value.replace(
      /^共 (\d+).+$/,
      '$1 records · All open alerts and the last 1,000 closed events are retained',
    )
  if (/^第 \d+ \/ \d+ 页 · 共 \d+ 条$/.test(value))
    return value.replace(/^第 (.+) 页 · 共 (\d+) 条$/, 'Page $1 · $2 records')
  if (/^\d+ (个观察中|个告警中|个恢复中|条未解除)$/.test(value))
    return value
      .replace('个观察中', 'pending')
      .replace('个告警中', 'firing')
      .replace('个恢复中', 'recovering')
      .replace('条未解除', 'open')
  if (/^沉默至 [\d/: —]+$/.test(value)) return value.replace('沉默至', 'Silenced until')
  if (/^开始观察 [\d/: —]+( · 结束 [\d/: —]+)?$/.test(value))
    return value.replace('开始观察', 'Monitoring since').replace('结束', 'Ended')
  if (/^(全部节点|仅选中节点|排除选中节点) · /u.test(value)) return value.replace(/^\S+/, t)
  if (
    (m =
      /^(CPU 使用率|内存使用率|磁盘使用率|下行带宽|上行带宽|双向合计带宽|管理连接离线)( ≥ [\d.]+(?:%| Mbit\/s))? · (?:立即|(\d+) 秒后)触发 · 恢复(?:立即|(\d+) 秒后)解除 · 解除时(不?)推送$/.exec(
        value,
      ))
  ) {
    return (
      t(m[1]) +
      (m[2] || '') +
      ' · Trigger ' +
      (m[3] ? 'after ' + m[3] + ' s' : 'immediately') +
      ' · Resolve ' +
      (m[4] ? 'after ' + m[4] + ' s' : 'immediately') +
      ' · ' +
      (m[5] ? 'No recovery notice' : 'Notify on recovery')
    )
  }
  if (
    /^[\w.-]+ · (CPU 使用率|内存使用率|磁盘使用率|下行带宽|上行带宽|双向合计带宽|管理连接离线)( ≥ [\d.]+(?:%| Mbit\/s))?( · 触发值 [\d.]+(?:%| Mbit\/s))?$/.test(
      value,
    )
  )
    return value
      .replace(/CPU 使用率|内存使用率|磁盘使用率|下行带宽|上行带宽|双向合计带宽|管理连接离线/, t)
      .replace('触发值', 'Triggered at')
  if (/^(插件设置|数据资源|编辑记录|新增记录|删除记录|清理数据) · .+$/u.test(value))
    return value.replace(/^\S+/, t)
  if (/^默认保留，重新安装时恢复。勾选后将永久删除 \d+ 项设置和 \d+ 条记录。$/.test(value))
    return value.replace(
      /^.+删除 (\d+) 项设置和 (\d+) 条记录。$/,
      'Data is kept for reinstallation by default. Selecting this permanently deletes $1 settings and $2 records.',
    )
  if (/^已保留 v[\d.]+ 数据 · \d+ 项设置 · \d+ 条记录$/.test(value))
    return value
      .replace('已保留', 'Retained')
      .replace(' 数据', ' data')
      .replace(' 项设置', ' settings')
      .replace(' 条记录', ' records')
  if (/^-?\d+ 至 -?\d+$/.test(value)) return value.replace(' 至 ', ' to ')
  if (/^库存上限 (?:\d+|不限) · .+ → .+$/.test(value))
    return value.replace(/^库存上限 (\d+|不限) · /, (_, n) => t('库存上限') + ' ' + t(n) + ' · ')
  if (/^(不限|\d+) → (不限|\d+)$/.test(value)) return value.replaceAll('不限', 'Unlimited')
  if (/^(将停用|将恢复|跳过) \d+$/.test(value)) return value.replace(/^\S+/, t)
  if (/^(跳过原因|线路及操作) · \d+$/.test(value)) return value.replace(/^\S+/, t)
  if (/^名单版本 \d+ · 下发 \d+ 条 · 跳过 \d+ 条$/.test(value))
    return value
      .replace('名单版本', 'List revision')
      .replace('下发', 'Deployed')
      .replace('跳过', 'Skipped')
      .replaceAll(' 条', '')
  return value
}
