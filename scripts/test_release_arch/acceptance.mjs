// Runs only in the disposable container. The parent receives one JSON object
// with fixed fields. Never print a response body, a child log or an exception.
import fs from 'node:fs'
import os from 'node:os'
import net from 'node:net'
import dgram from 'node:dgram'
import https from 'node:https'
import {once} from 'node:events'
import {spawn, spawnSync} from 'node:child_process'
import {createHash, randomBytes, X509Certificate} from 'node:crypto'
import {setTimeout as delay} from 'node:timers/promises'

const [arch, hopaxis, realm, gost] = process.argv.slice(2)
const host = '127.0.0.1', port = 19091, target = 24105
const data = '/tmp/node', ctl = '/tmp/controller', credential = '/tmp/registration'
const drivers = ['native', 'realm', 'gost']
const result = {arch, network:'none', uid:process.getuid(), versions:{}, traffic:[]}
const children = new Set()
let ca, session, password, newPassword, token, server, node, tcp, udp
let stage = 'isolation', leaked = false

function check(condition) {
  if (!condition) throw new Error()
}

function start(role, args) {
  const child = spawn('/fixture/hopaxis', [role, ...args], {stdio:['ignore', 'pipe', 'pipe']})
  children.add(child)
  child.on('error', () => { child.failed = true })
  child.on('exit', () => { child.finished = true; children.delete(child) })
  for (const stream of [child.stdout, child.stderr]) {
    let tail = ''
    stream.on('data', bytes => {
      tail += bytes.toString()
      if ([password, newPassword, token, session].some(value => value && tail.includes(value))) leaked = true
      if (tail.includes('公钥指纹')) child.ready = true
      tail = tail.slice(-512)
    })
  }
  return child
}

async function stop(child) {
  if (!child || child.finished) return
  child.kill('SIGTERM')
  await Promise.race([once(child, 'exit'), delay(12000, undefined, {ref:false})])
  if (!child.finished) {
    child.kill('SIGKILL')
    throw new Error()
  }
  check(child.exitCode === 0)
}

async function until(fn) {
  const deadline = Date.now() + 60000
  while (Date.now() < deadline) {
    check(!server?.failed && !server?.finished && !node?.failed && !node?.finished)
    const answer = await fn()
    if (answer) return answer
    await delay(250)
  }
  throw new Error()
}

async function api(path, body, expected = 200) {
  const headers = {'Content-Type':'application/json'}
  if (session) headers.Cookie = session
  return new Promise((resolve, reject) => {
    const request = https.request({host, port, path:'/api/v2/' + path, ca, rejectUnauthorized:true,
      agent:false, method:body ? 'POST' : 'GET', headers, timeout:12000}, response => {
      let text = ''
      response.on('data', chunk => { text += chunk })
      response.on('error', reject)
      response.on('end', () => {
        try {
          check(response.statusCode === expected)
          if (path === 'login') session = response.headers['set-cookie'][0].split(';')[0]
          resolve(JSON.parse(text))
        } catch (error) { reject(error) }
      })
    })
    request.on('timeout', () => request.destroy(new Error()))
    request.on('error', reject)
    request.end(body && JSON.stringify(body))
  })
}

function leafFingerprint() {
  return new Promise((resolve, reject) => {
    https.get({host, port, ca, agent:false, path:'/healthz', rejectUnauthorized:true}, response => {
      try {
        const cert = new X509Certificate(response.socket.getPeerCertificate().raw)
        resolve(createHash('sha256').update(cert.publicKey.export({type:'spki', format:'der'})).digest('hex'))
      } catch (error) { reject(error) }
      response.resume()
    }).on('error', reject)
  })
}

async function apply(catalog) {
  const revision = (await api('state')).revision
  const preview = await api('plans', {revision, catalog})
  const {job} = await api('plans/' + preview.id + '/apply', {})
  await until(async () => {
    const current = await api('jobs/' + job.id)
    check(current.status !== 'failed')
    return current.status === 'succeeded'
  })
}

async function echo(port, driver, phase) {
  const stream = randomBytes(65536), datagram = randomBytes(1200)
  await new Promise((resolve, reject) => {
    const socket = net.createConnection({host, port})
    const chunks = []
    let size = 0
    socket.setTimeout(6000)
    socket.on('timeout', () => socket.destroy(new Error()))
    socket.on('error', reject)
    socket.on('connect', () => socket.write(stream))
    socket.on('data', bytes => {
      chunks.push(bytes)
      size += bytes.length
      if (size >= stream.length) {
        socket.destroy()
        if (Buffer.concat(chunks).equals(stream)) resolve()
        else reject(new Error())
      }
    })
    socket.on('close', () => { if (size < stream.length) reject(new Error()) })
  })
  await new Promise((resolve, reject) => {
    const socket = dgram.createSocket('udp4')
    const timer = setTimeout(() => { socket.close(); reject(new Error()) }, 6000)
    socket.once('error', error => { clearTimeout(timer); socket.close(); reject(error) })
    socket.once('message', (bytes, peer) => {
      clearTimeout(timer)
      socket.close()
      if (bytes.equals(datagram) && peer.address === host && peer.port === port) resolve()
      else reject(new Error())
    })
    socket.send(datagram, port, host)
  })
  result.traffic.push({driver, stage:phase, tcp_bytes:stream.length, udp_bytes:datagram.length})
}

function checkPrograms() {
  const security = fs.readFileSync('/proc/self/status', 'utf8')
  check(Object.keys(os.networkInterfaces()).join() === 'lo' && process.getgid() === 65532 && result.uid === 65532)
  check(/CapEff:\s+0+\n/.test(security) && /NoNewPrivs:\s+1/.test(security))
  const mounts = fs.readFileSync('/proc/mounts', 'utf8').split('\n')
  for (const mount of ['/', '/fixture']) {
    check(mounts.some(line => line.split(' ')[1] === mount && line.split(' ')[3].split(',').includes('ro')))
  }
  result.unprivileged = true
  for (const [name, arg, version, prefix] of [
    ['hopaxis', 'version', hopaxis, ''], ['realm', '--version', realm, 'Realm '], ['gost', '-V', gost, 'gost ']
  ]) {
    stage = 'version_' + name
    const exec = spawnSync('/fixture/' + name, [arg], {encoding:'utf8', timeout:12000})
    check(exec.status === 0 && exec.stdout.trim().startsWith(prefix))
    check(exec.stdout.trim().slice(prefix.length).split(/\s+/)[0] === version)
    result.versions[name] = version
  }
}

async function run() {
  checkPrograms()
  stage = 'controller_tls'
  server = start('controller', ['--listen', host + ':' + port, '--data', ctl, '--profile', 'full'])
  await until(() => server.ready && fs.existsSync(ctl + '/admin-password') && fs.existsSync(ctl + '/controller-ca.pem'))
  ca = fs.readFileSync(ctl + '/controller-ca.pem')
  password = fs.readFileSync(ctl + '/admin-password', 'utf8').trim()
  await api('state', undefined, 401)
  await api('login', {password})
  const pin = (await api('state')).fingerprint
  check(pin === await leafFingerprint())
  result.admin_tls = true
  result.unauthenticated_status = 401

  stage = 'first_setup'
  check((await api('setup/status')).defaults.required)
  await api('node-packages', undefined, 428)
  const db = await api('database/health')
  newPassword = randomBytes(24).toString('base64url')
  const setup = await api('setup/finish', {
    password, new_password:newPassword, confirm:true, pending:true,
    driver:db.driver, profile:db.profile, revision:db.revision, apps_revision:(await api('apps')).revision
  })
  check(setup.relogin)
  // Finishing setup reopens the controller. Retry only the read, never the password rotation.
  await until(async () => {
    try {
      await api('state', undefined, 401)
      return true
    } catch (error) {
      if (['ECONNRESET', 'ECONNREFUSED', 'EPIPE'].includes(error.code)) return false
      throw error
    }
  })
  session = undefined
  await api('login', {password:newPassword})
  check(!(await api('setup/status')).defaults.required && (await api('state')).fingerprint === pin)

  stage = 'create_node'
  const catalog = {nodes:[{id:'edge', address:host, bind:host, pool:'24101-24103'}], templates:[], services:[]}
  await apply(catalog)
  const registration = await api('nodes/edge/enroll', {})
  check(registration.fingerprint === pin)
  token = registration.token
  fs.writeFileSync(credential, token, {mode:0o600, flag:'wx'})
  const startNode = () => start('node', ['--controller', 'https://' + host + ':' + port, '--data', data,
    '--id', 'edge', '--token-file', credential, '--fingerprint', pin, '--realm', '/fixture/realm', '--gost', '/fixture/gost'])
  stage = 'mtls_enrollment'
  node = startNode()
  const current = await until(async () => {
    const peer = (await api('state')).nodes[0]
    return peer.online && peer.enrolled && [...drivers, 'gost-relay'].every(d => peer.drivers.includes(d)) && peer
  })
  if (fs.existsSync(credential)) fs.unlinkSync(credential)
  const identity = await api('onboarding/edge')
  check(identity.online && identity.node_key && current.version === hopaxis)
  result.mtls = true

  stage = 'node_status'
  const status = fingerprint => spawnSync('/fixture/hopaxis', ['node-status', '--id', 'edge', '--data', data,
    '--fingerprint', fingerprint, '--version', hopaxis, '--drivers'], {encoding:'utf8', timeout:12000})
  const valid = status(pin)
  check(valid.status === 0 && valid.stdout.trim() === 'online')
  const invalid = status('0'.repeat(64))
  check(invalid.status > 0 && invalid.stdout.trim() === 'incompatible')
  result.local_status = 'online'
  result.wrong_fingerprint_rejected = true

  stage = 'start_echo'
  tcp = net.createServer(socket => { socket.on('error', () => {}); socket.pipe(socket) })
  tcp.listen(target, host)
  await once(tcp, 'listening')
  udp = dgram.createSocket('udp4')
  udp.on('message', (bytes, client) => udp.send(bytes, client.port, client.address))
  udp.bind(target, host)
  await once(udp, 'listening')
  for (const [index, driver] of drivers.entries()) {
    const ingress = 24101 + index
    stage = 'apply_' + driver
    catalog.templates.push({id:driver, driver, allow:[host], protocol:'both', paths:[{entry:'edge'}]})
    catalog.services.push({id:driver, template_id:driver, port:ingress, target:host + ':' + target})
    await apply(catalog)
    stage = 'echo_' + driver
    await echo(ingress, driver, 'applied')
  }

  stage = 'restart_node'
  const before = (await api('state')).nodes[0]
  await stop(node)
  check(!fs.existsSync(credential))
  node = startNode()
  await until(async () => {
    const peer = (await api('state')).nodes[0]
    return peer.online && peer.last_seen > before.last_seen && peer.revision === before.revision
  })
  check((await api('onboarding/edge')).node_key === identity.node_key)
  result.restarted = true
  for (const [index, driver] of drivers.entries()) {
    stage = 'restored_echo_' + driver
    await echo(24101 + index, driver, 'restarted')
  }
  stage = 'shutdown'
  await stop(node)
  await stop(server)
  check(!leaked)
  result.passed = true
}

try {
  await run()
  console.log(JSON.stringify(result))
} catch {
  console.log(JSON.stringify({passed:false, stage}))
  process.exitCode = 1
} finally {
  for (const child of [...children]) {
    try { await stop(child) } catch {}
  }
  if (tcp) tcp.close()
  if (udp) udp.close()
}
