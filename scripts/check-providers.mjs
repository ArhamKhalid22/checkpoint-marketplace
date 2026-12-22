// Public configuration checks only. No account or test charge is created.
import assert from 'node:assert/strict'
const origin = 'https://checkpoint-marketplace-lab.onrender.com'
const call = (path, options = {}) =>
  fetch(origin + path, { redirect: 'error', signal: AbortSignal.timeout(90000), ...options })
const health = await call('/healthz')
assert.equal(health.status, 200)
const config = await (await call('/api/config')).json()
assert.equal(config.hostedLab, true)
assert.ok(['oauth', 'simulation', 'off'].includes(config.googleMode))
assert.ok(['test', 'simulation', 'off'].includes(config.stripeMode))
console.log('Lab revision', health.headers.get('x-checkpoint-revision'))
console.log('Google', config.googleMode, 'Stripe', config.stripeMode)
if (config.googleMode === 'oauth') {
  const response = await call('/api/auth/google', {
    method: 'POST',
    headers: { Origin: origin, 'Content-Type': 'application/json' },
    body: JSON.stringify({ next: '/checkout' }),
  })
  assert.equal(response.status, 200)
  const url = new URL((await response.json()).url)
  assert.equal(url.origin, 'https://accounts.google.com')
  assert.equal(url.searchParams.get('redirect_uri'), origin + '/api/auth/google/callback')
  assert.equal(url.searchParams.get('code_challenge_method'), 'S256')
  assert.ok(url.searchParams.get('nonce') && url.searchParams.get('state'))
  console.log('Google authorization URL, callback and PKCE checked')
}
if (config.stripeMode === 'test') {
  const response = await call('/api/stripe/webhook', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: '{}',
  })
  assert.equal(response.status, 400)
  assert.equal((await response.json()).message, 'Invalid Stripe signature.')
  console.log('Stripe rejected the unsigned webhook')
}
if (config.googleMode !== 'oauth' || config.stripeMode !== 'test') {
  console.log('Setup pending. Open ' + origin + '/setup')
  process.exitCode = 2
} else {
  console.log(
    'Configuration checks passed. Complete a Google login and a Stripe sandbox payment to verify the accounts.',
  )
}
