// Literal interface text only. Customer-provided values stay in their original language.
export const v24English = {
  // Setup and database maintenance
  '测试空库、迁移运行主库或恢复同一控制器的加密快照。':
    'Check an empty database, migrate the primary database or restore an encrypted snapshot from this controller.',
  当前控制器: 'Current controller',
  连接配置: 'Connection profile',
  本机数据库: 'Local database',
  正常: 'Healthy',
  检查耗时: 'Check duration',
  复制脱敏支持信息: 'Copy redacted diagnostics',
  '仅包含版本、引擎、检查状态和任务进度':
    'Only the version, engine, check status and task progress are included',
  初始化向导: 'Setup wizard',
  测试与切换: 'Test and switch',
  导出加密备份: 'Export encrypted backup',
  恢复备份: 'Restore backup',
  任务与回执: 'Tasks and receipts',
  '暂无主库切换或备份任务。': 'No database switches or backups yet.',
  准备空库: 'Prepare an empty database',
  '首次设置可继续使用当前库。若选择迁移，系统会把管理员身份、应用选择、节点与账单一起复制到空库。SQLite 在本机自动创建新文件。':
    'Keep the current database during setup or migrate administrator identities, app selections, nodes and billing records to an empty database. SQLite creates a local file automatically.',
  '外库使用直连的专用可写库。将连接文件放入控制器数据目录下的':
    'Use a dedicated writable database with a direct connection. Store the connection file in the controller data directory under ',
  '，目录权限 0700，文件权限 0600。示例文件名为':
    '. Set the directory mode to 0700 and the file mode to 0600. Example filenames include ',
  或: ' or ',
  '。远端连接必须验证 TLS 证书。': '. Remote connections must verify TLS certificates.',
  '测试只核对外库连接、版本、写锁与空库条件。批准后才会建表和停写，任何已有业务表都不会被覆盖。':
    'The test checks the connection, version, write lock and empty database. Table creation and write suspension require approval. Existing business tables are never overwritten.',
  切换或恢复中断时怎么办: 'If a switch or restore is interrupted',
  '复制校验失败会恢复原写入端，外库可能已建表，请另备空库。进入切换后如启动中断，保留数据目录、原连接设置和目标凭据。核对唯一写入端后重启原服务，系统会读取 controller.db.switch 继续核对，切勿手动删除绑定记录。':
    'If copy verification fails, the original writer resumes. Prepare another empty database because tables may already exist on the target. If startup fails during a switch, keep the data directory, original connection settings and target credentials. Confirm that only one writer is active and restart the original service. It will use controller.db.switch to resume verification. Do not delete the binding manually.',
  '切换前的加密快照保存在 database-history 的任务目录下。单独保管 update-backup.key。对照回执核实节点执行版本、撤销记录、余额、订单和流量。':
    'The task directory in database-history holds the encrypted snapshot taken before the switch. Store update-backup.key separately. Check node revisions, revocations, balances, orders and traffic against the receipt.',
  '1 / 3　选择主库': '1 / 3　Choose the primary database',
  'SQLite · 本机主库': 'SQLite · Local primary database',
  连接正常: 'Connected',
  已登记节点: 'Enrolled nodes',
  数据来源: 'Data source',
  '使用现有数据 · 保留当前运行库及身份': 'Keep the current database, data and identities',
  '新空库 · SQLite（本机）': 'New empty database · SQLite (local)',
  从同一控制器的加密快照恢复: 'Restore an encrypted snapshot from this controller',
  从其他面板核验并合并: 'Verify and merge another controller',
  整机迁移与接管验收: 'Migrate and verify handoff',
  '选择新空库会先测试连接，再备份、复制和逐表核验。切换后请重新登录，核对回执再继续。选择其他面板时可先预览冲突。':
    'A new database is tested first. Data is then backed up, copied and verified table by table. Sign in again after the switch and check the receipt before continuing. For another controller, preview conflicts first.',
  '如何添加 MySQL 或 PostgreSQL': 'How to add MySQL or PostgreSQL',
  '在数据目录建立 0700 的 database-targets，提供 0600 的 main.mysql.dsn 或 main.postgres.dsn。外库须为空，远端连接必须验证 TLS。准备好后重新打开向导。':
    'Create database-targets in the data directory with mode 0700. Add main.mysql.dsn or main.postgres.dsn with mode 0600. The external database must be empty. Verify TLS on remote connections. Reopen the wizard when ready.',
  '要沿用已有外库，请在部署时绑定原安装标识与专用连接文件。切勿删除绑定、覆盖非空库或同时启动两个写入端。':
    'To reuse an external database, bind the original installation ID and dedicated connection file during deployment. Never delete the binding, overwrite a populated database or start two writers at once.',
  检查并继续: 'Check and continue',
  '2 / 3　选配应用': '2 / 3　Choose apps',
  前往应用中心: 'Open App center',
  '本步不会停用现有应用，也不会开启公开注册或支付。应用保存后即生效，退出向导会保留已完成的操作。':
    'This step keeps existing apps enabled and does not enable public registration or payments. Saved choices take effect immediately and persist if you leave the wizard.',
  保存选择并继续: 'Save and continue',
  '3 / 3　建立主管理员': '3 / 3　Set up the primary administrator',
  账号: 'Account',
  已核验主库: 'Verified primary database',
  已启用应用: 'Enabled apps',
  '请用安装时领取的初始口令复核身份。设置新密码后，原口令和已有管理会话失效。':
    'Verify your identity with the initial password from installation. Setting a new password invalidates the original password and all existing administrator sessions.',
  新主管理员密码: 'New primary administrator password',
  '12 至 72 字节，不得与原口令相同。': 'Use 12–72 bytes and choose a different password.',
  再次输入新密码: 'Repeat new password',
  当前主管理员密码: 'Current primary administrator password',
  '已核对运行主库和应用，确认改密并重新登录':
    'I reviewed the primary database and apps and agree to change the password and sign in again',
  '请另行清理安装时保存的旧口令文件。控制器不会改写挂载的密码文件。':
    'Remove old password files saved during installation separately. The controller will leave mounted password files untouched.',
  设置密码并完成: 'Set password and finish',
  复制并切换主库: 'Copy and switch primary database',
  选择目标库: 'Choose the target database',
  'SQLite · 新建本机库': 'SQLite · Create a local database',
  '尚未发现外库连接文件。请按页面说明在主机准备连接文件并刷新。':
    'No external connection files found. Prepare a connection file on the host as directed and refresh.',
  '测试不会切换当前主库。外库目标必须为空，连接文件仅在服务器读取。':
    'Testing keeps the active database unchanged. External targets must be empty. Only the server reads the connection file.',
  测试空库: 'Test empty database',
  从备份恢复并切换: 'Restore and switch to backup',
  本页导出的主库快照: 'Primary database snapshot exported here',
  '最大 2 GiB，仅支持当前控制器的加密主库快照。':
    'Up to 2 GiB. Only encrypted primary snapshots from this controller are supported.',
  '另行保管的密文 SHA-256': 'Ciphertext SHA-256 stored separately',
  核对备份范围: 'Review backup scope',
  当前主库: 'Current primary database',
  批准有效期至: 'Approval expires',
  当前控制器公钥指纹: 'Current controller public key fingerprint',
  '导出时会暂停控制器写入，快照含管理私钥和业务凭据。请使用独立的随机口令并另行保管。':
    'Export pauses controller writes. The snapshot includes the administrator private key and service credentials. Use a separate random passphrase and store it separately.',
  独立备份口令: 'Separate backup passphrase',
  '16 至 1024 字节，不得与管理密码相同。':
    'Use 16–1024 bytes and a passphrase different from the administrator password.',
  确认备份口令: 'Confirm backup passphrase',
  主管理员密码: 'Primary administrator password',
  '已妥善保管独立口令，批准导出': 'I have stored the separate passphrase securely and approve this export',
  '新控制器已就绪。请核对主库、选配应用并设置主管理员密码。':
    'Your controller is ready. Check the primary database, choose apps and set the primary administrator password.',
  首次设置: 'Initial setup',
  仅核心转发: 'Core forwarding only',
  '勾选后将立即安装并启用随附应用和依赖。留空可保留当前设置。':
    'Selected bundled apps and their dependencies will be installed and enabled immediately. Leave all unchecked to keep your current settings.',
  '3 / 3　核对主管理员': '3 / 3　Review primary administrator',
  更换密码并完成: 'Change password and finish',
  保留密码并完成: 'Keep password and finish',
  '这是已初始化的控制器。已有数据、身份和验证器会保留。无需改密时可直接完成。':
    'This controller is already set up. Existing data, identities and authenticators will be retained. You can finish without changing the password.',
  空库检查通过: 'Empty database verified',
  '当前控制器不支持自动重开，不能切换。': 'Switching requires automatic restart support on this controller.',
  '当前服务未接入自动重开功能，仅可检查目标与导出。':
    'Automatic restart is unavailable. You can only check a target or export a backup.',
  '批准后会暂停控制器写入，生成本机加密快照，复制并核对各表。成功后原库停用，面板按原地址重开，请重新登录。':
    'Approval pauses writes, creates a local encrypted snapshot, then copies and verifies each table. After success, the old database is deactivated. Sign in again at the same address.',
  '恢复将回到备份时的业务状态。请先停止外部写入，另行核对后续付款、授权与流量。保留当前主管理员密码、两步验证和 API 密钥清单，客户需重新登录。':
    'Stop external writes first. Reconcile payments, access changes and usage since the backup. The current primary admin password, two-step verification and API key list are kept. Customers must sign in again.',
  '已核对密文 SHA-256': 'Verified ciphertext SHA-256',
  原备份口令: 'Original backup passphrase',
  新动态码或未用恢复码: 'Fresh one-time code or unused recovery code',
  '已核对目标和停写影响，批准复制并切换主库':
    'I reviewed the target and write pause and approve copying and switching the primary database',
  '已核对目标和停写影响，批准从备份恢复并切换':
    'I reviewed the target and write pause and approve restoring and switching to the backup',
  '正在检查主库…': 'Checking primary database…',
  '正在读取任务…': 'Loading task…',
  '主库任务执行中。请保留此页查看进度。':
    'A database task is running. Keep this page open to monitor progress.',
  部署环境: 'Deployment environment',
  等待其他请求结束: 'Waiting for other requests',
  检查备份口令与完整性: 'Checking backup passphrase and integrity',
  加密并回读当前主库: 'Encrypting and verifying current database',
  锁定空库并创建表: 'Locking empty database and creating tables',
  复制并逐表回读: 'Copying and verifying each table',
  核对身份与切换记录: 'Checking identities and switch records',
  '正在重开控制器，请稍后重新登录': 'Restarting controller. Sign in again shortly.',
  备份可下载: 'Backup ready',
  切换完成: 'Switch complete',
  下载加密快照: 'Download encrypted snapshot',
  '切换前快照 SHA-256': 'Pre-switch snapshot SHA-256',
  '密文 SHA-256': 'Ciphertext SHA-256',
  '请将下方密文摘要与独立口令分开保管。同一会话可在任务开始后一小时内下载本次备份，启动下一次任务前请先保存。':
    'Store the ciphertext hash separately from the passphrase. Download the backup in this session within one hour of starting the task and before starting another task.',
  '连接中断。请等待服务重开后刷新，核对任务回执，勿重复提交。':
    'Connection lost. Wait for the service to restart and refresh to verify the task receipt. Do not resubmit.',
  '管理地址与 HTTPS': 'Management address and HTTPS',
  版本管理: 'Version management',
  '使用验证器动态码保护控制台和管理员密码登录。用户中心的验证器单独设置。':
    'Protect console and administrator password logins with an authenticator code. The user center has its own authenticator settings.',
  // Panel access
  当前公开地址: 'Current public address',
  随访问地址: 'Use the access address',
  当前监听端口: 'Current listening port',
  证书到期: 'Certificate expiration',
  '节点使用的公开地址（含公网端口）': 'Public address for nodes (include the public port)',
  控制器实际监听端口: 'Controller listening port',
  '仅可选用本机授权的入口。公开地址可通过四层转发映射到监听端口。更改不会修改防火墙、Docker 映射或节点启动参数。':
    'Choose a locally authorized entry. Layer 4 forwarding can map the public address to the listening port. This does not change firewall rules, Docker mappings or node startup options.',
  如何授权其他地址与端口: 'Authorize other addresses and ports',
  '在控制器环境变量 HOPAXIS_MANAGEMENT_ORIGINS 中加入完整的 HTTPS 根地址，包含公网端口。通过 HOPAXIS_PANEL_PORTS 增加允许监听的 1024 至 65535 端口。多项用英文逗号分隔，重启生效。':
    'Add full HTTPS origins including public ports to HOPAXIS_MANAGEMENT_ORIGINS on the controller. Add allowed listening ports from 1024 to 65535 to HOPAXIS_PANEL_PORTS. Separate entries with commas and restart to apply.',
  '控制器沿用原绑定 IP。在变更前先验证路由、端口映射与证书信任，并确保可从主机恢复。请同时保留原启动配置和证书以备降级。':
    'The controller retains its bind IP. Verify routing, port mappings, certificate trust and host recovery access first. Keep the original startup settings and certificate for rollback.',
  服务器证书: 'Server certificate',
  沿用当前证书: 'Keep current certificate',
  '自签 · 使用现有管理 CA 和内置服务器密钥': 'Self-signed · Use the management CA and built-in server key',
  '选择本机 PEM 文件': 'Choose local PEM files',
  '粘贴 PEM 文本': 'Paste PEM text',
  未加密私钥文件: 'Unencrypted private key file',
  '证书链 PEM': 'Certificate chain PEM',
  '未加密私钥 PEM': 'Unencrypted private key PEM',
  '每项最多 64 KiB，叶证书在前。签发方须受系统或本机信任。客户端证书的管理根保持不变。':
    'Up to 64 KiB each. Put the leaf certificate first. The system or local host must trust the issuer. The management root for client certificates stays the same.',
  查看当前指纹: 'View current fingerprints',
  当前证书: 'Current certificate',
  签发者: 'Issuer',
  有效期至: 'Valid until',
  '证书 SHA-256': 'Certificate SHA-256',
  // Customer profiles and access
  客户资料与头像额度: 'Customer profile and avatar quota',
  '更换登录邮箱后，账户 ID 保持不变。': 'Your account ID stays the same when you change your email.',
  '🌱 新芽': '🌱 Sprout',
  显示名: 'Display name',
  '显示名和展示备注对本人及管理员可见，不影响登录邮箱。':
    'The customer and administrator can see the display name and note. The sign-in email stays the same.',
  展示备注: 'Profile note',
  '请勿填写密码、令牌等敏感信息。': 'Keep passwords, tokens and other sensitive data out of this field.',
  更换头像: 'Change avatar',
  保留当前头像: 'Keep current avatar',
  随机换一个预设头像: 'Choose a random preset',
  '🌙 月牙': '🌙 Crescent',
  '🐳 蓝鲸': '🐳 Blue whale',
  '🦊 赤狐': '🦊 Red fox',
  '🌻 向日葵': '🌻 Sunflower',
  '🪐 星环': '🪐 Saturn',
  '🦉 林鸮': '🦉 Owl',
  '🍁 枫叶': '🍁 Maple leaf',
  上传图片: 'Upload image',
  头像文件: 'Avatar file',
  'PNG 或 JPEG，最多 128 KiB，宽高均不超过 256 像素。转为 PNG 后也须符合大小限制。':
    'PNG or JPEG, up to 128 KiB and 256 × 256 pixels. The converted PNG must also fit the size limit.',
  每日上传上限: 'Daily upload limit',
  '0 关闭上传，最多 20 次。修改额度不重置已用次数。':
    'Set 0 to disable uploads or allow up to 20. Changes preserve the existing count.',
  保存资料: 'Save profile',
  个人资料: 'Profile',
  已上传的头像: 'Uploaded avatar',
  '上传已关闭，仍可选用预设头像。': 'Uploads are disabled. You can still choose a preset.',
  资料已保存: 'Profile saved',
  管理身份与账户恢复: 'Administrator access and account recovery',
  客户邮箱: 'Customer email',
  客户两步验证: 'Customer two-factor authentication',
  关联管理员: 'Linked administrator',
  授予管理身份: 'Grant administrator access',
  重设客户密码: 'Reset customer password',
  清退客户: 'Offboard customer',
  撤销管理身份: 'Revoke administrator access',
  移除客户两步验证: 'Remove customer two-factor authentication',
  永久销户: 'Delete account permanently',
  子管理员名: 'Sub-administrator username',
  '小写字母开头，可含数字、下划线或短横线。':
    'Start with a lowercase letter. Digits, underscores and hyphens are allowed.',
  独立角色: 'Separate role',
  '运行观察员 · 线路、监控与用量': 'Operations observer · Routes, monitoring and usage',
  '审计员 · 作业与操作记录': 'Auditor · Jobs and audit log',
  客户新密码: 'New customer password',
  '12–72 字节': '12–72 bytes',
  输入目标邮箱确认永久删除: 'Enter the customer email to confirm permanent deletion',
  操作原因: 'Reason',
  '将记入审计，请勿填写凭据。': 'The audit log records this reason. Omit credentials.',
  管理员动态码或恢复码: 'Administrator one-time code or recovery code',
  '已启用管理员两步验证时必填。': 'Required if administrator two-factor authentication is enabled.',
  已核对目标客户及操作影响: 'I checked the customer and reviewed the impact',
  '生成独立管理账号、随机密码和验证器密钥。仅允许只读角色。请核实客户身份，并分别安全交付凭据。':
    'Create a separate administrator account with a random password and authenticator key. Only read-only roles are allowed. Verify the customer and deliver the credentials separately through secure channels.',
  '删除关联的子管理员账号并撤销其全部会话。客户本人的门户登录和订阅保持不变。':
    'Delete the linked sub-administrator account and revoke its sessions. The customer retains portal access and subscriptions.',
  '请先独立核对客户身份。所有门户会话将失效，现有两步验证和第三方绑定保留。':
    'Verify the customer independently first. All portal sessions will end. Two-factor authentication and linked accounts remain in place.',
  '请先独立核对客户身份。客户验证器和恢复码立即失效，所有门户会话退出。请提醒客户重新绑定验证器。':
    'Verify the customer independently first. This invalidates the authenticator and recovery codes and signs out all portal sessions. Remind the customer to set up an authenticator again.',
  '禁止登录，注销门户和支持会话，撤销关联的管理身份。余额、账单、订阅、线路及验证方式保留。请单独核对服务和自动续费。':
    'Block sign-in, end portal and support sessions and revoke linked administrator access. Keep balances, bills, subscriptions, routes and authentication methods. Check services and automatic renewals separately.',
  '永久删除客户、头像、资料、第三方登录和验证器。仅限已停用、零余额且无业务依赖的账户，无法撤销。':
    'Permanently delete the customer, avatar, profile, third-party sign-ins and authenticator. Only disabled accounts with zero balance and no service dependencies qualify. This cannot be undone.',
  单独发送邮件: 'Email customer',
  预览邮件: 'Preview email',
  '自定义标题将作为邮件主题。仅发送纯文本，24 小时内相同内容只提交一次。':
    'The title becomes the subject. Only plain text is sent. Identical content is submitted once per 24 hours.',
  正文标题: 'Message title',
  确认发送邮件: 'Confirm email',
  发送至已验证邮箱: 'Send to verified email',
  '仅发送给此客户，提交后无法撤回。请勿发送密码或验证码。':
    'Only this customer receives the message. It cannot be recalled. Do not send passwords or verification codes.',
  已创建独立子管理员: 'Separate administrator created',
  '仅本次显示。请分别通过安全渠道交付密码和独立验证器密钥，首次登录后请立即改密。':
    'Shown once. Deliver the password and authenticator key separately over secure channels. Change the password immediately after signing in.',
  初始管理密码: 'Initial administrator password',
  '验证器密钥（6 位，30 秒）': 'Authenticator key (6 digits, 30 seconds)',
  // Tickets and store
  资料与头像: 'Profile and avatar',
  发送邮件: 'Send email',
  附件配额: 'Attachment quotas',
  已解决: 'Resolved',
  更新早于: 'Updated before',
  '关闭后暂停全部上传与下载，保留旧文件。':
    'Disabling attachments stops uploads and downloads but keeps existing files.',
  允许内部备注附件: 'Allow internal note attachments',
  '仅主管理员可上传和下载，计入所属工单和账户。关闭后暂停备注附件上传和下载。':
    'Only the primary administrator can upload or download these files. They count toward ticket and account limits. Disabling this option suspends both operations.',
  '每单件数（1–20）': 'Files per ticket (1–20)',
  '每单 MiB（1–20）': 'MiB per ticket (1–20)',
  '每账户 MiB（1–64）': 'MiB per account (1–64)',
  '全站 MiB（1–128）': 'Site total in MiB (1–128)',
  '关闭后停止用户新购、续费、套餐兑换、加量和按量新申请，不影响已发放的权益与原订单结算。':
    'Closing the store stops purchases, renewals, plan redemptions, add-ons and new metered requests. Existing benefits and order settlement continue.',
  '关闭后停止授权，后台逐批暂停独立线路及自助按量规则。节点停服前的流量仍结算。重新启用后按余额和权限恢复。':
    'Disabling metered billing stops new authorizations and pauses dedicated and self-service metered routes in batches. Usage before shutdown is still billed. Re-enabling restores eligible services based on balance and permissions.',
  '拖动商品可调整顺序。手机或键盘操作可用上移、下移。未上架和未获授权的商品仍受原有销售限制。':
    'Drag products to reorder them or use Move up and Move down on mobile or with a keyboard. Listing and access restrictions still apply.',
  订阅套餐: 'Subscription plans',
  开发者公告: 'Developer announcements',
  '未订阅。可在本机预置 HOPAXIS_DEVELOPER_PUBLIC_KEY 和离线公告文件。':
    'No subscription. Configure HOPAXIS_DEVELOPER_PUBLIC_KEY and an offline announcement file locally.',
  导入签名文件: 'Import signed file',
  导入开发者公告: 'Import developer announcement',
  验签并导入: 'Verify and import',
  '仅接受本机预置公钥签发的更高修订，文件最大 48 KiB。':
    'Only newer revisions verified with the locally configured public key are accepted. Maximum file size is 48 KiB.',
  '签名公告 JSON': 'Signed announcement JSON',
  '公告源校验失败或修订过旧，仅显示已有且验签通过的内容。':
    'Source verification failed or the revision is outdated. Only previously verified content is shown.',
  查找客户: 'Find customers',
  // Directory and products
  '账户 ID、显示名、备注或邮箱': 'Account ID, display name, note or email',
  查看已选: 'View selection',
  '没有匹配的客户，请更换关键词。': 'No matching customers. Try another search.',
  查找并更换客户: 'Find and change customer',
  搜索与跨页选择: 'Search and select across pages',
  '已选账户 ID，可复制': 'Selected account IDs ready to copy',
  '已选账户 ID': 'Selected account IDs',
  取消选择: 'Deselect',
  收起已选: 'Hide selection',
  '正在查找…': 'Searching…',
  '购买后获得自助名额。用户创建规则时才开放入口，默认速率与流量由各入口共享，可单独选择速率分配。':
    'Purchasing grants self-service slots. Entries open when customers create rules. Entries share rate and traffic limits by default. You can choose how rates are allocated.',
  '在线直付等待时间（分钟）': 'Direct payment timeout (minutes)',
  '留空按 30 分钟，0 表示不自动关闭。未付订单会持续预占库存、端口和优惠，支付渠道的入口仍可能提前失效。':
    'Leave blank for 30 minutes or enter 0 to keep orders open. Unpaid orders reserve stock, ports and discounts. The payment link may expire sooner.',
  上下行及动态速率分配: 'Upload, download and dynamic rate allocation',
  '默认 · 固定订阅每入口，自助权益共享': 'Default · Per entry for fixed plans, shared for self-service',
  每条规则的每个入口: 'Each entry of each rule',
  当前权益的启用入口均分: 'Split evenly among active entries for this entitlement',
  商品动态限速: 'Dynamic product rate limits',
  按实际双向流量触发: 'Trigger on actual traffic in both directions',
  '最短限速时间（秒）': 'Minimum throttling time (seconds)',
  '需开启入口计量。均分模式按启用入口数平分触发值、临时上限和解除值，各入口独立计时。触发后达到最短限速时间且完整窗口均速不高于解除值才恢复。独立限额与账户策略同时生效。':
    'Requires entry metering. Shared mode divides the trigger, temporary cap and release threshold among active entries. Each entry has its own timer. Rates return to normal after the minimum duration when the full-window average is at or below the release threshold. Individual limits and account policies apply together.',
  '双向合计 ×2（倍率设为 2）': 'Both directions ×2 (set multiplier to 2)',
  // Forwarding groups
  '限制填 0 表示不限。固定套餐由管理员分配独立线路。自助权益按授权共享额度，速率按所选分配方式执行。':
    'Enter 0 for unlimited. Administrators allocate dedicated routes for fixed plans. Self-service rules share the authorized quota and use the selected rate allocation.',
  '先选公共入口，再按流向添加各段。可以拖动同一成员的转发段调整顺序。每个内部监听只允许相邻上游登记的出口 IP。':
    'Choose the common entry, then add stages in order. Drag stages within a member to reorder them. Each internal listener accepts only the registered exit IP of its immediate upstream.',
  '例如 直连或固定双跳': 'For example, direct or fixed two-hop',
  '每个端口只填写一次。所有成员复用同一落地，内部端口由系统分配。':
    'Enter each port once. Members share the same destination. The system assigns internal ports.',
  '上传 Mbit/s': 'Upload Mbit/s',
  '下载 Mbit/s': 'Download Mbit/s',
  '默认手动。开启后，控制器定时核对持续故障和恢复时间，只有已确认的成员可接替。':
    'Manual by default. When enabled, the controller checks how long failures and recoveries last. Only verified members can take over.',
  '另需最近的 TCPing 成功记录': 'Also require a recent successful TCPing',
  '另需最近的 Ping 成功记录': 'Also require a recent successful Ping',
  '额外检查使用各段已授权的监控记录，不会自行探测新地址。缺少样本时不选该成员。':
    'Extra checks use authorized monitoring records for each stage. They never probe new addresses. Members without samples are skipped.',
  业务落地: 'Service destination',
  '正在核对路径…': 'Checking paths…',
  删除组: 'Delete group',
  查看作业: 'View job',
  首选: 'Preferred',
  // Operations
  待核实: 'Needs review',
  '统一筛选最近 35 天的入口用量、来源地域、主机事件和实收。':
    'Filter entry traffic, source regions, host events and payments received over the last 35 days.',
  '用户 ID 或完整邮箱': 'User ID or full email',
  全部用户: 'All users',
  '按显示名、备注或 ID 查找': 'Search by display name, note or ID',
  刷新频率: 'Refresh interval',
  '1 分钟': '1 minute',
  刷新总览: 'Refresh overview',
  '按 UTC 日统计 · 点选日期查看当天': 'Daily totals in UTC · Select a day for details',
  每日收发明细: 'Daily traffic breakdown',
  按币种实收: 'Payments by currency',
  '仅含已结算的真实支付，按收款日归集，未折算汇率。':
    'Settled payments only, grouped by receipt date without currency conversion.',
  所选范围暂无记录: 'No records in this range',
  用户流量排行: 'Top users by traffic',
  线路流量排行: 'Top routes by traffic',
  来源地域: 'Source regions',
  来源采集未授权或未启用: 'Source collection is unauthorized or disabled',
  当前管理状态与所选日期的入口用量: 'Current management status and entry usage for the selected dates',
  管理连接与告警事件: 'Management connections and alerts',
  '最多显示最近 100 条，按用户筛选时只列当天有该用户计量记录的主机。':
    'Up to 100 recent events. Filtering by user includes only hosts with metered traffic for that user on the day.',
  '需启用用户、经营及支付应用。': 'Enable the user, business and payment apps.',
  收入构成: 'Revenue breakdown',
  收款渠道: 'Payment channels',
  每日实收: 'Daily receipts',
  通知应用未启用: 'Notifications app disabled',
  '最近 72 小时': 'Last 72 hours',
  负载: 'Load',
  '来源统计仅保存在内存中。重启控制器、停用应用或授权到期都会停止采集并清空记录。用户态入口统计新 TCP 连接与 UDP，内核入口仅统计获本机许可的连接跟踪差值。均不可计费。':
    'Source statistics are held in memory only. Restarting the controller, disabling the app or reaching authorization expiry stops collection and clears records. User-space entries count new TCP connections and UDP traffic. Kernel entries count only locally authorized connection-tracking changes. Neither is used for billing.',
  主机分组: 'Host group',
  分组与排序: 'Groups and order',
  清单布局: 'Inventory layout',
  通知矩阵: 'Notification matrix',
  // Bot delivery and monitoring
  '切换 Telegram 入站方式': 'Change Telegram delivery mode',
  长轮询: 'Long polling',
  本机停止: 'Stop locally',
  'Webhook 会覆盖现有回调，长轮询会删除回调并保留待收消息。本机停止仅拒收，不改远端。先核实机器人专供本站使用。':
    'Webhook replaces the existing callback. Long polling removes it and keeps pending messages. Stopping locally rejects messages without changing the remote settings. Verify that the bot is dedicated to this site.',
  验证管理员身份: 'Verify administrator identity',
  确认切换: 'Confirm switch',
  在线核对机器人身份与回调: 'Verify bot identity and callback online',
  确认自检: 'Confirm check',
  '将请求 getMe 和 getWebhookInfo，不发送测试消息。':
    'This requests getMe and getWebhookInfo without sending a test message.',
  'Telegram 自检结果': 'Telegram check results',
  待收消息: 'Pending messages',
  消息与按钮: 'Messages and buttons',
  回调: 'Callback',
  最近错误: 'Last error',
  '如需在面板录入网址，可另在许可中配置 managed_https，将服务 ID、固定公网地址和专用健康路径前缀绑定到当前节点已应用的自管直连服务。请仅授权无敏感内容的只读子目录。':
    'To enter URLs in the console, configure managed_https in the authorization. Bind the service ID, fixed public address and dedicated health path prefix to a self-managed direct service already deployed on this node. Authorize only read-only subdirectories without sensitive content.',
  '按日历史（天）': 'Daily history (days)',
  '默认 0 表示关闭。独立保存来源 IP、线路与账户的 UTC 日汇总，最多 90 天。':
    'Set 0 to disable (default). Retain separate daily UTC totals by source IP, route and account for up to 90 days.',
  '采集授权期限（小时）': 'Collection authorization (hours)',
  '按 UTC 整点到期并清空。活动授权只能缩短，到期后需再次确认。':
    'Expires and clears data on the UTC hour. Active authorizations can only be shortened. Confirm again after expiration.',
  允许已获主机许可的内核入口统计: 'Include locally authorized kernel entries',
  '仅适用 Linux 连接跟踪。撤销此项同时清空已有统计。':
    'Linux connection tracking only. Revoking this option also clears existing statistics.',
  // Host inventory
  主机分组与排序: 'Host groups and order',
  '同一主机可加入多个分组。删除分组会保留主机，顺序仅作用于当前清单。':
    'A host can belong to several groups. Removing a group keeps its hosts. This order applies only to the current inventory.',
  当前分组: 'Current group',
  全部主机: 'All hosts',
  置顶: 'Move to top',
  置底: 'Move to bottom',
  保存清单: 'Save inventory',
  修改组名: 'Rename group',
  分组前移: 'Move group up',
  分组后移: 'Move group down',
  移除分组: 'Remove group',
  移出组: 'Remove from group',
  可添加主机: 'Available hosts',
  加入组: 'Add to group',
  主机清单布局: 'Host inventory layout',
  展示方式: 'View',
  卡片密度: 'Card density',
  紧凑: 'Compact',
  标准: 'Standard',
  宽松: 'Spacious',
  '主机名始终显示。调整列宽（84 至 600 像素）、顺序和显示项，同步至登录此账户的设备。':
    'Host names are always visible. Column widths (84–600 px), order and visibility sync across devices signed into this account.',
  国家或地区: 'Country or region',
  管理状态: 'Management status',
  网卡收发: 'Interface traffic',
  '负载 (1 分钟)': 'Load (1 min)',
  驱动: 'Driver',
  限速: 'Rate limit',
  恢复主题默认: 'Restore theme defaults',
  保存到账户: 'Save to account',
  主机通知矩阵: 'Host notification matrix',
  推送管理上下线通知: 'Send management connection notifications',
  '关闭后保留事件和故障切换，清除待重试的上下线推送。':
    'Disabling keeps events and failover but clears connection notification retries.',
  离线与恢复: 'Offline and recovery',
  仅离线: 'Offline only',
  '默认跟随已启用渠道。恢复仅在对应离线已送达且规则允许时推送。切换主机前请保存当前更改。':
    'Enabled channels are used by default. Recovery is sent only after the offline alert was delivered and if the rule permits. Save changes before switching hosts.',
  保存当前主机: 'Save current host',
  'https://主机:端口': 'https://host:port',
  管理上线: 'Management connected',
  管理离线: 'Management disconnected',
  修正国家或地区: 'Correct country or region',
  管理上下线通知: 'Management connection notifications',
  已保存主机清单: 'Host inventory saved',
  已同步主机清单布局: 'Host inventory layout synced',
  已保存主机通知设置: 'Host notification settings saved',
  '仅修正主机清单标记，不影响来源地域、访问控制或 DNS。':
    'This only changes the inventory label. Source regions, access control and DNS stay the same.',
  保存标记: 'Save label',
  // Customer portal
  '此分组暂无主机。打开“分组与排序”添加成员。':
    'No hosts in this group. Open Groups and order to add members.',
  已收藏: 'Starred',
  规则类型: 'Rule type',
  自助: 'Self-service',
  管理员代建: 'Created by administrator',
  固定订阅: 'Fixed subscription',
  '对外入口（精确匹配）': 'Public entry (exact match)',
  批量收藏: 'Star in bulk',
  '清除筛选后可在分类内拖动序号，或点击序号移到任意页。收藏只改变个人目录。':
    'Clear filters to drag positions within a category or click a position to move across pages. Stars affect only your directory.',
  分类手工排序: 'Manual order by category',
  返回规则操作: 'Back to rule actions',
  加入收藏: 'Add star',
  取消收藏: 'Remove star',
  我的网络: 'My network',
  '采集 3 次': 'Take 3 samples',
  '面板看到的连接地址 ·': 'Connection address seen by the controller ·',
  '通过代理访问时，地址可能属于代理。此地址不会自动获得测速权限。':
    'When using a proxy, this may be the proxy address. It is not automatically authorized for speed tests.',
  '包含服务器响应时间，仅保留在本页。': 'Includes server response time. Stored only on this page.',
  // Updates
  正式版历史与兼容对照: 'Release history and compatibility',
  比较版本: 'Compare versions',
  '控制器和节点共用正式版号，各自在本机核验发布制品。v2.2.0 之前的版本需离线处理。':
    'Controllers and nodes use the same release numbers and verify artifacts locally. Handle versions before v2.2.0 offline.',
  '本机禁止回源，请按已核验的正式版本号对照。':
    'Remote lookup is disabled. Enter verified release numbers to compare.',
  控制器目标版本: 'Target controller version',
  节点目标版本: 'Target node version',
  选为控制器: 'Use for controller',
  选为节点: 'Use for node',
  回退影响: 'Rollback impact',
  节点目标: 'Node target',
  '按当前配置核对兼容限制。实际操作仍需本机授权、备份、制品校验与启动回执。':
    'Check compatibility against the current configuration. Execution still requires local authorization, backup, artifact verification and startup confirmation.',
  回退控制器: 'Roll back controller',
  节点兼容检查: 'Node compatibility',
  选择可回退节点: 'Choose eligible nodes',
  // Ticket lifecycle and diagnostics
  批量解决: 'Resolve selected',
  批量删除: 'Delete selected',
  开始处理: 'Start work',
  标为已解决: 'Mark resolved',
  永久删除工单: 'Delete ticket permanently',
  批量删除工单: 'Delete tickets permanently',
  确认永久删除: 'Confirm permanent deletion',
  批量解决工单: 'Resolve selected tickets',
  确认解决: 'Confirm resolution',
  解决工单: 'Resolve ticket',
  '解决后暂停回复，用户可评价，也可重开继续跟进。':
    'Resolving pauses replies. The customer can rate the response or reopen the ticket.',
  '工单将标为处理中，双方可继续回复。': 'This marks the ticket in progress. Both parties can still reply.',
  确认处理: 'Confirm start',
  工单处理中: 'Ticket in progress',
  工单已解决: 'Ticket resolved',
  清除所选附件: 'Clear selected attachments',
  '仅主管理员可见，不会发送给用户。备注和附件不会写入公开回复草稿。若发送结果未知，请保持原内容在此重试。':
    'Only the primary administrator can see this. Notes and attachments stay out of public reply drafts. If delivery is uncertain, retry here with the same content.',
  执行节点已领取: 'Claimed by execution node',
  等待执行节点: 'Waiting for execution node',
  '执行节点已上报本机适配器。每份许可只能使用一次。':
    'The execution node reported its local adapter. Each authorization can be used only once.',
  '执行节点暂不可用或本机许可已消耗。请先核实历史申请。':
    'The execution node is unavailable or the local authorization has been used. Check past requests first.',
  '凭据仅保存在执行节点。授权文件固定主机、实例、原地址和执行节点。':
    'Credentials stay on the execution node. The authorization file binds the host, instance, original address and execution node.',
  配置信息: 'Configuration',
  配置体检: 'Configuration check',
  '根据当前授权、配置和最近上报检查，不会向目标发起连接。':
    'This reviews permissions, settings and recent reports without connecting to the target.',
  在线日历与离线时段: 'Uptime calendar and outages',
  暂无负载数据: 'No load data',
  '采样受限，结果可能不完整。请核对采集容量、内核计数和读取权限。':
    'Sampling is limited and results may be incomplete. Check collection capacity, kernel counters and read permissions.',
  版本说明: 'Release notes',
  '自动识别 · 未知': 'Auto-detect · Unknown',
  '已保存 · 管理上下线通知': 'Saved · Management connection notifications',
  管理上下线历史: 'Management connection history',
  '主机台账已静音或未开启连接提醒。此处设置仍受台账限制。':
    'The host record is muted or connection alerts are off. Those limits still apply.',
  已启用的依赖方: 'Enabled dependents',
  各入口分别执行: 'Enforced per entry',
  所有启用入口均分: 'Split evenly across active entries',
  运维总览: 'Operations overview',
  执行位置: 'Execution host',
  版本历史: 'Version history',
  '浏览正式版说明，分别选择控制器和节点版本并核对回退影响。':
    'Read release notes, choose controller and node versions separately and review the impact of a rollback.',
  浏览与回退: 'Browse and roll back',
  转发链与主备组: 'Forwarding chains and failover groups',
  '复用现有入口，将主机或整条隧道编排成成员。手动或自动切换时，客户入口保持不变。':
    'Combine hosts and tunnels behind an existing entry. Customer addresses stay the same when switching members.',
  转发组子规则: 'Managed group rule',
  新建转发组: 'New forwarding group',
  编辑转发组: 'Edit forwarding group',
  先选择一套入口模板: 'Select an entry template',
  '添加一个成员可以串联多个转发段。需要主备时再添加第二个成员。自动切换默认关闭。':
    'Add a member to chain forwarding stages. Add a second for failover. Automatic switching is off by default.',
  预览整组: 'Preview group',
  当前成员: 'Active member',
  首选成员: 'Primary member',
  成员与路径: 'Members and routes',
  业务规则与入口: 'Business rules and entries',
  分段地址与诊断: 'Endpoints and diagnostics',
  手动切换: 'Switch manually',
  自动切换: 'Automatic failover',
  健康切换: 'Health-based failover',
  手动选择: 'Manual selection',
  分段测速: 'Test segment',
  核对测速路径: 'Review test path',
  整链测速: 'Test full path',
  同步子规则: 'Sync rules',
  整组暂停: 'Group paused',
  暂停整组: 'Pause group',
  启用整组: 'Resume group',
  公共入口模板: 'Entry template',
  业务规则: 'Business rules',
  业务名称: 'Service name',
  转发资源: 'Forwarding resource',
  限速与停用: 'Rate limits and status',
  停用此规则: 'Disable rule',
  组名: 'Group name',
  成员名称: 'Member name',
  接收主机: 'Receiving host',
  主机直转: 'Direct host',
  选择主机: 'Select host',
  添加下一段: 'Add stage',
  添加备用成员: 'Add standby member',
  添加业务规则: 'Add service rule',
  成员检查依据: 'Health criteria',
  首选恢复后自动回切: 'Switch back when the primary recovers',
  切换与同步记录: 'Switch and sync history',
  确认后的入口: 'Resulting entry points',
  配置变更明细: 'Configuration changes',
  节点回执和调度额度: 'Node acknowledgements and dispatch quotas',
  '入口和出口授权使用受信 FXP。固定路径可指定出口组，正向中继传递 UDP 帧。无入站连接的出口可选反向连接。':
    'Authorize FXP at both ends. Choose a fixed path or an exit group. Forward hops carry UDP frames. Use a reverse connection for an outbound-only exit.',
  内网发布: 'Publish private service',
  '只允许填写该出口可达的私网或回环 IP。回连不需要在出口开放业务端口。':
    'Only a private or loopback IP reachable by this exit is allowed. No incoming service port is required at the exit.',
  'GOST 和 FXP 可按入口配置固定中转和多个出口。双端及中间节点需要逐跳私网授权。':
    'Use fixed hops or multiple exits per entry with GOST and FXP. Each private link requires authorization at both ends.',
  'FXP V3 连接参数': 'FXP V3 connection options',
  '请求 Host': 'Request host',
  请求路径: 'Request path',
  客户端标识: 'User agent',
  'TLS 服务名': 'TLS server name',
  连接复用: 'Multiplexing',
  运行时默认: 'Runtime default',
  '可选。仅用于已授权的服务端。参数随线路目录保存，请勿填写密钥。':
    'Optional. Use only with authorized servers. These settings are stored in the catalog. Do not enter secrets.',
  '可选固定多跳和出口组。TCP 默认使用 TLS，UDP 使用 FXP 数据报，不受 TCP 连接类型影响。':
    'Use fixed hops or an exit group. TCP defaults to TLS. UDP uses FXP datagrams independently of the TCP settings.',
  '拖入证书和私钥，或选择 PEM 文件': 'Drop certificate and key files or select PEM files',
  '可使用一份合并文件，也可分开添加。文件在浏览器中拆分，确认前不上传。':
    'Select a combined file or separate files. They are parsed in the browser and only uploaded after confirmation.',
  '导入失败，请重新选择文件或手动核对后修改。':
    'Import failed. Choose the files again or review and edit the fields manually.',
  '正在读取证书，请稍候。': 'Reading certificate files…',
  '一次最多读取 10 个文件，合计不超过 128 KiB。': 'Choose up to 10 files totaling 128 KiB or less.',
  '只接受 PEM 证书链和一份未加密的 PEM 私钥。':
    'Only PEM certificates and a single unencrypted PEM private key are accepted.',
  '证书和私钥已读入，保存时将检查匹配关系。': 'Certificate and key loaded. They will be checked on save.',
  '私钥已读入，请补充证书链。': 'Key loaded. Add a certificate chain.',
  '证书链已读入，请补充私钥。': 'Certificate chain loaded. Add a private key.',
  '已手动修改，请核对两项内容。': 'Manually edited. Check both fields.',
  'nftables · 计费转发': 'nftables · Metered forwarding',
  'iptables · 计费转发': 'iptables · Metered forwarding',
  'Netfilter 计费转发': 'Metered Netfilter forwarding',
  '限制峰值无法保证避免运营商 QoS。纯内核 NAT 不支持此选项，可选择计费转发。':
    'Limiting peak rates cannot guarantee freedom from carrier QoS. Select metered forwarding to enforce these limits with Netfilter.',
  '需本机启用 nftables 并指定 IPv4 入口。内核将客户端连接交给 Node 执行限速与配额，按有效数据计量。':
    'Enable nftables locally and bind an IPv4 address. The Node enforces rates and quotas on redirected sessions using payload bytes.',
  '需本机启用 iptables 并指定 IPv4 入口。内核将客户端连接交给 Node 执行限速与配额，按有效数据计量。':
    'Enable iptables locally and bind an IPv4 address. The Node enforces rates and quotas on redirected sessions using payload bytes.',
  全站转发方式: 'Global forwarding settings',
  设置转发方式: 'Manage forwarding methods',
  全站停用转发方式: 'Disable forwarding methods site-wide',
  停用转发方式: 'Disable methods',
  重新允许的转发方式: 'Re-enable methods',
  全站已停用: 'Disabled site-wide',
  隧道与路径: 'Tunnels and routes',
  业务协议: 'Service protocol',
  多级中转: 'Multi-hop relay',
  命中转发方式: 'Restricted method',
  解除转发方式: 'Method restriction lifted',
  '勾选要停用的项目。只要命中其中一项，系统就会阻止新建、修改、启用和购买。双协议线路同时受 TCP 和 UDP 限制。':
    'Select methods to disable. Any match blocks new services, changes, activation and purchases. Both TCP and UDP restrictions apply to dual-protocol services.',
  '所有转发方式均可按权限使用。': 'All methods are available according to your permissions.',
  监听与回源地址族: 'Listener and destination IP families',
  沿用模板: 'From template',
  '仅 IPv4': 'IPv4 only',
  '仅 IPv6': 'IPv6 only',
  入口监听: 'Listener',
  目标连接: 'Destination',
  '用于用户态直连。模板固定的地址族不可放宽。入口须有同族对外 IP 或域名。目标域名没有所选类型时会拒绝连接。':
    'For direct forwarding. Template restrictions apply. Use a matching public IP or hostname. A connection fails if the destination has no address in the chosen family.',
  'TCP 主备健康检查': 'TCP failover health checks',
  '留空时仅在建连失败后尝试备用落地。启用后，入口沿原路径定期尝试连接每个落地，不发送业务内容。':
    'Leave the interval blank to try backups only after a connection failure. Otherwise the entry periodically connects to each destination over the configured route without sending application data.',
  '探测间隔（秒）': 'Check interval (s)',
  '连续失败（秒）': 'Failure window (s)',
  '连续恢复（秒）': 'Recovery window (s)',
  主落地恢复后继续用备用落地: 'Keep using the backup after the primary recovers',
  替换落地时保留已建立的连接: 'Keep established connections on destination changes',
  '新会话只使用新目标。GOST 会分配专用出口，首次启用或更改其他配置可能重连。':
    'New sessions use only current destinations. GOST allocates a dedicated exit. Enabling this or changing other settings can interrupt active connections.',
  当前首选: 'Preferred destination',
  暂停选择: 'Unavailable',
  上次探测: 'Last check',
  数据库与备份: 'Databases and backups',
  '线路和操作始终保留在两侧。拖动表头分隔线可调整宽度，双击可恢复。主管理员的调整会同步到账户，其他设置保存在当前浏览器。':
    'The service and action columns stay pinned. Drag a header divider to resize or double-click to reset. The primary administrator’s preferences sync to their account. Other preferences stay in this browser.',
}

// Match only fixed UI formats. Never feed a customer label, server error or
// credential back through the dictionary.
export function formatV24(text, t) {
  let m
  if (
    (m =
      /^本次扣除 (¥[\d.]+)，(共享|每入口)增加 ([\d.]+ [KMGTPE]?i?B)。加量截止 ([\d/: -]+|永久有效)，(续费不延长本批次|提前续费或赠送延长有效期后失效)。停用不保留。下发失败并回退后退款。$/.exec(
        text,
      ))
  ) {
    const terms =
      m[5] === '续费不延长本批次'
        ? 'Renewal does not extend this pack.'
        : 'Early renewal or a gifted extension cancels this pack.'
    return (
      'Charge ' +
      m[1] +
      ' for an extra ' +
      m[3] +
      (m[2] === '共享' ? ' shared.' : ' per entry.') +
      ' Valid until ' +
      t(m[4]) +
      '. ' +
      terms +
      ' Deactivation cancels the pack. A failed deployment is refunded after rollback.'
    )
  }
  if ((m = /^今日已上传 (\d+ \/ \d+) 次，每日 UTC 零点重置。预设头像不限次数。$/.exec(text)))
    return 'Uploads today: ' + m[1] + '. Resets at midnight UTC. Preset avatars are unlimited.'
  if (
    (m =
      /^全站已用 ([\d.]+ [KMGT]?i?B)。每个文件最多 2 MiB，每次最多 3 个、共 4 MiB。如需每单可用 20 MiB，请把件数设为至少 10。账户容量不得低于单工单容量，全站容量不得低于账户容量。下调配额不会删除已有文件，超限后仅可发送文字。$/.exec(
        text,
      ))
  )
    return (
      'Site usage: ' +
      m[1] +
      '. Up to 2 MiB per file and 3 files totaling 4 MiB per upload. Allow at least 10 files for a 20 MiB ticket. Account capacity must cover a ticket and site capacity must cover an account. Reducing quotas keeps existing files. Only text is allowed above the limit.'
    )
  if (
    (m =
      /^PNG、JPEG、静态 WebP\/GIF、普通 PDF 或 UTF-8 txt\/log。图片最多 419 万像素。每个最多 2 MiB，每次最多 3 个、共 4 MiB，每张工单最多 (\d+) 个、共 (\d+) MiB。请先移除凭据。$/.exec(
        text,
      ))
  )
    return (
      'PNG, JPEG, static WebP/GIF, standard PDF or UTF-8 txt/log. Up to 4.19 megapixels per image and 2 MiB per file. Up to 3 files totaling 4 MiB per upload and ' +
      m[1] +
      ' files totaling ' +
      m[2] +
      ' MiB per ticket. Remove credentials first.'
    )
  if (
    (m =
      /^支持 PNG、JPEG、静态 WebP\/GIF、普通 PDF 和 UTF-8 txt\/log。每个最多 2 MiB，每单 (\d+) 件、(\d+) MiB，每账户 (\d+) MiB，全站 (\d+) MiB。请勿打开不可信附件。关闭后也将暂停下载已上传的附件。$/.exec(
        text,
      ))
  )
    return (
      'PNG, JPEG, static WebP/GIF, standard PDF and UTF-8 txt/log. Up to 2 MiB per file, ' +
      m[1] +
      ' files and ' +
      m[2] +
      ' MiB per ticket, ' +
      m[3] +
      ' MiB per account and ' +
      m[4] +
      ' MiB site-wide. Do not open untrusted files. Disabling also blocks downloads.'
    )
  if ((m = /^全部附件 (\d+) 件 · ([\d.]+ [KMGT]?i?B)（含内部备注）$/.exec(text)))
    return 'Attachments: ' + m[1] + ' · ' + m[2] + ' (including internal notes)'
  if ((m = /^确认(授予管理身份|撤销管理身份|重设客户密码|移除客户两步验证|清退客户|永久销户)$/.exec(text)))
    return 'Confirm · ' + t(m[1])
  if ((m = /^余额 (¥-?[\d.]+ · [\d/: -]+)$/.exec(text))) return 'Balance ' + m[1]
  if ((m = /^已启用的依赖方 · ([一-鿿 A-Za-z、]+)$/.exec(text)))
    return t('已启用的依赖方') + ' · ' + m[1].split('、').map(t).join(', ')
  if ((m = /^全部主机 \((\d+)\)$/.exec(text))) return 'All hosts (' + m[1] + ')'
  if ((m = /^(组内主机|全部主机顺序|主机) · (\d+)$/.exec(text)))
    return {组内主机: 'Hosts in group', 全部主机顺序: 'Host order', 主机: 'Hosts'}[m[1]] + ' · ' + m[2]
  if ((m = /^(Discord|SMTP|Telegram|Webhook) · 渠道未启用$/.exec(text))) return m[1] + ' · Channel disabled'
  if ((m = /^管理上下线历史（(\d+)）$/.exec(text))) return 'Connection history (' + m[1] + ')'
  if ((m = /^端口池 ([\d,-]+)$/.exec(text))) return 'Port pool ' + m[1]
  if ((m = /^第 (\d+) 段$/.exec(text))) return 'Stage ' + m[1]
  if ((m = /^备用成员 (\d+)$/.exec(text))) return 'Standby member ' + m[1]
  if ((m = /^规则 (\d+)$/.exec(text))) return 'Rule ' + m[1]
  if ((m = /^接收 ([\d.]+ [KMGTPE]?i?B)　发送 ([\d.]+ [KMGTPE]?i?B)$/.exec(text)))
    return 'Received ' + m[1] + ' · Sent ' + m[2]
  if ((m = /^尚无流量([\d-]*)$/.exec(text))) return 'No traffic yet ' + m[1]
  if ((m = /^小时明细 (\d+) 小时 · 按日历史 (关闭|\d+ 天) · (\d+) 个网段$/.exec(text)))
    return (
      'Hourly detail: ' +
      m[1] +
      ' h · Daily history: ' +
      (m[2] === '关闭' ? 'off' : m[2].replace(' 天', ' days')) +
      ' · Networks: ' +
      m[3]
    )
  if ((m = /^浏览器到面板 · (\d+(?: \/ \d+){0,2}) ms$/.exec(text)))
    return 'Browser to controller · ' + m[1] + ' ms'
  if ((m = /^平均 (\d+) ms · 极差 (\d+) ms · 包含服务器响应时间，仅保留在本页。$/.exec(text)))
    return 'Average ' + m[1] + ' ms · Range ' + m[2] + ' ms · ' + t('包含服务器响应时间，仅保留在本页。')
  return text
}
