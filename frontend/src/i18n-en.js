// Literal UI labels only. Source text is the fallback.
import {accountLimitsEnglish} from './account-limits-en.js'
import {installLabels} from './install-en.js'
import {integrationEnglish, formatIntegration} from './i18n-integration.js'
import {nextEnglish, formatNext} from './i18n-next.js'
import {loginEnglish} from './console-login-en.js'
import {v211English, formatV211} from './i18n-v211.js'
import {v210English} from './i18n-v210.js'
import {v29English} from './i18n-v29.js'
import {v24English} from './i18n-v24.js'
export const english = {
  ...v211English,
  ...v210English,
  ...v29English,
  ...v24English,
  ...integrationEnglish,
  ...nextEnglish,
  ...installLabels,
  ...accountLimitsEnglish,
  ...loginEnglish,
  常用: 'Favorites',
  线路与策略: 'Routes and policies',
  节点运维: 'Node operations',
  监控与用量: 'Monitoring and usage',
  客户与计费: 'Customers and billing',
  编辑常用: 'Edit favorites',
  添加常用入口: 'Add shortcut',
  返回常用: 'Back to favorites',
  从常用移除: 'Remove from favorites',
  添加到常用: 'Add to favorites',
  '没有可添加的入口。': 'No matching shortcuts.',
  '还没有常用入口。': 'No favorites yet.',
  '仅调整常用入口和顺序，分类与应用设置不变。': 'These changes only affect your favorites and their order.',
  菜单项过多: 'Too many menu items.',
  菜单项无效或已重复: 'Invalid or duplicate menu item.',
  通知与集成: 'Notifications and integrations',
  应用与外观: 'Apps and appearance',
  内置应用: 'Built-in apps',
  功能插件: 'Plugins',
  插件页面快捷入口: 'Plugin page shortcuts',
  随附插件: 'Bundled plugins',
  主题外观: 'Themes',
  扩展目录: 'Catalog',
  扩展目录已更新: 'Catalog updated',
  返回目录: 'Back to catalog',
  先启用主题: 'Enable themes first',
  '按需启用本机组件，停用后保留配置和数据。':
    'Enable components as needed. Disabling a component keeps its configuration and data.',
  '在扩展目录同步来源。安装时控制器会重新核对来源、版本和摘要。':
    'Sync sources in the catalog. The controller checks the source, version and digest again during installation.',
  '抵扣码填 0 表示不限总次数。余额和套餐码每户限用一次。':
    'Enter 0 for unlimited uses of a discount code. Balance and plan codes are limited to one use per account.',
  '最多设置 20 档。加量在本期截止或订阅到期时失效。首档供旧客户端购买。每档容量须不同，两项都填 0 可删除该档。':
    'Set up to 20 distinct sizes. Extra data expires at the end of the billing period or subscription, whichever comes first. Older clients use the first size. Enter 0 in both fields to remove a size.',
  一般咨询: 'General inquiry',
  线路故障: 'Service issue',
  订单与计费: 'Orders and billing',
  普通: 'Normal',
  紧急: 'Urgent',
  低: 'Low',
  分类: 'Category',
  优先级: 'Priority',
  负责人: 'Assignee',
  未指派: 'Unassigned',
  允许文本附件: 'Allow text files',
  关闭附件: 'Disable attachments',
  不关联: 'None',
  关联订阅: 'Related subscription',
  添加内部备注: 'Add internal note',
  分类与指派: 'Classify and assign',
  满意度: 'Satisfaction',
  快捷回复: 'Quick reply',
  '附件（可选）': 'Attachment (optional)',
  关闭工单附件: 'Disable ticket attachments',
  允许上传: 'Allow uploads',
  保存备注: 'Save note',
  提交评价: 'Submit rating',
  内部备注已保存: 'Internal note saved',
  已更新工单: 'Ticket updated',
  评价已提交: 'Rating submitted',
  已更新附件设置: 'Attachment settings updated',
  '指派只记录跟进人，不会授予工单查看权限。': 'Assigning a ticket does not grant permission to view it.',
  '仅管理员可见，不会发送给用户。': 'Visible to administrators only. Customers will not receive this note.',
  '没有匹配的工单。': 'No tickets match.',
  '正在读取工单…': 'Loading tickets…',
  'UTF-8 纯文本 .txt，每个最多 64 KiB，每张工单最多 3 个。请先移除凭据。':
    'UTF-8 .txt files only. Up to three per ticket, 64 KiB each. Remove credentials before uploading.',
  '仅支持 UTF-8 纯文本 .txt，每个最多 64 KiB，单账户最多 2 MiB，全部账户合计 32 MiB。关闭后也将暂停下载已上传的附件。':
    'UTF-8 .txt files only. Up to 64 KiB per file, 2 MiB per account and 32 MiB overall. Disabling attachments also pauses downloads.',
  经营概览: 'Business overview',
  '按 UTC 自然日汇总，包含今天。': 'Daily UTC totals, including today.',
  每日变动: 'Daily activity',
  余额扣款: 'Balance debits',
  回退返还: 'Rollback refunds',
  订单预扣: 'Order holds',
  在线充值: 'Online deposits',
  日期: 'Date',
  余额变动分类: 'Balance changes by type',
  笔: 'entries',
  计量不完整: 'Incomplete metering',
  '暂无入口用量。': 'No entry usage yet.',
  入口用量前十: 'Top 10 entry services',
  每日明细: 'Daily totals',
  '余额扣款包含订单预扣和按量扣费。退款在实际返还日单独记账。':
    'Debits include order holds and usage charges. Refunds appear separately on the day of return.',
  '正在汇总账目…': 'Summarizing activity…',
  历史订单: 'Order history',
  历史流水: 'Balance history',
  按账户查看: 'Filter by account',
  全部账户: 'All accounts',
  '正在读取记录…': 'Loading records…',
  筛选: 'Filter',
  '订阅已更新，请刷新后重新核对到期时间和额度':
    'Subscription updated. Refresh and verify the expiry and quota.',
  签到赠流量: 'Daily data reward',
  '按套餐设置自动续费、付费加量和每日签到赠流量。':
    'Manage auto-renewal, data packs and daily rewards per plan.',
  '以上两项填 0 可停售流量包。': 'Set both fields above to zero to stop selling packs.',
  '每日签到赠量（每入口 MiB）': 'Daily reward (MiB per entry)',
  '签到填 0 关闭。每个账户每天按北京时间任选一个套餐领取一次。赠量与流量包仅在到期前不再重置额度时可用，续期或停用即失效。':
    'Set to zero to disable. Each account can claim one plan reward per Beijing day. Rewards and packs require no further quota resets before expiry. They expire on renewal or suspension.',
  '不限流量套餐不支持流量包或签到赠流量。': 'Unlimited plans do not accept packs or daily rewards.',
  确认领取: 'Claim reward',
  每入口赠量: 'Reward per entry',
  '签到日（北京时间）': 'Claim day (Beijing time)',
  '免费领取，今天不能再为其他套餐签到。赠量仅在本期有效，续期或停用后失效。':
    'Free to claim. You cannot claim another plan today. The reward expires on renewal or suspension.',
  '签到已提交，等待节点确认': 'Reward submitted, waiting for Node confirmation',
  今日签到赠量已到账: 'Daily reward granted',
  '签到已回退，请刷新后重试': 'Reward rolled back. Refresh to try again.',
  // Portal and deployment feedback
  已开入口计量: 'Entry metering enabled',
  暂无商店: 'No plugins yet',
  '使用小写字母开头，可含数字和短横线。升级时须与原来源一致。':
    'Start with a lowercase letter. Digits and hyphens are allowed. Upgrades require the original source.',
  'UTF-8 编码，最多 8 KiB。文件中的空格和换行也参与摘要计算。':
    'Use UTF-8, up to 8 KiB. Spaces and line breaks count toward the digest.',
  '请从独立可信渠道获取 64 位十六进制摘要。':
    'Obtain the 64-character hexadecimal digest from an independent trusted source.',
  '导入只更新商店。安装或升级前，请核对来源和允许的动作。':
    'Import updates only the store. Check the source and allowed actions before installing or upgrading.',
  清单已校验并导入: 'Manifest verified and imported',
  '将启用列出的动作，仍需管理员逐次选择节点并提交。':
    'The listed actions will be enabled. Each run requires an admin to select a node and submit the task.',
  '升级会取消待处理任务，清除旧版本方案，并保留启停状态。':
    'Upgrading cancels pending tasks and clears old plans. The enabled state is preserved.',
  '会取消待处理任务，已保存的方案仍保留。': 'Pending tasks will be canceled. Saved plans are retained.',
  '会取消待处理任务并清除方案。商店清单和历史记录仍保留。':
    'Pending tasks will be canceled and plans removed. The store manifest and history remain.',
  '移除商店清单并保留版本记录。刷新含此插件的签名目录时可重新加入。':
    'Remove the manifest and keep its version history. Refreshing a signed catalog containing this plugin can add it again.',
  '从商店移除此离线清单。历史记录仍保留。':
    'Remove this offline manifest from the store and keep its history.',
  '启用后可由管理员手动提交任务。': 'Admins can submit tasks manually after enabling.',
  '此操作不会恢复已写入的节点参数。需要恢复时，请先在已启用的插件中操作。':
    'This leaves applied node settings in place. To restore them, use the enabled plugin first.',
  '两端需在 Linux Node 授权安装受信 FXP 程序。每个入口请选择一台自管出口，限制出口网络访问范围。':
    'Both Linux nodes require an authorized, trusted FXP installation. Select one self-managed exit per entry and restrict exit network access.',
  '仅支持 UDP 业务。使用官方 FXP V2 UDP 承载与自适应纠错。每个入口请选择一台自管出口，开放承载 UDP 端口。仅用于互信节点。':
    'UDP only. Uses official FXP V2 UDP transport with adaptive error correction. Select one self-managed exit per entry and open its UDP tunnel port. Use only between mutually trusted nodes.',
  '每个入口请选择一台互信自管出口。TCP 默认使用 TLS，UDP 使用 FXP 数据报，不受 TCP 连接类型影响。':
    'Select a trusted, self-managed exit for each entry. TCP defaults to TLS. UDP always uses FXP datagrams.',
  'FXP V3 的 TCP 连接类型': 'FXP V3 TCP connection type',
  'TLS（默认）': 'TLS (default)',
  'HTTP（外层明文）': 'HTTP (cleartext handshake)',
  'WebSocket 握手（外层明文）': 'WebSocket (cleartext handshake)',
  'HTTP 和 WebSocket 握手不使用外层 TLS，握手信息在链路上可见。仅用于已隔离的可信网络。':
    'HTTP and WebSocket handshakes have no outer TLS protection. Handshake information is visible on the network. Use only on isolated, trusted networks.',
  'WebSocket 升级后传输 FXP 数据，不能连接通用 WebSocket 客户端。':
    'After the WebSocket upgrade, both peers speak FXP. Standard WebSocket clients are incompatible.',
  '已了解风险，并确认入口与出口均已授权明文外层':
    'I understand the risk and confirm both peers authorize cleartext handshakes.',
  '请先核对两端的 FXP 版本和功能开关，仅在可信隔离网络中使用。':
    'Check the FXP versions and feature permissions on both nodes. Use only on a trusted, isolated network.',
  '下列节点离线或未上报所需能力，请核对两端授权。':
    'The following nodes are offline or lack the required capability. Check authorization on both peers.',
  'FXP V3 · UDP 数据报': 'FXP V3 · UDP datagrams',
  'FXP V3 · TCP TLS（默认）': 'FXP V3 · TCP over TLS (default)',
  'FXP V3 · TCP TLS（默认） / UDP 数据报': 'FXP V3 · TCP over TLS (default) / UDP datagrams',
  'FXP V3 · TCP HTTP（外层明文）': 'FXP V3 · TCP over HTTP (cleartext handshake)',
  'FXP V3 · TCP HTTP（外层明文） / UDP 数据报':
    'FXP V3 · TCP over HTTP (cleartext handshake) / UDP datagrams',
  'FXP V3 · TCP WebSocket 握手（外层明文）': 'FXP V3 · TCP with WebSocket upgrade (cleartext handshake)',
  'FXP V3 · TCP WebSocket 握手（外层明文） / UDP 数据报':
    'FXP V3 · TCP with WebSocket upgrade (cleartext handshake) / UDP datagrams',
  '需开启内核转发与相应授权，仅支持 IPv4 固定目标。支持 IP 层计量，不支持限速或配额。':
    'Enable kernel forwarding and grant permissions. Fixed IPv4 destinations only. IP-layer metering is available. Rate limits and quotas are unsupported.',
  '要求明确的 IPv4 监听地址、固定 IPv4 目标和 IPv4 来源，支持 IP 层计量，需要新版节点；不支持限速或配额。':
    'Requires a specific IPv4 listen address, fixed IPv4 destination, IPv4 sources and an updated node. IP-layer metering is available. Rate limits and quotas are unsupported.',
  // Scoped route operations and user self-service
  线路运维员: 'Route operator',
  重启: 'Restart',
  确认重启: 'Confirm restart',
  重置密码: 'Reset password',
  '如需变更权限或重置验证器，请联系超级管理员。':
    'Contact the super admin to change permissions or reset your authenticator.',
  '可授予只读权限或指定线路的运维权限，并设置到期时间。':
    'Grant read-only access or permission to operate specific routes. An expiration date is optional.',
  '部分线路已变更或被接管，需由超级管理员重新核对授权。':
    'Some routes have changed or are now managed. The super admin must review access.',
  请等待变更完成: 'Wait for the change to finish',
  当前状态无可用操作: 'No actions available in the current state',
  '将按现有访问策略开放入口，自动分配的端口可能改变。':
    'Entries will open under the existing access policy. Automatic ports may change.',
  '将关闭该线路全部入口并中断现有连接。':
    'This will close all route entries and interrupt existing connections.',
  '将重启该线路全部入口，现有连接可能中断。':
    'This will restart all route entries and may interrupt existing connections.',
  影响范围: 'Scope',
  '允许来源包含 /0，请确认允许所有来源访问。':
    'Allowed sources include /0. Confirm that all sources should have access.',
  '变更已提交，请查看本人最近一次变更': 'Change submitted. Check your latest change.',
  '搜索名称或线路 ID': 'Search by name or route ID',
  只看已选: 'Selected only',
  '没有符合条件的普通线路。': 'No matching unmanaged routes.',
  '读取权限覆盖整个控制器。线路包含地址和目标，审计包含操作者及登录来源，请按需勾选。':
    'Read access covers the whole controller. Routes include addresses and destinations. Audit logs identify operators and sign-in sources. Grant only the access needed.',
  '该账号可对以下线路执行所选动作，停用和重启可能中断连接。':
    'This account can perform the selected actions on these routes. Stopping or restarting may interrupt connections.',
  确认授权: 'Confirm access',
  '正在读取可授权线路…': 'Loading eligible routes…',
  主落地: 'Primary destination',
  备用: 'Backup',
  '登录状态已变更，请重新登录。': 'Session changed. Sign in again.',
  '订单已回退，请核对余额。': 'Order rolled back. Check your balance.',
  已退出登录: 'Signed out',
  '密码已修改，请重新登录。': 'Password changed. Sign in again.',
  '注册成功，请登录。': 'Registration complete. Sign in to continue.',
  已暂停: 'Paused',
  '正在读取自助规则…': 'Loading self-service rules…',
  我的转发规则: 'My forwarding rules',
  新建规则: 'New rule',
  '自助授权未开通或已失效。仍可停用或删除原有规则。':
    'Self-service access is unavailable or expired. You can still disable or remove existing rules.',
  '正在等待节点确认，当前显示已生效的配置。':
    'Waiting for node confirmation. The active configuration is shown.',
  '下发未完成，正在回退。': 'Deployment incomplete. Rolling back.',
  '上次变更未生效，已回退。请检查配置后重试。':
    'The last change was rolled back. Check the configuration and try again.',
  暂无规则: 'No rules yet',
  '选择模板与落地，填写授权范围内的入口端口。':
    'Select a template and destination, then enter an allowed entry port.',
  '请联系管理员分配资源。': 'Contact your administrator to assign resources.',
  修改: 'Edit',
  '变更已提交，等待节点确认': 'Change submitted. Awaiting node confirmation.',
  变更已生效: 'Change applied',
  修改转发规则: 'Edit forwarding rule',
  新建转发规则: 'New forwarding rule',
  保存修改: 'Save changes',
  创建并启用: 'Create and enable',
  规则名称: 'Rule name',
  '保存后仍处于停用状态，请另行启用。': 'The rule will remain disabled after saving. Enable it separately.',
  '变更将直接下发，节点确认后生效。':
    'Changes are deployed directly and take effect after node confirmation.',
  '单独分配可用模板、落地、规则数量和入口端口。':
    'Assign templates, destinations, rule limits and entry ports per account.',
  '正在读取账户…': 'Loading accounts…',
  暂无账户: 'No accounts yet',
  '请先在用户与套餐中创建账户。': 'Create an account under Users and plans first.',
  选择账户: 'Select account',
  资源授权: 'Resource access',
  未授权: 'Not authorized',
  已授权: 'Authorized',
  需重新核对: 'Review needed',
  配置授权: 'Configure access',
  禁用授权: 'Disable access',
  '正在下发或回退，请刷新查看最新结果。': 'Deployment or rollback in progress. Refresh for updates.',
  '上次变更失败并已回退，请检查节点后重试。':
    'The last change failed and was rolled back. Check the nodes and try again.',
  '授权已关闭，仍有运行中的规则。请停用或回收。':
    'Access is disabled. Stop or remove any remaining active rules.',
  全部回收: 'Remove all',
  保存并授权: 'Save and authorize',
  '选中的模板和落地可自由组合。请给每项填写用户可见的别名，避免包含内部地址或密钥。':
    'Selected templates and destinations can be combined freely. Provide public aliases without internal addresses or secrets.',
  '规则上限（含已停用）': 'Rule limit (including disabled rules)',
  结束端口: 'Last port',
  起始端口: 'First port',
  确认保存: 'Confirm save',
  '两项填 0 可停售流量包。流量包随当前期限失效，只在到期之前不会再次重置额度时出售。':
    'Set both values to 0 to stop selling data packs. Packs expire with the current term and are sold only if no quota reset is due before expiration.',
  '授权会重新分配监听身份并启用线路，自动端口可能变化。请先确认该线路仅供选定用户使用。单价和倍率在授权期间固定。':
    'Authorization reassigns listener identities and enables the route. Automatic ports may change. Verify that only the selected user uses this route. The price and multiplier stay fixed throughout the authorization.',
  '核对全部授权，扣取已报流量差额并尝试停服或恢复。':
    'Check all authorizations, charge outstanding usage and attempt to suspend or resume service as needed.',
  '线路将在节点确认后停用。已使用的流量仍需结算，充值后不再自动恢复。':
    'The route will be disabled after node confirmation. Previous usage remains payable. Topping up will no longer resume service automatically.',
  '账号启用且补扣后仍有余额，系统会自动尝试恢复。':
    'Automatic resumption requires an enabled account with a positive balance after outstanding charges.',
  '计量有缺口或异常，保留此前可信读数，暂停该日新增计费。':
    'Metering is incomplete or inconsistent. Earlier reliable readings are retained and new charges for this day are paused.',
  '本期曾确认达到阈值，计量中断后保持退出。':
    'The threshold was reached this period. The node stays excluded during metering gaps.',
  '检测到计量缺口或网卡错误，暂停新的退出判断。':
    'A metering gap or interface error has paused new exclusion decisions.',
  // Plugin catalogs and portal messages
  '正在读取插件…': 'Loading plugins…',
  'HopAxis 内置': 'Built into HopAxis',
  '远程目录未启用。仅可在控制器本机配置受信来源、HTTPS 地址和公钥。':
    'Remote catalog disabled. Configure trusted sources, HTTPS URLs and public keys locally on the controller.',
  '尚未获取目录 · 仅手动获取': 'Catalog not fetched · Manual refresh only',
  刷新远程目录: 'Refresh remote catalog',
  'HTTPS 主机': 'HTTPS host',
  'Ed25519 公钥指纹（SHA-256）': 'Ed25519 public key fingerprint (SHA-256)',
  '控制器将请求本机指定的目录。通过验签后只更新商店清单，安装和升级仍需另行确认。':
    'The controller will fetch the locally configured catalog. Verification updates only the store manifests. Installs and upgrades still need separate confirmation.',
  获取并验签: 'Fetch and verify',
  刷新本地: 'Refresh local data',
  刷新签名目录: 'Refresh signed catalog',
  '在商店安装 BBR 插件后，选择「核对并保存方案」。':
    'Install the BBR plugin from the store, then review and save a plan.',
  站内通知: 'Notifications',
  消息与支持: 'Messages and support',
  '正在读取站内通知…': 'Loading notifications…',
  查看全部: 'View all',
  只看未读: 'Unread only',
  全部已读: 'Mark all as read',
  提醒设置: 'Alert settings',
  开启提醒: 'Enable alerts',
  '提醒已关闭。开启后，可在这里查看余额、套餐到期、入口额度、按量异常、订单结果和工单回复。不会向站外发送消息。':
    'Alerts are off. Enable them to see balance, plan expiration, entry quota, billing issues, order results and ticket replies here. No external messages are sent.',
  已读: 'Read',
  未读: 'Unread',
  标为已读: 'Mark as read',
  '没有未读通知。': 'No unread notifications.',
  '暂无站内通知。': 'No notifications yet.',
  提醒设置已保存: 'Alert settings saved',
  站内提醒设置: 'Notification settings',
  接收站内提醒: 'Receive in-app alerts',
  '关闭后停止新增，已收到的记录仍可查看。':
    'Turning this off stops new alerts. Previous alerts remain available.',
  '余额低于（元）': 'Balance below (CNY)',
  '填 0 关闭固定余额提醒。自动续费余额不足仍会提醒。':
    'Enter 0 to disable the balance threshold. You will still receive alerts for insufficient auto-renewal funds.',
  到期提前天数: 'Days before expiration',
  '入口额度已用（%）': 'Entry quota used (%)',
  '刷新用户中心时检查。额度与按量异常每 5 分钟最多检查一次。不开启自动扣费，也不会发送邮件或聊天消息。':
    'Checks run when you refresh the user center. Quota and billing issues are checked at most every five minutes. This will neither enable automatic charges nor send emails or chat messages.',
  '工单当前关闭。': 'Support tickets are disabled.',
  工单已提交: 'Ticket submitted',
  回复已发送: 'Reply sent',
  工单已关闭: 'Ticket closed',
  '正在读取绑定状态…': 'Loading link status…',
  'Telegram 私聊': 'Telegram direct messages',
  已绑定: 'Linked',
  未绑定: 'Not linked',
  '个人机器人未开启，请联系管理员。': 'The personal bot is disabled. Contact your administrator.',
  '请向管理员核实个人机器人的用户名。仅在与该机器人的私聊中发送绑定命令，切勿把命令交给他人。':
    'Verify the bot username with your administrator. Send the link command only in a private chat with that bot. Never share the command.',
  '发送 /account 查询余额，/usage 查看本月订阅用量，/expiry 查看最近到期时间，/rules 列出自助规则。':
    'Send /account for your balance, /usage for monthly subscription usage, /expiry for the next expiration or /rules for self-service rules.',
  '绑定后可在私聊中申请启停本人的自助规则，每次都需发送一次性确认命令。':
    'After linking, you can start or stop your own self-service rules in private chat. Each request requires a one-time confirmation command.',
  '已配置为只读查询。': 'Read-only access.',
  一次性绑定命令: 'One-time link command',
  '5 分钟内有效，仅显示一次。发送后请刷新状态。重新生成会使旧码失效。':
    'Shown once and valid for five minutes. Refresh after sending. Generating a new code invalidates the old one.',
  重新生成: 'Regenerate',
  生成绑定码: 'Generate link code',
  作废绑定码: 'Invalidate link code',
  '绑定码已到期，请刷新状态或重新生成。': 'Link code expired. Refresh or generate another code.',
  '撤销 Telegram 授权': 'Revoke Telegram access',
  '将解除当前绑定并作废绑定码和待确认命令。已提交的规则变更仍会继续执行。':
    'This unlinks Telegram and invalidates link codes and pending confirmations. Submitted rule changes will still run.',
  确认撤销: 'Confirm revocation',
  '正在读取 Discord 绑定状态…': 'Loading Discord link status…',
  等待绑定: 'Awaiting link',
  'Discord 私聊查询': 'Discord direct messages',
  '管理员尚未启用 Discord 机器人。已有绑定仍可解除。':
    'The Discord bot is disabled. You can still unlink your account.',
  '请核对机器人应用 ID': 'Verify the bot application ID',
  '。绑定仅用于查询，不能用 Discord 登录。': '. Linking allows queries only. Discord sign-in is unavailable.',
  在机器人私聊中使用: 'In a private chat with the bot, use',
  '查看状态，': 'for status, ',
  '查本月流量，': 'for monthly traffic, ',
  '查套餐和到期时间，': 'for plans and expiration, and ',
  '查工单进度。': 'for ticket progress.',
  重新生成绑定码: 'Regenerate link code',
  撤销绑定码: 'Revoke link code',
  '生成 Discord 绑定码': 'Generate Discord link code',
  '解除 Discord 绑定或撤销绑定码': 'Unlink Discord or revoke link code',
  确认解除: 'Confirm unlink',
  '持码人可绑定并查询你的套餐、流量和工单状态。仅在本人 Discord 中使用。':
    'Anyone with this code can link an account and view your plans, traffic and tickets. Use it only in your own Discord account.',
  '解除后，原 Discord 不再能查询此账户，未使用的绑定码也将失效。':
    'Unlinking revokes Discord access to this account and invalidates unused link codes.',
  '动态码或恢复码（已开启两步验证时必填）':
    'Authenticator or recovery code (required for two-step verification)',
  '已解除绑定，绑定码已失效。': 'Unlinked. Link codes invalidated.',
  '在 Discord 私聊中完成绑定': 'Finish linking in a Discord direct message',
  '核对应用 ID': 'Verify the application ID',
  '，在与该机器人的私聊中选择': ', select ',
  '，将绑定码粘贴到': ' in a direct message with the bot, then paste the link code into the ',
  '参数。': 'parameter.',
  一次性绑定码: 'One-time link code',
  // Dispatch quotas and billing
  双向合计: 'Sum of both directions',
  '仅发送 TX': 'Transmit only (TX)',
  '仅接收 RX': 'Receive only (RX)',
  取收发较大值: 'Higher of TX and RX',
  节点调度额度: 'Node dispatch quotas',
  '按 UTC 周期统计节点网卡流量。达到阈值后，节点退出动态出口和多节点 DDNS 候选，下一周期重新评估。':
    'Network traffic is metered in UTC periods. At the threshold, the node leaves dynamic exit and multi-node DDNS pools until reassessment next period.',
  '正在读取额度…': 'Loading quotas…',
  未启用: 'Disabled',
  退出调度: 'Excluded from dispatch',
  计量有缺口: 'Metering gap',
  未达阈值: 'Below threshold',
  配置额度: 'Set quota',
  数据不完整: 'Incomplete data',
  '只影响已授权的动态候选。固定 IX 线路保持原样。请核对计量网卡，避免物理网卡与隧道重复计数。':
    'Only authorized dynamic candidates are affected. Fixed IX routes stay unchanged. Avoid counting traffic on both the physical interface and tunnel.',
  '请先在资源中添加节点。': 'Add a node under Resources first.',
  调度额度: 'Dispatch quota',
  启用自动退出调度: 'Enable automatic exclusion',
  '仅授权从动态出口和多节点 DDNS 候选中移除此节点。关闭后解除额度限制。':
    'Allows removal only from dynamic exit and multi-node DDNS pools. Disable to remove the quota restriction.',
  '周期额度（GiB）': 'Quota per period (GiB)',
  '退出阈值（%）': 'Exclusion threshold (%)',
  网卡计量方向: 'Interface traffic direction',
  '重置周期（UTC 00:00）': 'Reset interval (00:00 UTC)',
  '当月没有该日期时，按当月最后一天重置。': 'Shorter months reset on the last day.',
  '启用或修改规则后将按整个当前周期重新计算，可能立即退出调度。固定 IX 线路不受影响。':
    'Enabling or changing this rule recalculates the entire current period and may immediately exclude the node. Fixed IX routes are unaffected.',
  节点调度额度已保存: 'Node dispatch quota saved',
  确认启用调度额度: 'Enable dispatch quota?',
  '达到阈值后，该节点将退出动态出口和多节点 DDNS 候选。请确认有其他可用节点。':
    'At the threshold this node will leave dynamic exit and multi-node DDNS pools. Make sure other nodes are available.',
  续费与加量: 'Renewals and add-ons',
  '按套餐授权。用户确认后才会从余额扣款。':
    'Configure options per plan. Balances are charged only after user confirmation.',
  '正在读取套餐…': 'Loading plans…',
  已停售: 'Off sale',
  允许自动续费: 'Auto-renewal allowed',
  自动续费关闭: 'Auto-renewal off',
  '请先在「用户与套餐」创建套餐。': 'Create a plan under Users and plans first.',
  保存套餐选项: 'Save plan options',
  允许用户开启余额自动续费: 'Allow auto-renewal from balance',
  '每入口加量（MiB）': 'Extra data per entry (MiB)',
  '每包售价（元）': 'Price per pack (CNY)',
  '不限流量套餐无法出售流量包。': 'Unlimited plans cannot offer data packs.',
  '此套餐没有可启用的选项。': 'No options are available for this plan.',
  已保存套餐选项: 'Plan options saved',
  '正在读取续费选项…': 'Loading renewal options…',
  已开启自动续费: 'Auto-renewal on',
  关闭自动续费: 'Disable auto-renewal',
  开启自动续费: 'Enable auto-renewal',
  '当前没有提供续费或加量选项的有效订阅。': 'No active subscriptions offer renewals or add-ons.',
  购买一次性流量包: 'Buy a one-time data pack',
  当前到期时间: 'Current expiration',
  可用余额: 'Available balance',
  '关闭后不再自动扣款，已提交的订单仍会结算。':
    'Automatic charges will stop. Orders already submitted will still be settled.',
  '该订单已回退，请核对余额': 'Order rolled back. Check your balance.',
  '已提交流量包订单，请在订单中查看结果': 'Data pack order submitted. Check Orders for the result.',
  已更新续费设置: 'Renewal settings updated',
  按量账单: 'Usage bills',
  按流量计费: 'Usage-based billing',
  '为独立线路指定付费账户。每天按 UTC 汇总入口流量，约每 30 秒结算差额。':
    'Assign a payer to a standalone route. Entry traffic is totaled daily in UTC. Differences are settled about every 30 seconds.',
  新增授权: 'New authorization',
  计费授权: 'Billing authorizations',
  立即结算: 'Settle now',
  '正在读取授权…': 'Loading authorizations…',
  已核对账单和下发状态: 'Bills and deployment status checked',
  '已受理，请刷新查看节点确认结果': 'Accepted. Refresh for node confirmation.',
  新增按量授权: 'New billing authorization',
  核对授权: 'Review authorization',
  付费账户: 'Billing account',
  请选择账户: 'Select an account',
  独立线路: 'Standalone route',
  请选择线路: 'Select a route',
  '单价（分 / GiB）': 'Price (CNY cents/GiB)',
  流量倍率: 'Traffic multiplier',
  确认计费授权: 'Confirm billing authorization',
  授权并启用: 'Authorize and enable',
  确认结算: 'Confirm settlement',
  终止按量授权: 'End billing authorization',
  确认终止: 'Confirm termination',
  等待开通确认: 'Awaiting activation',
  开通已回退: 'Activation rolled back',
  恢复中: 'Resuming',
  停服中: 'Suspending',
  等待恢复: 'Awaiting resumption',
  等待停服: 'Awaiting suspension',
  待管理员核对: 'Pending admin review',
  已终止: 'Terminated',
  终止中: 'Terminating',
  '还没有按流量计费的授权。': 'No usage-based billing authorizations yet.',
  '暂无按流量计费的线路。': 'No metered routes yet.',
  按量线路: 'Metered routes',
  '尚无入口上报，不估算流量。': 'No entry reports yet. Usage will not be estimated.',
  终止授权: 'End authorization',
  '正在读取按量账单…': 'Loading usage bills…',
  刷新账单: 'Refresh bills',
  '按 UTC 日合计入口上传和下载，按倍率计算到分，余额不足会暂停服务。':
    'Uploads and downloads across entries are totaled per UTC day, multiplied and billed to the cent. Insufficient funds suspend service.',
  投递失败: 'Delivery failed',
  通知设置已保存: 'Notification settings saved',
  通知已发送: 'Notification sent',
  '可切换渠道分别配置，阈值和日报时间由所有启用的渠道共用。':
    'Configure each channel separately. Enabled channels share the alert threshold and daily report time.',
  入口有效至: 'Checkout available until',
  '请核对 USDT 网络和精确数量。请勿在收银台换链或换币，否则无法自动入账。':
    'Check the USDT network and exact amount. Switching networks or currencies at checkout prevents automatic credit.',
  仅出站: 'Outbound only',
  管理员两步验证: 'Admin two-step verification',
  管理验证器: 'Manage authenticator',
  设置管理员验证器: 'Set up admin authenticator',
  '添加 HopAxis 管理员到验证器': 'Add HopAxis admin to your authenticator',
  管理员两步验证已开启: 'Admin two-step verification enabled',
  管理员两步验证已关闭: 'Admin two-step verification disabled',
  关闭管理员两步验证: 'Disable admin two-step verification',
  '当前使用外部主库。请用 MySQL 或 PostgreSQL 的原生工具备份和恢复整个数据库，保留数据目录与自有 TLS 凭据。':
    'Use the native MySQL or PostgreSQL tools for full backups and recovery. Keep the data directory and your TLS credentials.',
  部分出口离线: 'Some exits offline',
  部分出口异常: 'Some exits degraded',
  出口离线: 'Exit offline',
  出口异常: 'Exit error',
  等待回连: 'Awaiting reverse connection',
  等待上报: 'Waiting for report',
  业务路径拓扑: 'Service topology',
  候选出口: 'Candidate exits',
  反向出口: 'Reverse exit',
  主动回连: 'Connect back',
  出口主动回连: 'Reverse connection from exit',
  入口承载: 'Entry tunnel',
  轮询: 'Round robin',
  低延迟优先: 'Prefer lower latency',
  故障备用: 'Failover',
  自定义线路列表: 'Customize route list',
  列设置: 'Columns',
  每入口额度: 'Quota per entry',
  已更新线路列表: 'Route list updated',
  恢复默认: 'Restore defaults',
  '线路和操作始终保留在两侧。拖动表头分隔线可调整宽度，双击可恢复。设置保存在当前浏览器。':
    'Route and Actions stay at the edges. Drag a divider to resize it or double-click to reset it. Settings are saved in this browser.',
  // Preferences and account access
  自动: 'Auto',
  关闭: 'Close',
  返回修改: 'Back to edit',
  关闭提示: 'Dismiss',
  用户登录: 'User sign-in',
  创建账户: 'Create account',
  '已有账号，返回登录': 'Already registered? Sign in',
  注册账户: 'Register',
  邮箱: 'Email',
  密码: 'Password',
  原密码: 'Current password',
  新密码: 'New password',
  账户安全: 'Account security',
  修改密码: 'Change password',
  改密: 'Password',
  '邀请码（可选）': 'Invitation code (optional)',
  '12–72 字节': '12–72 bytes',
  '12–72 字节，修改后需要重新登录。': '12–72 bytes. Sign in again after changing your password.',
  已开启两步验证: 'Use two-step verification',
  当前登录密码: 'Current password',
  'Google 登录': 'Sign in with Google',
  'Telegram 登录': 'Sign in with Telegram',
  两步验证: 'Two-step verification',
  第三方账号: 'Linked accounts',
  已开启: 'On',
  未开启: 'Off',
  设置验证器: 'Set up authenticator',
  关闭两步验证: 'Disable two-step verification',
  确认关闭两步验证: 'Confirm and disable',
  绑定: 'Link',
  解除绑定: 'Unlink',
  '开启后，每次使用密码或第三方账号登录都要提供动态码或一次性恢复码。':
    'After enabling, enter a one-time code or recovery code whenever you sign in with a password or linked account.',
  '请先验证密码，再在验证器中手动添加 HopAxis 账户。':
    'Verify your password, then add HopAxis manually in your authenticator.',
  '添加 HopAxis 到验证器': 'Add HopAxis to your authenticator',
  '选择基于时间的 6 位动态码，每 30 秒更新。密钥 5 分钟内有效，请勿转发。':
    'Use a six-digit time-based code that changes every 30 seconds. The secret expires in five minutes. Keep it private.',
  设置密钥: 'Setup key',
  验证器中的动态码: 'Authenticator code',
  验证并开启: 'Verify and enable',
  两步验证已开启: 'Two-step verification enabled',
  '请立即安全保存以下 8 个恢复码。每个仅能使用一次，关闭后无法重新查看。其他会话已退出。':
    'Save these eight single-use recovery codes securely now. They will not appear again. Other sessions have been signed out.',
  一次性恢复码: 'Single-use recovery codes',
  下一步: 'Next',
  确认: 'Confirm',
  退出: 'Sign out',
  // Navigation and shared actions
  转发管理: 'Forwarding',
  转发线路: 'Forwarding routes',
  线路模板: 'Route templates',
  线路地图: 'Route map',
  网络资源: 'Network resources',
  节点管理: 'Nodes',
  落地资源: 'Destinations',
  商家映射: 'Provider mappings',
  端口池: 'Port pool',
  '动态 DNS': 'Dynamic DNS',
  运行与维护: 'Operations',
  流量统计: 'Traffic',
  节点诊断: 'Node diagnostics',
  变更作业: 'Deployment jobs',
  配置历史: 'Configuration history',
  通知与日报: 'Alerts and reports',
  节点维护: 'Node maintenance',
  监控与测速: 'Monitoring and tests',
  'AI 运维助手': 'AI assistant',
  插件商店: 'Plugin store',
  账户与计费: 'Accounts and billing',
  用户与套餐: 'Users and plans',
  支付渠道: 'Payment channels',
  更多功能: 'More features',
  全部功能: 'All features',
  偏好设置: 'Preferences',
  搜索功能: 'Find a feature',
  '搜索功能，如限速、备份、工单': 'Search for rate limits, backups, tickets…',
  '未找到匹配的功能，请换个关键词。': 'No matching features. Try another term.',
  系统运维: 'Maintenance',
  运行监控: 'Monitoring',
  更多: 'More',
  设置: 'Settings',
  系统设置: 'System settings',
  线路: 'Routes',
  资源: 'Resources',
  流量: 'Traffic',
  诊断: 'Health',
  刷新状态: 'Refresh status',
  状态已刷新: 'Status refreshed',
  刷新: 'Refresh',
  控制器已连接: 'Controller connected',
  同步中断: 'Sync interrupted',
  重试: 'Retry',
  '无法同步控制器，正在显示上次获取的数据。': 'Cannot sync. Showing the last saved state.',
  有作业执行中: 'Job in progress',
  有进行中的作业或节点异常: 'Job in progress or node issue',
  编辑: 'Edit',
  删除: 'Delete',
  启用: 'Enable',
  停用: 'Disable',
  查看: 'View',
  复制: 'Copy',
  已复制: 'Copied',
  '已选中，请手动复制': 'Selected. Copy manually.',
  请手动复制: 'Copy manually',
  提交: 'Submit',
  保存设置: 'Save settings',
  全部: 'All',
  已启用: 'Enabled',
  已停用: 'Disabled',
  需关注: 'Attention',
  待接入: 'Pending',
  离线: 'Offline',
  在线: 'Online',
  异常: 'Error',
  有异常: 'Error',
  节点离线: 'Node offline',
  缺少路径: 'Missing path',
  变更中: 'Updating',
  已完成: 'Completed',
  下发中: 'Deploying',
  回退中: 'Rolling back',
  失败: 'Failed',
  // Routes and the first node
  开通第一条线路: 'Create your first route',
  接入第一个节点: 'Connect your first node',
  '选择入口与固定中转，填入落地地址。应用前可核对端口分配。':
    'Select an entry and fixed relays, then enter a destination. Review port assignments before applying.',
  '在转发机上安装 Node，即可从这里管理线路。管理机要参与转发时，也在本机接入一个 Node。':
    'Install Node on a forwarding host to manage routes here. To forward traffic on the controller host, install Node there too.',
  先建立线路模板: 'Create a template first',
  批量管理: 'Batch actions',
  新建线路: 'New route',
  显示方式: 'View',
  拓扑: 'Map',
  列表: 'List',
  查找线路: 'Find a route',
  '搜索线路、节点、端口或落地': 'Search routes, nodes, ports or targets',
  线路状态: 'Route status',
  按模板分组的线路: 'Routes by template',
  全部线路: 'All routes',
  没有匹配的线路: 'No matching routes',
  '尝试其他名称、端口、节点或目标地址。': 'Try another name, port, node or destination.',
  清除筛选: 'Clear filters',
  查看路径: 'View path',
  固定路径拓扑: 'Fixed path topology',
  转发线路明细: 'Route details',
  线路分页: 'Route pages',
  每页条数: 'Rows per page',
  页码: 'Page number',
  跳转: 'Go',
  模板与入口: 'Template and entries',
  端口: 'Port',
  本月用量: 'Monthly usage',
  操作: 'Actions',
  复制为新线路: 'Duplicate as new route',
  复制线路: 'Duplicate route',
  启用线路: 'Enable route',
  停用线路: 'Disable route',
  删除线路: 'Delete route',
  编辑线路: 'Edit route',
  入口: 'Entry',
  中转: 'Relay',
  出口: 'Exit',
  固定中转: 'Fixed relay',
  落地: 'Destination',
  共享: 'Shared',
  直达: 'Direct',
  入口监听端口: 'Listening port',
  入口数量: 'Entries',
  '上传 / 下载限速': 'Up / down limit',
  本月入口用量: 'Entry usage this month',
  查看此线路流量: 'View route traffic',
  不限速: 'Unlimited',
  不限: 'Unlimited',
  待上报: 'Pending',
  未采集: 'No data',
  暂无用量: 'No usage',
  连接地址: 'Connection addresses',
  复制入口地址: 'Copy entry address',
  已复制入口地址: 'Entry address copied',
  访问权限与更多参数: 'Access and advanced settings',
  '线路 ID': 'Route ID',
  分组: 'Groups',
  归属: 'Owner',
  落地地址: 'Destination address',
  允许来源: 'Allowed sources',
  各入口限速: 'Per-entry limits',
  月用量预警: 'Monthly alert',
  '此线路已停用。重新启用时会重新检查端口。':
    'This route is disabled. Ports will be checked again when you enable it.',
  '尚未分配路径。': 'No path assigned.',
  // Resources and editor
  节点: 'Nodes',
  接入节点: 'Add node',
  接入: 'Connect',
  新建节点: 'New node',
  新建落地: 'New destination',
  新建落地资源: 'New destination',
  新建模板: 'New template',
  新建线路模板: 'New route template',
  新建商家映射: 'New provider mapping',
  添加映射: 'Add mapping',
  暂无节点: 'No nodes yet',
  暂无线路模板: 'No templates yet',
  暂无落地资源: 'No destinations yet',
  暂无商家映射: 'No provider mappings yet',
  资源类型: 'Resource type',
  编辑节点: 'Edit node',
  编辑落地资源: 'Edit destination',
  编辑线路模板: 'Edit route template',
  编辑商家映射: 'Edit provider mapping',
  删除节点: 'Delete node',
  删除线路模板: 'Delete route template',
  删除落地资源: 'Delete destination',
  删除商家映射: 'Delete provider mapping',
  '集中维护落地地址和端口，修改后可一次预览所有关联线路。':
    'Manage destination addresses and ports here. Review all affected routes together.',
  '在自管的入口或 IX 安装 Node。每台机器只需登记一次，同一台机器可以承担多种角色。':
    'Install Node on each managed entry or IX relay. Register each host once, even if it has multiple roles.',
  '将多个入口和各自的固定路径保存为模板。下一次开通只需指定端口和落地。':
    'Save entries and their fixed paths as a template. Next time, specify just a port and destination.',
  '商家只提供接入地址和固定落地时，在这里登记映射。无需安装 Node。':
    'Register provider mappings with a fixed entry and destination here. No Node installation is needed.',
  '要配置入口组与固定中转，请先接入一个节点。':
    'Connect a node before configuring entry groups and fixed relays.',
  名称: 'Name',
  对外地址: 'Public address',
  '广州 A': 'Guangzhou A',
  '香港 01': 'Hong Kong 01',
  华南双线: 'South China dual entry',
  'IP 或域名': 'IP or domain',
  可用端口池: 'Available ports',
  手动指定端口: 'Manual port',
  '留空时只能手动指定入口端口。中转或自动分配需要端口池。':
    'Leave blank for manual entry ports only. Relays and automatic allocation require a port pool.',
  '保存节点后将生成接入凭据，请在目标机器上启动独立的 Node。':
    'Saving generates enrollment credentials. Start a separate Node process on the target host.',
  带宽限制: 'Bandwidth limits',
  '上传 (Mbit/s)': 'Upload (Mbit/s)',
  '下载 (Mbit/s)': 'Download (Mbit/s)',
  '此节点的转发共享上限。方向以客户端为准，留空或填 0 表示不限。':
    'All forwarding on this node shares the cap. Directions are relative to the client. Leave blank or enter 0 for no limit.',
  '各入口分别生效，并受所在节点的总上限约束。方向以客户端为准，留空或填 0 表示不限。':
    'Each entry has its own cap under the node limit. Directions are relative to the client. Leave blank or enter 0 for no limit.',
  按上游指定连接地址: 'Addresses by upstream',
  地图位置: 'Map location',
  '手动标注经纬度。留空时不在地图上定位，不向外部服务发送地址。':
    'Enter coordinates manually. Leave blank to omit from the map. Addresses stay local.',
  纬度: 'Latitude',
  经度: 'Longitude',
  动态限速与连接限制: 'Dynamic rate and connection limits',
  '额度、有效期与连接限制': 'Quota, expiry and connections',
  '同时在线 IP 数': 'Concurrent IPs',
  最大连接数: 'Maximum connections',
  启用动态限速: 'Enable dynamic rate limits',
  '本机所有入口共享连接和 IP 名额。TCP 和 UDP 会话共用名额，留空或填 0 不限制。':
    'All entries share the connection and IP limits. TCP and UDP sessions count together. Leave blank or enter 0 for no limit.',
  '默认按转发载荷分别统计上传和下载，也可选用网卡反馈。固定限速仍生效。':
    'Upload and download payloads are measured separately by default. You can also use interface feedback. Fixed caps still apply.',
  '窗口平均速率达到触发值时限速，降至解除值后恢复。请为协议开销和其他进程预留余量。':
    'A window average reaching the trigger activates the limit. It recovers at the release threshold. Allow headroom for protocol overhead and other processes.',
  网卡反馈与突发抑制: 'Interface feedback and burst control',
  '请选择实际出口网卡。网卡流量包含其他进程，限速只作用于本节点的受管转发。':
    'Choose the actual egress interface. It includes traffic from other processes. Only managed forwarding on this node is limited.',
  采样来源: 'Sample source',
  '转发载荷（各方向独立）': 'Forwarded payload per direction',
  采样方向: 'Sample direction',
  '发送 (TX)': 'Transmit (TX)',
  '接收 (RX)': 'Receive (RX)',
  '突发时间（毫秒）': 'Burst duration (ms)',
  '每步调节量 (Mbit/s)': 'Step size (Mbit/s)',
  自动分四步: 'Automatic, up to 4 steps',
  '选中网卡后，双向转发从启动起共享触发值作为上限。触发后每秒降一步，解除后逐步恢复。采样异常时直接使用临时上限。':
    'With an interface selected, both directions share the trigger rate as their initial cap. The cap decreases one step per second after triggering and recovers gradually. Sampling failure applies the temporary cap immediately.',
  '突发容量至少为 1500 字节，超过可用容量的 UDP 包会整包丢弃。':
    'Burst capacity is at least 1,500 bytes. UDP datagrams exceeding available capacity are dropped whole.',
  '请先接入支持网卡反馈的 Linux Node。': 'Connect a Linux Node with interface feedback support first.',
  '未检测到可用的反馈网卡，请核对节点上报。': 'The feedback interface is unavailable. Check the node report.',
  反馈网卡: 'Feedback interface',
  触发窗口: 'Trigger window',
  解除窗口: 'Release window',
  每步调节量: 'Step size',
  突发时间: 'Burst duration',
  当前共享上限: 'Current shared cap',
  突发容量: 'Burst capacity',
  最近采样: 'Latest sample',
  正在采样: 'Sampling',
  常态上限: 'Normal cap',
  逐步降速: 'Reducing rate',
  临时限速: 'Temporary cap',
  逐步恢复: 'Recovering',
  '采样异常，保护限速': 'Sampling failed, fallback cap active',
  采样异常: 'Sampling error',
  '无法读取反馈网卡，请检查网卡名称和读取权限':
    'Cannot read the feedback interface. Check its name and permissions.',
  '网卡采样间隔异常，正在重新观察': 'Unexpected sampling interval. Restarting observation.',
  '网卡计数已重置，正在重新观察': 'Interface counters reset. Restarting observation.',
  '触发值 (Mbit/s)': 'Trigger (Mbit/s)',
  '触发窗口（秒）': 'Trigger window (s)',
  '临时上限 (Mbit/s)': 'Temporary cap (Mbit/s)',
  '解除值 (Mbit/s)': 'Release (Mbit/s)',
  '解除窗口（秒）': 'Release window (s)',
  '监听地址、端口映射与统计网卡': 'Bind address, NAT and interfaces',
  '本机监听 IP': 'Local bind IP',
  '出站源 IP': 'Outbound IP',
  留空自动识别: 'Leave blank for automatic detection',
  自动识别: 'Automatic',
  '域名自动跟随全部同族地址，并补充下一跳实测的出口 IP。填入单个 IP 可改为固定放行。':
    'For hostnames, allow all addresses in the receiving IP family and include the source seen by the next hop. Enter one IP to override.',
  '中转按上一跳自动放行域名的全部同族 IP 和相邻节点核实的出口。域名解析失败时沿用上次结果。':
    'Each relay allows its upstream host’s DNS addresses of the matching family and verified egress IPs. Failed lookups keep the last good result.',
  '中转来源 · 自动识别': 'Automatic relay sources',
  刷新识别结果: 'Refresh results',
  '当前使用域名。两端升级到 v2.8.0 后，可额外核验 NAT 出口。':
    'Using DNS. Upgrade both nodes to v2.8.0 or later to verify NAT egress as well.',
  '本次没有可用的核验端口，保留现有来源。': 'No verification port available. Existing sources are retained.',
  '正在核验相邻节点的实际来源。': 'Checking the source seen by the next hop.',
  '等待节点确认，原有白名单仍然有效。': 'Awaiting node confirmation. The previous allowlist remains active.',
  '等待相邻节点上线后核验出口。': 'Waiting for both nodes to come online.',
  '本次未能核验出口，稍后自动重试。': 'Egress verification failed. Retrying automatically.',
  上游域名: 'Upstream hostname',
  域名地址: 'DNS addresses',
  下一跳实测: 'Seen by the next hop',
  网卡上报匹配: 'Matching interface IPs',
  '尚未获得可用来源。系统会自动重试，首次确认前不会放行。':
    'No verified source yet. Retrying automatically. Access stays closed until verification.',
  '域名解析失败，正在沿用上次成功结果。': 'DNS lookup failed. Keeping the last good result.',
  '已发现变更，等待同步。': 'Changes detected. Sync pending.',
  '配置已有更新，请刷新后重新查看。': 'Configuration changed. Refresh to see the latest results.',
  '选为自管中转的上游后，会自动识别来源。':
    'Source detection starts automatically when this node is placed before a managed relay.',
  排除端口: 'Excluded ports',
  'NAT 映射': 'NAT mappings',
  统计网卡: 'Metered interfaces',
  全部非回环网卡: 'All non-loopback interfaces',
  落地地址与端口: 'Destination host and port',
  '例如 hk.example.org:443 或 [2001:db8::1]:443': 'For example, hk.example.org:443 or [2001:db8::1]:443',
  '商家端口池 ID（可选）': 'Provider pool ID (optional)',
  '留空用作固定映射。相同池 ID 的端口共享调度额度，每条线路独占一个端口。':
    'Leave blank for a fixed mapping. Ports in one pool share dispatch quota. Each service reserves a dedicated port.',
  '池内端口到期时间（本地）': 'Port expiry (local time)',
  '留空长期有效。到期时前置停止使用该端口。':
    'Leave blank for no expiry. The front stops using the port at expiry.',
  '内置转发可混用自管出口与商家端口池。按顺序设置主备。':
    'Native forwarding supports managed exits and provider port pools in priority order.',
  '前置直连 2–8 个 IX，共用一个落地，不加 TLS。自管 IX 支持 UDP 核验和 TCP 落地探测。商家池只能判断 TCP 接入失败，无法检测 UDP 静默丢包。':
    'The front uses 2–8 IX exits to one destination without extra TLS. Managed exits support UDP checks and TCP destination probes. Provider ports can detect TCP dial failure only, not silent UDP loss.',
  '留空不探测。启用后自管 IX 定时连接落地，只影响新 TCP 连接。':
    'Leave blank to disable. Managed IX exits probe the destination for new TCP connections only.',
  '仅统计自管出口监听，共享监听请勿跨组相加。商家池估算见节点调度额度。':
    'Managed exit listeners only. Avoid adding shared listeners across groups. See Dispatch quotas for provider estimates.',
  批量登记池内端口: 'Add multiple ports to a pool',
  更多接入地址: 'Additional endpoints',
  '每行一个地址和端口，共用上述池、协议、有效期、来源限制和下方固定落地。请逐一核对商家配置。':
    'One endpoint per line. Ports share the pool, protocol, expiry, permitted sources and fixed destination. Verify each mapping with the provider.',
  前置估算: 'Front estimate',
  商家端口池: 'Provider port pool',
  商家计量方向: 'Provider traffic direction',
  '按各前置与商家端口之间的应用字节估算。RX 为发往商家，TX 为商家返回。可按实际账单校正。':
    'Estimated payload across fronts. RX goes to the provider, TX returns from it. Adjust to match the bill.',
  '达到阈值后，整个商家池退出动态调度。': 'At threshold, the entire provider pool leaves dynamic selection.',
  商家端口已到期: 'Provider port expired',
  商家支持的协议: 'Provider protocol',
  商家分配的接入地址: 'Provider entry',
  商家绑定的落地地址: 'Fixed destination',
  限制上游节点: 'Restrict upstream nodes',
  已核对商家配置: 'Provider configuration verified',
  已核对: 'Verified',
  待核对: 'Unverified',
  新模板名称: 'New template name',
  留空按入口命名: 'Defaults to entry name',
  入口端口: 'Entry port',
  自动分配: 'Automatic',
  线路名称: 'Route name',
  留空以落地地址命名: 'Defaults to destination',
  线路分组: 'Route groups',
  '可选，用逗号分隔': 'Optional, comma-separated',
  可选: 'Optional',
  新建模板并保存: 'Create and save template',
  直接填写: 'Enter manually',
  选择节点: 'Select node',
  移除中转: 'Remove relay',
  中转节点: 'Relay node',
  移除此入口: 'Remove entry',
  添加中转: 'Add relay',
  末端商家映射: 'Final provider mapping',
  直达落地: 'Direct to destination',
  添加入口: 'Add entry',
  转发内核: 'Forwarding engine',
  内置转发: 'Built-in',
  协议: 'Protocol',
  允许访问入口的来源: 'Allowed entry sources',
  '请填写可信 IP 或 CIDR，多个来源用逗号隔开。此设置适用于本模板的所有入口。':
    'Enter trusted IPs or CIDRs separated by commas. These rules apply to every entry in the template.',
  '内置 TCP / UDP 转发，无需额外安装内核。': 'Built-in TCP / UDP forwarding. No extra engine needed.',
  仅网卡: 'Interfaces only',
  网卡与入口: 'Interfaces and entries',
  '网卡、入口及自管中转': 'Interfaces, entries and managed relays',
  'TCP 透传与加密': 'TCP forwarding and encryption',
  多出口与反向隧道: 'Multiple exits and reverse tunnels',
  'WireGuard 私网': 'WireGuard network',
  'GOST 隧道承载': 'GOST tunnel carrier',
  'GOST 承载': 'GOST carrier',
  '当前版本不支持此 GOST 承载，请明确选择支持的承载方式。':
    'This version does not support this GOST carrier. Choose a supported carrier explicitly.',
  '支持 TCP 和 UDP 业务。请为每个入口指定一个固定出口或使用正向多出口策略。':
    'TCP and UDP traffic are supported. Choose one fixed exit per entry or a forward multi-exit policy.',
  '每个入口在各出口独占一个 WireGuard 内层 TCP 端口。':
    'Each entry needs a dedicated inner WireGuard TCP port on each exit.',
  'TLS 1.3（默认）': 'TLS 1.3 (default)',
  '多路复用 · TLS': 'Multiplexed TLS',
  '多路复用 · WSS': 'Multiplexed WSS',
  'TCP · 仅 WireGuard': 'TCP (WireGuard only)',
  '多路复用 · TCP · 仅 WireGuard': 'Multiplexed TCP (WireGuard only)',
  '非默认承载要求所有入口使用正向自管隧道。请添加中转或选择正向出口策略。':
    'All entries must use managed forward tunnels for non-default carriers. Add a relay or select a forward exit policy.',
  '只允许入口直达自管出口。WireGuard 负责节点间加密和身份验证，不叠加 TLS。双方须在本机为同一端口配置 gost_tcp。':
    'Entries must connect directly to managed exits. WireGuard encrypts and authenticates the link without extra TLS. Both peers must list the same port under gost_tcp.',
  '节点离线或未上报 gost-wg-tcp-v1': 'Nodes offline or missing gost-wg-tcp-v1',
  '请填写双方已授权的 WireGuard 配置名。': 'Enter the WireGuard profile authorized on both peers.',
  'WireGuard 专用 TCP 仅支持入口直达自管出口，请移除中间层、备选中转和商家映射。':
    'WireGuard-only TCP requires direct managed exits. Remove intermediate relays, backup hops and provider mappings.',
  出口策略: 'Exit policy',
  '固定路径（默认）': 'Fixed path (default)',
  不使用: 'None',
  节点上的配置名: 'Node configuration name',
  用量预警与归属: 'Usage alerts and owner',
  '本月入口用量预警 (GiB)': 'Monthly entry alert (GiB)',
  不开启预警: 'Alerts off',
  预览变更: 'Preview changes',
  变更预览: 'Review changes',
  回退预览: 'Review rollback',
  按此顺序下发: 'Deployment order',
  分配结果: 'Assignments',
  自管中转: 'Managed relays',
  变更明细: 'Changes',
  '预览保留 5 分钟，不占用端口。确认时会再次检查版本和节点状态。':
    'The preview expires in five minutes and reserves no ports. Version and node status are checked again on confirmation.',
  确认应用: 'Apply changes',
  确认删除: 'Confirm deletion',
  确认回退: 'Confirm rollback',
  生成接入凭据: 'Generate credentials',
  撤销节点身份: 'Revoke node identity',
  '节点 ID': 'Node ID',
  'Node 版本': 'Node version',
  启用驱动: 'Enabled drivers',
  '监听 IP': 'Bind IP',
  节点共享限速: 'Shared node cap',
  一次性登记令牌: 'Single-use enrollment token',
  'Linux 程序': 'Linux binary',
  '核对命令中的地址可从节点访问，再选择一种方式启动。控制器与 Node 同机时也按此方式接入。':
    'Check that the node can reach the address in the command, then choose a startup method. Follow the same steps if Node shares the controller host.',
  // Traffic, diagnostics and settings
  '按 UTC 自然日统计，容量使用二进制单位。': 'Calendar days use UTC. Volumes use binary units.',
  统计周期: 'Time range',
  统计范围: 'Scope',
  整机网卡: 'Host interfaces',
  入口用量: 'Entry usage',
  中转实测: 'Relay usage',
  今日: 'Today',
  '近 7 天': 'Last 7 days',
  本月: 'This month',
  '近 30 天': 'Last 30 days',
  全部节点: 'All nodes',
  上传: 'Upload',
  下载: 'Download',
  接收: 'Received',
  发送: 'Sent',
  '节点 / 线路': 'Node / route',
  合计: 'Total',
  数据有缺口: 'Partial data',
  '（有缺口）': ' (partial)',
  暂无用量记录: 'No usage records',
  查看节点: 'View nodes',
  查看模板: 'View templates',
  '等待 Node 上报网卡数据，也可以在节点设置中检查所选接口。':
    'Waiting for interface data from Node. Check the interfaces selected in node settings.',
  '在线路模板开启入口计量后，节点会记录之后的新用量。':
    'Enable entry metering in the route template to start recording usage.',
  '在线路模板选择「网卡、入口及自管中转」，并确认配置了自管 IX。':
    'Select “Interfaces, entries and managed relays” in the template and configure a managed IX.',
  '统计所选网卡的所有收发，可能包括转发两侧和其他进程。请勿与入口流量相加。':
    'Includes all traffic on selected interfaces, possibly both sides of forwarding and other processes. Keep this separate from entry usage.',
  '仅汇总已开启计量的前置入口。每条路径计一次，不重复累加中转或落地。':
    'Counts each metered entry path once, excluding relay and destination traffic.',
  '中转监听或隧道的独立读数，多个入口共用时只计一次。商家映射没有自管 Node，无法直接采集。':
    'Shared relay listeners or tunnels count once. Direct metering is unavailable for provider mappings without a managed Node.',
  诊断内容: 'Diagnostics',
  '查看各节点的连接状态、速率和最近上报时间。': 'Check node connectivity, speed and last report.',
  '跟踪下发进度，查看每次变更的执行结果。': 'Track deployment progress and review change results.',
  '选择已提交的版本，预览恢复后的变化。': 'Select a committed revision to preview a rollback.',
  没有可诊断的节点: 'No nodes to inspect',
  '请先登记节点并启动 Node。': 'Register a node and start Node first.',
  '在线表示控制器收到心跳。请单独验证落地服务和实际业务连接。':
    'Online means the controller received a heartbeat. Check the destination service and real connections separately.',
  暂无变更记录: 'No changes yet',
  '提交线路或资源变更后，可以在这里跟踪执行结果。': 'Track results here after changing a route or resource.',
  查看记录: 'View record',
  查看进度: 'View progress',
  关闭变更结果: 'Dismiss result',
  变更结果: 'Change result',
  节点确认进度: 'Node acknowledgments',
  原始错误: 'Original error',
  操作记录: 'Audit log',
  最近的管理操作: 'Recent admin actions',
  控制器: 'Controller',
  管理地址: 'Admin address',
  程序版本: 'Version',
  配置版本: 'Revision',
  管理指纹: 'Fingerprint',
  外观: 'Appearance',
  界面外观: 'Appearance',
  备份与恢复: 'Backup and recovery',
  '下载一致的控制器数据库副本。备份包含身份与访问凭据，请加密离线保存，另行保管外部 TLS 证书和密钥。':
    'Download a consistent copy of the controller database. It contains credentials. Keep an encrypted copy offline and store external TLS certificates and keys separately.',
  加密备份: 'Encrypted backup',
  下载明文备份: 'Download unencrypted',
  '正在准备备份…': 'Preparing backup…',
  如何在新控制器恢复: 'Restore on a new controller',
  '隔离旧控制器，使用全新的数据目录离线恢复。启动后核对各节点已执行的配置版本。':
    'Isolate the old controller. Restore offline into a fresh data directory and check each node’s revision after startup.',
  离线恢复命令: 'Offline restore command',
  备份口令: 'Backup passphrase',
  再次输入口令: 'Repeat passphrase',
  '至少 16 个字符。请使用独立口令并另行保管，遗失后无法恢复。':
    'Use a unique passphrase of at least 16 characters. Store it separately. A lost passphrase cannot be recovered.',
  '使用 age 格式加密整个控制器数据库。恢复时指定 --passphrase-file。':
    'Encrypt the database in age format. Use --passphrase-file when restoring.',
  加密并下载: 'Encrypt and download',
  'API 密钥': 'API keys',
  新建密钥: 'New key',
  '使用 Bearer 令牌访问': 'Use a bearer token to access',
  '。可按应用分别签发密钥并随时撤销。': '. Issue one key per application and revoke it at any time.',
  '新建 API 密钥': 'New API key',
  生成密钥: 'Generate key',
  应用名称: 'Application name',
  '例如 Xboard': 'e.g. Xboard',
  权限: 'Permissions',
  只读: 'Read only',
  读写: 'Read and write',
  '只读可查看全部资源、用量与作业。读写还可提交目录变更。密钥不能管理身份或下载备份。':
    'Read access covers all resources, usage and jobs. Write access also allows catalog changes. Keys cannot manage identities or download backups.',
  'API 密钥已生成': 'API key generated',
  '密钥仅显示一次。请保存到安全位置，关闭后将无法再次查看。':
    'Save this key securely now. It will only be shown once.',
  'Bearer 令牌': 'Bearer token',
  撤销: 'Revoke',
  撤销密钥: 'Revoke key',
  // Customer portal
  用户中心: 'User center',
  用户中心已刷新: 'User center refreshed',
  '正在连接用户中心…': 'Connecting to user center…',
  我的订阅: 'My subscriptions',
  选购套餐: 'Plans',
  订单与余额: 'Orders and balance',
  邀请奖励: 'Referrals',
  工单: 'Tickets',
  查看可购套餐: 'Browse plans',
  我的入口: 'My endpoints',
  '暂无订阅。': 'No subscriptions yet.',
  有效: 'Active',
  已到期: 'Expired',
  已停止提供此入口: 'Endpoint discontinued',
  '入口当前不可用，请联系管理员。': 'Endpoint unavailable. Contact the administrator.',
  '每个套餐独立分配入口，续费会延长期限，不会重置已用流量。':
    'Each plan has separate endpoints. Renewing extends the term and keeps existing usage.',
  '没有可购买的套餐，请联系管理员。': 'No plans are available. Contact the administrator.',
  购买: 'Buy',
  续费: 'Renew',
  确认购买: 'Confirm purchase',
  '抵扣码（可选）': 'Discount code (optional)',
  '确认后将从账户余额预扣套餐费用，抵扣码生效时仅扣减折后金额。分配失败并回退后返还。':
    'Confirm to reserve the price from your balance after any discount. The amount is refunded if allocation fails and rolls back.',
  确认使用余额: 'Pay from balance',
  '订单已受理，等待节点确认。请勿重复下单。':
    'Order received. Wait for node confirmation before ordering again.',
  订单已提交: 'Order submitted',
  最近订单: 'Recent orders',
  '金额按人民币结算。仅下发成功的订单发放权益，失败后回退并返还余额。':
    'Payments are in CNY. Access starts after successful deployment. Failed deployments roll back and restore your balance.',
  '暂无订单。': 'No orders yet.',
  余额流水: 'Balance history',
  '暂无余额变动。': 'No balance changes.',
  余额: 'Balance',
  兑换: 'Redeem',
  兑换余额: 'Redeem credit',
  兑换码: 'Redemption code',
  兑换成功: 'Credit redeemed',
  邀请好友: 'Invite friends',
  复制邀请码: 'Copy invitation code',
  邀请码: 'Invitation code',
  已邀请: 'Invited',
  返佣比例: 'Commission rate',
  可申请额度: 'Available to withdraw',
  '好友注册时填写邀请码，按其购买套餐实际使用的余额计算奖励。开通成功后奖励进入可用余额。':
    'Friends enter your code when signing up. Earn commission on the amount they spend on plans. Rewards are credited when the plan activates.',
  申请提现: 'Request withdrawal',
  提现记录: 'Withdrawals',
  '暂无提现。': 'No withdrawals yet.',
  申请返佣提现: 'Withdraw commission',
  '金额（元）': 'Amount (CNY)',
  '申请金额从余额扣除，管理员拒绝时退回。实际结算需联系管理员。':
    'The requested amount is deducted and refunded if declined. Contact the administrator for settlement.',
  提交申请: 'Submit request',
  提现申请已提交: 'Withdrawal requested',
  提交工单: 'New ticket',
  主题: 'Subject',
  内容: 'Message',
  '请勿粘贴支付密钥、密码或令牌。': 'Do not paste payment keys, passwords or tokens.',
  '暂无工单。': 'No tickets yet.',
  关闭工单: 'Close ticket',
  发送回复: 'Send reply',
  确认关闭: 'Confirm closure',
  '关闭后无法继续回复。': 'Replies are disabled after closing.',
  已回复: 'Answered',
  待回复: 'Awaiting reply',
  已关闭: 'Closed',
  处理中: 'Processing',
  已回退: 'Rolled back',
  已结算: 'Settled',
  已退回: 'Returned',
  // Checkout
  充值: 'Top up',
  返回用户中心: 'Back to user center',
  余额充值: 'Top up balance',
  '正在核对订单…': 'Checking orders…',
  新订单: 'New order',
  支付方式: 'Payment method',
  '充值金额（人民币）': 'Amount (CNY)',
  创建待支付订单: 'Create payment order',
  '暂未开放充值，请联系管理员。': 'Top-ups are unavailable. Contact the administrator.',
  '支付渠道返回后，刷新订单查看到账状态。遇到延迟请保留订单号，先核对原订单，避免重复支付。':
    'Refresh orders after returning from checkout. If delayed, keep the order ID and check the original order before paying again.',
  最近充值: 'Recent top-ups',
  刷新订单: 'Refresh orders',
  暂无充值记录: 'No top-ups yet',
  '正式渠道。确认金额后再前往收银台。': 'Live payment. Verify the amount before checkout.',
  '测试渠道。即使支付成功也不会增加余额。':
    'Test payment. Your balance will stay unchanged even if payment succeeds.',
  '请返回用户中心登录后再充值。': 'Return to the user center and sign in before topping up.',
  '渠道已确认，余额已入账。': 'Payment confirmed. Balance credited.',
  '订单待确认。请仅在尚未付款时前往收银台。':
    'Pending confirmation. Only proceed to checkout if you have not paid.',
  '已完成测试，余额未变动。': 'Test complete. Balance unchanged.',
  '创建订单失败，请核对渠道配置。': 'Order creation failed. Check payment channel settings.',
  '金额须为正数，最多保留两位小数。': 'Enter a positive amount with up to two decimal places.',
  '请按显示的单笔范围填写金额。': 'Enter an amount within the displayed limits.',
  支付宝: 'Alipay',
  微信支付: 'WeChat Pay',
  易支付: 'Epay',
  '支付宝 · 测试': 'Alipay · Test',
  '微信支付 · 测试': 'WeChat Pay · Test',
  '易支付 · 测试': 'Epay · Test',
  'Stripe Checkout · 测试': 'Stripe Checkout · Test',
  'PayPal · 测试': 'PayPal · Test',
  正在创建: 'Creating',
  待确认: 'Pending',
  '测试完成，未入账': 'Test complete, no credit',
  已入账: 'Credited',
  创建失败: 'Creation failed',
  请核对: 'Check order',
  前往收银台: 'Proceed to checkout',
  微信扫码支付: 'Scan with WeChat',
  本订单微信付款码: 'WeChat payment code for this order',
  '收银台入口已关闭，如已支付请联系管理员核对。':
    'Checkout is closed. If already paid, contact the administrator.',
  // Batch actions
  批量操作类型: 'Batch action type',
  管理已有线路: 'Manage routes',
  '新增 / 导入': 'Add / import',
  筛选线路: 'Filter routes',
  '名称、端口、节点或落地': 'Name, port, node or destination',
  按分组筛选: 'Filter by group',
  全部分组: 'All groups',
  未分组: 'Ungrouped',
  按状态筛选: 'Filter by status',
  全部状态: 'All statuses',
  已选线路: 'Selected routes',
  本页: 'This page',
  选中筛选结果: 'Select all matches',
  清空: 'Clear',
  上一页: 'Previous',
  下一页: 'Next',
  对已选线路执行: 'Action for selected routes',
  修改模板或落地: 'Change template or destination',
  调整分组: 'Edit groups',
  重启入口: 'Restart entries',
  导出文件: 'Export file',
  保持原模板: 'Keep template',
  保持原落地: 'Keep destination',
  落地操作: 'Destination action',
  修改地址和端口: 'Change address and port',
  只修改地址: 'Change address only',
  只修改端口: 'Change port only',
  引用已登记的落地: 'Use a saved destination',
  新落地: 'New destination',
  '填写固定地址会解除所选线路对原落地资源的引用。':
    'A fixed address unlinks the original destination resource.',
  请选择落地资源: 'Choose a destination',
  副本的入口端口: 'Entry ports for copies',
  沿用当前端口: 'Keep current ports',
  按列表分配: 'Use a list',
  按目录顺序填写端口: 'Ports in catalog order',
  '端口数量与选中线路数一致，请在预览中核对对应关系。':
    'Enter one port per selected route. Review assignments in the preview.',
  分组操作: 'Group action',
  加入分组: 'Add to groups',
  移出分组: 'Remove from groups',
  替换全部分组: 'Replace all groups',
  填写分组名: 'Group names',
  导出格式: 'Export format',
  'JSON · 保留线路配置': 'JSON · route configuration',
  'TXT · 端口、落地和名称': 'TXT · ports, destinations and names',
  使用模板: 'Template',
  '请选择，JSON 沿用原模板': 'Choose a template or keep the one in JSON',
  导入后的状态: 'State after import',
  '按原设置，文本默认启用': 'Preserve state, enable text imports',
  全部停用: 'Disable all',
  全部启用: 'Enable all',
  手动粘贴或从文件载入: 'Paste or load a file',
  '选择 TXT / JSON': 'Choose TXT / JSON',
  端口范围和导入规则: 'Port ranges and import rules',
  '文本每行一条，格式为「入口端口 → 落地地址:端口 名称」。入口留空则自动分配，文本需要指定模板。空行和以 # 开头的行会被跳过。':
    'Enter one route per line as “entry port → destination:port name”. Omit the entry port for automatic allocation. Text imports require a template. Blank lines and lines starting with # are skipped.',
  '将重建已启用线路的入口监听，现有连接可能中断。已停用线路保持停用。':
    'Rebuilding active listeners may interrupt connections. Disabled routes stay disabled.',
  '只删除勾选的线路。没有其他引用的自管中转端口会被释放。':
    'Delete only checked routes. Release managed relay ports with no remaining references.',
  '停用会断开这些线路的转发。重新启用时会再次检查端口。':
    'Disabling stops forwarding on these routes. Ports are checked again when you enable them.',
  // Map, ports, DNS and status dashboard
  '显示标注位置与规划路径，多出口显示所有可选分支。':
    'Shows mapped locations and planned paths, including all possible exits.',
  显示全部: 'Show all',
  网络地理位置: 'Network locations',
  '编辑节点、商家映射或落地资源，在「地图位置」标注经纬度。未标注的线路段不会绘制。':
    'Set coordinates under Map location for nodes, provider mappings or destinations. Unmapped segments are omitted.',
  '蓝色为在线节点，橙色为未连接，绿色为商家或落地。':
    'Blue marks online nodes, orange marks offline nodes, and green marks providers or destinations.',
  'Natural Earth · 离线底图': 'Natural Earth · Offline map',
  线路详情: 'Route details',
  '按协议核对已提交的监听和 NAT 映射。实际占用以下发时的绑定检查为准。':
    'Review committed listeners and NAT mappings by protocol. Port availability is checked at deployment.',
  编辑端口池: 'Edit port pool',
  筛选协议: 'Filter protocol',
  '正在读取端口池…': 'Loading port pool…',
  '请先添加节点。': 'Add a node first.',
  空闲: 'Free',
  已用: 'In use',
  可用: 'Available',
  独占: 'Exclusive',
  排除: 'Excluded',
  冲突: 'Conflict',
  '这个范围没有匹配的端口。': 'No matching ports in this range.',
  '按指定顺序选取在线节点的公网地址。不会改变转发线路。':
    'Use the public addresses of online nodes in order of priority. Forwarding routes stay unchanged.',
  新建记录: 'New record',
  '正在载入…': 'Loading…',
  暂无记录: 'No records yet',
  '只会同步明确授权的单值 A 或 AAAA 记录。':
    'Sync only explicitly authorized single-value A or AAAA records.',
  '控制器未配置凭据。请先配置 HOPAXIS_DNS_FILE。支持 Cloudflare、阿里云、腾讯云 DNSPod、华为云与 HTTPS Webhook。':
    'Set HOPAXIS_DNS_FILE to configure credentials for Cloudflare, Alibaba Cloud, Tencent DNSPod, Huawei Cloud or an HTTPS webhook.',
  '动态 DNS 记录': 'Dynamic DNS record',
  服务商配置: 'Provider profile',
  区域: 'Zone',
  记录名: 'Record name',
  记录类型: 'Record type',
  地址来源: 'Address sources',
  '首选节点排在最上面。只选一台时不切换。':
    'The first node has priority. Select just one for a fixed source.',
  上移: 'Move up',
  下移: 'Move down',
  '启用后每分钟检查。管理连接离线会跳过该节点。请确认此域名没有其他用途，同步不会验证业务可达性。':
    'Checks run every minute and skip offline nodes. Use a dedicated record. Application reachability is not tested.',
  '启用定时同步，允许更新 DNS': 'Schedule sync and allow DNS updates',
  同步: 'Sync',
  移除: 'Remove',
  状态: 'Status',
  上游优先级: 'Upstream priority',
  最近同步: 'Last sync',
  地址: 'Address',
  状态看板: 'Status dashboard',
  '汇总管理连接的在线样本。实际业务是否可用，请另行检测。':
    'Availability is based on management heartbeats. Test service connectivity separately.',
  公开状态页: 'Public status page',
  '正在获取在线率…': 'Loading uptime…',
  全局资源: 'All resources',
  节点在线: 'Online nodes',
  入口监听: 'Entry listeners',
  中转监听: 'Relay listeners',
  共享中转: 'Shared relays',
  入口流量排行: 'Top entry traffic',
  '7 天': '7 days',
  '30 天': '30 days',
  告警事件: 'Alerts',
  管理在线率: 'Management uptime',
  未公开: 'Private',
  打开公开页: 'Open public page',
  '暂无事件。通知是否开启不影响本页记录。': 'No events. Events are recorded even with alerts disabled.',
  '尚无该时段的入口计量。按 UTC 汇总前十条线路。':
    'No entry readings for this period. The top ten routes are ranked by UTC usage.',
  '接入节点并开通线路后可查看。': 'Connect a node and create a route first.',
  '允许匿名访问 /status': 'Allow anonymous access to /status',
  '关闭后清空发布清单，历史数据仍保留在管理端。':
    'Disabling clears the public list. The console retains the history.',
  搜索资源: 'Find resources',
  输入节点或线路名称: 'Enter a node or route name',
  公开别名: 'Public alias',
  保存发布范围: 'Save selection',
  服务状态: 'Service status',
  连接异常: 'Disconnected',
  部分异常: 'Degraded',
  '正在加载状态…': 'Loading status…',
  每分钟刷新一次: 'Updates every minute',
  状态页未开放: 'Status page unavailable',
  '暂时没有最新状态，请稍后重试。': 'Status unavailable. Try again later.',
  无法同步: 'Sync failed',
  '在线率按管理连接采样计算，不代表端到端业务可达率。未采样时段不计入。':
    'Uptime measures management connectivity. End-to-end service availability may differ. Unsampled periods are excluded.',
  // Monitoring and maintenance
  '单独检查节点资源和已配置的业务路径。': 'Check node resources and configured paths independently.',
  资源监控: 'Resource monitor',
  监控节点: 'Monitored node',
  内存: 'Memory',
  磁盘: 'Disk',
  数据盘: 'Data disk',
  暂无数据: 'No data',
  暂无负载数据: 'No load data',
  '已连接 TCP / 在用 UDP 套接字': 'Established TCP / active UDP sockets',
  网卡公网地址: 'Public addresses',
  其他网卡地址: 'Other addresses',
  运行时间: 'Uptime',
  采集时间: 'Sampled at',
  '最近 24 小时': 'Last 24 hours',
  监控指标: 'Metric',
  '读取历史中…': 'Loading history…',
  '每分钟保留一个样本。曲线断开表示缺少读数，容器内的读数以节点可见的资源为准。':
    'One sample per minute. Gaps indicate missing readings. Containers report resources visible to Node.',
  '暂无该指标历史。CPU 需要两次采样，无法采集的指标不会记为零。':
    'No history for this metric. CPU needs two samples. Missing measurements are excluded.',
  '节点尚未连接。以下读数保留上一次上报结果。': 'Node disconnected. Showing its last report.',
  '等待 Node 上报资源样本。旧版节点请先升级。': 'Waiting for samples from Node. Upgrade older nodes first.',
  '24 小时前': '24 hours ago',
  '12 小时前': '12 hours ago',
  现在: 'Now',
  链路测试: 'Path test',
  最近测试: 'Recent tests',
  '读取记录中…': 'Loading records…',
  尚未接入节点: 'No nodes connected',
  '请先接入一台自管节点。': 'Connect a managed node first.',
  没有可测试的线路: 'No routes to test',
  '启用线路后可检查每一段的连接状态。': 'Enable a route to check each segment.',
  查看线路: 'View routes',
  线路与入口: 'Route and entry',
  检查方式: 'Test type',
  自管节点区段: 'Managed segment',
  '分段 TCP 测速': 'Segment TCP speed',
  '分段 UDP 测速': 'Segment UDP speed',
  '整链 TCP 测速': 'Full path TCP speed',
  '整链 UDP 测速': 'Full path UDP speed',
  开始测试: 'Run test',
  '每个自管节点向自己的下一跳检测 3 次。只检查 TCP 建连，未验证应用响应。':
    'Each managed node checks its next hop three times. TCP tests only verify connection setup.',
  '每个自管节点向自己的下一跳检测 3 次。ICMP 需要系统允许，超时不能直接认定业务不可用。':
    'Each managed node probes its next hop three times. ICMP requires system permission. Timeouts alone do not prove service failure.',
  'TCPing 历史': 'TCPing history',
  'Ping 历史': 'Ping history',
  自动探测: 'Scheduled checks',
  '每 5 分钟': 'Every 5 minutes',
  '每 15 分钟': 'Every 15 minutes',
  '每 30 分钟': 'Every 30 minutes',
  每小时: 'Hourly',
  应用周期: 'Apply schedule',
  分段延迟趋势: 'Segment latency',
  '暂无样本，请先测试或启用周期探测。': 'No samples yet. Run a test or enable scheduled checks.',
  部分成功: 'Partial success',
  接收端就绪: 'Receiver ready',
  等待结果: 'Awaiting results',
  '维护任务使用节点管理连接，升级与回退需要本机授权。':
    'Maintenance uses the management connection. Upgrades and rollbacks require local authorization.',
  批量操作: 'Bulk actions',
  管理代理: 'Management proxy',
  版本升级: 'Upgrade',
  版本回退: 'Roll back',
  最近任务: 'Recent tasks',
  暂无维护记录: 'No maintenance records',
  '提交后可在这里确认每台节点的结果。': 'Review each node’s result here after submitting.',
  连接方式: 'Connection mode',
  指定代理: 'Custom proxy',
  系统环境变量: 'System environment',
  直接连接: 'Direct',
  代理地址: 'Proxy address',
  目标版本: 'Target version',
  已核对选择范围和影响: 'I have reviewed the selection and impact',
  提交任务: 'Submit task',
  等待节点: 'Waiting for node',
  已确认: 'Confirmed',
  执行失败: 'Failed',
  任务已过期: 'Task expired',
  身份已撤销: 'Identity revoked',
  // Notifications, assistant and plugin store
  '跟踪节点上下线、资源超限、动态限速、计量异常和本月用量。':
    'Track node connectivity, resource limits, rate limits, metering errors and monthly usage.',
  配置通知: 'Configure alerts',
  '正在读取通知记录…': 'Loading alerts…',
  通知已关闭: 'Alerts off',
  发送测试通知: 'Send test alert',
  暂无发送记录: 'No alerts sent',
  '请先配置渠道，启用后仅在状态变化时推送。':
    'Configure a channel. Once enabled, alerts are sent on status changes.',
  启用通知: 'Enable alerts',
  '保存并启用后，会将状态变化发送至所选渠道。': 'Save and enable to send updates to the selected channel.',
  发送方式: 'Channel',
  'SMTP 邮件': 'SMTP email',
  'SMTP 地址与端口': 'SMTP host and port',
  发信邮箱: 'Sender email',
  '收件邮箱或 Telegram 会话 ID': 'Recipient email or Telegram chat ID',
  'Bot Token、Webhook 完整地址或 SMTP 授权码': 'Bot token, full webhook URL or SMTP password',
  '同一渠道留空可保留先前的密钥。': 'Leave blank to retain credentials for the same channel.',
  '仅支持 HTTPS 或加密 SMTP。': 'Only HTTPS and encrypted SMTP are supported.',
  资源预警百分比: 'Resource alert threshold (%)',
  '日报小时 (UTC)': 'Daily report hour (UTC)',
  发送每日用量报告: 'Send daily usage reports',
  '通知记录和配置保存在控制器。密钥会随备份一起导出，请加密保管。':
    'The controller stores notification records and settings. Backups include credentials. Encrypt them for storage.',
  '将向已配置的接收方实际发送一条测试消息。': 'This sends a real test message to the configured recipient.',
  确认发送: 'Confirm send',
  '只读查询当前控制器。每次提问都会重新读取数据。':
    'Read-only queries use a fresh controller snapshot each time.',
  '模型与 MCP': 'Model and MCP',
  '想了解什么？': 'What would you like to know?',
  '例如，今天的入口流量是多少？': 'How much entry traffic was there today?',
  快捷本地查询: 'Quick local queries',
  本地查询: 'Local query',
  'AI 分析': 'AI analysis',
  查询结果: 'Query results',
  本页记录: 'Page history',
  '选择快捷查询，或输入节点、流量、线路、变更相关的问题。离开此页后记录清空。':
    'Choose a quick query or ask about nodes, traffic, routes or changes. Leaving this page clears the history.',
  '默认本地查询，问题原文不会发送给模型。':
    'Queries run locally by default. Your question stays on the controller.',
  '本地查询 · 模型未启用 · 不向外发送数据': 'Local queries · Model disabled · No external requests',
  运行概览: 'Overview',
  节点在线情况: 'Node availability',
  今天的入口流量: 'Entry traffic today',
  '近 7 天流量': 'Traffic over the last 7 days',
  线路与监听: 'Routes and listeners',
  最近变更: 'Recent changes',
  本地数据: 'Local data',
  目标主机: 'Target host',
  '允许 AI 分析': 'Allow AI analysis',
  服务地址: 'Service URL',
  '仅接受声明式清单。BBR 默认只读，写入和恢复需要本机授权与管理员二次确认。':
    'Only declarative manifests are accepted. BBR is read-only by default. Changes and restores require local authorization and a second admin confirmation.',
  商店: 'Store',
  插件管理: 'Plugin management',
  参数方案: 'Parameter plans',
  任务回执: 'Task results',
  事件: 'Events',
  导入清单: 'Import manifest',
  导入离线清单: 'Import offline manifest',
  校验并加入商店: 'Verify and add',
  来源标识: 'Source ID',
  'JSON 清单': 'JSON manifest',
  '固定 SHA-256': 'Pinned SHA-256',
  未安装: 'Not installed',
  安装: 'Install',
  卸载: 'Uninstall',
  升级: 'Upgrade',
  移除来源: 'Remove source',
  清除方案: 'Clear plan',
  核对清单与摘要: 'Check manifest and digest',
  来源: 'Source',
  插件: 'Plugin',
  允许动作: 'Allowed actions',
  读取平台信息: 'Read platform info',
  检查网络参数: 'Inspect network settings',
  核对并保存方案: 'Check and save plan',
  应用到节点: 'Apply to node',
  恢复原参数: 'Restore original settings',
  任务失败: 'Task failed',
  已取消: 'Canceled',
  已过期: 'Expired',
  目标拥塞控制算法: 'Target congestion control',
  目标默认队列: 'Target queue',
  核对并保存: 'Check and save',
  提交检查: 'Submit check',
  确认安装: 'Confirm install',
  确认启用: 'Confirm activation',
  确认停用: 'Confirm deactivation',
  确认卸载: 'Confirm uninstall',
  确认升级: 'Confirm upgrade',
  确认移除来源: 'Confirm source removal',
  确认清除方案: 'Confirm removal',
  暂无参数方案: 'No plans',
  暂无任务回执: 'No task results',
  暂无事件: 'No events',
  '在商店操作插件后可在这里查看记录。': 'Actions on store plugins will appear here.',
  // Plan management and billing
  套餐商店: 'Plan store',
  购买套餐: 'Buy a plan',
  套餐列表: 'Plans',
  立即购买: 'Buy now',
  前往登录: 'Sign in',
  返回商店: 'Back to store',
  返回首页: 'Back to home',
  返回控制台: 'Back to console',
  管理控制台: 'Admin console',
  '用户门户独立登录，按账户和订阅分配入口。':
    'The user portal has its own sign-in. Entries are allocated by account and subscription.',
  '读取账户资料…': 'Loading accounts…',
  账户: 'Accounts',
  套餐: 'Plans',
  订阅与订单: 'Subscriptions and orders',
  流水与券码: 'Transactions and codes',
  返佣提现: 'Commission withdrawals',
  账户管理内容: 'Account management',
  添加用户: 'Add user',
  '先添加用户，或在设置中开放注册。': 'Add a user or enable registration in settings.',
  可登录: 'Active',
  已禁用: 'Disabled',
  调账: 'Adjust',
  管理: 'Manage',
  销售方案: 'Plans for sale',
  新建套餐: 'New plan',
  '先创建带端口池的线路模板和落地资源，再上架套餐。':
    'Create a route template with a port pool and a destination before listing plans.',
  已下架: 'Unlisted',
  需复核: 'Review needed',
  公开: 'Public',
  需授权: 'Restricted',
  下架: 'Unlist',
  上架: 'List',
  兑换与抵扣: 'Credit and discounts',
  发放券码: 'Issue code',
  '账户 ID': 'Account ID',
  邀请人: 'Referrer',
  重设密码: 'Reset password',
  禁用登录: 'Disable login',
  启用登录: 'Enable login',
  赠送套餐: 'Gift a plan',
  撤销授权: 'Revoke access',
  允许购买: 'Allow purchase',
  '暂无需授权的套餐。': 'No restricted plans.',
  用户中心设置: 'User center settings',
  开放注册: 'Allow registration',
  '无需验证邮箱所有权。公开部署前请评估滥用风险。':
    'Email ownership is not verified. Assess abuse risks before enabling public access.',
  开放工单: 'Enable tickets',
  '邀请人返佣比例 (%)': 'Referral commission (%)',
  允许申请返佣提现: 'Allow commission withdrawals',
  '实际付款由管理员线下完成。': 'Administrators settle payments offline.',
  初始密码: 'Initial password',
  '12–72 字节，请安全交付。': '12–72 bytes. Deliver securely.',
  重设并注销现有会话: 'Reset and sign out existing sessions',
  允许登录: 'Allow sign-in',
  授权购买: 'Grant purchase access',
  撤销购买权限: 'Revoke purchase access',
  调整余额: 'Adjust balance',
  '调账金额（元，扣款填负数）': 'Amount in CNY (negative for deductions)',
  原因: 'Reason',
  核对: 'Review',
  确认调账: 'Confirm balance change',
  确认入账: 'Post adjustment',
  发布套餐: 'Publish plan',
  核对套餐: 'Review plan',
  套餐名称: 'Plan name',
  指定落地: 'Destination',
  '售价（元）': 'Price (CNY)',
  每次购买天数: 'Days per purchase',
  最大在用订阅数: 'Maximum active subscriptions',
  '同时使用 IP 数': 'Concurrent IPs',
  并发连接数: 'Concurrent connections',
  '每入口流量 (GiB)': 'Traffic per entry (GiB)',
  流量重置: 'Traffic reset',
  '每月 1 日 UTC': 'First day of each month (UTC)',
  不重置: 'Never',
  '每周一 UTC': 'Every Monday (UTC)',
  '每日 UTC': 'Daily (UTC)',
  所有已登录用户均可购买: 'Available to all signed-in users',
  '默认需在账户详情授权。': 'By default, grant access in account details.',
  确认发布: 'Confirm publication',
  购买范围: 'Eligible users',
  模板: 'Template',
  下架套餐: 'Unlist plan',
  上架套餐: 'List plan',
  确认赠送: 'Confirm gift',
  停用订阅: 'Disable subscription',
  生成券码: 'Generate code',
  类型: 'Type',
  余额兑换码: 'Credit code',
  套餐抵扣码: 'Discount code',
  '兑换金额（元）或抵扣比例 (%)': 'Credit (CNY) or discount (%)',
  发放数量: 'Uses',
  有效天数: 'Validity (days)',
  券码: 'Code',
  撤销券码: 'Revoke code',
  确认已付款: 'Confirm payment',
  确认已结算: 'Confirm settlement',
  退回申请: 'Decline request',
  退回: 'Decline',
  订阅管理: 'Subscriptions',
  '仅处理人民币余额充值，支付密钥从控制器的独立文件加载。':
    'CNY balance top-ups only. The controller loads payment credentials from a separate file.',
  配置渠道: 'Configure channels',
  '正在读取订单…': 'Loading orders…',
  收款配置: 'Payment settings',
  '最近 100 笔订单': 'Last 100 orders',
  异步通知地址: 'Callback URL',
  打开用户充值页: 'Open top-up page',
  配置支付渠道: 'Configure payment channels',
  '每笔最低金额（元）': 'Minimum per order (CNY)',
  '每笔最高金额（元）': 'Maximum per order (CNY)',
  '真实收款，核实后入账': 'Live payment. Credit after verification.',
  '仅测试，不入账': 'Test only. No credit.',
  '停止新订单后仍会核对已有订单的回调。测试渠道不会改变用户余额。':
    'Existing callbacks are verified even when new orders are disabled. Test payments leave the balance unchanged.',
  '尚未配置商户。设置 HOPAXIS_PAYMENT_FILE 指向独立 JSON 文件并重启控制器，再选择要启用的渠道。':
    'Set HOPAXIS_PAYMENT_FILE to a separate JSON file and restart the controller. Then select payment channels to enable.',
  '尚未加载商户文件，可先设置单笔金额范围。': 'No merchant file loaded. You can set order limits now.',
  '启用正式渠道后用户可以发起真实付款。请先核对商户身份、币种和公网回调地址。':
    'Live channels accept real payments. Verify merchant identity, currency and public callback URLs first.',
  // Additional editor and job labels
  上传与下载合计: 'Upload and download',
  仅上传: 'Upload only',
  仅下载: 'Download only',
  较大方向: 'Larger direction',
  每天: 'Daily',
  每周一: 'Every Monday',
  每月: 'Monthly',
  '每个入口的额度 (GiB)': 'Quota per entry (GiB)',
  计量倍率: 'Usage multiplier',
  额度计量方向: 'Metered direction',
  '重置周期 (UTC)': 'Reset interval (UTC)',
  每月重置日: 'Monthly reset day',
  '到期时间（浏览器本地时区）': 'Expires (browser time zone)',
  '留空表示永久有效。到期后暂停本条线路的入口，保留监听端口。':
    'Leave blank for no expiry. Expiry pauses this route’s entries and reserves the listening ports.',
  '只在按月重置时生效。': 'Only applies to monthly resets.',
  '主备 · 连接失败后尝试下一个出口': 'Failover · try the next exit if a connection fails',
  '轮询 · 按新连接分配': 'Round robin · distribute new connections',
  '每台入口共享来源 IP 数': 'Shared source IP limit per entry node',
  每台入口共享会话数: 'Shared sessions per entry node',
  '0 不限制，同机同来源跨规则只占一个 IP。': '0 is unlimited. One address counts once across the node.',
  'TCP 和 UDP 分别计会话。握手期间也会预占名额。':
    'TCP and UDP sessions count separately, including pending connections.',
  '填 0 不设流量上限。': '0 means no data allowance limit.',
  '请设置共享额度、入口连接限制或动态限速。':
    'Set a data allowance, a session limit or a dynamic rate limit.',
  每台入口: 'Per entry node',
  会话: 'Sessions',
  入口会话限制: 'Entry session policy',
  双向活跃: 'Bidirectional',
  '随机 · 每个新会话独立选择出口': 'Random · pick an exit for each new session',
  '来源 IP 哈希 · 同一来源优先使用相同出口': 'Source IP hash · prefer the same exit for each address',
  首选失败后重选: 'Retried after a connection failure',
  '低延迟 · 按近期建连耗时优选': 'Low latency · favor faster recent connections',
  '反向 · 出口主动连接入口': 'Reverse · exit connects to entry',
  '可信 PROXY 上游 IP 或 CIDR': 'Trusted PROXY upstream IPs or CIDRs',
  '向落地传递真实 IP': 'Forward the client IP to the destination',
  '目标 TLS 证书校验名': 'TLS server name',
  '目标 WSS 路径': 'WSS path',
  '入口 TCP Fast Open': 'Entry TCP Fast Open',
  '额度、到期与连接状态': 'Quota, expiry and connections',
  '同时在线 IP 数上限': 'IP limit',
  连接数上限: 'Connection limit',
  动态限速: 'Dynamic rate limit',
  限速状态: 'Rate limit status',
  最近上报: 'Last report',
  到期时间: 'Expires',
  各入口额度: 'Quota per entry',
  当前版本: 'Current revision',
  变更记录: 'Change log',
  所有作业: 'All jobs',
  取消并回退: 'Cancel and roll back',
  回退到此版本: 'Restore this revision',
  取消作业并回退: 'Cancel job and roll back',
  '控制器将按反向顺序恢复旧配置。离线节点需要重新连接并确认回退，期间不能提交新变更。':
    'The controller restores the previous configuration in reverse order. Offline nodes must reconnect and confirm rollback before new changes can be submitted.',
  '服务 ID': 'Service ID',
  '资源 ID': 'Resource ID',
  '模板 ID': 'Template ID',
  '映射 ID': 'Mapping ID',
  接入地址: 'Entry address',
  固定落地: 'Fixed destination',
  允许上游: 'Allowed upstreams',
  核对状态: 'Verification',
  入口地址: 'Entry address',
  落地服务: 'Destination service',
  出口节点: 'Exit nodes',
  入口计量: 'Entry metering',
  入口与中转计量: 'Entry and relay metering',
  允许所有上游: 'All upstreams allowed',
  留空不启用: 'Leave blank to disable',
  '按「本机端口=对外端口」填写，在商家控制台完成对应映射。':
    'Enter local port=public port. Set up the same mapping with your provider.',
  '多个网卡用逗号隔开。避免同时统计物理接口和关联的虚拟接口。':
    'Separate interfaces with commas. Avoid counting both a physical interface and its virtual interfaces.',
  '限制峰值无法保证避免运营商 QoS。nftables 和 iptables 不支持此选项。':
    'Limiting peaks cannot guarantee avoidance of provider QoS. Unsupported with nftables and iptables.',
  '不勾选时允许所有节点使用该映射。': 'Leave all unchecked to allow every node to use this mapping.',
  '仅已确认的映射可用于线路。HopAxis 不会修改商家端口。':
    'Only verified mappings can be used. HopAxis leaves provider ports unchanged.',
  '引用此资源的线路将同时更新。已有商家映射需要重新核对。':
    'Linked routes will also be updated. Verify existing provider mappings again.',
  '修改后，引用此模板的线路会一并更新。确认前请核对影响范围。':
    'Changes also update all routes using this template. Review the impact before confirming.',
  '不同归属的业务单独分配中转。': 'Separate owners use separate relays.',
  '按 UTC 自然月合计各入口，达到阈值仅提示，不暂停转发。模板需启用入口计量。':
    'Sums all entries per UTC calendar month. The alert does not pause forwarding. Enable entry metering in the template.',
  '此线路已停用。保存修改后仍保持停用状态。': 'This route will remain disabled after saving.',
  先接入入口节点: 'Connect an entry node first',
  '每条线路至少需要一个入口节点。': 'Every route needs at least one entry node.',
  // Admin sign-in and delegated access
  我的账号: 'My account',
  '会话已过期，请重新登录。': 'Session expired. Sign in again.',
  '使用刚刷新的动态码，或一枚尚未使用的恢复码。':
    'Use a fresh authenticator code or an unused recovery code.',
  验证器: 'Authenticator',
  '恢复码即将用完，请在退出前重新生成并保存。':
    'You are running low on recovery codes. Generate and save new ones before signing out.',
  重新生成恢复码: 'Regenerate recovery codes',
  '开启后，管理面板、管理员命令和在线交接在密码登录时都要提供动态码或恢复码。':
    'Password sign-in to the dashboard, admin CLI and online handoff will require an authenticator or recovery code.',
  '请立即将这 8 枚一次性恢复码单独存放在安全位置，关闭后无法再次查看。其他管理员会话已退出。':
    'Store these eight single-use recovery codes separately in a safe place now. They will disappear when you close this window. Other admin sessions have ended.',
  '每个动态码只能使用一次，请等待下一次刷新后再登录。验证器遗失时，登录和关闭验证各需一枚恢复码，请至少保留两枚。':
    'Use each code once. Wait for the next code before signing in. Keep at least two recovery codes in case you lose your authenticator, one to sign in and one to disable verification.',
  '请先确认管理命令和自动化任务可提供动态码。设置完成后，其他管理员会话将退出。':
    'Make sure admin commands and automated tasks can supply one-time codes. Setup will end other admin sessions.',
  '请手动添加基于时间的密钥，选择 6 位数字，每 30 秒更新。5 分钟内完成验证，切勿分享密钥。':
    'Add the time-based secret manually. Choose six digits and a 30-second interval. Verify within five minutes and keep the secret private.',
  确认重新生成: 'Confirm regeneration',
  '关闭后只需密码即可登录，其他管理员会话将退出。':
    'Only a password will be required. Other admin sessions will end.',
  '原恢复码将全部失效，其他管理员会话将退出。':
    'All old recovery codes will expire and other admin sessions will end.',
  恢复码已更新: 'Recovery codes updated',
  运行观察员: 'Operations observer',
  审计员: 'Auditor',
  '线路、资源与入口': 'Routes, resources and entries',
  节点与监控记录: 'Nodes and monitoring records',
  流量用量: 'Traffic usage',
  作业与配置历史: 'Jobs and configuration history',
  操作审计: 'Audit log',
  '12 至 72 字节。请用独立密码。': 'Use a unique password of 12–72 bytes.',
  仅限个人资料与改密: 'Profile and password changes only',
  管理员与权限: 'Admins and permissions',
  '管理控制台账号。用户中心的客户账号和订阅在业务管理中单独维护。':
    'Manage dashboard accounts here. Manage customer accounts and subscriptions separately in the billing section.',
  '正在读取账号…': 'Loading accounts…',
  已启用动态码: 'One-time codes enabled',
  仅密码登录: 'Password only',
  长期有效: 'No expiration',
  我的管理员账号: 'My admin account',
  '只能查看授权范围内的数据。如需变更权限或重置验证器，请联系超级管理员。':
    'You can only view authorized data. Contact the super admin to change permissions or reset your authenticator.',
  修改我的密码: 'Change my password',
  创建管理员: 'Create admin',
  '只有 admin 可以分配权限。变更账号后，该账号的所有会话立即失效。':
    'Only admin can grant permissions. Changing an account immediately ends all its sessions.',
  授权: 'Grant access',
  撤销会话: 'Revoke sessions',
  尚未创建子管理员: 'No delegated admins yet',
  '可按工作需要授予只读权限，并设置到期时间。':
    'Grant read-only access as needed and set an expiration date.',
  '仅显示一次。请通过独立安全渠道交给本人。如密钥遗失，需由超级管理员重新生成。':
    'Shown only once. Send the secret privately through a separate secure channel. Only the super admin can replace a lost secret.',
  'TOTP 密钥': 'TOTP secret',
  '在验证器中选择基于时间的密钥，使用 SHA-1、6 位动态码、30 秒周期。':
    'Choose a time-based secret in your authenticator with SHA-1, six digits and a 30-second interval.',
  '账号已更新，原会话已失效': 'Account updated. Previous sessions ended.',
  管理员已创建: 'Admin created',
  保存并撤销会话: 'Save and revoke sessions',
  创建账号: 'Create account',
  登录账号: 'Username',
  '3 至 32 位，小写字母开头，可含数字、下划线和短横线。':
    'Use 3–32 characters starting with a lowercase letter. Digits, underscores and hyphens are allowed.',
  启用动态码: 'Enable one-time codes',
  '创建成功后只显示一次密钥。': 'The secret appears once after account creation.',
  角色: 'Role',
  '到期时间（本地）': 'Expires (local time)',
  '留空表示长期有效。': 'Leave blank for no expiration.',
  '权限仅限读取。线路包含地址和目标，审计包含操作者及登录来源，请按需勾选。':
    'All permissions are read-only. Routes include addresses and destinations. Audit logs identify operators and sign-in sources. Grant only the access needed.',
  '该账号的所有设备将被登出。': 'This account will be signed out on all devices.',
  '该账号的所有设备将被登出。重新启用前无法再次登录。':
    'This account will be signed out on all devices. Sign-in will be blocked until the account is enabled again.',
  重置并撤销会话: 'Reset and revoke sessions',
  确认并撤销会话: 'Confirm and revoke sessions',
  重新生成密钥: 'Regenerate secret',
  关闭动态码: 'Disable one-time codes',
  '原密钥立即失效。关闭动态码后，仅凭密码即可登录。':
    'The old secret expires immediately. Disabling one-time codes allows password-only sign-in.',
  保存并退出登录: 'Save and sign out',
  当前密码: 'Current password',
  // Local mirrors and offline installation
  国内下载: 'China mirrors',
  国内下载与离线安装: 'China mirrors and offline installation',
  '当前控制器没有公开下载目录。可在一台能获取发布包的机器上生成镜像目录，再放到国内服务器。':
    'This controller has no public download directory. Prepare a mirror on a machine with access to release packages and copy it to a server in China.',
  使用本机分发目录: 'Serve files locally',
  '在可信构建机上核对 SHA256SUMS 摘要。将输出的公开目录单独复制到控制器，启动时加 --release-dir /srv/hopaxis/public。只读分发不需要额外端口。':
    'Verify the SHA256SUMS digest on a trusted build machine. Copy only the public directory to the controller and start it with --release-dir /srv/hopaxis/public. Read-only downloads require no extra port.',
  生成镜像目录: 'Prepare mirror directory',
  完全离线: 'Fully offline',
  '将已验证的 Linux 离线包或 Docker 镜像送至目标机器。无需访问 GitHub 或在线安装插件。':
    'Transfer the verified Linux package or Docker image to the target machine. GitHub access and online plugin installation are unnecessary.',
  发布目录: 'Release directory',
  安装类型: 'Installation type',
  转发节点: 'Forwarding node',
  管理面板: 'Control panel',
  'Docker 离线镜像': 'Offline Docker image',
  '仅在信任此控制器及其证书的 Linux 机器上使用。核对清单摘要，再以 root 身份执行。命令只安装文件或载入镜像，不启动服务。':
    'Use only on Linux machines that trust this controller and its certificate. Verify the manifest digest before running as root. The command installs files or loads an image without starting services.',
  安装命令: 'Installation command',
  '请使用支持镜像隔离的新版脚本，核对安装目录和 HTTPS 地址。':
    'Use a newer installer with mirror-only support and verify the installation directory and HTTPS address.',
  '开发版请使用独立测试主机和数据目录。':
    'Use a separate test machine and data directory for development builds.',
  '目标机若不能解析或访问当前控制器，请另用可达的国内 HTTPS 镜像地址和相同的清单。本页不会为不支持镜像隔离的旧脚本生成执行命令。':
    'If the target cannot resolve or reach this controller, use a reachable HTTPS mirror in China with the same manifest. This page only generates commands for installers with mirror-only support.',
  // Route groups, rollout and destination policy
  入口组: 'Entry group',
  出口组: 'Exit group',
  新建入口组: 'New entry group',
  新建出口组: 'New exit group',
  编辑入口组: 'Edit entry group',
  编辑出口组: 'Edit exit group',
  删除入口组: 'Delete entry group',
  删除出口组: 'Delete exit group',
  暂无入口组: 'No entry groups yet',
  暂无出口组: 'No exit groups yet',
  '本月入口用量按当前成员和关联线路统计。统计周期为 UTC 自然月，≥ 表示上报有缺口。':
    'Monthly entry usage covers current members and linked routes. Months use UTC. ≥ indicates missing readings.',
  '本月用量按关联线路当前使用的出口监听汇总，组内去重。共享监听可能包含其他业务，请勿跨组相加。':
    'Monthly usage counts each active exit listener once per group. Shared listeners may include other traffic. Avoid adding totals across groups.',
  '多个模板可引用同一组入口，各自设置新增成员路径。':
    'Templates can share an entry group and define their own paths for new members.',
  '按优先级排列自管出口，引用时需在 GOST 模板选择策略。':
    'Order self-managed exits by priority and select a policy in the GOST template.',
  '统一维护成员和顺序。预览时核对受影响的模板和线路。':
    'Manage membership and order. Review affected templates and routes in the preview.',
  分组类型: 'Group type',
  '请先接入节点。': 'Connect a node first.',
  本月出口监听: 'Exit listeners this month',
  查看引用: 'View references',
  用此组新建模板: 'Create template from group',
  编辑模板: 'Edit template',
  暂无关联线路: 'No linked routes',
  '正在核对动态 DNS 引用…': 'Checking dynamic DNS references…',
  编辑成员: 'Edit members',
  添加成员: 'Add members',
  '选择 1 至 1000 个节点，动态 DNS 按此顺序选取入口。':
    'Select 1–1,000 nodes. Dynamic DNS uses this order to select entries.',
  '按优先级选择 1 至 8 个出口，反向隧道限 1 个，多出口策略至少 2 个。':
    'Choose 1–8 exits by priority. Reverse tunnels require one exit and multi-exit policies require at least two.',
  移除成员: 'Remove member',
  请先解除模板引用: 'Unlink templates first',
  '编辑下列模板，改为手动选择或引用其他组。':
    'Edit these templates to select nodes manually or use another group.',
  等待下发: 'Queued',
  等待重试: 'Waiting to retry',
  需重新预览: 'New preview required',
  '每次只增加一个成员。节点离线或端口冲突时，其他候选可以继续下发。':
    'Add one member at a time. Other candidates can proceed if a node is offline or a port is in use.',
  选择入口组: 'Select entry group',
  管理分组: 'Manage groups',
  '请先在「入口与出口组」创建入口组。': 'Create an entry group in Entry and exit groups first.',
  '正在读取扩容记录…': 'Loading rollout history…',
  查看作业: 'View job',
  单独重试: 'Retry this node',
  取消重试: 'Cancel retry',
  重新选取: 'Select again',
  '已停止重试，等待节点确认回退。': 'Retries stopped. Waiting for rollback confirmation.',
  暂无扩容记录: 'No rollout history',
  '从上方选择要增加成员的入口组。': 'Choose an entry group above to add members.',
  逐一预览: 'Preview each member',
  '每批最多 64 个节点。可沿用各模板的默认路径，或为每个新增入口单独指定中转。':
    'Choose up to 64 nodes per batch. Use each template’s default path or select relays for individual entries.',
  选择候选节点: 'Select candidate nodes',
  '暂无引用模板，本次只增加组成员。若已绑定动态 DNS，成员也会同步更新。':
    'No templates reference this group. Only members will be added. Linked dynamic DNS records will also be updated.',
  移除候选: 'Remove candidate',
  '确认后按成功顺序追加成员，关联模板和动态 DNS 将随之更新。离线和冲突成员会自动重试，可随时取消。':
    'Members are added in order of successful deployment. Linked templates and dynamic DNS update automatically. Offline nodes and conflicts are retried until canceled.',
  查看变更: 'View changes',
  确认下发: 'Confirm deployment',
  '已确认扩容，请查看各成员进度': 'Rollout confirmed. Check each member’s progress.',
  '将撤销该成员的下发，等待节点确认回退。':
    'Cancel this member’s deployment and wait for rollback confirmation.',
  '停止该成员的后续重试。': 'Stop future retries for this member.',
  '将按已审核的路径重新检查这个成员。若有其他变更正在执行，将等待作业结束。':
    'Recheck this member using the approved path after any running change finishes.',
  取消扩容: 'Cancel rollout',
  确认取消: 'Confirm cancellation',
  立即重试: 'Retry now',
  已申请取消: 'Cancellation requested',
  已安排重试: 'Retry scheduled',
  主目标: 'Primary destination',
  审核线路: 'Routes to review',
  监听变更: 'Listener changes',
  确认扩容: 'Confirm rollout',
  备用目标: 'Backup destination',
  恢复: 'Restore',
  保存名单: 'Save list',
  '全局按主机和端口精确匹配。保存名单后，新建、修改和启用线路都会检查主目标、备用目标和商家映射。':
    'Match exact hosts and ports globally. After saving, route creation, edits and activation check primary and backup destinations and provider mappings.',
  '正在核对转发目标…': 'Checking destinations…',
  策略已停用: 'Disabled by policy',
  原已停用: 'Previously disabled',
  受保护: 'Protected',
  可恢复: 'Restorable',
  已启用且命中: 'Enabled matches',
  其中受保护: 'Protected matches',
  预览停用: 'Preview deactivation',
  预览恢复: 'Preview restoration',
  编辑名单: 'Edit list',
  当前禁止的目标: 'Blocked destinations',
  禁止列表: 'Blocklist',
  '名单为空。可添加域名、IPv4 或带方括号的 IPv6 地址和端口。':
    'The list is empty. Add a domain, IPv4 address or bracketed IPv6 address with a port.',
  '保存名单不会自动停用或恢复线路。现有连接仍可能转发，请核对下方命中记录，再单独确认停用。':
    'Saving leaves route states unchanged. Existing connections may continue forwarding. Review matches below and confirm deactivation separately.',
  线路审核: 'Route review',
  暂无待处理线路: 'No routes to review',
  '命中名单、由策略停用及可恢复的线路会显示在这里。':
    'Matches, routes disabled by policy and restorable routes appear here.',
  查找线路或目标: 'Search routes or destinations',
  '线路名、ID 或目标地址': 'Route name, ID or destination',
  处理状态: 'Review status',
  可停用: 'Can disable',
  选择本页可操作的线路: 'Select eligible routes on this page',
  '没有匹配的线路。': 'No matching routes.',
  编辑禁止列表: 'Edit blocklist',
  预览名单变更: 'Preview list changes',
  '每行一个主机和端口，最多 4096 项': 'One host and port per line, up to 4,096 entries',
  '域名忽略大小写和末尾的点。仅匹配填写的主机和端口，不解析 DNS，不支持通配符、CIDR 或端口范围。':
    'Domain names ignore case and trailing dots. Only exact host and port pairs match. DNS lookups, wildcards, CIDR and port ranges are unsupported.',
  '删除一行即可解除该目标的限制。留空并确认将清空整份名单。':
    'Remove a line to unblock that destination. Confirming an empty list clears all entries.',
  确认清空名单: 'Confirm clearing the list',
  确认保存名单: 'Confirm saving the list',
  '只更新全局名单。已启用的命中线路仍在转发，需另行停用。解除限制后线路也会保持停用。':
    'Only the global list changes. Disable matching active routes separately. Unblocked routes remain disabled.',
  '所选线路的所有入口都将停用，包括未命中的目标。现有连接可能中断。':
    'Disable every entry on the selected routes, including unmatched destinations. Existing connections may be interrupted.',
  '将重新开放下列线路的入口。请确认分配到的端口及访问范围。':
    'Reopen entries for the following routes. Check assigned ports and access scope.',
  新增禁止: 'Newly blocked',
  解除禁止: 'Unblocked',
  保存后的线路状态: 'Route status after saving',
  '涉及节点 ·': 'Affected nodes ·',
  '已更新禁止列表，线路状态未变': 'Blocklist updated. Route states unchanged.',
  线路变更已完成: 'Route changes complete',
  '已提交作业，请等待节点确认': 'Job submitted. Waiting for node confirmation.',
  // Purchase periods, data packs and payment notices
  购买周期: 'Billing period',
  '购买数量（期）': 'Number of periods',
  '多期共用一条订阅，不增加入口或流量额度。自动续费和赠送仍按默认周期执行。':
    'Multiple periods extend one subscription without adding entries or quota. Automatic renewals and gifts use the default period.',
  '请填写允许的购买期数。': 'Enter an allowed number of periods.',
  '订单总价超过上限，请减少数量。': 'Order total exceeds the limit. Reduce the quantity.',
  选购流量包: 'Choose a data pack',
  核对订单: 'Review order',
  '每入口流量 · 每份售价': 'Data per entry · Price per pack',
  购买份数: 'Quantity',
  '请核对档位与购买份数。': 'Check the selected tier and quantity.',
  所选档位: 'Selected tier',
  签到活动已结束: 'Check-in promotion ended',
  '签到赠量正在下发，请等待节点确认。': 'Check-in data is being allocated. Waiting for node confirmation.',
  '今日签到赠量已到账。': 'Today’s check-in data has been credited.',
  '上次签到已回退，今天仍可重新领取。': 'The last check-in was rolled back. You can try again today.',
  '每个账户每天可选一个套餐签到，免费领取一次流量。':
    'Each account can claim free data for one plan per day.',
  '附加档每入口加量（MiB）': 'Extra tier data per entry (MiB)',
  '附加档每包售价（元）': 'Extra tier price per pack (CNY)',
  '最多可设置 12 档流量包。': 'Up to 12 data pack tiers are allowed.',
  新增档位: 'Add tier',
  '首档供旧客户端购买。每档容量须不同，两项都填 0 可删除该档。':
    'Older clients use the first tier. Give each tier a unique size. Set both fields to 0 to remove a tier.',
  '每单最多购买（份）': 'Maximum packs per order',
  每日签到: 'Daily check-in',
  '赠量上限（每入口 MiB）': 'Maximum reward per entry (MiB)',
  '填 0 为固定赠量。设置更高上限后，每天在两者之间为每个账户确定一次赠量。':
    'Use 0 for a fixed reward. A higher limit gives each account a daily reward within the specified range.',
  '最后可签到日（北京时间）': 'Last check-in date (Beijing time)',
  '留空不限。活动结束后已领赠量仍在本期有效。':
    'Leave blank for no end date. Claimed rewards remain valid for the current period.',
  '签到填 0 关闭，同时清空上限和截止日。每个账户每天按北京时间任选一个套餐领取一次。赠量与流量包仅在到期前不再重置额度时可用，续期或停用即失效。':
    'To disable check-ins, set the reward to 0 and clear the limit and end date. Accounts can claim one plan reward per day in Beijing time. Rewards and packs apply only after the last quota reset before expiration and expire on renewal or deactivation.',
  '请按上方网络和精确数量支付 USDT。粘贴后逐位核对地址，勿重复支付。到账以渠道确认为准。':
    'Use the network and exact USDT amount shown above. Check every character of the pasted address. Pay only once. Credit requires confirmation from the payment provider.',
  收款地址: 'Recipient address',
  复制地址: 'Copy address',
  复制数量: 'Copy amount',
  '站内收银。请按订单显示的网络、收款地址和精确 USDT 数量支付。':
    'On-site checkout. Use the network, recipient address and exact USDT amount on the order.',
  'USDT 渠道的充值金额必须大于 0.01 元': 'USDT top-ups must exceed ¥0.01',
  '订单待确认。已付款请等待渠道核验，勿重复支付。':
    'Order pending. If you have paid, wait for verification. Do not pay again.',
  '已复制地址，请核对粘贴结果。': 'Address copied. Verify the pasted address.',
  '已复制精确数量。': 'Exact amount copied.',
  '无法访问剪贴板，请手动复制并核对。': 'Clipboard unavailable. Copy manually and verify.',
  开启: 'On',
  '无法读取支付配置。请检查文件权限、商户字段、公钥和私钥。':
    'Cannot read payment settings. Check file permissions, merchant details and key pairs.',
  站内展示地址与数量: 'Show address and amount on site',
  托管收银台: 'Hosted checkout',
  '启用 USDT 前，请确认网关支持签名回调中的 network 字段，并已开启严格到账核验。':
    'Before enabling USDT, verify that the gateway supports the network field in signed callbacks and strict payment verification is on.',
  '新订单仅展示商户核对过的地址和精确数量。停用后隐藏原站内报价。':
    'New orders show only merchant-verified addresses and exact amounts. Disabling hides existing on-site quotes.',
  全局支付告警: 'Global payment alerts',
  收款告警: 'Payment received alerts',
  '正式订单入账后通知，每分钟最多 10 条。': 'Notify after live orders are credited, up to 10 per minute.',
  失败告警: 'Failure alerts',
  '建单、扣款确认或回调异常时通知，同渠道同类异常 5 分钟内合并。':
    'Report order creation, capture and callback failures. The same failure type on a channel is grouped for five minutes.',
  '请先在通知设置中启用接收渠道。告警隐藏账户、金额和交易详情。':
    'Enable a delivery channel in notification settings first. Alerts omit accounts, amounts and transaction details.',
  支付设置已保存: 'Payment settings saved',
  // Maintenance, assistant and ticket tools
  批量接入: 'Bulk enrollment',
  尚未上报: 'Not reported yet',
  已授权升级: 'Upgrades authorized',
  未授权升级: 'Upgrades not authorized',
  '普通 Node 只接受管理代理配置。原生部署加 --allow-updates 后，才可以从官方发布页或本机受信离线目录更新。容器请重新部署对应镜像。':
    'Standard nodes only accept management proxy settings. Native installations require --allow-updates to update from official releases or a trusted local directory. Redeploy the image for containers.',
  '没有满足条件的在线节点。请检查节点版本及本机授权。':
    'No eligible online nodes. Check node versions and local permissions.',
  '支持 SOCKS5、SOCKS5H、HTTP 和 HTTPS。切换前测试控制器连通性。':
    'Supports SOCKS5, SOCKS5H, HTTP and HTTPS. Test connectivity to the controller before switching.',
  '会中断选中机器的已有连接。请先备份，建议先用一台非关键节点验证。版本回退不还原数据目录。':
    'Existing connections on selected machines will be interrupted. Back up first and test on a noncritical node. Rolling back the version leaves the data directory unchanged.',
  批量接入新节点: 'Enroll multiple nodes',
  登记上限: 'Enrollment limit',
  '密钥有效期 10 分钟，仅新增节点。新机器自动出现在资源目录，不分配线路或自动启用转发。':
    'This key is valid for 10 minutes and only adds nodes. New nodes appear in resources without routes or forwarding enabled.',
  批量接入密钥已生成: 'Bulk enrollment key created',
  临时密钥: 'Temporary key',
  命令示例: 'Example command',
  批量接入密钥已撤销: 'Bulk enrollment key revoked',
  线路健康定位: 'Diagnose route health',
  节点状态: 'Node status',
  今天: 'Today',
  '先问今天的入口流量，再问「近 7 天呢？」':
    'Ask about today’s entry traffic, then “What about the last 7 days?”',
  '仅提交匹配的关键词，问题原文留在浏览器。':
    'Only matching keywords are sent. Your question stays in the browser.',
  再查并对比: 'Run again and compare',
  '目录版本已变化，请刷新后再查以定位对象。':
    'The catalog changed. Refresh and run the query again to locate items.',
  '可追问「有什么变化？」或切换流量周期。仅保留本页最近 8 次结果。':
    'Ask “What changed?” or choose another traffic period. This page keeps the latest eight results.',
  'AI 建议 · 请核对实际状态': 'AI suggestions · Verify the current status',
  导出只读报告: 'Export read-only report',
  确认本次模型分析: 'Confirm model analysis',
  匹配关键词: 'Matched keywords',
  '只发送本次查询的统计摘要、时间和版本号。问题原文、历史和诊断建议不会发送。':
    'Only this query’s summary statistics, time and revision will be sent. Your question, history and diagnostic suggestions stay private.',
  仅本次发送: 'Send once',
  '本地查询 · 模型未启用 · 问题原文留在浏览器':
    'Local query · Model off · Your question stays in the browser',
  'OpenAI 兼容模型': 'OpenAI-compatible model',
  '仅点击 AI 分析时发送查询时间、版本号及相关统计。不会发送原始问题、名称、地址或错误文本。':
    'AI analysis sends the query time, revision and related statistics only when requested. Original questions, names, addresses and error messages are excluded.',
  '未配置可用模型。请在控制器环境中设置 HOPAXIS_AI_ENDPOINT、HOPAXIS_AI_MODEL 和可选的 HOPAXIS_AI_API_KEY，重启后在此启用。':
    'No model configured. Set HOPAXIS_AI_ENDPOINT, HOPAXIS_AI_MODEL and optionally HOPAXIS_AI_API_KEY on the controller. Restart and enable the model here.',
  '只读 MCP': 'Read-only MCP',
  '客户端使用控制器环境中的独立 HOPAXIS_MCP_TOKEN，以 Bearer 方式鉴权。MCP 不会调用模型。':
    'Clients authenticate with the controller’s separate HOPAXIS_MCP_TOKEN as a Bearer token. MCP does not call the model.',
  '服务未启用。请为控制器配置至少 32 字符的独立随机 HOPAXIS_MCP_TOKEN 并重启。':
    'Service disabled. Set a separate random HOPAXIS_MCP_TOKEN of at least 32 characters on the controller and restart.',
  'MCP 可用工具': 'Allowed MCP tools',
  '只开放勾选的工具，取消全部将禁止查询。概览需要同时勾选节点、线路、作业和流量。健康定位与额度只返回计数。':
    'Only selected tools are available. Deselect all to block queries. Overview requires nodes, routes, jobs and traffic. Health and quota tools return counts only.',
  助手设置已保存: 'Assistant settings saved',
  管理快捷回复: 'Manage quick replies',
  开启附件: 'Enable attachments',
  '主题、编号或邮箱': 'Subject, ID or email',
  主题或编号: 'Subject or ID',
  每页: 'Per page',
  '5 张': '5 tickets',
  '10 张': '10 tickets',
  '20 张': '20 tickets',
  搜索: 'Search',
  '正在查询…': 'Searching…',
  批量关闭: 'Close selected',
  选择: 'Select',
  '暂无匹配的工单。': 'No matching tickets.',
  请选择: 'Select',
  '5 分 · 非常满意': '5 · Very satisfied',
  '4 分': '4',
  '3 分': '3',
  '2 分': '2',
  '1 分 · 不满意': '1 · Dissatisfied',
  '评价（可选）': 'Feedback (optional)',
  评价: 'Feedback',
  重开工单: 'Reopen ticket',
  管理共享快捷回复: 'Manage shared quick replies',
  '最多 20 条，每条最多 500 字。清空内容即可删除。保存后所有管理员共享。':
    'Save up to 20 replies of 500 characters each. Clear a reply to remove it. Saved replies are shared with all admins.',
  添加回复: 'Add reply',
  快捷回复已更新: 'Quick replies updated',
  批量关闭工单: 'Close multiple tickets',
  确认关闭所选: 'Confirm closing selection',
  已批量关闭工单: 'Selected tickets closed',
  '恢复为待回复状态，保留已有评价和回复。':
    'Return to awaiting reply and keep previous feedback and replies.',
  确认重开: 'Confirm reopening',
  工单已重开: 'Ticket reopened',
  '关闭后暂停回复，重开后可继续跟进。': 'Closing pauses replies. Reopen to continue the conversation.',
  备注: 'Note',
  开启工单附件: 'Enable ticket attachments',
  'PNG、JPEG、普通 PDF 或 UTF-8 txt/log。图片最多 419 万像素。每个最多 2 MiB，每次最多 3 个、共 4 MiB，每张工单最多 6 个、共 8 MiB。请先移除凭据。':
    'PNG, JPEG, standard PDF or UTF-8 txt/log. Images up to 4.19 megapixels. Maximum 2 MiB per file, 3 files totaling 4 MiB per upload and 6 files totaling 8 MiB per ticket. Remove credentials first.',
  '支持 PNG、JPEG、普通 PDF 和 UTF-8 txt/log。单文件最多 2 MiB，单工单 8 MiB，单账户 16 MiB，全部账户合计 32 MiB。请勿打开不可信附件。关闭后也将暂停下载已上传的附件。':
    'Supports PNG, JPEG, standard PDF and UTF-8 txt/log. Limits are 2 MiB per file, 8 MiB per ticket, 16 MiB per account and 32 MiB in total. Avoid opening untrusted files. Disabling also blocks downloads of existing attachments.',
  // Signed catalogs, plugins and monitoring widgets
  仅离线验签: 'Offline verification only',
  尚未获取目录: 'Catalog not fetched yet',
  '公钥已更换。旧清单尚未使用新公钥验签。':
    'The public key changed. The existing manifest has yet to be verified with the new key.',
  导入签名包: 'Import signed bundle',
  上次修订号: 'Last revision',
  尚未验签: 'Not yet verified',
  '无法读取文件，请检查 UTF-8 编码。': 'Cannot read file. Check UTF-8 encoding.',
  验签并预览: 'Verify and preview',
  离线签名包: 'Offline signed bundle',
  '选择发布方签名的单个 JSON 文件，最多 2 MiB。公钥取自控制器本机。':
    'Select one publisher-signed JSON file up to 2 MiB. The controller uses its local public key.',
  '预览会核对签名、来源、修订号和插件版本，不联网，也不会修改商店。':
    'Preview checks the signature, source, revision and plugin versions offline without changing the store.',
  '签名来源或公钥已变化，请刷新本地后重试。':
    'The signing source or public key changed. Refresh locally and retry.',
  新增: 'Added',
  更新: 'Updated',
  未变: 'Unchanged',
  确认导入签名包: 'Confirm signed bundle import',
  '目录 SHA-256': 'Catalog SHA-256',
  公钥指纹: 'Public key fingerprint',
  '确认时将重新验签和检查版本。导入只更新商店，不会自动安装、升级或下发任务。':
    'Confirmation rechecks the signature and versions. Import only updates the store. Installation, upgrades and tasks require separate approval.',
  确认导入: 'Confirm import',
  无: 'None',
  面板组件: 'Dashboard widgets',
  验签修订号: 'Verified revision',
  验签公钥指纹: 'Verification key fingerprint',
  升级版本: 'Version change',
  新增动作: 'Added actions',
  移除动作: 'Removed actions',
  '新版本增加了允许动作，请核对后再升级。': 'Review the new actions before upgrading.',
  打开面板: 'Open dashboard',
  搜索插件: 'Search plugins',
  '名称、ID、来源或动作': 'Name, ID, source or action',
  全部来源: 'All sources',
  已安装: 'Installed',
  可升级: 'Update available',
  已验签: 'Verified',
  没有匹配的插件: 'No matching plugins',
  '请调整搜索条件、切换来源或导入清单。': 'Adjust the search, switch sources or import a manifest.',
  '当前算法 / 队列': 'Current algorithm / queue',
  '目标算法 / 队列': 'Target algorithm / queue',
  确认有效期至: 'Confirmation expires',
  '将修改节点可见的内核运行参数，可能影响同一网络命名空间内其他服务。不会写入系统启动配置。':
    'Changes to runtime kernel settings may affect other services in the same network namespace. System startup settings stay unchanged.',
  '输入的节点 ID 不匹配。': 'Node ID does not match.',
  '已提交变更，请核对节点回执': 'Changes submitted. Check the node receipt.',
  '没有符合条件的节点。请检查 Linux 节点是否在线、已在本机设置 HOPAXIS_ALLOW_BBR=1 并拥有两个参数的写权限。应用前还需保存该节点的方案。':
    'No eligible nodes. Check that the Linux node is online, has HOPAXIS_ALLOW_BBR=1 set locally and can write both parameters. Save a plan for this node before applying it.',
  '没有可用节点。请检查节点是否在线、版本同步且支持插件。':
    'No eligible nodes. Check connectivity, version compatibility and plugin support.',
  '只核对算法可用性和参数取值。队列支持情况需另行确认。成功后替换控制器里的方案，不会修改节点网络。':
    'Only algorithm availability and parameter values are checked. Verify queue support separately. Success replaces the controller plan without changing node networking.',
  '仅从所选节点读取信息。任务将在 5 分钟后过期。':
    'Read information from the selected node only. The task expires in 5 minutes.',
  '已提交，等待节点回执': 'Submitted. Waiting for the node receipt.',
  商店版本: 'Store version',
  当前安装版本: 'Installed version',
  节点健康: 'Node health',
  网卡速率: 'Interface throughput',
  中转引用: 'Relay references',
  入口流量: 'Entry traffic',
  已连接: 'Connected',
  条线路: 'routes',
  请先启用插件: 'Enable the plugin first',
  '使用当前控制器快照。流量仅统计 UTC 当天的入口用量，每项最多显示前十条。':
    'Based on the current controller snapshot. Traffic includes today’s entry usage in UTC. Each widget shows up to ten rows.',
  // Source analytics and announcements
  '仅主管理员可见。按客户端 IP 汇总入口收发字节，地区仅匹配本地网段表。':
    'Primary admin only. Entry traffic is grouped by client IP. Regions come from the local network table.',
  '正在读取来源设置…': 'Loading source settings…',
  采集中: 'Collecting',
  采集已关闭: 'Collection off',
  地区与保留时间: 'Regions and retention',
  关闭并清空: 'Stop and clear',
  开启采集: 'Start collection',
  '来源明细仅保存在内存中。重启控制器或停用应用会停止采集并清空记录。只统计用户态入口的新 TCP 连接与 UDP 流量，不能用于计费。':
    'Source data is held in memory. Restarting the controller or disabling the app stops collection and clears records. Only new TCP connections and UDP traffic at user-space entries are counted. Do not use this for billing.',
  '已达到采集上限，以下结果可能不完整。': 'Collection limit reached. Results may be incomplete.',
  等待入口流量: 'Waiting for entry traffic',
  尚未采集来源: 'No sources collected',
  '有新连接后，请稍候刷新。': 'Refresh shortly after a new connection arrives.',
  '开启前请确认已获得采集客户端 IP 的授权。':
    'Confirm you have permission to collect client IP addresses before starting.',
  '按双向用量从高到低排列。展开查看关联线路和入口节点。':
    'Sorted by total traffic in both directions. Expand a row to see related routes and entry nodes.',
  '来源采集已关闭，记录已清空': 'Source collection stopped and records cleared',
  来源设置已保存: 'Source settings saved',
  开启来源采集: 'Start source collection',
  继续: 'Continue',
  '保留时间（小时）': 'Retention (hours)',
  '按 UTC 整点清理，缩短时间会立即删除超期数据。':
    'Cleanup runs every hour on the hour in UTC. Shortening retention deletes expired records immediately.',
  '本地地区表（选填）': 'Local region table (optional)',
  '192.0.2.0/24 华东\n2001:db8::/32 华南': '192.0.2.0/24 East China\n2001:db8::/32 South China',
  '每行填写 CIDR 和地区名，最多 512 行。重叠时使用最长前缀，未覆盖的地址显示为「未匹配」。':
    'Enter a CIDR and region per line, up to 512 lines. The longest prefix wins. Other addresses appear as unmatched.',
  '地区表和保留设置保存到控制器。系统不会向外部服务查询地址。':
    'The controller stores the region table and retention settings. Addresses are never sent to external lookup services.',
  '请在每个网段后填写地区名。': 'Enter a region after each network.',
  '确认采集客户端 IP': 'Confirm client IP collection',
  '已获授权，开启采集': 'I have permission. Start collection',
  关闭并清空来源统计: 'Stop and clear source analytics',
  '立即清空控制器记录，节点下次心跳或授权到期后清空内存。保留地区表和保留时间。':
    'Clear controller records now. Nodes clear memory at the next heartbeat or when authorization expires. The region table and retention settings are kept.',
  '向全部客户或指定账户发布消息。重要公告会在用户中心持续提醒，直到客户确认已读。':
    'Post to all customers or selected accounts. Important announcements stay visible in the user center until marked as read.',
  '正在读取公告…': 'Loading announcements…',
  已撤回: 'Withdrawn',
  待发布: 'Scheduled',
  已发布: 'Published',
  新建公告: 'New announcement',
  尚无公告: 'No announcements yet',
  '可立即发布或指定发布时间。': 'Publish now or schedule a time.',
  重要: 'Important',
  撤回: 'Withdraw',
  全部客户: 'All customers',
  撤回公告: 'Withdraw announcement',
  确认撤回: 'Confirm withdrawal',
  '撤回后客户将无法查看，待发布公告也会取消。此操作无法撤销。':
    'Customers will lose access and scheduled publication will be canceled. This cannot be undone.',
  公告已撤回: 'Announcement withdrawn',
  编辑公告: 'Edit announcement',
  预览公告: 'Preview announcement',
  标题: 'Title',
  '正文（纯文本）': 'Body (plain text)',
  重要公告: 'Important announcement',
  '未读时在用户中心顶部显示标题。': 'Show the title at the top of the user center until read.',
  接收范围: 'Audience',
  '接收范围 ·': 'Audience ·',
  指定账户: 'Selected accounts',
  '暂无客户，可选择全部客户供后续注册的客户查看。':
    'No customers yet. Select all customers to include future registrations.',
  发布时间: 'Publication time',
  '使用本地时间，留空立即发布。': 'Use local time. Leave blank to publish now.',
  '留空长期有效。': 'Leave blank for no expiration.',
  '保存修改后，客户需要重新确认已读，已读人数也将重置。':
    'Saving resets the read count. Customers will need to mark the announcement as read again.',
  '请填写标题和正文。': 'Enter a title and body.',
  '请选择 1 至 128 个账户。': 'Choose 1 to 128 accounts.',
  确认公告: 'Confirm announcement',
  确认定时发布: 'Confirm schedule',
  立即发布: 'Publish now',
  已安排发布: 'Publication scheduled',
  公告已发布: 'Announcement published',
  查看公告: 'View announcements',
  '暂无有效公告。': 'No active announcements.',
  // Application center and built-in components
  应用中心: 'App center',
  '按需启用本机组件，在这里管理菜单和插件。': 'Enable local components and manage menus and plugins.',
  菜单偏好: 'Menu preferences',
  '正在读取应用…': 'Loading apps…',
  依赖: 'Requires',
  打开: 'Open',
  仅安装: 'Install only',
  安装并启用: 'Install and enable',
  '没有匹配的应用。': 'No matching apps.',
  轻量模式: 'Light mode',
  完整模式: 'Full mode',
  自定义模式: 'Custom mode',
  核心转发始终可用: 'Core forwarding is always available',
  启用全部: 'Enable all',
  筛选应用: 'Filter apps',
  搜索应用: 'Search apps',
  切到轻量模式: 'Switch to light mode',
  启用全部应用: 'Enable all apps',
  全部应用: 'All apps',
  '移除所有可选应用，保留数据。存在客户账户时，请使用菜单偏好精简界面。':
    'Remove all optional apps and keep their data. If customer accounts exist, simplify the sidebar in Menu preferences instead.',
  '将启用所有内置应用。外部接入、公开注册和支付开关仍需分别配置。':
    'Enable all built-in apps. Configure external integrations, public registration and payments separately.',
  '移除本机应用登记，保留配置与历史数据。可随时重新安装。':
    'Remove the local app registration and keep settings and history. You can reinstall it anytime.',
  '停用相应入口与后台任务。已发起的支付仍可接收回调。':
    'Disable the associated entry points and background tasks. Existing payments can still receive callbacks.',
  '从本机随附组件安装，应用会保持停用。': 'Install the bundled component and leave the app disabled.',
  '立即启用对应菜单、接口与后台任务。': 'Enable the associated menus, APIs and background tasks now.',
  '来源分析的内存记录将被清空。': 'Source analytics records in memory will be cleared.',
  同时启用依赖应用: 'Also enable',
  请先停用: 'First disable',
  保存菜单: 'Save menu',
  '只调整主管理员的侧边栏。隐藏后仍可从「全部功能」搜索打开，权限和后台任务不变。':
    'Only the primary admin’s sidebar changes. Hidden items remain searchable in All features. Permissions and background tasks stay the same.',
  菜单已保存: 'Menu saved',
  来源分析: 'Source analytics',
  '按需统计来源、节点与线路。采集默认关闭，须另行授权。':
    'View traffic by source, node and route. Collection is off by default and requires separate authorization.',
  链路监控: 'Link monitoring',
  '延迟、链路诊断、吞吐测试和定时探测。':
    'Check latency, diagnose links, test throughput and schedule probes.',
  '按授权记录同步地址和入口组。': 'Sync addresses and entry groups for authorized records.',
  '异常提醒、定时日报与投递记录。': 'Manage alerts, scheduled daily reports and delivery history.',
  '管理在线率、故障记录和可选公开页面。': 'Manage uptime, incidents and the optional public status page.',
  '客户门户、套餐、续费、自助转发、按量计费和共享额度。':
    'Manage the customer portal, plans, renewals, self-service forwarding, metered billing and shared quotas.',
  在线支付: 'Online payments',
  '充值收银台与渠道配置。停用后保留已创建订单的回调。':
    'Configure checkout and payment channels. Existing orders can still receive callbacks after deactivation.',
  '资金流向、每日账目和用量排行。': 'Review cash flow, daily accounts and usage rankings.',
  工单支持: 'Support tickets',
  '客户支持、分类、指派与反馈。': 'Manage customer support, categories, assignments and feedback.',
  客户公告: 'Customer announcements',
  '可定时发布、指定账户和查看阅读反馈。': 'Schedule announcements, select recipients and track reads.',
  个人机器人: 'Personal bots',
  '门户绑定 Telegram、Discord 与本人查询。':
    'Link Telegram or Discord in the portal and check your own account.',
  运维助手: 'Operations assistant',
  '只读运维查询、授权模型分析和 MCP。': 'Run read-only queries, approve model analysis and use MCP.',
  入口与出口组: 'Entry and exit groups',
  入口组扩容: 'Expand entry groups',
  禁止转发目标: 'Blocked destinations',
  // Forwarding
  本机传输服务: 'Local transport service',
  外部程序: 'External program',
  传输配置名: 'Transport profile name',
  '只使用入口节点预先授权的本地固定目标服务。':
    'Use only a local fixed-destination service authorized on the entry node.',
  '仅支持直连。请预先配置 HOPAXIS_TRANSPORT_FILE 并核对本机固定服务的目标及协议。':
    'Direct connections only. Configure HOPAXIS_TRANSPORT_FILE first and verify the destination and protocol of the fixed local service.',
  多落地与负载均衡: 'Multiple destinations and load balancing',
  落地策略: 'Destination policy',
  主备: 'Failover',
  随机: 'Random',
  '来源 IP 哈希': 'Source IP hash',
  其他落地地址与端口: 'Additional destination hosts and ports',
  '上面填写首个落地，其他地址每行一个，最多 10 个。仅限内置直连或 GOST 单个自管中转。只对新连接和新 UDP 会话选路。':
    'Enter the first destination above and up to 10 more here, one per line. Requires built-in direct forwarding or one self-managed GOST relay. Selection applies only to new connections and UDP sessions.',
  落地目标组: 'Destination group',
  'GOST 多出口可在每个入口前往出口的路径中增加固定中转。反向回连请保留空中转，两种策略都不能使用商家映射。':
    'With multiple GOST exits, each entry can use fixed relays on the way to the exit. Leave relays empty for reverse connections. Neither policy supports provider mappings.',
  '多出口按顺序选 2–8 个节点，均连接同一落地。故障时只对新连接或新 UDP 会话重选。反向隧道可选多个入口和同一个出口，各入口端口池需要额外的 TCP 承载端口，允许出口的实际来源 IP。':
    'Select 2–8 exits in order for the same destination. Failover applies only to new connections or UDP sessions. Reverse tunnels can use multiple entries and a single exit. Reserve an extra TCP tunnel port in each entry pool and allow the actual source IP of the exit.',
  '使用内置 GOST 共享隧道。多出口可先经过固定中转，反向回连需直达入口。':
    'Uses the built-in shared GOST tunnel. Multiple exits can follow fixed relays. Reverse connections must reach the entry directly.',
  '直转需要在入口节点安装 GOST。': 'Direct forwarding requires GOST on the entry node.',
  '请先在每个相关节点安装 Realm 并检查驱动状态。':
    'Install Realm on each participating node and check driver status first.',
  '需安装 socat，仅支持 TCP。': 'Requires socat. TCP only.',
  '需安装含 Stream 模块的 Nginx。': 'Requires Nginx with the Stream module.',
  自助转发: 'Self-service forwarding',
  入口离线: 'Entry offline',
  回连已就绪: 'Reverse connection ready',
  暂无连接样本: 'No connection samples',
  未指定: 'Unspecified',
  未命名模板: 'Unnamed template',
}

// Only translate known formats. Keep names and identifiers in captures verbatim.
export function formatEnglish(value, t) {
  if (!/[\u3400-\u9fff]/u.test(value)) return value
  // Only controller-defined apps are named inside these prompts.
  if (/^(切到轻量模式|启用全部应用|(?:安装|启用|停用|卸载)「[^」]+」) · 已完成$/.test(value)) {
    return t(value.replace(/ · 已完成$/, '')) + ' · Completed'
  }
  if (/^(安装|启用|停用|卸载)「[^」]+」$/.test(value)) {
    return value.replace(/^(.+)「(.+)」$/, (_, op, name) => t(op) + ' “' + t(name) + '”')
  }
  if (/^(同时启用依赖应用|请先停用) [\u3400-\u9fff A-Z、]+$/.test(value) || value === '· 用户与套餐') {
    return value.replace(
      /^(\S+) (.+)$/,
      (_, label, names) => t(label) + ' ' + names.split('、').map(t).join(', '),
    )
  }
  if (/^(移除所有可选应用|停用相应入口).+。 来源分析的内存记录将被清空。$/.test(value))
    return value.split(' ').map(t).join(' ')
  if (/^最多保留 \d+ 小时 · \d+ 个网段$/.test(value))
    return value.replace(/^最多保留 (\d+) 小时 · (\d+) 个网段$/, 'Retention up to $1 h · Networks: $2')
  if (/^地区用量 · \d+ 个分组$/.test(value))
    return value.replace('地区用量', 'Usage by region').replace(' 个分组', ' groups')
  if (/^来源排行 · 显示 \d+ \/ \d+ 个 IP$/.test(value))
    return value.replace('来源排行 · 显示', 'Top sources · Showing').replace(' 个 IP', ' IPs')
  if (
    /^所有支持的入口节点将向控制器上报客户端 IP、入口监听和收发字节，最多保留 \d+ 小时。请确认已获得授权。$/.test(
      value,
    )
  ) {
    return value.replace(
      /^.+保留 (\d+) 小时。.+$/,
      'All supported entry nodes will report client IPs, entry listeners and traffic totals to the controller. Retention is limited to $1 hours. Confirm you have permission.',
    )
  }
  if (/^公告记录 · \d+$/.test(value)) return value.replace('公告记录', 'Announcements')
  if (/^客户公告 · \d+ 条未读$/.test(value)) return value.replace('客户公告', t).replace(' 条未读', ' unread')
  if (
    /^(全部客户|指定 \d+ 个账户) · \d+ 人已读 · [\d/: ]+ 发布( · [\d/: ]+ 到期)?( · [\d/: ]+ 撤回)?$/.test(
      value,
    )
  ) {
    return value
      .replace('全部客户', t)
      .replace(/指定 (\d+) 个账户/, 'Selected accounts: $1')
      .replace(' 人已读', ' read')
      .replace(/([\d/: ]+) 发布/, ' Published$1')
      .replace(/([\d/: ]+) 到期/, ' Expires$1')
      .replace(/([\d/: ]+) 撤回/, ' Withdrawn$1')
  }
  if (/^(立即发布|[\d/: ]+ 发布) · (长期有效|[\d/: ]+ 到期)$/.test(value)) {
    return value
      .replace('立即发布', t)
      .replace('长期有效', t)
      .replace(/^([\d/: ]+) 发布/, 'Publish $1')
      .replace(/ · ([\d/: ]+) 到期/, ' · Expires $1')
  }
  if (/^· [\d/: ]+ 到期$/.test(value)) return value.replace(/^· (.+) 到期$/, '· Expires $1')
  if (/^显示 \d+ \/ \d+ 个插件$/.test(value)) return value.replace('显示', 'Plugins ·').replace(' 个插件', '')
  if (/^受信签名源（\d+） · 刷新目录或导入签名包$/.test(value))
    return value.replace(
      /^.+（(\d+)）.+$/,
      'Trusted signing sources ($1) · Refresh catalogs or import signed bundles',
    )
  if (/^目录修订号 \d+ · 新增或更新 \d+ 项，未变 \d+ 项$/.test(value))
    return value.replace(
      /^目录修订号 (\d+) · 新增或更新 (\d+) 项，未变 (\d+) 项$/,
      'Catalog revision $1 · Added or updated: $2 · Unchanged: $3',
    )
  if (/^旧公钥验签 · /.test(value)) return value.replace('旧公钥验签', 'Verified with previous key')
  if (/^(入口组|出口组|已启用且命中|其中受保护|可恢复) \d+$/.test(value)) return value.replace(/^\S+/, t)
  if (/^(入口组|出口组) · \d+ 个成员 · (未采集|(?:≥ )?[\d.]+ [KMGTPE]?i?B)$/.test(value))
    return value.replace(/入口组|出口组|未采集/g, t).replace(/(\d+) 个成员/, 'Members: $1')
  if (/^动态 DNS · \d+ 条记录$/.test(value))
    return value.replace('动态 DNS', t).replace(/(\d+) 条记录/, 'Records: $1')
  if (/^选择节点 · 已选 \d+ \/ \d+$/.test(value))
    return value.replace('选择节点 · 已选', 'Select nodes · Selected')
  if (/^第 \d+ \/ \d+ 页$/.test(value)) return value.replace(/^第 (.+) 页$/, 'Page $1')
  if (/^(禁止列表|当前禁止的目标|新增禁止|解除禁止|预览停用|预览恢复|审核线路|监听变更) · \d+$/.test(value))
    return value.replace(/^\S+/, t)
  if (/^(添加成员|确认扩容) · /.test(value)) return value.replace(/^\S+/, t)
  if (/^已选 \d+ \/ 64 · 选择节点添加$/.test(value))
    return value.replace('已选', 'Selected').replace('选择节点添加', 'Select nodes to add')
  if (/^\d+ \/ \d+ 在线$/.test(value)) return value.replace(' 在线', ' online')
  if (/^\d+ 个模板 · \d+ 条线路$/.test(value))
    return value.replace(/^(\d+) 个模板 · (\d+) 条线路$/, 'Templates: $1 · Routes: $2')
  if (/^\d+ 个成员 · \d+ 个可选节点$/.test(value))
    return value.replace(/^(\d+) 个成员 · (\d+) 个可选节点$/, 'Members: $1 · Available nodes: $2')
  if (/^扩容记录 · \d+ 个进行中$/.test(value))
    return value.replace('扩容记录', 'Rollout history').replace(' 个进行中', ' in progress')
  if (/^名单版本 \d+ · 目录版本 \d+$/.test(value))
    return value.replace('名单版本', 'List version').replace('目录版本', 'Catalog revision')
  if (/^共 \d+ 条 · 第 \d+ \/ \d+ 页$/.test(value))
    return value.replace(/^共 (\d+) 条 · 第 (.+) 页$/, 'Results: $1 · Page $2')
  if (/^(命中|解除)(主目标|备用目标|商家映射)$/.test(value))
    return value.replace(
      /^(命中|解除)(.+)$/,
      (_, op, kind) => (op === '命中' ? 'Matched' : 'Unblocked') + ' · ' + t(kind),
    )
  if (/^确认(停用|恢复) \d+ 条线路$/.test(value))
    return value.replace(
      /^确认(停用|恢复) (\d+) 条线路$/,
      (_, op, count) => 'Confirm · ' + t(op) + ' · ' + count + ' routes',
    )
  if (/^预览有效至 [\d/: ]+$/.test(value)) return value.replace('预览有效至', 'Preview expires')
  if (/^第 \d+ 页 · 本页 \d+ 张 · \d+ 张未读$/.test(value))
    return value.replace(/^第 (\d+) 页 · 本页 (\d+) 张 · (\d+) 张未读$/, 'Page $1 · Tickets: $2 · Unread: $3')
  if (/^回复 \d+$/.test(value)) return value.replace('回复', 'Reply')
  if (/^(尚未上报|[\w.+-]+) · (已授权升级|未授权升级)$/.test(value))
    return value.replace(/尚未上报|已授权升级|未授权升级/g, t)
  if (/^已提交 \d+ 个维护任务，请查看节点回执$/.test(value))
    return value.replace(/^已提交 (\d+).+$/, 'Maintenance tasks submitted: $1. Check node receipts.')
  if (/^现有密钥还能登记 \d+ 台设备，有效至 [\d/: ]+。重新生成将令未使用名额失效。$/.test(value))
    return value.replace(
      /^.+登记 (\d+) 台设备，有效至 (.+?)。.+$/,
      'Remaining enrollments: $1. Expires $2. Generating a new key invalidates unused slots.',
    )
  if (/^有效至 [\d/: ]+，将密钥单独保存至每台机器的私有文件，再替换命令中的节点 ID 和业务地址。$/.test(value))
    return value.replace(
      /^有效至 (.+?)，.+$/,
      'Expires $1. Save the key in a private file on each machine. Replace the node ID and service address in the command.',
    )
  if (/^默认本地查询 · AI 分析逐次确认后向 .+ 发送统计摘要$/.test(value))
    return value.replace(
      /^.+确认后向 (.+) 发送统计摘要$/,
      'Local by default · Each AI query requires approval to send statistics to $1',
    )
  if (/^[\d/: ]+ · 配置版本 \d+$/.test(value)) return value.replace('配置版本', 'Revision')
  if (/^\d+ 条记录 · 接收 \d+ B · 发送 \d+ B$/.test(value))
    return value.replace(' 条记录 · 接收', ' records · Received').replace('发送', 'Sent')
  if (
    /^(追问 · )?(运行概览|节点状态|入口流量|最近变更|线路与监听|线路健康定位|节点调度额度) (今天|近 7 天|本月|近 30 天|（不按日期筛选）)$/.test(
      value,
    )
  ) {
    return value
      .replace('追问', 'Follow up')
      .replace(
        /运行概览|节点状态|入口流量|最近变更|线路与监听|线路健康定位|节点调度额度|今天|近 7 天|本月|近 30 天/g,
        t,
      )
      .replace('（不按日期筛选）', '(all dates)')
  }
  if (/^\d+ 天 · ¥[\d.]+$/.test(value)) return value.replace(' 天', ' days')
  if (/^可选周期 · (?:¥[\d.]+ \/ \d+ 天)(?: · ¥[\d.]+ \/ \d+ 天)*$/.test(value))
    return value.replace('可选周期', 'Available periods').replaceAll(' 天', ' days')
  if (/^每单最多 \d+ 期，仅延长有效期$/.test(value))
    return value.replace(/^每单最多 (\d+).+$/, 'Up to $1 periods per order. Extends validity only.')
  if (/^\d+ 天 × \d+ 期，共 \d+ 天 · 抵扣前合计 ¥[\d.]+$/.test(value))
    return value.replace(
      /^(\d+) 天 × (\d+) 期，共 (\d+) 天 · 抵扣前合计 /,
      '$1 days × $2 = $3 days · Before discounts ',
    )
  if (/^[\d.]+ [KMGTPE]?i?B · ¥[\d.]+（最多 \d+ 份）$/.test(value))
    return value.replace(/（最多 (\d+) 份）$/, ' (max $1)')
  if (/^合计 ¥[\d.]+ · 每入口增加 [\d.]+ [KMGTPE]?i?B$/.test(value))
    return value.replace('合计', 'Total').replace('每入口增加', 'Extra per entry')
  if (/^此档最多 \d+ 份$/.test(value))
    return value.replace(/^此档最多 (\d+) 份$/, 'Maximum quantity for this tier: $1')
  if (/^\d{4}-\d\d-\d\d（北京时间） · /.test(value))
    return value.replace(/^(.+?)（北京时间） · (.+)$/, (_, date, msg) => date + ' (Beijing time) · ' + t(msg))
  if (/^签到领 [\d.]+ [KMGTPE]?i?B$/.test(value)) return value.replace('签到领', 'Check in for')
  if (/^签到赠 [\d.]+ [KMGTPE]?i?B \/ 入口/.test(value))
    return value
      .replace('签到赠', 'Check-in reward')
      .replace(' / 入口', ' per entry')
      .replace('截至', 'through')
      .replace('今日已领取', 'Claimed today')
      .replace(
        '仅限到期前最后一个计量周期，且不能超过额度上限',
        'Only in the final billing period, within quota limits',
      )
  if (/^收款告警 · (开启|关闭)　失败告警 · (开启|关闭)$/.test(value))
    return value.replace(/收款告警|失败告警|开启/g, t).replaceAll('关闭', 'Off')
  if (/^GMPay · HMAC-SHA256 · callback_version=2 · (站内展示地址与数量|托管收银台)$/.test(value))
    return value.replace(/\S+$/, t)
  if (/^USDT · /.test(value))
    return value.replace(' · 测试', ' · Test').replace(' · 站内收银', ' · On-site checkout')
  if (/^[\d/: ]+ · 订单号 /.test(value)) return value.replace(' · 订单号 ', ' · Order ')
  if (/^渠道确认时间 [\d/: ]+$/.test(value)) return value.replace('渠道确认时间', 'Confirmed by provider')
  if (/^用户 [\w.-]+(?: · 渠道流水 .+)?$/.test(value))
    return value.replace(/^用户 /, 'User ').replace(' · 渠道流水 ', ' · Transaction ')
  if (/^输入节点 ID「[^」]+」确认本次变更$/.test(value))
    return value.replace(/^输入节点 ID「(.+)」确认本次变更$/, 'Enter node ID “$1” to confirm this change')
  if (/^子管理员 · \d+$/.test(value)) return value.replace('子管理员', 'Delegated admins')
  if (/^(已启用动态码|仅密码登录) · (长期有效|到期于 [\d/: ]+)$/.test(value)) {
    return value.replace(/已启用动态码|仅密码登录|长期有效/g, t).replace('到期于', 'Expires')
  }
  if (/^剩余 \d+ 枚一次性恢复码。只在管理员登录和验证器设置时使用。$/.test(value)) {
    return value.replace(
      /^剩余 (\d+).+$/,
      'Single-use recovery codes left: $1. For admin sign-in and authenticator settings only.',
    )
  }
  if (
    /^(授权|确认授权|配置授权|重置密码|验证器|撤销会话|启用|停用|调度额度|安装|升级|卸载|移除来源|清除方案) · /.test(
      value,
    )
  ) {
    return value.replace(/^[^ ]+/, t)
  }
  if (/^[a-z][a-z0-9_-]* 的验证器密钥$/.test(value))
    return value.replace(/^(.+) 的验证器密钥$/, 'Authenticator secret for $1')
  // The first permission itself contains the list delimiter.
  if (/^(?:(?:线路、资源与入口|节点与监控记录|流量用量|作业与配置历史|操作审计)(?:、|$))+$/.test(value)) {
    return value
      .replace(/线路、资源与入口|节点与监控记录|流量用量|作业与配置历史|操作审计/g, t)
      .replaceAll('、', ' · ')
  }
  if (/^仅限指定线路和动作 · \d+ 条授权$/.test(value))
    return value.replace(/^.+ · (\d+) 条授权$/, 'Selected routes and actions only · Grants: $1')
  if (/^授权线路 · \d+$/.test(value)) return value.replace('授权线路', 'Authorized routes')
  if (/^本人最近一次变更 · /.test(value)) return value.replace('本人最近一次变更', 'My last change')
  if (/^已选 \d+ \/ \d+ 条$/.test(value)) return value.replace(/^已选 (.+) 条$/, '$1 selected')
  if (/^逐条选择普通线路及可执行的动作，最多 \d+ 条。托管线路不参与授权。$/.test(value)) {
    return value.replace(
      /^.+最多 (\d+) 条。.+$/,
      'Select up to $1 regular routes and the actions allowed on each. Managed routes are excluded.',
    )
  }
  if (/^(启用|停用|重启)线路 · 变更预览$/.test(value))
    return value.replace(/^(.+)线路 · 变更预览$/, (_, op) => t(op) + ' route · Preview')
  if (/^[\w.-]+ 授权动作$/.test(value)) return value.replace(' 授权动作', ' · Allowed actions')
  if (/^[\w.-]+ · 已授权(?:启用|停用|重启)(?:、(?:启用|停用|重启))*$/.test(value))
    return value
      .replace('已授权', 'Allowed: ')
      .replace(/启用|停用|重启/g, t)
      .replaceAll('、', ', ')
  if (/^请检查节点 .+ 的管理连接和执行状态。$/.test(value))
    return value.replace(
      /^请检查节点 (.+) 的管理连接和执行状态。$/,
      'Check the management connection and execution status of $1.',
    )
  if (/^上次连接 .+ · [\d.]+ ms$/.test(value)) return value.replace('上次连接', 'Last connection')
  if (/^(落地|备用) \d+$/.test(value)) return value.replace(/^\S+/, t)
  if (/^.+ \/ [^/]+ \/ (?:TCP|UDP|TCP \+ UDP) \/ (已开入口计量|仅网卡)$/.test(value)) {
    return value.replace(/^(.*) \/ ([^/]+) \/ (.+) \/ (.+)$/, (_, nodes, driver, protocol, mode) =>
      [nodes, t(driver), protocol, t(mode)].join(' / '),
    )
  }
  if (/^我的转发规则 · \d+ \/ \d+$/.test(value)) return value.replace('我的转发规则', t)
  if (/^现有规则 · \d+$/.test(value)) return value.replace('现有规则', 'Current rules')
  if (/^可选范围 \d+–\d+$/.test(value)) return value.replace('可选范围', 'Allowed range')
  if (/^入口端口范围 \d+–\d+。停用的规则仍占数量配额，删除后释放。$/.test(value))
    return value.replace(
      /^入口端口范围 (.+?)。.+$/,
      'Entry ports $1. Disabled rules count toward the limit until deleted.',
    )
  if (/^已启用 \d+ 个渠道$/.test(value)) return value.replace(/^已启用 (\d+) 个渠道$/, 'Enabled channels: $1')
  if (/^资源告警阈值 \d+%，/.test(value))
    return value
      .replace('资源告警阈值', 'Resource threshold')
      .replace('%，', '% · ')
      .replace('未开启日报。', 'Daily reports off')
      .replace(/每天 UTC (\d+) 时推送前一日统计。$/, "Previous day's report at $1:00 UTC")
  if (/^自动投递 .+　待解除告警 \d+ 条$/.test(value))
    return value.replace(/^自动投递 (.+)　待解除告警 (\d+) 条$/, 'Automatic delivery $1 · Open alerts: $2')
  if (/^(Telegram|Discord|SMTP 邮件|HTTPS Webhook) · 已启用$/.test(value))
    return value.replace('SMTP 邮件', t).replace('已启用', t)
  if (/^共 \d+ 个落地$/.test(value)) return value.replace(/^共 (\d+) 个落地$/, '$1 destinations')
  if (/^\d+ 个入口 · /.test(value))
    return value.replace(
      /^(\d+) 个入口 · (.+)$/,
      (_, count, driver) => count + (count === '1' ? ' entry' : ' entries') + ' · ' + t(driver),
    )
  if (/^已启用 \d+ \/ \d+ · 退出调度 \d+$/.test(value))
    return value.replace('已启用', 'Enabled').replace('退出调度', 'Excluded')
  if (/^(双向合计|仅发送 TX|仅接收 RX|取收发较大值) · /.test(value)) {
    return value
      .replace(/^(.+?) · /, (_, direction) => t(direction) + ' · ')
      .replace(/数据不完整|暂无数据/g, t)
      .replace('已用', 'Used')
      .replace('额度', 'Quota')
      .replace(' 时退出（', ' exclusion threshold (')
      .replace('）', ')')
  }
  if (/^(每月 \d+ 日|每周一|每天)重置 · 本期从 /.test(value)) {
    return value
      .replace(/^每月 (\d+) 日/, 'Monthly on day $1')
      .replace(/^每周一|^每天/, t)
      .replace('重置 · 本期从', ' · Period starts')
      .replace(' 开始 · 下次重置', ' · Next reset')
  }
  if (/^收件箱 · \d+ 条未读$/.test(value))
    return value.replace(/^收件箱 · (\d+) 条未读$/, 'Inbox · $1 unread')
  if (/^仅站内提醒 · 到期前 \d+ 天 · 入口额度使用达 \d+%/.test(value)) {
    return value
      .replace('仅站内提醒 · 到期前', 'In-app only ·')
      .replace(' 天 · 入口额度使用达 ', ' days before expiration · Entry quota used ')
      .replace('余额低于', 'Balance below')
      .replace(
        '。在用户中心刷新时检查，保留最近 100 条。',
        '. Checked on refresh. The latest 100 alerts are retained.',
      )
  }
  if (/^已绑定 · 尾号 \d+$/.test(value)) return value.replace('已绑定 · 尾号', 'Linked · Ending in')
  if (/^绑定码有效至 [\d/: ]+。重新生成后旧码立即失效。$/.test(value))
    return value
      .replace('绑定码有效至', 'Link code expires')
      .replace('。重新生成后旧码立即失效。', '. Generating a new code invalidates the old one.')
  if (/^签名目录 · /.test(value)) return value.replace('签名目录', 'Signed catalog')
  if (/^修订号 \d+ · 上次验签 /.test(value))
    return value
      .replace('修订号', 'Revision')
      .replace('上次验签', 'Last verified')
      .replace('仅手动获取', 'Manual refresh only')
  if (/^(HopAxis 内置|已验签 · |安装快照 · |离线来源 · )/.test(value)) {
    return value
      .replace(/^HopAxis 内置/, 'Built into HopAxis')
      .replace(/^已验签/, 'Verified')
      .replace(/^安装快照/, 'Installed snapshot')
      .replace(/^离线来源/, 'Offline source')
  }
  if (/^加 [\d.]+ [KMGTPE]?i?B · ¥[\d.]+$/.test(value)) return value.replace('加', 'Add')
  if (/^到期前 6 小时内按原价 ¥[\d.]+ 续 \d+ 天。关闭许可将清除该套餐已有授权。$/.test(value)) {
    return value.replace(
      /^.+原价 (¥[\d.]+) 续 (\d+) 天。.+$/,
      'Renew for $2 days at the original price of $1 within six hours of expiration. Disabling this option clears all existing auto-renewal permissions for this plan.',
    )
  }
  if (/^¥[\d.]+ \/ \d+ 天 · (每包|未提供流量包)/.test(value)) {
    return value
      .replace(' 天 · ', ' days · ')
      .replace('每包 ', 'Pack: ')
      .replace('，', ' for ')
      .replace('未提供流量包', 'No data packs')
      .replace(/ 等 (\d+) 档/, ' ($1 tiers)')
      .replace(/每单最多 (\d+) 份/, 'Max $1 per order')
      .replace('签到赠', 'Check-in reward')
      .replace(' 至 ', ' to ')
      .replace('截至', 'through')
  }
  if (/^[\d/: ]+ 到期|^¥[\d.]+ \/ \d+ 天，提前|^· (暂不可购买|等待订单结算|本期暂不可加量)$/.test(value)) {
    return value
      .replace(/^([\d/: ]+) 到期/, 'Expires $1')
      .replace('每入口额度', 'Quota per entry')
      .replace(' 天，提前 6 小时内尝试续费', ' days, renewal attempted within six hours of expiration')
      .replace('暂不可购买', 'Unavailable')
      .replace('等待订单结算', 'Awaiting settlement')
      .replace('本期暂不可加量', 'No add-ons this period')
  }
  if (
    /^本次扣除 ¥[\d.]+，每入口增加 [\d.]+ [KMGTPE]?i?B。期限不变。续费、赠送延长有效期或停用后，加量失效。下发失败并回退后退款。$/.test(
      value,
    )
  ) {
    return value.replace(
      /^本次扣除 (.+?)，每入口增加 (.+?)。.+$/,
      'Charge $1 for an extra $2 per entry. Expiration stays the same. Renewal, a gifted extension or deactivation cancels the extra data. A failed deployment is refunded after rollback.',
    )
  }
  if (/^每次到期前 6 小时内，自动从余额扣除 ¥[\d.]+ 续 \d+ 天。/.test(value)) {
    return value.replace(
      /^.+?扣除 (¥[\d.]+) 续 (\d+) 天。.+$/,
      'Within six hours of each expiration, charge $1 from the balance for $2 days. Insufficient funds trigger retries until expiration. Renewal restores the original quota and keeps usage totals. Disable anytime.',
    )
  }
  if (/^UTC 日账单（\d+） · 最近 /.test(value))
    return value
      .replace('UTC 日账单（', 'Daily bills (UTC, ')
      .replace('） · 最近', ') · Latest')
      .replace('已扣', 'Charged')
  if (/^已扣 ¥[\d.]+ \/ 应付 ¥[\d.]+$/.test(value))
    return value.replace('已扣', 'Charged').replace('应付', 'Due')
  if (/^上传 .+ · 下载 .+ · 已上报 \d+\/\d+ 个入口$/.test(value))
    return value
      .replace('上传', 'Up')
      .replace('下载', 'Down')
      .replace('已上报', 'Reporting entries')
      .replace(' 个入口', '')
  if (/^¥[\d.]+ \/ GiB × [\d.]+ 倍 · /.test(value))
    return value
      .replace(' 倍 · ', ' · From ')
      .replace(' 起 ', ' ')
      .replace('至 ', 'to ')
      .replace(' · 1 个入口', ' · 1 entry')
      .replace(' 个入口', ' entries')
  if (/^待扣 ¥[\d.]+。请补足欠款并保留正余额。$/.test(value))
    return value.replace(
      /^待扣 (¥[\d.]+)。.+$/,
      'Outstanding: $1. Pay the amount due and maintain a positive balance.',
    )
  if (/^最近流水 [\w.-]+$/.test(value)) return value.replace('最近流水', 'Latest transaction')
  if (/^[^\s@]+@[^\s@]+ · 授权号 [\w.-]+$/.test(value))
    return value.replace(' · 授权号 ', ' · Authorization ')
  if (/^共 \d+ 条线路(，\d+ 条需关注)?$/.test(value)) {
    return value
      .replace(/^共 1 条线路/, '1 route')
      .replace(/^共 /, '')
      .replace(' 条线路', ' routes')
      .replace('，1 条需关注', ', 1 needs attention')
      .replace('，', ', ')
      .replace(' 条需关注', ' need attention')
  }
  if (/^\d+ \/ \d+ 个节点在线$/.test(value)) return value.replace(' 个节点在线', ' nodes online')
  if (value === '1 条线路') return '1 route'
  if (value === '1 条线路引用') return '1 linked route'
  if (/^\d+ 条线路(引用)?$/.test(value))
    return value.replace(' 条线路引用', ' linked routes').replace(' 条线路', ' routes')
  if (/^\d+ 条已启用$/.test(value)) return value.replace(' 条已启用', ' enabled')
  if (/^\d+ 个账户$/.test(value)) return value.replace(' 个账户', ' accounts')
  if (/^(中转|出口) \d+$/.test(value)) return value.replace(/^\S+/, t)
  if (/^更新于 \d[\d:]+$/.test(value)) return value.replace('更新于', 'Updated')
  if (/^.+　配置版本 \d+$/.test(value)) return value.replace('　配置版本 ', ' · Revision ')
  if (/^.+ · 余额$/.test(value)) return value.replace(/ · 余额$/, ' · Balance')
  if (/^(单笔|每笔) ¥[\d.]+ – ¥[\d.]+$/.test(value)) return value.replace(/^.. /, 'Per order: ')
  if (/^已授权，确认扣款 ¥[\d.]+$/.test(value)) return value.replace('已授权，确认扣款', 'Confirm charge of')
  if (/^确认从已授权的 PayPal 订单扣款 ¥[\d.]+？$/.test(value)) {
    return value.replace(
      /^确认从已授权的 PayPal 订单扣款 (¥[\d.]+)？$/,
      'Charge $1 to the authorized PayPal order?',
    )
  }
  if (/^¥[\d.]+ · /.test(value))
    return value.replace(/^(¥[\d.]+ · )(.+)$/, (_, amount, method) => amount + t(method))
  if (/^¥[\d.]+ \/ \d+ 天 · 上传 /.test(value)) {
    return value
      .replace(' 天 · 上传 ', ' days · Up ')
      .replace(' · 下载 ', ' · Down ')
      .replaceAll('不限', 'Unlimited')
      .replace(' · 各入口 ', ' · Per entry ')
      .replace(' 个 IP', ' IPs')
      .replace(' 个连接', ' connections')
  }
  if (/^\d{4}-\d\d-\d\d　/.test(value)) return value.replace(/上传|下载|接收|发送|未采集|（有缺口）/g, t)
  if (/^(今日|近 7 天|本月|近 30 天)(整机网卡|入口用量|中转实测)合计$/.test(value)) {
    return value.replace(
      /^(.+?)(整机网卡|入口用量|中转实测)合计$/,
      (_, period, scope) => t(period) + ' · ' + t(scope) + ' total',
    )
  }
  if (/^新增 \d+ 个监听，移除 \d+ 个。更新监听可能中断已有连接。$/.test(value)) {
    return value.replace(
      /^新增 (\d+) 个监听，移除 (\d+).+$/,
      'Listeners added: $1, removed: $2. Updating listeners may interrupt connections.',
    )
  }
  if (/^已选 \d+ 条(（筛选外 \d+ 条）)?$/.test(value))
    return value.replace(/^已选 (\d+) 条/, '$1 selected').replace(/（筛选外 (\d+) 条）$/, ' ($1 hidden)')
  if (/^\d+ \/ \d+ 页 · 共 \d+ 条$/.test(value))
    return value.replace(' 页 · 共 ', ' · ').replace(' 条', ' routes')
  if (/^\d+ 个已标注位置$/.test(value)) return value.replace(' 个已标注位置', ' mapped locations')
  if (/^\d+ 项当前告警$/.test(value)) return value.replace(' 项当前告警', ' active alerts')
  if (/^\d\d-\d\d · /.test(value)) return value.replace(' 次在线', ' online').replace('无样本', 'No samples')
  if (/^(线路|节点) · (尚无有效采样|[\d.]+% 在线 · \d+ 次采样)$/.test(value)) {
    return value
      .replace(/^线路/, 'Route')
      .replace(/^节点/, 'Node')
      .replace('尚无有效采样', 'No samples')
      .replace(' 在线', ' uptime')
      .replace(' · 1 次采样', ' · 1 sample')
      .replace(' 次采样', ' samples')
  }
  if (/^近 7 个 UTC 自然日（含今天）。.*最近更新于 [\d/: ]+。$/.test(value)) {
    return value.replace(
      /^.*最近更新于 (.+)。$/,
      'Last 7 UTC days including today. Green indicates all samples online, orange some, red none and gray no samples. Updated $1.',
    )
  }
  return formatIntegration(formatNext(formatV211(value, t), t), t)
}
