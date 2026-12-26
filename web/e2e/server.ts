import { spawn, type ChildProcess } from 'node:child_process'
import { closeSync, mkdirSync, openSync, readFileSync, rmSync } from 'node:fs'
import net from 'node:net'
import path from 'node:path'

const BIN = process.env.AIRCHECK_BIN ?? path.resolve('../bin/aircheck')
export const ADMIN = { username: 'admin', password: 'e2e-admin-password' }

const running = new Set<ChildProcess>()
// A worker that dies must not leave servers behind.
process.on('exit', () => running.forEach((c) => c.kill('SIGKILL')))

const freePort = () =>
  new Promise<number>((resolve, reject) => {
    const s = net.createServer()
    s.on('error', reject)
    s.listen(0, '127.0.0.1', () => {
      const { port } = s.address() as net.AddressInfo
      s.close(() => resolve(port))
    })
  })

export interface Server {
  url: string
  /** What it wrote so far. */
  log: () => string
  stop: () => Promise<void>
}

/** startServer runs the real server on a free port. The data directory is new, unless `keep`. */
export async function startServer(name: string, { env = {}, keep = false, admin = true }: { env?: Record<string, string>; keep?: boolean; admin?: boolean } = {}): Promise<Server> {
  const dir = path.resolve('.e2e', name)
  if (!keep) rmSync(dir, { recursive: true, force: true })
  mkdirSync(dir, { recursive: true })
  const listen = `127.0.0.1:${await freePort()}`
  const url = `http://${listen}`
  const file = path.join(dir, 'server.log')
  const log = () => readFileSync(file, 'utf8')
  const fd = openSync(file, 'a')
  const own = Object.fromEntries(Object.entries(process.env).filter(([k]) => !k.startsWith('AIRCHECK_')))
  const child = spawn(BIN, ['serve'], {
    cwd: dir,
    stdio: ['ignore', fd, fd],
    env: {
      ...own,
      AIRCHECK_HTTP_LISTEN: listen,
      AIRCHECK_HTTP_EXTERNAL_URL: url,
      AIRCHECK_DATA_DIR: path.join(dir, 'data'),
      AIRCHECK_FEATURES_MCP: 'true',
      AIRCHECK_FEATURES_PULSE: 'true',
      AIRCHECK_FEATURES_WEBHOOKS: 'true',
      AIRCHECK_FEATURES_TERRALINK: 'true',
      ...(admin ? { AIRCHECK_BOOTSTRAP_USERNAME: ADMIN.username, AIRCHECK_BOOTSTRAP_PASSWORD: ADMIN.password } : {}),
      ...env,
    },
  })
  closeSync(fd)
  running.add(child)
  child.on('exit', () => running.delete(child))
  const deadline = Date.now() + 15_000
  for (;;) {
    if (child.exitCode !== null) throw new Error(`the server ended with ${child.exitCode}:\n${log().slice(-3000)}`)
    if (Date.now() > deadline) throw new Error(`the server is not ready:\n${log().slice(-3000)}`)
    const ok = await fetch(`${url}/readyz`).then((r) => r.ok, () => false)
    if (ok) break
    await new Promise((r) => setTimeout(r, 50))
  }
  return {
    url,
    log,
    stop: () =>
      new Promise<void>((resolve) => {
        if (child.exitCode !== null || child.signalCode !== null) return resolve()
        const t = setTimeout(() => child.kill('SIGKILL'), 5_000)
        child.once('exit', () => (clearTimeout(t), resolve()))
        child.kill('SIGTERM')
      }),
  }
}

const DEMO = process.env.AIRCHECK_DEMO_BIN ?? path.resolve('../bin/aircheck-demo')
export const DEMO_ADMIN = { username: 'admin', password: 'demo-password' }

/** startDemo runs the server with its made-up data. It takes some seconds to fill in. */
export async function startDemo(): Promise<Server> {
  const port = await freePort()
  const child = spawn(DEMO, ['-listen', `127.0.0.1:${port}`], { stdio: ['ignore', 'pipe', 'pipe'] })
  running.add(child)
  child.on('exit', () => running.delete(child))
  let out = ''
  child.stderr.on('data', (b: Buffer) => (out += b.toString()))
  await new Promise<void>((resolve, reject) => {
    const t = setTimeout(() => reject(new Error(`the demo is not ready:\n${out.slice(-3000)}`)), 60_000)
    child.once('exit', (code) => reject(new Error(`the demo ended with ${code}:\n${out.slice(-3000)}`)))
    child.stdout.on('data', (b: Buffer) => {
      out += b.toString()
      if (!out.includes('with demo data')) return
      clearTimeout(t)
      resolve()
    })
  })
  return {
    url: `http://localhost:${port}`,
    log: () => out,
    stop: () => new Promise<void>((resolve) => (child.once('exit', () => resolve()), child.kill('SIGTERM'))),
  }
}
