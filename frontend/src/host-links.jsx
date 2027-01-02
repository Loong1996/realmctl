import {ui} from './state.js'
import {guarded} from './sheet.js'
import {t} from './i18n.js'
import {english} from './i18n-en.js'

Object.assign(english, {
  部署配置: 'Deployment settings',
  节点配置: 'Node settings',
  配置换址服务商: 'Configure recovery provider',
  '使用内置转发时可跳过。已有固定转发服务时，请在「节点配置」登记回环端口、协议和目标，等待节点确认。':
    'Skip this for built-in forwarding. For an existing forwarder, register its loopback port, protocol and destination in Node settings, then wait for the node to confirm.',
  '仅支持直连。请在节点配置中核对外置服务的固定目标和协议。':
    'Direct routes only. Verify the fixed target and protocol in Node settings.',
  '可在节点配置中限定托管专网的对端地址或网段。':
    'Limit the peer addresses or CIDRs for managed networks in Node settings.',
  '正式包提供 ForwardxWG。自备组件路径、可信摘要和 Mimic 0.7.1 网卡参数可在部署配置中生成。':
    'Releases include ForwardxWG. Generate custom paths, trusted hashes and Mimic 0.7.1 interface settings in Deployment settings.',
  '新版 Linux 节点默认支持 Stream。可在部署配置中指定自备 Nginx 的路径。':
    'Current Linux nodes support Stream by default. Specify your own Nginx binary in Deployment settings.',
  '应用时同步写入专用文件。可在功能开关中禁用 BBR 持久化。':
    'This also writes a dedicated file. You can disable BBR persistence under Feature switches.',
  '仅可选择已生效的业务入口。可在节点配置中进一步限定端口和协议。':
    'Only active service listeners can be selected. Further restrict protocols and ports in Node settings.',
  '请先在功能开关中配置主机换址服务商。':
    'Configure an address recovery provider under Feature switches first.',
  '支持相邻节点 IP 和域名。映射入口先核验中转来源。ICMP 不可用时，可通过当前 TCP 下一跳端口追踪。':
    'Supports IPs and domains for adjacent nodes. Verify the relay source on mapped listeners. If ICMP is unavailable, use the current TCP next-hop port.',
})
// Use nested sheets so following a hint never discards an unfinished editor.
export function HostLinks({group, node, provider = false}) {
  if (!ui.state || ui.state.staff) return null
  const run = async mode => {
    const active = ui.state,
      parent = document.querySelector('#sheet[open] .sheet-form')
    const module =
      mode === 'host'
        ? await import('./host-settings.js')
        : mode === 'provider'
          ? await import('./settings-editor.js')
          : await import('./node-settings.js')
    if (!ui.state || ui.state.staff || active !== ui.state || (parent && !parent.isConnected)) return
    if (mode === 'host') return module.openHostSettings(group)
    if (mode === 'provider') return module.editSetting('recovery')
    return module.openNodeSettings(node, !!parent)
  }
  const action = (mode, text) => (
    <button
      type="button"
      className="btn small plain"
      data-configure={mode}
      onClick={() => guarded(() => run(mode))}
    >
      {t(text)}
    </button>
  )
  return (
    <div className="inline">
      {provider && action('provider', '配置换址服务商')}
      {node != null && action('node', '节点配置')}
      {group && action('host', '部署配置')}
    </div>
  )
}
