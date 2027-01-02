import {mountRegion} from './react-root.js'
import {t as tr} from './i18n.js'
import {$, button, input, select, notice} from './ui.js'
import {open, close, notify} from './sheet.js'
import {ui} from './state.js'
import {request} from './commerce-request.js'
import {AccountID} from './customer-profile.js'
import {externalStart, googleEnabled} from './federation.js'
import './commerce-next-en.js'

let policy = {},
  countdown
const access = async () => (policy = await request('/portal/options'))
const evidence = form => ({
  challenge: form.elements.challenge?.value || '',
  answer: form.elements.answer?.value || '',
})
const pw = {type: 'password', autoComplete: 'current-password', maxLength: '72', required: true}
const codeFields = purpose => (
  <>
    {' '}
    <input type="hidden" name="verification_id" />
    <div className="access-code">
      {input('8 位验证码', 'verification_code', '', {
        inputMode: 'numeric',
        autoComplete: 'one-time-code',
        required: true,
        pattern: '[0-9]{8}',
        maxLength: '8',
      })}
      {button('access-code', '发送验证码', 'next', 'plain small', purpose)}
    </div>
    <small className="access-code-status" role="status" data-i18n=""></small>
  </>
)

export function loginExtras(register) {
  return (
    <>
      {' '}
      {((register && policy.register_challenge) || (!register && policy.login_challenge)) && (
        <div
          className="access-captcha"
          data-purpose={(register ? 'register' : 'login') ?? ''}
          aria-live="polite"
        ></div>
      )}
      {register && policy.verify_email && codeFields('register')}
      {register &&
        policy.google_registration &&
        googleEnabled() &&
        button('google-signup', '通过 Google 注册', 'link', 'plain')}
      {!register && policy.bot_signin && (
        <a className="btn plain" href="/api/v2/bots/signin" data-i18n="">
          Telegram / Discord 私聊登录
        </a>
      )}
      {!register &&
        (policy.recover_email || policy.recover_telegram) &&
        button('access-forgot', '忘记密码', 'key', 'small plain')}
    </>
  )
}

export async function challenge(form) {
  const box = $('.access-captcha', form)
  if (!box) return
  const purpose = box.dataset.purpose
  const token = {}
  box.loading = token
  mountRegion(box, <small data-i18n="">正在准备人机验证…</small>)
  try {
    const response = await request('/portal/challenge', {purpose})
    if (!box.isConnected || box.loading !== token) return
    const challengeID = response.id
    const src = '/api/v2/portal/challenge/' + response.type + '/' + encodeURIComponent(challengeID)
    mountRegion(
      box,
      <>
        {' '}
        <input type="hidden" name="challenge" defaultValue={challengeID ?? ''} />
        {response.type === 'image' ? (
          <>
            {' '}
            <img alt={tr('5 位数字验证码，可选择刷新') ?? ''} width="196" height="57" src={src} />
            {input('图片验证码', 'answer', '', {
              required: true,
              pattern: '[0-9]{5}',
              autoComplete: 'off',
              inputMode: 'numeric',
              maxLength: '5',
            })}
          </>
        ) : (
          <>
            {' '}
            <input type="hidden" name="answer" />
            <iframe title="Cap" sandbox="allow-scripts" src={src} referrerPolicy="no-referrer"></iframe>
          </>
        )}
        {button('access-refresh', '刷新验证', 'refresh', 'plain small')}
        <p role="status" data-i18n=""></p>
      </>,
    )
    const picture = $('img', box)
    picture?.addEventListener('error', () => {
      if (picture.isConnected && box.loading === token)
        $('[role=status]', box).textContent = '验证图片未能加载，请刷新。'
    })
  } catch (e) {
    if (box.isConnected && box.loading === token)
      mountRegion(
        box,
        <>
          {' '}
          <p className="error" role="alert">
            {e.message}
          </p>
          {button('access-refresh', '刷新验证', 'refresh', 'plain small')}
        </>,
      )
  }
}

window.addEventListener('message', event => {
  if (!event.source || event.origin !== 'null') return
  const frame = Array.from(document.querySelectorAll('.access-captcha iframe')).find(
    item => item.contentWindow === event.source,
  )
  if (!frame) return
  const box = frame.closest('.access-captcha')
  if (event.data?.id !== $('input[name=challenge]', box)?.value) return
  const token = event.data?.token
  const accepted = !event.data.error && typeof token === 'string' && token.length > 0 && token.length <= 8192
  $('input[name=answer]', box).value = accepted ? token : ''
  $('p', box).textContent = event.data.error ? 'Cap 验证失败，请重新验证。' : accepted ? '验证已完成' : ''
})

async function sendCode(purpose, btn) {
  const form = btn.form
  const email = form.elements.email
  if (!email.reportValidity()) return
  if (purpose === 'verify' && !form.elements.password.reportValidity()) return
  const args = {purpose, email: email.value, channel: form.elements.channel?.value || 'email'}
  if (purpose === 'verify')
    Object.assign(args, {account: form.elements.account.value, password: form.elements.password.value})
  if (purpose === 'register') Object.assign(args, evidence(form))
  let result
  try {
    result = await request('/portal/security/code', args)
  } catch (e) {
    if (purpose === 'register') await challenge(form)
    throw e
  }
  if (!form.isConnected) return
  form.elements.verification_id.value = result.verification_id
  const msg = $('.access-code-status', form)
  msg.textContent = result.message
  if (purpose === 'register') {
    const area = $('.access-captcha', form)
    if (area) mountRegion(area, '')
  }
  const until = Date.now() + result.cooldown * 1000
  const tick = () => {
    if (!btn.isConnected) return
    const left = Math.ceil((until - Date.now()) / 1000)
    btn.disabled = left > 0
    btn.textContent = left > 0 ? left + ' s' : '重新发送'
    if (left > 0) setTimeout(tick, 1000)
    else if (purpose === 'register') challenge(form)
  }
  tick()
  form.elements.verification_code.focus()
}

function recovery(done) {
  const kinds = []
  if (policy.recover_email) kinds.push(['email', '已验证邮箱'])
  if (policy.recover_telegram) kinds.push(['telegram', '已绑定 Telegram'])
  if (!kinds.length) throw new Error(tr('当前没有可用的找回方式。'))
  open({
    title: '找回登录密码',
    apply: '重设密码',
    body: (
      <>
        {' '}
        {input('账户邮箱', 'email', $('#portal-login [name=email]')?.value || '', {
          type: 'email',
          autoComplete: 'username',
          required: true,
        })}
        {select('验证通道', 'channel', kinds)}
        {codeFields('recover')}
        {input('新密码', 'password', '', {
          type: 'password',
          minLength: '12',
          maxLength: '72',
          required: true,
          autoComplete: 'new-password',
        })}
        {notice(<span data-i18n="">重设后所有登录会话将失效。两步验证仍然有效。</span>)}
      </>
    ),
    confirm: async d => {
      d.delete('channel')
      await request('/portal/security/reset', Object.fromEntries(d))
      close()
      done('密码已重设，请重新登录。', d.get('email'))
    },
  })
  for (const option of document.querySelectorAll('#sheet [name=channel] option'))
    option.setAttribute('data-i18n', '')
}
function verifyEmail(account, done) {
  open({
    title: '验证或更换邮箱',
    apply: '确认绑定并注销',
    body: (
      <>
        {' '}
        <AccountID id="verify-account-id" name="account" value={account.id} />
        {input(
          '邮箱',
          'email',
          account.email,
          {type: 'email', autoComplete: 'email', required: true},
          '可填写新邮箱。更换后，账户 ID、余额、订单、订阅和线路保持不变。',
        )}
        {input('当前登录密码', 'password', '', pw)}
        {codeFields('verify')}
        {input(
          '动态码或恢复码',
          'code',
          '',
          {autoComplete: 'one-time-code', maxLength: '80'},
          '已启用两步验证时必填。',
        )}
        {notice(
          <span data-i18n="">
            验证成功后，你的所有设备都将退出登录。若更换邮箱，请用新邮箱登录，并在「站内通知」中重新保存已订阅的邮件提醒。
          </span>,
          'warn',
        )}
      </>
    ),
    confirm: async d => {
      await request('/portal/security/verify', Object.fromEntries(d))
      close()
      done('邮箱验证成功，请重新登录。', d.get('email'))
    },
  })
}
export function emailAction(account) {
  return (
    (policy.verify_email || policy.recover_email) &&
    button('access-email', account.email_verified ? '更换邮箱' : '验证或更换邮箱', 'link', 'small plain')
  )
}
export async function accessOptions() {
  return access()
}

export async function supportStart() {
  if (location.hash !== '#support') return false
  const entry = sessionStorage.getItem('hopaxis.support.entry')
  if (entry) {
    sessionStorage.removeItem('hopaxis.support.entry')
    const claim = await request('/portal/support/enter', {entry})
    sessionStorage.setItem('hopaxis.support.tab', claim.tab)
  }
  ui.supportTab = sessionStorage.getItem('hopaxis.support.tab')
  if (!ui.supportTab) throw new Error(tr('支持会话无效。请返回管理台重新进入。'))
  return true
}
export function leaveSupport() {
  sessionStorage.removeItem('hopaxis.support.tab')
  clearTimeout(countdown)
  ui.supportTab = ''
  location.replace('/admin#commerce')
}
export function supportBanner(data) {
  if (!data.support) return ''
  return (
    <div className="portal-support" role="status">
      <strong>
        <span data-i18n="">临时支持 ·</span> <bdi translate="no">{data.accounts[0].email}</bdi>
      </strong>
      <span data-i18n="">{data.support.actions?.length ? '有限代操作' : '只读诊断'}</span>
      <time id="support-clock"></time>
      {button('access-leave', '退出并返回管理台', 'logout', 'small')}
    </div>
  )
}
export function showSupport(data) {
  const clock = $('#support-clock')
  clearTimeout(countdown)
  if (!clock || !data.support) return
  const update = () => {
    if (!clock.isConnected) return
    const left = Math.ceil(data.support.expires - Date.now() / 1000)
    if (left <= 0) {
      leaveSupport()
      return
    }
    clock.textContent = Math.floor(left / 60) + ':' + String(left % 60).padStart(2, '0')
    countdown = setTimeout(update, 1000)
  }
  update()
}

export function loginOnce(done) {
  if (!location.hash.startsWith('#one-time=')) return
  const token = location.hash.slice('#one-time='.length)
  history.replaceState(null, '', '/portal')
  open({
    title: '一次性网页登录',
    apply: '确认登录',
    body: (
      <>
        {' '}
        {notice(
          <span data-i18n="">仅在本人刚刚申请了私聊登录时继续。两分钟内有效，验证失败后请重新申请。</span>,
        )}
        {input(
          '动态码或恢复码',
          'code',
          '',
          {autoComplete: 'one-time-code', maxLength: '80'},
          '已启用两步验证时必填。',
        )}
        {policy.login_challenge && <div className="access-captcha" data-purpose="login"></div>}
      </>
    ),
    confirm: async d => {
      await request('/portal/login/once', {token, ...Object.fromEntries(d)})
      close()
      await done()
    },
  })
  if (policy.login_challenge) challenge($('#sheet form'))
}

export function accessActions(snapshot, signedOut) {
  return {
    external: id => externalStart(id, false, evidence($('#portal-login'))),
    'google-signup': () => externalStart('google', false, {signup: true, ...evidence($('#portal-login'))}),
    'access-refresh': async (_, btn) => {
      const form = btn.form
      await challenge(form)
      if (form.isConnected)
        $(
          '.access-captcha input[name=answer]:not([type=hidden]), .access-captcha iframe, .access-captcha [data-do=access-refresh]',
          form,
        )?.focus()
    },
    'access-code': sendCode,
    'access-email': () => verifyEmail(snapshot().accounts[0], signedOut),
    'access-forgot': () => recovery(signedOut),
    'access-leave': async () => {
      try {
        await request('/portal/support/leave', {})
      } finally {
        leaveSupport()
      }
    },
  }
}
