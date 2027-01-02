// This module only generates text from a fixed schema in the browser. It has
// no access to the server filesystem, environment, shell or credential values.
const field = (id, zh, en, kind = 'file', example = '') => ({id, zh, en, kind, example})
const section = (id, zh, en, roles, items) => ({id, zh, en, roles, items})
const program = (id, name) =>
  field(id, name + ' 程序', name + ' binary', 'file', '/opt/hopaxis/bin/' + id.toLowerCase())
const digest = (id, name) => field(id, name + ' 摘要', name + ' SHA-256', 'sha')
const grant = (id, zh, en) => field(id, zh, en, 'grant')
const node = ['node'],
  panel = ['controller'],
  both = ['node', 'controller']
export const hostSections = [
  section('start', '进程与目录', 'Process and storage', both, [
    field('DATA', '独立数据目录', 'Private data directory', 'dir', '/var/lib/hopaxis/node'),
    field(
      'MODULE_DIR',
      '精简版离线模块目录',
      'Offline module directory (lite)',
      'dir',
      '/opt/hopaxis/modules',
    ),
  ]),
  section('packages', '更新包与镜像', 'Update packages and mirrors', both, [
    field('PACKAGE_DIR', '仅使用本机离线版本目录', 'Use local releases only', 'dir', '/opt/hopaxis/releases'),
    field('UPDATE_BRIDGE', '已授权的 Compose 更新通信目录', 'Approved Compose update mailbox', [
      '/run/hopaxis-update',
    ]),
    field(
      'CACHE_DIR',
      '自行维护的下载缓存目录',
      'Self-managed download cache',
      'dir',
      '/var/lib/hopaxis/cache',
    ),
    field(
      'MIRRORS',
      '自有 HTTPS 镜像',
      'Private HTTPS mirrors',
      'mirrors',
      'https://mirror.example.org/hopaxis',
    ),
    field('MIRROR_ONLY', '回源策略', 'Origin fallback', 'origin'),
    field('SUMS_FILE', '固定清单文件', 'Pinned manifest file'),
    digest('SUMS_SHA256', 'SHA256SUMS'),
    field(
      'RELEASE_KEY',
      'Ed25519 发布验证公钥',
      'Ed25519 release verification public key',
      'public-key',
      'Base64',
    ),
  ]),
  section('agent', '初次登记与管理连接', 'Enrollment and management', node, [
    field('NODE_ID', '节点标识', 'Node ID', 'id', 'edge-1'),
    field('NODE_NAME', '发现时显示名称', 'Discovery name', 'name', '广州-01'),
    field('CONTROLLER', '管理地址', 'Management URL', 'https', 'https://panel.example.org:9800'),
    field('FINGERPRINT', '控制器公钥指纹', 'Controller fingerprint', 'sha'),
    field('TOKEN_FILE', '一次性登记文件', 'One-time enrollment file'),
    field(
      'ANNOUNCE_ADDRESS',
      '发现时登记的业务地址',
      'Discovery service address',
      'host',
      'edge.example.org',
    ),
    field('PROXY_FILE', '初次连接代理文件', 'Initial proxy file'),
    field('MANAGEMENT_MODE', '管理连接方式', 'Management connection', ['auto', 'direct', 'wss']),
    field('MANAGEMENT_CA', '反向代理 CA 证书', 'Reverse proxy CA certificate'),
  ]),
  section('panel', '面板初次启动', 'Initial panel startup', panel, [
    field('PROFILE', '初始应用模式', 'Initial app mode', ['full', 'light']),
    field('LISTEN', '管理监听', 'Management listener', 'listen', '127.0.0.1:9800'),
    field('ADVERTISE', '对外管理地址', 'Advertised URL', 'https', 'https://panel.example.org:9800'),
    field('TLS_CERT', '证书链文件', 'Certificate chain file'),
    field('TLS_KEY', '私钥文件路径', 'Private key file path'),
    field('ADMIN_PASSWORD_FILE', '初始管理员密码文件路径', 'Initial administrator password file path'),
    field('SSH_TARGETS', '可信 SSH 主机清单', 'Trusted SSH target file'),
    grant('ALLOW_UPDATES', '原生控制器升级与回滚', 'Native controller updates and rollbacks'),
    grant('ALLOW_OFFICIAL_PACKAGES', '允许面板从官方获取节点程序', 'Allow official node packages'),
    field('NODE_PACKAGE_DIR', '节点安装包缓存目录', 'Node package cache directory', 'dir'),
    field('RELEASE_DIR', '已核验的公开分发目录', 'Verified public distribution directory', 'dir'),
    field('SUMS_VERSION', '固定清单对应版本', 'Version for the pinned manifest', 'version', 'v2.18.1'),
  ]),
  section('ha', '主库与高可用', 'Primary database and HA', panel, [
    field('DB_DRIVER', '外部数据库类型', 'External engine', ['mysql', 'postgres']),
    field('DB_DSN_FILE', '数据库连接文件路径', 'Database connection file path'),
    field('HA_ID', '独立实例标识', 'Instance ID', 'ha', 'panel-b'),
    field('HA_PIN', '接管指纹', 'Failover fingerprint', 'sha'),
  ]),
  section('geo', '入口筛选与地址库', 'Ingress and geographic data', both, [
    field('INGRESS_DB', '离线地址库', 'Offline geographic database', 'file', '/etc/hopaxis/ingress.db'),
    digest('INGRESS_SHA256', 'IP'),
  ]),
  section('source', '监控与来源授权', 'Diagnostics and source permissions', node, [
    field('OBSERVE_PORT', '本机测量端口', 'Local measurement port', 'probe', 'auto / 0 / 24500'),
    field(
      'OBSERVE_TRACE',
      '本机诊断范围',
      'Local trace scope',
      'trace',
      'auto / 0 / listener@node@host:port',
    ),
    field('INGRESS_PORTS', '本机入站范围', 'Local ingress scope', 'ports', 'tcp/30001,udp/30001'),
    field('CONNTRACK_FILE', '内核入口统计许可文件', 'Kernel source statistics grant'),
    field('TRANSPORT_FILE', '本机外置服务清单', 'External service manifest'),
  ]),
  section('wg', 'WireGuard 与适配组件', 'WireGuard and adapters', node, [
    field(
      'WG_FILE',
      '独立专网配置文件',
      'Standalone WireGuard configuration',
      'file',
      '/etc/hopaxis/wg.json',
    ),
    field(
      'MANAGED_WG_PEERS',
      '托管专网外层对端',
      'Managed tunnel peers',
      'peers',
      '192.0.2.0/24,2001:db8::2',
    ),
    program('FORWARDXWG', 'ForwardxWG'),
    digest('FORWARDXWG_SHA256', 'ForwardxWG'),
    program('MIMIC', 'Mimic 0.7.1'),
    field('MIMIC_NETWORK', '专网名称', 'Private network name', 'network', 'south'),
    field('MIMIC_INTERFACE', '已授权网卡', 'Approved interface', 'device', 'eth0'),
    field('MIMIC_LOCAL', '该网卡本机地址与端口', 'Local interface endpoint', 'endpoint', '192.0.2.1:40101'),
  ]),
  section('kernels', '转发内核', 'Forwarding engines', node, [
    program('REALM', 'Realm'),
    program('GOST', 'GOST'),
    program('NGINX', 'Nginx Stream'),
    program('SOCAT', 'socat'),
    field('KERNEL_ACTIONS', '准许的内核操作', 'Allowed engine actions', 'actions'),
    field('KERNEL_MANIFEST', '内核清单 SHA-256', 'Engine manifest SHA-256', 'sha'),
    program('FXP', 'FXP'),
    digest('FXP_SHA256', 'FXP'),
    field('FXP_TRUSTED_PEERS', 'FXP 可信对端', 'FXP trusted peers', 'fxp'),
    field('FXP_V3_PLAINTEXT', 'FXP 明文外层', 'FXP plaintext transport', 'fxp'),
  ]),
  section('authority', '本机权限上限', 'Local permission limits', node, [
    grant('ALLOW_UPDATES', '节点更新', 'Node updates'),
    grant('ALLOW_SUPPORT', '诊断支持包', 'Support packs'),
    grant('ALLOW_MANAGEMENT_RELAYS', '管理中继', 'Management relays'),
    grant('ALLOW_KERNELS', '内核管理', 'Engine management'),
    grant('ALLOW_STREAM', 'Nginx Stream', 'Nginx Stream'),
    grant('ALLOW_MANAGED_WG', '托管 WireGuard', 'Managed WireGuard'),
    grant('ALLOW_FORWARDXWG', 'ForwardxWG', 'ForwardxWG'),
    grant('ALLOW_MIMIC', 'Mimic', 'Mimic'),
    grant('ALLOW_INGRESS', '区域入站', 'Regional ingress'),
    grant('ENABLE_NFT', 'nftables', 'nftables'),
    grant('ENABLE_IPTABLES', 'iptables', 'iptables'),
    grant('ALLOW_BBR', 'BBR 调整', 'BBR tuning'),
    grant('ALLOW_BBR_PERSIST', 'BBR 持久化', 'BBR persistence'),
    grant('BBR_HOST', '要求宿主机 BBR 协作服务', 'Require BBR host helper'),
    grant('ALLOW_POWER_OFF', '专用主机关机申请', 'Dedicated host power-off requests'),
    field('POWER_OFF_FILE', '限时关机许可文件', 'Time-limited power-off grant'),
    field('LOCAL_RECOVERY', '本机换址适配许可文件', 'Local address recovery grant'),
  ]),
]
export const hostTerms = hostSections
  .flatMap(x => [x.zh, x.en, ...x.items.flatMap(f => [f.zh, f.en, 'HOPAXIS_' + f.id])])
  .join(' ')
export const groupsFor = role => hostSections.filter(x => x.roles.includes(role))
const port = x => /^[1-9]\d{0,4}$/.test(x) && Number(x) <= 65535
const allowed = x => port(x) && +x >= 1024 && ![2222, 9800, 9810].includes(+x)
const ip4 = x =>
  x.split('.').length === 4 && x.split('.').every(i => /^(0|[1-9]\d{0,2})$/.test(i) && Number(i) < 256)
function ip6(x) {
  if (!x.includes(':') || !/^[a-f\d:]+$/i.test(x)) return false
  try {
    return new URL('https://[' + x + ']/').hostname.startsWith('[')
  } catch {
    return false
  }
}
const host = x =>
  ip4(x) ||
  ip6(x) ||
  (x.length <= 253 &&
    !/^[.\d]+$/.test(x) &&
    x.split('.').every(s => /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/i.test(s)))
function address(x, kind) {
  const m = /^(?:\[([0-9a-f:]+)\]|([0-9a-z.-]*))(?::([0-9]+))?$/i.exec(x)
  if (!m || (m[3] != null && !port(m[3])) || (kind !== 'https' && !m[3])) return false
  const addr = m[1] || m[2]
  if (
    kind === 'endpoint' &&
    (+m[3] < 1024 || (!m[1] && !ip4(addr)) || /^(?:127\.|0\.|22[4-9]\.|23\d\.|24\d\.|25\d\.)/.test(addr))
  )
    return false
  if (!addr) return kind === 'listen'
  if (!m[1]) return host(addr)
  if (!ip6(addr)) return false
  const ip = new URL('https://[' + addr + ']/').hostname
  return (
    kind !== 'endpoint' ||
    !(ip === '[::]' || ip === '[::1]' || ip.startsWith('[ff') || ip.startsWith('[::ffff:'))
  )
}
function absolute(x) {
  return (
    x.length <= 400 &&
    x.startsWith('/') &&
    x
      .split('/')
      .slice(1)
      .every(s => /^[a-zA-Z0-9._+-]{1,128}$/.test(s) && s !== '.' && s !== '..') &&
    !/^\/(?:proc|dev|sys)(?:\/|$)/.test(x)
  )
}
function set(x, max, check) {
  const list = x.split(',')
  return list.length <= max && new Set(list).size === list.length && list.every(check)
}
const tests = {
  file: absolute,
  dir: absolute,
  sha: x => /^[0-9a-f]{64}$/.test(x),
  id: x => /^[a-zA-Z0-9][\w.-]{0,63}$/.test(x),
  name: x => x === x.trim() && /^[\p{L}\p{N} ._-]{1,128}$/u.test(x),
  device: x => /^[\w][a-zA-Z0-9._-]{0,14}$/.test(x) && /^[a-zA-Z0-9]/.test(x),
  network: x => /^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,62}$/.test(x),
  ha: x => /^[a-zA-Z0-9][a-zA-Z0-9_-]{0,47}$/.test(x),
  probe: x => x === 'auto' || x === '0' || allowed(x),
  host,
  listen: x => address(x, 'listen'),
  endpoint: x => address(x, 'endpoint'),
  https: x => x.startsWith('https://') && address(x.slice(8), 'https'),
  grant: x => ['0', '1'].includes(x),
  fxp: x => ['yes', 'no'].includes(x),
  origin: x => ['0', '1'].includes(x),
  version: x => /^v(?:0|[1-9]\d{0,6})(?:\.(?:0|[1-9]\d{0,6})){2}$/.test(x),
  'public-key': x => /^[A-Za-z\d+/]{42}[AEIMQUYcgkosw048]=$/.test(x),
  mirrors: x =>
    set(x, 8, s => {
      if (!s.startsWith('https://')) return false
      const [name, ...path] = s.slice(8).split('/')
      return (
        address(name, 'https') && path.every(x => /^[A-Za-z0-9._~-]+$/.test(x) && x !== '.' && x !== '..')
      )
    }),
  actions: x => set(x, 3, k => ['install', 'upgrade', 'remove'].includes(k)),
  ports: x => set(x, 256, item => /^(tcp|udp)\//.test(item) && allowed(item.slice(4))),
  trace: x =>
    ['0', 'auto'].includes(x) ||
    set(x, 64, s => {
      const p = s.split('@')
      return (
        p.length === 3 && p.slice(0, 2).every(q => /^[a-z\d._-]{1,160}$/i.test(q)) && address(p[2], 'trace')
      )
    }),
  peers: x =>
    set(x, 128, s => {
      const [addr, bits, ...rest] = s.split('/')
      return (
        rest.length === 0 &&
        (ip4(addr) || ip6(addr)) &&
        (bits === undefined || (/^[1-9]\d{0,2}$/.test(bits) && +bits <= (ip4(addr) ? 32 : 128)))
      )
    }),
}
const paired = [
  ['INGRESS_DB', 'INGRESS_SHA256'],
  ['FXP', 'FXP_SHA256'],
  ['FORWARDXWG', 'FORWARDXWG_SHA256'],
  ['MIMIC', 'MIMIC_NETWORK', 'MIMIC_INTERFACE', 'MIMIC_LOCAL'],
  ['TLS_CERT', 'TLS_KEY'],
  ['DB_DRIVER', 'DB_DSN_FILE'],
  ['HA_ID', 'HA_PIN'],
]
export function hostConfig(role, format, input) {
  if (!['node', 'controller'].includes(role) || !['systemd', 'compose', 'env'].includes(format))
    throw new Error('Invalid export')
  const fields = groupsFor(role).flatMap(x => x.items),
    known = new Set(fields.map(f => f.id)),
    values = new Map(),
    errors = {}
  for (const name of Object.keys(input))
    if (!known.has(name) || typeof input[name] !== 'string') throw new Error('Invalid input')
  for (const f of fields) {
    const raw = input[f.id]
    if (raw == null || raw === '') continue
    const x = f.kind === 'sha' ? raw.toLowerCase() : raw
    if (
      x.length > 4096 ||
      /[\u0000-\u001f\u007f]/.test(x) ||
      (f.kind !== 'name' && x.includes(' ')) ||
      !(Array.isArray(f.kind) ? f.kind.includes(x) : tests[f.kind](x))
    )
      errors[f.id] = '格式错误'
    else values.set(f.id, x)
  }
  const enabled = k => values.has(k)
  for (const keys of paired) {
    if (keys.some(enabled))
      for (const key of keys) if (!enabled(key) && !errors[key]) errors[key] = '请补齐关联项'
  }
  if (enabled('HA_ID')) {
    if (!enabled('ADVERTISE')) errors.ADVERTISE = '请补齐关联项'
    if (enabled('ADMIN_PASSWORD_FILE')) errors.ADMIN_PASSWORD_FILE = '主备接管不能使用初始密码'
  }
  if (enabled('SUMS_VERSION') && !enabled('SUMS_SHA256')) errors.SUMS_SHA256 = '请补齐关联项'
  if (values.get('ALLOW_UPDATES') === '1' && (enabled('HA_ID') || format === 'compose'))
    errors.ALLOW_UPDATES = '原生自升级不能用于主备或 Compose'
  if (enabled('UPDATE_BRIDGE') && (format !== 'compose' || (enabled('ALLOW_UPDATES') && role === 'node')))
    errors.UPDATE_BRIDGE = '仅供已授权的 Compose 监管服务，节点不要设置原生升级项'
  if (enabled('POWER_OFF_FILE') && format === 'compose') errors.POWER_OFF_FILE = '仅支持原生专用主机'
  if (
    values.get('MIRROR_ONLY') === '1' &&
    enabled('MIRRORS') &&
    values
      .get('MIRRORS')
      .split(',')
      .some(x => /(^|\.)(github\.com|githubusercontent\.com|ghcr\.io)$/i.test(x.slice(8).split(/[/:]/, 1)[0]))
  )
    errors.MIRRORS = '禁回源时请选择独立镜像'
  if (enabled('RELEASE_DIR')) {
    const paths = ['DATA', 'CACHE_DIR', 'NODE_PACKAGE_DIR', 'MODULE_DIR'].filter(enabled)
    const root = values.get('RELEASE_DIR') + '/'
    if (paths.some(k => root.startsWith(values.get(k) + '/') || (values.get(k) + '/').startsWith(root)))
      errors.RELEASE_DIR = '公开目录必须独立于数据与缓存'
  }
  if (values.get('ALLOW_KERNELS') === '0' && enabled('KERNEL_ACTIONS'))
    errors.KERNEL_ACTIONS = '请先核对本机权限'
  if (Object.keys(errors).length || !values.size) return {values, errors, text: ''}
  const env = Object.fromEntries(Array.from(values, ([k, v]) => ['HOPAXIS_' + k, v]))
  const text =
    (format === 'compose'
      ? JSON.stringify({services: {[role]: {environment: env}}}, null, 2)
      : Object.entries(env)
          .map(([key, val]) => key + '=' + val)
          .join('\n')) + '\n'
  const name = 'hopaxis-' + role + (format === 'compose' ? '.override.yaml' : '.env')
  return {values, errors, text, name}
}
