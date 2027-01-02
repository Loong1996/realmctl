import {exportRecovery} from './recovery.js'
import {ConnectionSettings} from './connection-settings.js'
import {mountRegion, textPart} from './react-root.js'
import {$, title, status, details, button, notice, check, input, select, stamp, size} from './ui.js'
import {request, ui} from './state.js'
import {open, close, copyField, guarded} from './sheet.js'
import {english} from './i18n-en.js'
import {t} from './console-preferences.js'
import {setupActions} from './panel-setup.js'

Object.assign(english, {
  当前数据库: 'Current database',
  备份与迁移: 'Backup and migration',
  数据位置: 'Storage',
  主库文件: 'Primary file',
  主库数据卷: 'Database volume',
  数据库容器目录: 'Path in database container',
  面板数据目录: 'Panel data directory',
  自备数据库服务器: 'Your database server',
  如何查看数据位置: 'How to locate your data',
  '在 Docker 宿主机运行以下只读命令，按卷名查看挂载点。':
    'Run this read-only command on the Docker host to find each volume’s mount point.',
  'SQLite 文件位于面板运行环境中。使用 Docker 时，请核对挂载到该目录的卷或宿主机目录。':
    'The SQLite path is relative to the panel’s environment. In Docker, check which volume or host directory is mounted there.',
  '主库由数据库服务器管理。连接配置确定了目标库，面板目录只保存本机文件。':
    'The connection profile selects a database on your server. The panel directory holds local files separately.',
  '主库与面板密钥分开存放。请保留面板数据目录，迁移时导出整站迁移包。':
    'Database storage is separate from the panel keys. Keep the panel directory and export a site package before moving.',
  '请用面板导出备份，避免直接复制或修改运行中的数据库文件。':
    'Export a backup from the panel. Avoid copying or editing live database files.',
  查询卷挂载点: 'Inspect volume mount points',
  主库占用: 'Primary size',
  面板数据卷: 'Panel volume',
  最近备份: 'Last backup',
  迁移准备与故障恢复: 'Migration preparation and recovery',
  '查看数据位置，备份或迁移面板。': 'Check storage, create a backup or move your panel.',
  '换机请导出整站迁移包，在新面板的安装引导中导入。主库备份用于当前面板恢复。':
    'To move servers, export a site package and import it during setup. Use a primary backup to restore this panel.',
  导出整站迁移包: 'Export site package',
  导入完整备份: 'Import a backup',

  面板主备: 'Controller failover',
  当前写入实例: 'Active writer',
  最近写锁检查: 'Last writer check',
  本次接管时间: 'Active since',
  自动接管指纹: 'Failover pin',
  固定管理地址: 'Stable controller address',
  主备部署参数: 'Failover settings',
  '主备接管需要已核对身份的外部主库。请先连接并迁移主库，再生成接管配置。':
    'Failover needs a verified external database. Connect and migrate the primary before preparing standby settings.',
  '接管需先在启动配置中设置固定的 HTTPS 管理地址。':
    'Set a stable HTTPS management address at startup before enabling failover.',
  '两个实例须各自保留独立目录，使用同一外部主库、固定管理地址和接管指纹。':
    'Use separate data directories, the same external database, a stable management address and the same failover pin.',
  '自动接管已启用。维护主库、交接或更换面板证书前，先停用所有备用实例，再切回单机运行。':
    'Automatic failover is enabled. Before database maintenance, handoff or certificate changes, stop all standby instances and switch to single-instance mode.',
})
function highAvailability(ha) {
  if (!ha)
    return (
      <section id="database-ha">
        <details className="fold">
          <summary>{t('主备部署参数')}</summary>
          <p>{t('主备接管需要已核对身份的外部主库。请先连接并迁移主库，再生成接管配置。')}</p>
          {button('host-settings', '主机部署工作台', 'settings', 'small', 'ha')}
        </details>
      </section>
    )
  return (
    <section id="database-ha">
      <h3>{t('面板主备')}</h3>
      {ha.active &&
        details([
          [t('当前写入实例'), <span data-i18n-skip="">{ha.member}</span>],
          [t('本次接管时间'), stamp(ha.since)],
          [t('最近写锁检查'), stamp(ha.checked)],
        ])}
      {ha.active &&
        notice(t('自动接管已启用。维护主库、交接或更换面板证书前，先停用所有备用实例，再切回单机运行。'))}
      <details className="fold">
        <summary>{t('主备部署参数')}</summary>
        {ha.pin ? (
          <>
            {' '}
            <p>{t('两个实例须各自保留独立目录，使用同一外部主库、固定管理地址和接管指纹。')}</p>
            {copyField('database-origin', t('固定管理地址'), ha.origin)}
            {copyField('database-pin', t('自动接管指纹'), ha.pin)}
          </>
        ) : (
          notice(t('接管需先在启动配置中设置固定的 HTTPS 管理地址。'))
        )}
        {button('host-settings', '主机部署工作台', 'settings', 'small', 'ha')}
      </details>
    </section>
  )
}

const engines = {sqlite: 'SQLite', mysql: 'MySQL 8.4', postgres: 'PostgreSQL 17+'}
const actions = {
  package: '导出整站迁移包',
  import: '导入完整备份',
  copy: '复制并切换主库',
  restore: '从备份恢复并切换',
  export: '导出加密备份',
}
const phases = {
  queued: '等待其他请求结束',
  authenticating: '检查备份口令与完整性',
  backing_up: '加密并回读当前主库',
  preparing: '锁定空库并创建表',
  copying: '复制并逐表回读',
  verified: '核对身份与切换记录',
  restarting: '正在重开控制器，请稍后重新登录',
  ready: '备份可下载',
  failed: '任务失败',
  active: '切换完成',
}
const password = {type: 'password', autoComplete: 'new-password', required: true, maxLength: '1024'}

function view() {
  return (
    <>
      {' '}
      {title(
        '数据库与备份',
        t('查看数据位置，备份或迁移面板。'),
        button('database-refresh', '刷新状态', 'refresh'),
      )}
      <section className="surface block module-group">
        <h2>{t('当前数据库')}</h2>
        <div id="database-health" aria-live="polite">
          正在检查主库…
        </div>
        <div className="actions">
          {ui.hasPanelSetup && button('panel-setup', '初始化向导', 'settings')}
          {button('settings-edit', '管理备用连接', 'settings', 'small', 'db-profiles')}
          {button('database-action', '测试与切换', 'forward', '', 'copy')}
        </div>
      </section>
      <section className="surface block module-group">
        <h2>{t('备份与迁移')}</h2>
        <p>{t('换机请导出整站迁移包，在新面板的安装引导中导入。主库备份用于当前面板恢复。')}</p>
        <div className="actions">
          {ui.hasPanelSetup && button('database-action', t('导出整站迁移包'), 'backup', 'primary', 'package')}
          {button('database-action', '导出加密备份', 'lock', '', 'export')}
          {button('database-action', '恢复备份', 'history', '', 'restore')}
          {!ui.state.staff && (
            <button className="btn" type="button" onClick={exportRecovery}>
              {t('导出节点认领灾备包')}
            </button>
          )}
        </div>
      </section>
      <section className="surface block module-group">
        <h2>任务与回执</h2>
        <div id="database-job" role="status">
          正在读取任务…
        </div>
      </section>
      <section className="surface block module-group">
        <details className="fold">
          <summary>{t('迁移准备与故障恢复')}</summary>
          <p>
            首次设置可继续使用当前库。若选择迁移，系统会把管理员身份、应用选择、节点与账单一起复制到空库。SQLite
            在本机自动创建新文件。
          </p>
          <p data-i18n="">
            在「管理备用连接」登记专用可写空库。远端连接验证
            TLS，仅数字回环地址可明确允许本机明文。保存后在「测试与切换」中核验。
          </p>
          <details className="fold" data-i18n="">
            <summary data-i18n="">沿用已有连接文件</summary>
            {'外库使用直连的专用可写库。将连接文件放入控制器数据目录下的 '}
            <code>database-targets</code>
            {'，目录权限 0700，文件权限 0600。示例文件名为 '}
            <code>main.mysql.dsn</code>
            {' 或 '}
            <code>main.postgres.dsn</code>。远端连接必须验证 TLS 证书。
          </details>
          <details className="fold">
            <summary>切换或恢复中断时怎么办</summary>
            <p>
              复制校验失败会恢复原写入端，外库可能已建表，请另备空库。进入切换后如启动中断，保留数据目录、原连接设置和目标凭据。核对唯一写入端后重启原服务，系统会读取
              controller.db.switch 继续核对，切勿手动删除绑定记录。
            </p>
            <p>
              切换前的加密快照保存在 database-history 的任务目录下。单独保管
              update-backup.key。用网页登记的外库切换后，还要保护 database-private/active.key 和
              controller.db.primary。对照回执核实节点执行版本、撤销记录、余额、订单和流量。
            </p>
          </details>
        </details>
      </section>
    </>
  )
}

function showJob(job) {
  if (!job?.id) return notice('暂无主库切换或备份任务。')
  return (
    <>
      {' '}
      {details([
        ['任务', actions[job.action]],
        ['目标引擎', engines[job.driver]],
        [
          '状态',
          status(
            phases[job.phase] || job.phase,
            job.phase === 'failed' ? 'bad' : isRunning(job) ? 'warn' : 'ok',
          ),
        ],
        ['开始时间', stamp(job.at)],
        ['任务编号', job.id],
        ...(job.total ? [['已核对', job.tables + ' / ' + job.total + ' 张表，' + job.rows + ' 行']] : []),
      ])}
      {job.message && notice(job.message, 'warn')}
      {job.phase === 'ready' && (
        <>
          {' '}
          <p>
            请将下方密文摘要与独立口令分开保管。同一会话可在任务开始后一小时内下载本次备份，启动下一次任务前请先保存。
          </p>
          {copyField('database-sha', '密文 SHA-256', job.sha256)}
          {job.fingerprint && copyField('database-source-pin', t('当前控制器公钥指纹'), job.fingerprint)}
          <a
            className="btn primary"
            download
            onClick={event => {
              event.preventDefault()
              const href = event.currentTarget.href
              guarded(async () => {
                await request('/admin/verification')
                const link = document.createElement('a')
                link.href = href
                link.download = ''
                link.click()
              })
            }}
            href={'/api/v2/database/download/' + textPart(job.id)}
          >
            下载加密快照
          </a>
        </>
      )}
      {job.phase === 'active' && copyField('database-previous', '切换前快照 SHA-256', job.sha256)}
      {job.phase === 'failed' && notice('请刷新主库状态。确认问题已解决后，使用新空库重新测试。', 'warn')}
    </>
  )
}

function isRunning(job) {
  return job?.id && !['ready', 'failed', 'active'].includes(job.phase)
}

async function watch(job) {
  const box = $('#database-job')
  if (!box?.isConnected) return
  mountRegion(box, showJob(job))
  if (!isRunning(job)) return
  await new Promise(resolve => setTimeout(resolve, 1000))
  if (!box.isConnected) return
  try {
    const current = await request('/database/job')
    if (box.isConnected && current.id === job.id) return watch(current)
  } catch (e) {
    if (!box.isConnected) return
    if (e.status === 401) return window.dispatchEvent(new Event('session-expired'))
    mountRegion(
      box,
      <>
        {' '}
        {showJob(job)}
        {notice('连接中断。请等待服务重开后刷新，核对任务回执，勿重复提交。', 'warn')}
      </>,
    )
  }
}

function storageRows(info) {
  const rows = []
  const path = value => <code data-i18n-skip="">{value}</code>
  if (info.driver === 'sqlite') {
    if (info.db_path) rows.push(['主库文件', path(info.db_path)])
    else rows.push(['面板数据目录', path(info.data_dir)])
  } else {
    if (info.db_volume) {
      rows.push(['主库数据卷', path(info.db_volume)])
      if (info.db_path) rows.push(['数据库容器目录', path(info.db_path)])
    } else if (['mysql', 'postgres'].includes(info.driver)) {
      rows.push(['数据位置', <span data-i18n="">自备数据库服务器</span>])
      rows.push(['连接配置', info.profile ? path(info.profile) : '部署环境'])
    }
    if (info.data_dir) rows.push(['面板数据目录', path(info.data_dir)])
  }
  if (info.data_volume) rows.push(['面板数据卷', path(info.data_volume)])
  return rows
}

function StorageHelp({info}) {
  if (!Object.hasOwn(engines, info.driver)) return null
  // Never interpolate a profile, filesystem path or user-supplied text into a command.
  const volumes = [info.db_volume, info.data_volume].filter(name =>
    ['hopaxis-panel-data', 'hopaxis-panel-mysql', 'hopaxis-panel-postgres'].includes(name),
  )
  return (
    <details className="fold" id="database-storage">
      <summary>如何查看数据位置</summary>
      <p>
        {info.driver === 'sqlite'
          ? 'SQLite 文件位于面板运行环境中。使用 Docker 时，请核对挂载到该目录的卷或宿主机目录。'
          : info.db_volume
            ? '主库与面板密钥分开存放。请保留面板数据目录，迁移时导出整站迁移包。'
            : '主库由数据库服务器管理。连接配置确定了目标库，面板目录只保存本机文件。'}
      </p>
      {volumes.length > 0 && (
        <>
          <p>在 Docker 宿主机运行以下只读命令，按卷名查看挂载点。</p>
          {copyField(
            'database-mounts',
            '查询卷挂载点',
            "docker volume inspect --format '{{.Name}} {{.Mountpoint}}' " + volumes.join(' '),
          )}
        </>
      )}
      <p>请用面板导出备份，避免直接复制或修改运行中的数据库文件。</p>
    </details>
  )
}

async function mount() {
  const box = $('#database-health')
  const current = await request('/database/job')
  if (!box?.isConnected) return
  if (isRunning(current)) {
    mountRegion(box, notice('主库任务执行中。请保留此页查看进度。'))
    return watch(current)
  }
  const info = await request('/database/health')
  if (!box.isConnected) return
  for (const button of box.parentElement.querySelectorAll(
    '[data-do="database-action"]:not([data-id="export"])',
  ))
    button.disabled = !!info.ha?.active
  mountRegion(
    box,
    <>
      {' '}
      {details([
        ['运行主库', engines[info.driver] || '绑定待检查'],
        ...storageRows(info),
        ...(info.database_bytes != null ? [[t('主库占用'), size(info.database_bytes)]] : []),
        [t('最近备份'), info.last_backup ? stamp(info.last_backup) : '—'],
        [
          '连接状态',
          status(
            info.health.code === 'ok' ? '正常' : info.health.code,
            info.health.code === 'ok' ? 'ok' : 'bad',
          ),
        ],
        ['检查耗时', info.latency_ms + ' ms'],
        ['程序版本', info.version],
        ['目录版本', info.revision],
      ])}
      <StorageHelp info={info} />
      {highAvailability(info.ha)}
      {info.health.code !== 'ok' && notice(info.health.advice, 'warn')}
      {info.profiles_issue && notice(info.profiles_issue.advice, 'warn')}
      <details className="fold">
        <summary>复制脱敏支持信息</summary>
        {copyField(
          'database-support',
          '仅包含版本、引擎、检查状态和任务进度',
          JSON.stringify(
            {
              version: info.version,
              driver: info.driver,
              revision: info.revision,
              health: info.health.code,
              latency_ms: info.latency_ms,
              checked_at: new Date().toISOString(),
              task: info.job?.phase || info.receipt?.phase,
              tables: info.job?.tables || info.receipt?.tables,
              total: info.job?.total || info.receipt?.total,
            },
            null,
            2,
          ),
        )}
      </details>
      {!info.restart && notice('当前服务未接入自动重开功能，仅可检查目标与导出。', 'warn')}
    </>,
  )
  return watch(info.job?.id ? info.job : info.receipt)
}

const tr = (zh, en) => (document.documentElement.lang === 'en' ? en : zh)
const pause = ms => new Promise(resolve => setTimeout(resolve, ms))
export async function provision(driver) {
  const order = await request('/database/managed', {driver})
  const end = Date.now() + 720000
  while (Date.now() < end) {
    await pause(1500)
    const progress = await request('/database/managed?id=' + order.id)
    if (progress.state === 'ready') return 'web:hopaxis_managed.' + driver
    if (progress.state === 'conflict')
      throw Error(
        tr(
          '容器或卷的归属不符，已保留原数据。',
          'Ownership mismatch. The original volume has been preserved.',
        ),
      )
    if (progress.state !== 'pending')
      throw Error(
        tr(
          '未能启动数据库，请检查 Docker 版本、镜像来源和磁盘空间。',
          'Database failed to start. Check the Docker version, image source and disk space.',
        ) +
          ' · ' +
          progress.state,
      )
  }
  throw Error(tr('等待超时，请检查宿主机状态。', 'Timed out. Check the Docker host.'))
}

export async function followSetupJob(job) {
  const end = Date.now() + 1800000
  let lost = 0
  while (Date.now() < end) {
    await pause(1200)
    let state
    try {
      state = await request('/database/job')
    } catch (e) {
      if (e.status === 401 || ++lost > 8) {
        location.assign('/admin')
        return
      }
      continue
    }
    if (!state.id || state.id !== job.id || state.phase === 'restarting') {
      await pause(1500)
      location.replace('/admin')
      return
    }
    if (state.phase === 'failed')
      throw Error(
        state.message || tr('迁移失败，请核对目标库。', 'Migration failed. Check the target database.'),
      )
  }
  throw Error(tr('请核对主库任务状态，勿重复提交。', 'Check the database job before retrying.'))
}

function importReview(preview, record, passphrase) {
  const {driver, ticket, target} = preview
  const ports = [record.listeners.tcp, record.listeners.http].filter(v => v.enabled).map(v => v.address)
  const published = [record.ports.tcp_port, record.ports.http_port].filter(Boolean)
  open({
    title: tr('核对整站迁移', 'Review site migration'),
    apply: tr('导入并重新登录', 'Import and sign in again'),
    danger: true,
    body: (
      <>
        {details([
          [tr('原面板', 'Original panel'), record.name || 'HopAxis'],
          [tr('版本', 'Version'), record.version || tr('旧版主库快照', 'Legacy snapshot')],
          [tr('目标数据库', 'Target database'), engines[driver] + ' · ' + target],
          [tr('目录版本', 'Revision'), record.revision],
          ...(record.version
            ? [
                [tr('备份时间', 'Created'), stamp(record.at)],
                [tr('节点', 'Nodes'), record.nodes],
                [tr('附件', 'Attachments'), record.files],
              ]
            : []),
          ...(record.origin ? [[tr('原管理地址', 'Original address'), record.origin]] : []),
          ...(ports.length ? [[tr('节点监听', 'Listeners'), ports.join(' · ')]] : []),
          ...(published.length ? [[tr('需发布端口', 'Ports to publish'), published.join(', ')]] : []),
        ])}
        {notice(
          tr(
            '登录将恢复为旧面板账号及两步验证，客户需重新登录。请先停用旧面板，并在开放访问前复查备份后撤销的 API 密钥和权限。',
            'Sign in with the original credentials and two-step verification. Customers must sign in again. Stop the original panel and review API keys and permissions revoked since the backup before reopening access.',
          ),
          'warn',
        )}
        {check(
          tr(
            '已隔离原面板并核对监听地址和端口',
            'I isolated the original panel and checked its addresses and ports.',
          ),
          'confirm',
          false,
        )}
      </>
    ),
    confirm: async d => {
      if (!d.has('confirm'))
        throw Error(tr('请先确认已隔离旧面板', 'Confirm the original controller is isolated.'))
      const job = await request('/database/apply', {
        action: 'import',
        target,
        ticket,
        passphrase,
        confirm: true,
        isolated: true,
      })
      close()
      await watch(job)
    },
  })
}

export async function selectTarget(action, selected = 'sqlite', setup = false) {
  const info = await request('/database/health')
  if (info.health.code !== 'ok') throw new Error(info.health.advice)
  if (action === 'export' || action === 'package') return review(await request('/database/test', {action}))
  const choices = info.profiles
    .filter(p => !info.managed_available || !p.name.startsWith('web:hopaxis_managed.'))
    .map(p => [p.name, p.driver === 'sqlite' ? 'SQLite · 新建本机库' : engines[p.driver] + ' · ' + p.name])
  if (info.managed_available)
    for (const driver of ['mysql', 'postgres'])
      if (info.profile !== 'web:hopaxis_managed.' + driver)
        choices.push(['managed:' + driver, engines[driver] + ' · ' + tr('自动部署', 'Managed')])
  const importing = action === 'import'
  open({
    title: actions[action],
    apply: importing ? tr('核验并预览', 'Verify and preview') : '测试空库',
    body: (
      <>
        {' '}
        {select('选择目标库', 'target', choices, selected)}
        <ConnectionSettings
          id="db-profiles"
          label="添加或编辑备用连接"
          refresh={() => selectTarget(action, selected, setup)}
        />
        {choices.length === 1 &&
          notice('目前只有本机 SQLite。可先登记 MySQL 或 PostgreSQL 空库，再选择目标。')}
        {(action === 'restore' || importing) && (
          <>
            {' '}
            {input(
              importing
                ? tr('整站迁移包或原主库快照', 'Site package or original primary snapshot')
                : '本页导出的主库快照',
              'backup',
              '',
              {type: 'file', accept: '.age', required: true},
              importing
                ? 'age · ' + size(info.limit)
                : '最大 ' + size(info.limit) + '，仅支持当前控制器的加密主库快照。',
            )}
            {importing && (
              <>
                {input(tr('原控制器公钥指纹', 'Original controller fingerprint'), 'pin', '', {
                  required: true,
                  pattern: '[0-9A-Fa-f]{64}',
                  maxLength: 64,
                })}
                {input(tr('独立备份口令', 'Backup passphrase'), 'passphrase', '', password)}
              </>
            )}
            {input('另行保管的密文 SHA-256', 'sha256', '', {
              required: true,
              minLength: '64',
              maxLength: '64',
              pattern: '[0-9a-fA-F]{64}',
            })}
          </>
        )}
        {notice('仅点击测试才连接目标。外库必须为空，未经批准不会切换主库。')}
      </>
    ),
    confirm: async data => {
      let target = data.get('target')
      const file = data.get('backup')
      if (file && (!file.size || file.size > info.limit)) throw new Error('请选择不超过 2 GiB 的加密快照。')
      if (target.startsWith('managed:')) target = await provision(target.slice(8))
      const preview = await request('/database/test', {
        pin: data.get('pin')?.trim().toLowerCase(),
        action,
        target,
        sha256: data.get('sha256')?.trim().toLowerCase(),
      })
      if (file) {
        const response = await fetch('/api/v2/database/upload', {
          method: 'POST',
          credentials: 'same-origin',
          cache: 'no-store',
          redirect: 'error',
          headers: {'Content-Type': 'application/octet-stream', 'X-HopAxis-Ticket': preview.ticket},
          body: file,
        })
        const received = await response.json()
        if (!response.ok || received.sha256 !== preview.sha256)
          throw new Error(received.error || '密文摘要不符，请核对文件。')
      }
      if (importing) {
        const passphrase = data.get('passphrase')
        const record = await request('/database/review', {ticket: preview.ticket, passphrase})
        return importReview(preview, record, passphrase)
      }
      review(preview, setup)
    },
  })
}

function review(preview, setup = false) {
  const {action, source, target, driver, ticket} = preview
  const changing = action !== 'export' && action !== 'package'
  const unavailable = changing && !preview.restart
  open({
    title: changing ? '空库检查通过' : '核对备份范围',
    danger: changing,
    apply: actions[action],
    body: (
      <>
        {' '}
        {details([
          ['当前主库', engines[source]],
          ['目录版本', preview.revision],
          ['批准有效期至', stamp(preview.expires)],
          ...(changing ? [['目标', engines[driver] + ' · ' + target]] : []),
        ])}
        {copyField('database-pin', '当前控制器公钥指纹', preview.fingerprint)}
        {unavailable && notice('当前控制器不支持自动重开，不能切换。', 'warn')}
        {action === 'restore' && (
          <>
            {' '}
            {copyField('database-import', '已核对密文 SHA-256', preview.sha256)}
            {notice(
              '恢复将回到备份时的业务状态。请先停止外部写入，另行核对后续付款、授权与流量。保留当前主管理员密码、两步验证和 API 密钥清单，客户需重新登录。',
              'warn',
            )}
          </>
        )}
        {notice(
          changing
            ? '批准后会暂停控制器写入，生成本机加密快照，复制并核对各表。成功后原库停用，面板按原地址重开，请重新登录。'
            : '导出时会暂停控制器写入，快照含管理私钥和业务凭据。请使用独立的随机口令并另行保管。',
          'warn',
        )}
        {!unavailable && (
          <>
            {' '}
            {action !== 'copy' &&
              input(
                action === 'restore' ? '原备份口令' : '独立备份口令',
                'passphrase',
                '',
                password,
                '16 至 1024 字节，不得与管理密码相同。',
              )}
            {action === 'package' &&
              check(
                tr('包含本机独立审计归档（如有）', 'Include local audit archive, if present'),
                'include_audit',
                false,
              )}
            {!changing && input('确认备份口令', 'repeat', '', password)}
            {check(
              changing ? '已核对目标和停写影响，批准' + actions[action] : '已妥善保管独立口令，批准导出',
              'confirm',
              false,
            )}
          </>
        )}
      </>
    ),
    confirm: unavailable
      ? null
      : async data => {
          if (!data.has('confirm')) throw new Error('请先核对并明确批准本次操作。')
          const passphrase = data.get('passphrase') || ''
          if (!changing && passphrase !== data.get('repeat')) throw new Error('两次备份口令不一致。')
          const job = await request('/database/apply', {
            ticket,
            target,
            action,

            passphrase,
            include_audit: data.has('include_audit'),
            confirm: true,
          })
          if (setup && action === 'copy' && ui.requiresSetup) {
            close()
            return followSetupJob(job)
          }
          if (setup) history.replaceState(null, '', '/admin?setup=1#database')
          close()
          $('#database-job')?.scrollIntoView({block: 'nearest'})
          await watch(job)
        },
  })
}

export default {
  id: 'database',
  label: '数据库与备份',
  group: '系统运维',
  icon: 'stack',
  view,
  mount,
  actions: {...setupActions, 'database-refresh': mount, 'database-action': action => selectTarget(action)},
}
