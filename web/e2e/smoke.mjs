// Browser smoke and accessibility check of the owner UI (WEB-080).
// Needs a running server with owner Ada / "correct horse" (see CI) and Chrome.
// Usage: BASE=http://127.0.0.1:18789/synlibris/ node e2e/smoke.mjs [browser locale, default pl-PL: the UI must stay English]
import { chromium } from 'playwright-core'
import { readFileSync, mkdirSync } from 'node:fs'
const axeSrc = readFileSync(new URL('../node_modules/axe-core/axe.min.js', import.meta.url), 'utf8')
const OUT = process.env.OUT || 'e2e/out'
mkdirSync(OUT, { recursive: true })
const base = process.env.BASE || 'http://127.0.0.1:18789/synlibris/'
const browser = await chromium.launch({ executablePath: process.env.CHROME || '/usr/bin/google-chrome', args: ['--no-sandbox'] })
const page = await browser.newPage({ bypassCSP: true, viewport: { width: 1280, height: 860 }, locale: process.argv[2] || 'pl-PL', colorScheme: process.env.COLOR || 'light' })
const errors = []
let violations = 0
page.on('console', (m) => m.type() === 'error' && errors.push(m.text()))
page.on('pageerror', (e) => errors.push(String(e)))
await page.goto(base)
await page.getByLabel(/Name/).fill('Ada')
await page.getByLabel(/Password/).fill('correct horse')
await page.getByRole('button', { name: /Sign in/ }).click()
await page.waitForSelector('header.top')
// seed through the API (offline mode first: no catalogue calls)
await page.evaluate(async () => {
  const me = await (await fetch('api/v1/auth/me')).json()
  const h = { 'Content-Type': 'application/json', 'X-CSRF-Token': me.csrf_token }
  await fetch('api/v1/settings/offline', { method: 'PUT', headers: h, body: '{"enabled":true}' })
  await fetch('api/v1/settings/connection', { method: 'PUT', headers: h, body: JSON.stringify({ local_address: '192.168.1.10', local_port: 9443, remote_address: 'library.example.com', remote_port: 9443, share_port: 8443, shares_enabled: false, cert_fingerprint: Array(32).fill('AB').join(':') }) })
  for (const [title, a, y] of [['Lalka', 'Bolesław Prus', 1890], ['Potop', 'Henryk Sienkiewicz', 1886], ['Pan Tadeusz', 'Adam Mickiewicz', 1834]])
    await fetch('api/v1/items', { method: 'POST', headers: h, body: JSON.stringify({ media_type: 'book', title, published_year: y, contributors: [{ name: a, role: 'author' }], identifiers: [] }) })
  await fetch('api/v1/users', { method: 'POST', headers: h, body: JSON.stringify({ role: 'member', name: 'Ola' }) })
})
async function axe(name) {
  await page.addScriptTag({ content: axeSrc })
  const r = await page.evaluate(async () => (await window.axe.run(document, { runOnly: ['wcag2a', 'wcag2aa', 'wcag21aa'] })).violations.map((v) => `${v.id} (${v.nodes.length}): ${v.nodes[0]?.target}`))
  console.log(name, r.length ? r : 'axe: no violations')
  violations += r.length
}
await page.goto(base + '#/library'); await page.reload(); await page.waitForSelector('table.list'); await page.screenshot({ path: OUT + '/library.png' }); await axe('library')
await page.getByRole('searchbox').fill('sienkewicz'); await page.keyboard.press('Enter'); await page.waitForSelector('.note')
console.log('search:', await page.locator('table.list tbody tr').count(), 'rows;', await page.locator('.note').textContent().catch(() => ''))
await page.locator('table.list a').first().click(); await page.waitForSelector('article.item'); await page.screenshot({ path: OUT + '/item.png' }); await axe('item')
await page.getByRole('button', { name: /^Edit$/ }).click(); await page.getByLabel(/^Notes/).fill('Na półce w salonie'); await page.getByRole('button', { name: /^Save$/ }).click(); await page.waitForTimeout(400)
console.log('saved notes:', await page.locator('.notes').textContent())
await page.goto(base + '#/add'); await page.getByLabel(/ISBN/).fill('9788381962469'); await page.getByRole('button', { name: /Look up/ }).click(); await page.waitForTimeout(800); await page.screenshot({ path: OUT + '/add.png' }); await axe('add')
await page.goto(base + '#/settings'); await page.waitForSelector('table.list'); await page.screenshot({ path: OUT + '/settings.png' }); await axe('settings')
await page.getByRole('tab', { name: 'Connection' }).click(); await page.waitForSelector('#c_laddr'); await page.screenshot({ path: OUT + '/connection.png' }); await axe('connection')
console.log('local address:', await page.locator('#c_laddr').inputValue())
await page.getByRole('tab', { name: 'Region' }).click(); await page.waitForSelector('#r_home'); await axe('region')
console.log('home country choices:', await page.locator('#r_home option').allTextContents())
// export and data (EXP-010, EXP-130): the download works, the clear button waits for DELETE
await page.getByRole('tab', { name: 'Export and data' }).click(); await page.waitForSelector('#ex_json'); await axe('export and data')
const dl = page.waitForEvent('download'); await page.getByRole('button', { name: 'Download' }).click()
console.log('export download:', (await dl).suggestedFilename())
await page.locator('#ex_keys').check(); console.log('download disabled until the keys warning is ticked:', await page.getByRole('button', { name: 'Download' }).isDisabled()); await page.locator('#ex_keys').uncheck()
console.log('clear disabled before DELETE:', await page.getByRole('button', { name: 'Clear all data' }).isDisabled())
await page.locator('#cl_word').fill('DELETE'); console.log('clear enabled after DELETE:', await page.getByRole('button', { name: 'Clear all data' }).isEnabled()); await page.locator('#cl_word').fill('')
await page.screenshot({ path: OUT + '/export.png', fullPage: true })
// English only (WEB-080): no Polish UI text whatever the browser language
const polish = await page.evaluate(() => /Biblioteka|Ustawienia|Zapisz|Połączenie/.test(document.body.innerText))
if (polish) { console.log('Polish UI text found'); violations++ }
await page.goto(base + '#/import'); await page.setInputFiles('#imp-file', new URL('../../backend/internal/importer/testdata/mylibrary_synthetic.csv', import.meta.url).pathname)
await page.waitForSelector('#imp-dry-h'); await page.screenshot({ path: OUT + '/import-dryrun.png', fullPage: true }); await axe('import dry run')
await page.getByRole('button', { name: /^Import \(/ }).click(); await page.waitForSelector('.progress'); await page.waitForTimeout(1500); await page.reload(); await page.waitForSelector('.progress')
await page.screenshot({ path: OUT + '/import-batch.png', fullPage: true }); await axe('import batch')
await page.goto(base + '#/covers'); await page.waitForSelector('#cov-start-h'); await axe('covers')
await page.selectOption('#cov-pace', '10'); await page.getByRole('button', { name: 'Start' }).click(); await page.waitForSelector('#cov-run-h')
await page.screenshot({ path: OUT + '/covers-run.png', fullPage: true }); await axe('covers run')
page.once('dialog', (d) => d.accept()); await page.getByRole('button', { name: 'Cancel' }).click(); await page.waitForSelector('#cov-start-h')
// re-check (LKP-180): select one item in the library, start, cancel
await page.goto(base + '#/library'); await page.waitForSelector('table.list'); await page.locator('table.list tbody input[type=checkbox]').first().check()
await page.getByRole('button', { name: 'Re-check selected' }).click(); await page.waitForSelector('#rc-start-h'); await page.screenshot({ path: OUT + '/recheck.png', fullPage: true }); await axe('recheck')
await page.selectOption('#rc-pace', '10'); await page.getByRole('button', { name: 'Start' }).click(); await page.waitForSelector('#rc-run-h')
await page.screenshot({ path: OUT + '/recheck-run.png', fullPage: true }); await axe('recheck run')
page.once('dialog', (d) => d.accept()); await page.getByRole('button', { name: 'Cancel' }).click(); await page.waitForSelector('#rc-start-h')
// places, copy values, series (CAT-080..120)
await page.goto(base + '#/settings'); await page.waitForSelector('table.list'); await page.getByRole('tab', { name: 'Locations' }).click(); await page.waitForSelector('#loc_new')
await page.locator('#loc_new').fill('B3'); await page.getByRole('button', { name: 'Add place' }).click(); await page.waitForSelector('.list-group-item'); await axe('locations')
await page.getByRole('tab', { name: 'Region' }).click(); await page.waitForSelector('#r_cur'); console.log('currency:', await page.locator('#r_cur').inputValue())
await page.goto(base + '#/library'); await page.reload(); await page.waitForSelector('#lib_loc'); await page.locator('table.list a').first().click(); await page.waitForSelector('article.item')
await page.getByRole('button', { name: 'Edit copy' }).first().click(); await page.waitForSelector('form.copyedit')
await page.locator('form.copyedit input[list]').fill('B3'); await page.getByLabel(/^Value/).fill('25'); await page.getByLabel('Condition').selectOption('good'); await axe('copy editor')
await page.locator('form.copyedit').getByRole('button', { name: 'Save' }).click(); await page.waitForTimeout(400)
console.log('copy:', (await page.locator('.list-group-item').first().textContent())?.replace(/\s+/g, ' ').trim())
const placeSel = page.getByRole('combobox', { name: 'Location' }).first(); await placeSel.selectOption(''); await page.waitForTimeout(400); console.log('place after "No place":', await placeSel.inputValue() || '(none)')
await placeSel.selectOption('B3'); await page.waitForTimeout(400); console.log('place from dropdown:', await placeSel.inputValue()); await axe('place dropdown')
await page.getByRole('button', { name: /^Edit$/ }).click(); await page.locator('#f_series_name').fill('Trylogia'); await page.locator('#f_series_number').fill('2'); await page.getByRole('button', { name: /^Save$/ }).first().click(); await page.waitForTimeout(400)
await page.screenshot({ path: OUT + '/item-comfort.png', fullPage: true })
// ADD-125: a cover photo gets a straightened version to choose (COVER_PHOTO: a photo of a cover on a table)
if (process.env.COVER_PHOTO) {
  await page.locator('input[type=file][accept^="image/"]').setInputFiles(process.env.COVER_PHOTO)
  await page.waitForSelector('fieldset.coverchoice', { timeout: 20000 }); await page.screenshot({ path: OUT + '/cover-choice.png', fullPage: true }); await axe('cover choice')
  await page.locator('fieldset.coverchoice').getByRole('button', { name: 'Save' }).click(); await page.waitForSelector('fieldset.coverchoice', { state: 'detached' })
  console.log('cover saved:', await page.locator('img[alt^="Cover"]').count())
}
await page.goto(base + '#/series'); await page.waitForSelector('table.list'); await page.screenshot({ path: OUT + '/series.png', fullPage: true }); await axe('series')
console.log('series row:', (await page.locator('table.list tbody tr').first().textContent())?.replace(/\s+/g, ' ').trim())
await page.goto(base + '#/library'); await page.reload(); await page.waitForSelector('table.list'); console.log('value line:', await page.locator('p.small.text-body-secondary').first().textContent().catch(() => '')); await axe('library with places')
await page.goto(base + '#/users'); await page.waitForSelector('table.list'); await page.getByRole('button', { name: /Pair/ }).nth(1).click(); await page.waitForSelector('.pairing img'); await page.screenshot({ path: OUT + '/users.png', fullPage: true }); await axe('users')
await page.setViewportSize({ width: 375, height: 800 }); await page.goto(base + '#/library'); await page.waitForSelector('table.list')
const wide = await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 1)
console.log('375 px horizontal scroll:', wide)
// the 401 of the first "who am I" before sign-in is expected
const real = errors.filter((e) => !e.includes('401'))
console.log('errors:', real)
await browser.close()
if (violations || real.length) process.exit(1)
