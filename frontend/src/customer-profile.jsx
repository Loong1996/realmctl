import {mountRegion} from './react-root.js'
import {$, button, input, notice, select} from './ui.js'
import {request, ui} from './state.js'
import {open, close, notify} from './sheet.js'

// The directory, profile and email-change form use the same opaque key.
// Only verification submits it, and the server checks it against the session.
export function AccountID({id, value, name}) {
  return (
    <div className="copy-field account-id">
      <div className="between">
        <label htmlFor={id} data-i18n="">
          账户 ID
        </label>
        {button('copy', '复制', 'copy', 'plain small', id)}
      </div>
      <textarea
        id={id}
        name={name}
        rows={1}
        value={value}
        readOnly
        dir="ltr"
        translate="no"
        spellCheck={false}
      />
    </div>
  )
}

const presets = ['🌱 新芽', '🌙 月牙', '🐳 蓝鲸', '🦊 赤狐', '🌻 向日葵', '🪐 星环', '🦉 林鸮', '🍁 枫叶']
const path = admin => (admin ? '/commerce/profile' : '/portal/profile')
const read = (id, admin) => request(path(admin) + '?account=' + encodeURIComponent(id))
const avatar = (p, size) =>
  p.preset ? (
    <span role="img" aria-label={presets[p.preset - 1] ?? ''}>
      {presets[p.preset - 1]?.split(' ')[0]}
    </span>
  ) : (
    <canvas data-avatar="" width={size} height={size} aria-label="已上传的头像"></canvas>
  )

async function paint(box, p) {
  const canvas = $('[data-avatar]', box)
  if (!canvas || !p.image) return
  const bytes = Uint8Array.from(atob(p.image), c => c.charCodeAt(0))
  const image = await createImageBitmap(new Blob([bytes], {type: 'image/png'}))
  const side = Math.min(image.width, image.height)
  canvas
    .getContext('2d')
    .drawImage(
      image,
      (image.width - side) / 2,
      (image.height - side) / 2,
      side,
      side,
      0,
      0,
      canvas.width,
      canvas.height,
    )
  image.close()
}
export async function showProfile(id, profile) {
  const identity = $('.portal-identity')
  if (!identity || ui.supportTab) return
  const token = Symbol()
  identity.profileRequest = token
  try {
    const p = profile || (await read(id, false))
    if (!identity.isConnected || identity.profileRequest !== token || id !== p.account || ui.supportTab)
      return
    const name = $('strong', identity)
    name.removeAttribute('data-i18n')
    mountRegion(
      name,
      <span className="inline">
        {avatar(p, 32)} <bdi translate="no">{p.name || '欢迎回来'}</bdi>
      </span>,
    )
    $('[data-profile-note]', identity)?.remove()
    if (p.note) {
      const note = document.createElement('small')
      note.dataset.profileNote = ''
      note.translate = false
      note.dir = 'auto'
      note.textContent = p.note
      identity.append(note)
    }
    await paint(name, p)
  } catch (e) {
    if (identity.isConnected && identity.profileRequest === token)
      notify('个人资料未能显示，请重新打开个人资料。', true)
  }
}

export async function editProfile(id, reload) {
  if (ui.supportTab) throw new Error('支持会话不能修改资料。')
  const admin = !!reload
  const identity = $('.portal-identity')
  const p = await read(id, admin)
  if (p.account !== id || (!admin && !identity?.isConnected)) throw new Error('账户已切换，请刷新。')
  const canUpload = p.used < p.limit
  const options = [
    ['keep', '保留当前头像'],
    ['random', '随机换一个预设头像'],
    ...presets.map((name, i) => [String(i + 1), name]),
  ]
  if (canUpload) options.push(['upload', '上传图片'])
  open({
    title: admin ? '客户资料与头像额度' : '个人资料',
    apply: '保存资料',
    body: (
      <>
        {' '}
        <div className="inline">
          {avatar(p, 64)}
          <div className="grow">
            <AccountID id="customer-account-id" value={id} />
            <small data-i18n="">更换登录邮箱后，账户 ID 保持不变。</small>
          </div>
        </div>
        {input(
          '显示名',
          'name',
          p.name,
          {maxLength: '40', autoComplete: 'nickname'},
          '显示名和展示备注对本人及管理员可见，不影响登录邮箱。',
        )}
        {input('展示备注', 'note', p.note, {maxLength: '160'}, '请勿填写密码、令牌等敏感信息。')}
        {select('更换头像', 'avatar', options, 'keep')}
        {canUpload && (
          <div data-avatar-picker="" hidden>
            <label className="field">
              <span>头像文件</span>
              <input type="file" name="file" accept="image/png,image/jpeg" />
            </label>
            <small>PNG 或 JPEG，最多 128 KiB，宽高均不超过 256 像素。转为 PNG 后也须符合大小限制。</small>
          </div>
        )}
        {notice(
          p.limit
            ? '今日已上传 ' + p.used + ' / ' + p.limit + ' 次，每日 UTC 零点重置。预设头像不限次数。'
            : '上传已关闭，仍可选用预设头像。',
        )}
        {admin &&
          input(
            '每日上传上限',
            'limit',
            p.limit,
            {type: 'number', min: '0', max: '20', required: true},
            '0 关闭上传，最多 20 次。修改额度不重置已用次数。',
          )}
      </>
    ),
    confirm: async d => {
      const value = d.get('avatar')
      const edit = {account: id, version: p.version, name: d.get('name'), note: d.get('note'), avatar: value}
      if (admin) edit.limit = Number(d.get('limit'))
      if (Number(value) > 0) {
        edit.avatar = 'preset'
        edit.preset = Number(value)
      }
      if (value === 'upload') {
        const file = d.get('file')
        if (!file?.size || file.size > 128 * 1024) throw new Error('请选择不超过 128 KiB 的图片。')
        const bytes = new Uint8Array(await file.arrayBuffer())
        let binary = ''
        for (const b of bytes) binary += String.fromCharCode(b)
        edit.image = btoa(binary)
      }
      const saved = await request(path(admin), edit)
      close()
      if (admin) await reload()
      else if (identity?.isConnected) await showProfile(id, saved)
      notify('资料已保存')
    },
  })
  const form = $('#sheet form')
  if (canUpload)
    form.elements.avatar.onchange = () => {
      const upload = form.elements.avatar.value === 'upload'
      $('[data-avatar-picker]', form).hidden = !upload
      form.elements.file.required = upload
    }
  await paint(form, p)
}
