import { once } from 'node:events'
import { spawn } from 'node:child_process'
import { randomBytes } from 'node:crypto'
import { fileURLToPath } from 'node:url'
import pg from 'pg'

const databaseURL = process.env.CHECKPOINT_TEST_DATABASE_URL
if (!databaseURL) throw new Error('Set CHECKPOINT_TEST_DATABASE_URL to run Playwright against PostgreSQL.')

const schema = `checkpoint_e2e_${randomBytes(8).toString('hex')}`
const admin = new pg.Client({ connectionString: databaseURL })
const database = new URL(databaseURL)
database.searchParams.set('search_path', `${schema},public`)
await admin.connect()
let created = false
try {
  await admin.query(`CREATE SCHEMA ${schema}`)
  created = true
  const app = spawn('go', ['run', './cmd/checkpoint'], {
    cwd: fileURLToPath(new URL('../..', import.meta.url)),
    env: { ...process.env, HOST: '127.0.0.1', PORT: '18188', DATABASE_URL: database.href, APP_HTTPS: 'false' },
    stdio: 'inherit',
  })
  let stopping = false
  const stop = () => {
    stopping = true
    app.kill('SIGTERM')
  }
  process.on('SIGTERM', stop)
  process.on('SIGINT', stop)
  const [code] = await once(app, 'exit')
  if (!stopping) process.exitCode = code || 1
} finally {
  try {
    if (created) await admin.query(`DROP SCHEMA ${schema} CASCADE`)
  } finally { await admin.end() }
}
