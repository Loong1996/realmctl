import {english} from './i18n-en.js'

Object.assign(english, {
  认领旧节点: 'Recover nodes',
  已有节点重新接入: 'Reconnect existing node',
  导出节点认领灾备包: 'Export node recovery file',
  导入节点认领灾备包: 'Import node recovery file',
  '请完成扫码或选择稍后绑定。': 'Enter a code or select Set up later.',
  欢迎使用: 'Welcome',
  上一步: 'Back',
  启用应用: 'Enabled apps',
  '站点名称限 24 个字符，可含文字、数字、空格、下划线、中点、& 和短横线，首尾不留空白':
    'Use up to 24 letters, digits, spaces, underscores, middle dots, ampersands or hyphens, with no surrounding spaces.',
  '本次设置没有未保存的更改。': 'All settings have been saved.',
  已完成: 'Done',
  '新密码须与当前密码不同。': 'The new password must differ from the current one.',
  修改新密码: 'Edit password',
  管理员安全: 'Admin security',
  面板设置: 'Panel settings',
  节点通信: 'Node connections',
  功能选择: 'Features',
  确认设置: 'Review',
  '欢迎使用 HopAxis': 'Welcome to HopAxis',
  保护管理员账号: 'Secure the admin account',
  设置站点与管理入口: 'Site and panel address',
  选择节点管理通道: 'Connect your nodes',
  选择使用场景: 'How will you use HopAxis?',
  检查并完成初始化: 'Review and finish setup',
  个人自用: 'Personal use',
  '管理节点、线路和 IX 中转': 'Manage nodes, routes and IX relays',
  使用场景: 'Use case',
  使用场景无效: 'Invalid use case.',
  默认常用入口: 'Default favorites',
  '线路、节点和监控，另含入口与出口组、端口池和节点调度额度。':
    'Routes, nodes and monitoring, plus entry and exit groups, port pools and dispatch quotas.',
  '线路、节点和监控，另含用户与套餐、经营概览和自助转发。':
    'Routes, nodes and monitoring, plus customers and plans, business insights and self-service forwarding.',
  '只显示已启用的功能。已编辑的常用入口会保留。':
    'Only enabled features appear. Your custom favorites are preserved.',
  自定义应用: 'Customize apps',
  全选可用应用: 'Select all available apps',
  恢复推荐: 'Restore defaults',
  '勾选应用时会自动启用依赖项，取消依赖项会同时取消相关应用。':
    'Selecting an app adds its dependencies. Deselecting a dependency also removes apps that need it.',
  商业运营: 'Business',
  '用户、套餐、续费、订阅和工单': 'Customers, plans, renewals, subscriptions and support',
  标准版: 'Standard',
  默认主题: 'Default theme',
  跟随浏览器时区: 'Browser time zone',
  '先确认语言与默认主题。安装后可随时在系统设置中调整。':
    'Choose a language and default theme. You can change these later in Settings.',
  '语言与明暗外观保存在此浏览器。站点已有发布主题时，优先显示已发布的主题。':
    'Language and display settings are local to this browser. A published site theme takes precedence.',
  '使用 12 至 72 字节的新密码，首尾不留空白。完成初始化后生效。':
    'Use 12–72 bytes with no leading or trailing whitespace. The new password takes effect after setup.',
  '请设置 12 至 72 字节的新密码，首尾不留空白。': 'Use 12–72 bytes with no leading or trailing whitespace.',
  站点名称: 'Site name',
  面板显示时区: 'Panel time zone',
  '可以继续使用当前地址。换域名或证书时，先试用新入口，未确认将自动回退。':
    'You can keep the current address. A change of domain or certificate is tested first and reverts unless confirmed.',
  主库迁移或恢复: 'Move or restore the primary database',
  '更改主库后请重新登录，核对主库回执后继续。其他面板的合并和交接请在初始化后操作。':
    'Sign in again after a database change and check the receipt. Merge or hand off other panels after setup.',
  '已验证主库切换，请核对回执。': 'Primary database switch verified. Check the receipt.',
  将启用: 'Will enable',
  '部分功能缺少本机组件，完成设置后可在应用中心安装。':
    'Some features need components that are not available here. Install them in Apps after setup.',
  '未选的应用会停用并保留数据。连接审计需在插件中心单独安装和授权。':
    'Unselected apps will be disabled and their data retained. Install and authorize connection auditing separately in Plugins.',
  以下应用将停用并保留数据: 'These apps will be disabled and their data retained',
  '恢复进度时不会读取新密码，请重新输入。':
    'Your new password was not saved with your progress. Enter it again.',
  '已核对设置，确认保存并重新登录': 'I have reviewed the settings and will sign in again after saving',
  '初始化已完成，请稍候，然后用当前有效密码重新登录。':
    'Setup complete. Wait a moment, then sign in with the current password.',
  返回设置: 'Back to Settings',
  '为 admin 设置新密码。完成前仍使用安装时的初始密码。':
    'Choose a new password for admin. Your initial password stays active until setup is complete.',
  '可保留当前密码。仅在需要更换密码时填写下方两项。':
    'Leave both fields blank to keep your current password.',
  管理验证器: 'Manage authenticator',
  '开启后请妥善保管一次性恢复码。验证器设置会立即生效。':
    'Store the one-time recovery codes safely. Authenticator changes take effect immediately.',
  '继续后监听立即生效。如仅使用 mTLS，无需开启额外端口。':
    'Listener changes take effect when you continue. mTLS alone needs no extra port.',
  '已核对监听地址和来源，确认立即应用': 'I have checked the addresses and sources and want to apply them now',
  完成初始化: 'Finish setup',
  应用监听并继续: 'Apply listeners and continue',
  '初始化进度已在其他窗口更新，请刷新': 'Setup was updated in another window. Refresh to continue.',
  '请核对站点名称、时区和默认主题': 'Check the site name, time zone and default theme.',
})
Object.assign(english, {
  'Windows 显示缩放': 'Windows display scaling',
  '仅对当前浏览器生效。': 'Only applies to this browser.',
  冰川蓝: 'Glacier blue',
  靛青: 'Indigo',
  鸢尾紫: 'Violet',
  玫瑰红: 'Rose',
  琥珀橙: 'Amber',
  松石绿: 'Jade',
  湖水青: 'Cyan',
  完成设置: 'Finish setup',
  绑定验证器: 'Link authenticator',
  稍后绑定: 'Set up later',
  设置验证器: 'Set up authenticator',
  '两步验证可稍后开启，不影响继续安装。': 'You can set up two-step verification later.',
  验证器二维码: 'Authenticator QR code',
  '扫码后输入一次动态码即可绑定。': 'Scan the QR code, then enter one code to pair.',
  手动添加: 'Enter manually',
  '6 位动态码': '6-digit code',
  刷新二维码: 'Refresh QR code',
  '请单独保存以下一次性恢复码，仅显示一次。':
    'Save these single-use recovery codes separately. They are shown only once.',
  '完成设置时更新端口映射，面板会短暂重启。':
    'Port mappings will be applied on finish. The panel will restart briefly.',
  '保留原监听，稍后设置': 'Keep existing listeners and set up later',
  '监听未能应用，请登录后重试。': 'Setup completed. Sign in to retry the listener changes.',
})
