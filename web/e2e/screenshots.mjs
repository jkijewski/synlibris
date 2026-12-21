// Seeds the made-up demo library (demo.json, covers from covers.py) into a
// throwaway server and takes the web UI screenshots for the README and the
// user guide. Run by scripts/screenshots/run.sh; never against a real library.
// Usage: BASE=http://127.0.0.1:18789/synlibris/ COVERS=/tmp/covers OUT=../docs/images node e2e/screenshots.mjs
import { chromium } from 'playwright-core'
import { readFileSync, readdirSync } from 'node:fs'
import { join } from 'node:path'

const base = process.env.BASE || 'http://127.0.0.1:18789/synlibris/'
const coversDir = process.env.COVERS || '/tmp/covers'
const out = process.env.OUT || 'docs/images'
const demo = JSON.parse(readFileSync(new URL('../../scripts/screenshots/demo.json', import.meta.url), 'utf8'))
const covers = Object.fromEntries(readdirSync(coversDir).map((f) => [f.replace(/\.jpg$/, ''), readFileSync(join(coversDir, f)).toString('base64')]))
const day = (n) => new Date(Date.now() + n * 86400000).toISOString().slice(0, 10)

const browser = await chromium.launch({ executablePath: process.env.CHROME || '/usr/bin/google-chrome', args: ['--no-sandbox'] })
const page = await browser.newPage({ bypassCSP: true, viewport: { width: 1280, height: 800 }, deviceScaleFactor: 1.5, locale: 'en-GB', colorScheme: 'light' })
page.on('pageerror', (e) => console.error('page error:', String(e)))
await page.goto(base)
await page.getByLabel(/Name/).fill('Ada')
await page.getByLabel(/Password/).fill('correct horse')
await page.getByRole('button', { name: /Sign in/ }).click()
await page.waitForSelector('header.top')

const log = await page.evaluate(async ({ demo, covers, dates }) => {
  const me = await (await fetch('api/v1/auth/me')).json()
  const h = { 'Content-Type': 'application/json', 'X-CSRF-Token': me.csrf_token }
  const notes = []
  const call = async (method, path, body) => {
    const r = await fetch('api/v1/' + path, { method, headers: h, body: body === undefined ? undefined : JSON.stringify(body) })
    const text = await r.text()
    if (!r.ok) notes.push(`${method} ${path}: ${r.status} ${text.slice(0, 160)}`)
    return text ? JSON.parse(text) : {}
  }
  const jpeg = (b64) => Uint8Array.from(atob(b64), (c) => c.charCodeAt(0))
  await call('PUT', 'settings/offline', { enabled: true }) // no catalogue calls
  await call('PUT', 'settings/region', { home_country: 'PL', currency: 'PLN' })
  await call('PUT', 'settings/connection', { local_address: '192.168.1.10', local_port: 9443, remote_address: 'library.example.com', remote_port: 9443, share_port: 9444, shares_enabled: true, cert_fingerprint: Array(32).fill('AB').join(':') })
  const friends = {}
  for (const f of demo.friends) friends[f.name] = (await call('POST', 'friends', f)).id
  const ids = {}
  for (const it of demo.items) {
    const body = {
      media_type: it.media_type, title: it.title, subtitle: it.subtitle, published_year: it.year, publisher: it.publisher,
      language: it.language, pages: it.pages, series_name: it.series, series_number: it.series_number, entered_by_hand: true,
      contributors: it.people.map((name) => ({ name, role: it.role || 'author' })), identifiers: [],
      extra: { genres: it.genres },
      copy: it.borrowed_from ? { status: 'borrowed' } : { location: it.place, condition: it.condition, current_value: it.value },
    }
    const item = await call('POST', 'items', body)
    ids[it.key] = item.id
    const r = await fetch(`api/v1/items/${item.id}/cover`, { method: 'PUT', headers: { 'Content-Type': 'image/jpeg', 'X-CSRF-Token': me.csrf_token }, body: jpeg(covers[it.key]) })
    if (!r.ok) notes.push(`cover ${it.key}: ${r.status} ${await r.text()}`)
    if (it.rating || it.read) await call('PUT', `items/${item.id}/marks`, { status: it.read ? 'read' : undefined, rating: it.rating, favourite: it.rating === 5 })
    if (it.borrowed_from) await call('POST', 'loans', { direction: 'in', item_id: item.id, friend_id: friends[it.borrowed_from], due: dates['+25'] })
  }
  for (const l of demo.loans) await call('POST', 'loans', { direction: 'out', item_id: ids[l.item], friend_id: friends[l.friend], due: dates[l.due] })
  await call('PATCH', 'series', { name: 'The Glass Road', total: 4 })
  for (const w of demo.wishlist)
    await call('POST', 'wishlist', { item: { media_type: w.media_type, title: w.title, subtitle: w.subtitle, published_year: w.year, contributors: w.people.map((name) => ({ name, role: w.role || 'author' })) }, priority: w.priority, note: w.note })
  await call('POST', 'users', { role: 'member', name: 'Tomek' })
  await call('POST', 'users', { role: 'member', name: 'Ola' })
  return notes
}, { demo, covers, dates: { '+0': day(0), '+2': day(2), '+20': day(20), '+25': day(25) } })
if (log.length) console.log('seeding notes:\n' + log.join('\n'))

async function shot(hash, name, ready, prepare) {
  await page.goto(base + hash)
  await page.reload()
  await page.waitForSelector(ready)
  if (prepare) await prepare()
  await page.waitForTimeout(500) // covers
  await page.screenshot({ path: `${out}/${name}.png` })
  console.log('wrote', `${out}/${name}.png`)
}
await shot('#/library', 'web-library', 'main h1', async () => {
  await page.getByRole('button', { name: 'Covers', exact: true }).click()
  await page.waitForTimeout(800)
})
await shot('#/library', 'web-library-table', 'main h1', async () => {
  await page.getByRole('button', { name: 'Table', exact: true }).click()
  await page.waitForSelector('table.list')
})
await shot('#/library', 'web-search', 'table.list', async () => {
  await page.getByRole('searchbox').fill('glas rod')
  await page.keyboard.press('Enter')
  await page.waitForTimeout(600)
})
const atlas = await page.evaluate(async () => (await (await fetch('api/v1/items?q=lighthouse')).json()).items[0].id)
await shot('#/item/' + atlas, 'web-item', 'article.item')
await shot('#/series', 'web-series', 'main h1')
await shot('#/loans', 'web-loans', 'main h1')
await shot('#/reports/genre', 'web-reports', 'main h1')
// a paired phone for the Android screenshot test (ScreenshotsTest)
if (process.env.TOKEN_FILE) {
  const code = await page.evaluate(async () => {
    const me = await (await fetch('api/v1/auth/me')).json()
    const r = await fetch(`api/v1/users/${me.user_id}/pairing-codes`, { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': me.csrf_token }, body: '{}' })
    return (await r.json()).payload?.code
  })
  const paired = await (await fetch(process.env.APP_BASE + 'api/v1/auth/pair', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ code, device_name: 'Demo phone' }) })).json()
  const { writeFileSync } = await import('node:fs')
  writeFileSync(process.env.TOKEN_FILE, paired.token || '')
  if (!paired.token) console.log('pairing failed:', JSON.stringify(paired))
}
await browser.close()
