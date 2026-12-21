<script>
  /** @import { Json, Timer } from '../lib/types.js' */
  import { familyInfo } from '../lib/media.svelte.js'
  import { get, post, put, del, api } from '../lib/api.js'
  import { t, fmtDate } from '../lib/i18n.js'
  import DataTab from '../lib/DataTab.svelte'
  import LocationsTab from '../lib/LocationsTab.svelte'
  import { CURRENCIES, loadPlaces } from '../lib/places.svelte.js'

  let tab = $state('sources')
  let conn = $state(/** @type {Json | null} */ (null))
  let region = $state(/** @type {Json | null} */ (null))
  let offline = $state(/** @type {Json | null} */ (null))
  let debug = $state(/** @type {Json | null} */ (null))
  let lendingSet = $state(/** @type {Json | null} */ (null))
  let wishSet = $state(/** @type {Json | null} */ (null))
  let debugPhotos = $state(/** @type {Json[]} */ ([]))
  let sources = $state(/** @type {Json[]} */ ([]))
  let keys = $state(/** @type {Json} */ ({}))
  let tests = $state(/** @type {Json} */ ({}))
  let msg = $state('')
  let error = $state('')
  let busy = $state('')
  let countries = $state(/** @type {Json[]} */ ([]))
  let shares = $state(/** @type {Json[]} */ ([]))

  async function loadShares() {
    try {
      shares = (await get('shares')).shares
    } catch (e) {
      error = e.message
    }
  }

  /** @param {Json} sh */
  async function stopShare(sh) {
    error = ''
    try {
      await del('shares/' + sh.id)
      await loadShares()
    } catch (e) {
      error = e.message
    }
  }

  async function load() {
    try {
      ;[conn, region, offline, lendingSet, wishSet] = await Promise.all([get('settings/connection'), get('settings/region'), get('settings/offline'), get('settings/lending'), get('settings/wishlist')])
      // NFR-200: only test builds of the server have a debug section
      debug = (await get('version')).test_build ? await get('settings/debug').catch(() => null) : null
      ;({ sources, custom_order: customOrder } = await get('sources'))
      countries = (await get('lookup/countries')).countries
      await loadShares()
    } catch (e) {
      error = e.message
    }
  }
  load()

  /** @param {string} name @param {Json | null} value */
  async function saveSection(name, value) {
    msg = ''
    error = ''
    busy = name
    try {
      await put('settings/' + name, value)
      if (name === 'region') loadPlaces()
      msg = t('saved')
    } catch (e) {
      error = e.message
    } finally {
      busy = ''
    }
  }

  let remoteCheck = $state('')

  async function detect() {
    busy = 'detect'
    error = ''
    remoteCheck = ''
    try {
      conn = await put('settings/connection', conn)
      const r = await post('settings/connection/detect-fingerprint')
      conn.cert_fingerprint = r.cert_fingerprint
      remoteCheck = r.remote_check || ''
    } catch (e) {
      error = e.message
    } finally {
      busy = ''
    }
  }

  /** @param {Json} s @param {Json} body */
  async function patchSource(s, body) {
    error = ''
    try {
      sources = (await api('PATCH', 'sources/' + s.name, body)).data.sources
    } catch (e) {
      error = e.message
    }
  }

  /** @param {Json} s */
  async function saveKey(s) {
    error = ''
    try {
      sources = (await put('sources/' + s.name + '/credential', { secret: keys[s.name] || '' })).sources
      keys[s.name] = ''
    } catch (e) {
      error = e.message
    }
  }

  // the owner's order of sources (up/down arrows)
  let customOrder = $state(false)
  /** @param {string[]} order */
  async function saveOrder(order) {
    busy = 'order'
    error = ''
    try {
      ;({ sources, custom_order: customOrder } = await put('sources/order', { order }))
    } catch (e) {
      error = e.message
    } finally {
      busy = ''
    }
  }
  /** @param {number} i @param {number} d */
  function move(i, d) {
    const names = sources.map((x) => x.name)
    const j = i + d
    if (j < 0 || j >= names.length) return
    ;[names[i], names[j]] = [names[j], names[i]]
    saveOrder(names)
    msg = sources[i].label + ' ' + t('src_moved') + ' ' + (j + 1)
  }

  /** @param {Json} s */
  async function test(s) {
    busy = 'test-' + s.name
    try {
      tests[s.name] = (await post('sources/' + s.name + '/test')).result
      sources = (await get('sources')).sources
    } catch (e) {
      tests[s.name] = e.message
    } finally {
      busy = ''
    }
  }

  // NFR-200 debug mode: test builds of the server only
  async function loadDebugPhotos() {
    try {
      debugPhotos = (await get('debug/photos')).records
    } catch (e) {
      error = e.message
    }
  }
  async function clearDebugPhotos() {
    try {
      await del('debug/photos')
      debugPhotos = []
      msg = t('debug_cleared')
    } catch (e) {
      error = e.message
    }
  }
  const stepText = (/** @type {Json[] | undefined} */ st) => (st || []).map((/** @type {Json} */ x) => `${x.name} ${x.ms} ms${x.note ? ' (' + x.note + ')' : ''}`).join(' · ')

  // backups (EXP-070): checked snapshots in the shared folder's backups/
  let backups = $state(/** @type {Json | null} */ (null))
  let backupSet = $state(/** @type {Json | null} */ (null))
  async function loadBackups() {
    try {
      backupSet = await get('settings/backup')
      backups = await get('backups')
    } catch (e) {
      error = e.message
    }
  }
  async function backupNow() {
    busy = 'backup'
    error = ''
    msg = ''
    try {
      await post('backups')
      await loadBackups()
      msg = t('bk_made')
    } catch (e) {
      error = e.message
    } finally {
      busy = ''
    }
  }
  /** @param {string} r */
  const reasonText = (r) => t('bk_reason_' + r) !== 'bk_reason_' + r ? t('bk_reason_' + r) : r

  const tabs = $derived(['sources', 'connection', 'region', 'locations', 'lending', 'wishlist', 'offline', 'backups', 'data', ...(debug ? ['debug'] : [])])
</script>

<h1 class="h3 mb-3">{t('nav_settings')}</h1>
<ul class="nav nav-tabs mb-3" role="tablist">
  {#each tabs as k}
    <li class="nav-item" role="presentation">
      <button class="nav-link" class:active={tab === k} role="tab" aria-selected={tab === k} onclick={() => { tab = k; msg = ''; if (k === 'debug') loadDebugPhotos(); if (k === 'backups') loadBackups() }}>{t('set_' + k)}</button>
    </li>
  {/each}
</ul>
<div aria-live="polite">
  {#if msg}<div class="note alert alert-success py-2" role="status">{msg}</div>{/if}
  {#if error}<div class="alert alert-danger py-2" role="alert">{error}</div>{/if}
</div>

{#if tab === 'sources'}
  <div class="d-flex flex-wrap align-items-center gap-2 mb-2">
    <p class="text-body-secondary small mb-0 flex-grow-1">{customOrder ? t('src_order_custom') : t('src_order_auto')}</p>
    {#if customOrder}<button class="btn btn-outline-secondary btn-sm" disabled={busy === 'order'} onclick={() => saveOrder([])}>{t('src_order_reset')}</button>{/if}
  </div>
  <div class="table-responsive">
    <table class="list table align-middle">
      <thead><tr><th scope="col"><span class="visually-hidden">{t('src_order')}</span></th><th scope="col">{t('set_sources')}</th><th scope="col">{t('src_enabled')}</th><th scope="col">{t('src_used')} / {t('src_budget')}</th><th scope="col">{t('src_key')}</th><th scope="col"></th></tr></thead>
      <tbody>
        {#each sources as s, i (s.name)}
          <tr>
            <td class="text-nowrap">
              <button class="btn btn-outline-secondary btn-sm px-2" aria-label={t('src_up') + ': ' + s.label} title={t('src_up')} disabled={i === 0 || busy === 'order'} onclick={() => move(i, -1)}>↑</button>
              <button class="btn btn-outline-secondary btn-sm px-2" aria-label={t('src_down') + ': ' + s.label} title={t('src_down')} disabled={i === sources.length - 1 || busy === 'order'} onclick={() => move(i, 1)}>↓</button>
            </td>
            <th scope="row">{s.label}
              <div class="small fw-normal text-body-secondary">{(s.media || ['book']).map((/** @type {string} */ m) => familyInfo(m).label).join(', ')}</div>
              {#if s.paused_until}<small class="text-danger">⏸ {fmtDate(s.paused_until)}</small>{/if}</th>
            <td><div class="form-check form-switch"><input class="form-check-input" type="checkbox" role="switch" aria-label={t('src_enabled') + ': ' + s.label} checked={s.enabled} onchange={(e) => patchSource(s, { enabled: e.currentTarget.checked })} /></div></td>
            <td>
              <div class="d-flex align-items-center gap-2 flex-wrap">
                <span>{s.used_today}</span>
                {#if s.free_limit}
                  <span>/</span>
                  <input class="form-control form-control-sm num" type="number" min="0" max={s.free_limit} value={s.budget || s.free_limit} aria-label={t('src_budget') + ': ' + s.label}
                    onchange={(e) => patchSource(s, { budget: Number(e.currentTarget.value) })} />
                  <small class="text-body-secondary">({t('src_free_limit')} {s.free_limit})</small>
                {/if}
              </div>
            </td>
            <td>
              {#if s.needs_key}
                {#if s.key_unreadable}<div class="small mb-1 text-danger" role="alert">{t('src_key_unreadable')}</div>{:else if s.key_set}<div class="small mb-1">✓ {t('src_key_set')} {s.key_hint}</div>{/if}
                <form class="input-group input-group-sm" onsubmit={(e) => { e.preventDefault(); saveKey(s) }}>
                  <input class="form-control" type="password" autocomplete="off" aria-label={t('src_key') + ': ' + s.label} bind:value={keys[s.name]} />
                  <button class="btn btn-primary" type="submit">{t('src_save_key')}</button>
                </form>
                {#if t('key_how_' + s.name) !== 'key_how_' + s.name}<details class="small mt-1"><summary>{t('key_how')}</summary>{t('key_how_' + s.name)}</details>{/if}
                {#if s.attribution}<div class="small text-body-secondary mt-1">{s.attribution}</div>{/if}
              {:else}—{/if}
            </td>
            <td>
              <button class="btn btn-outline-primary btn-sm" onclick={() => test(s)} disabled={busy === 'test-' + s.name}>{#if busy === 'test-' + s.name}<span class="spinner-border spinner-border-sm me-1" aria-hidden="true"></span>{/if}{t('src_test')}</button>
              {#if tests[s.name] || s.last_test_result}<div class="small text-body-secondary mt-1">{tests[s.name] || s.last_test_result}</div>{/if}
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
{:else if tab === 'connection' && conn}
  <form onsubmit={(e) => { e.preventDefault(); saveSection('connection', conn) }}>
    <p class="text-body-secondary">{t('connection_help')}</p>
    <div class="row g-3">
      <div class="col-12 col-lg-6">
        <fieldset class="card card-body h-100">
          <legend class="h6">{t('local_title')}</legend>
          <div class="row g-2">
            <div class="col-8"><label class="form-label" for="c_laddr">{t('address')}</label><input id="c_laddr" class="form-control" bind:value={conn.local_address} placeholder="192.168.1.10" required /></div>
            <div class="col-4"><label class="form-label" for="c_lport">{t('port')}</label><input id="c_lport" class="form-control" type="number" min="1" max="65535" bind:value={conn.local_port} /></div>
          </div>
          <div class="form-text">{t('local_help')}</div>
        </fieldset>
      </div>
      <div class="col-12 col-lg-6">
        <fieldset class="card card-body h-100">
          <legend class="h6">{t('remote_title')}</legend>
          <div class="row g-2">
            <div class="col-8"><label class="form-label" for="c_raddr">{t('address')}</label><input id="c_raddr" class="form-control" bind:value={conn.remote_address} placeholder="library.example.com" /></div>
            <div class="col-4"><label class="form-label" for="c_rport">{t('port')}</label><input id="c_rport" class="form-control" type="number" min="1" max="65535" bind:value={conn.remote_port} /></div>
          </div>
          <div class="form-text">{t('remote_help')}</div>
        </fieldset>
      </div>
      <div class="col-12">
        <label class="form-label" for="c_fp">{t('fingerprint')}</label>
        <div class="input-group">
          <input id="c_fp" class="form-control mono" bind:value={conn.cert_fingerprint} />
          <button type="button" class="btn btn-outline-primary" onclick={detect} disabled={busy === 'detect'}>{#if busy === 'detect'}<span class="spinner-border spinner-border-sm me-1" aria-hidden="true"></span>{/if}{t('detect')}</button>
        </div>
        {#if remoteCheck}
          <div class="alert mt-2 py-2" class:alert-success={remoteCheck === 'same'} class:alert-danger={remoteCheck === 'different'} class:alert-warning={remoteCheck === 'unreachable'} role="status">{t('remote_' + remoteCheck)}</div>
        {/if}
      </div>
      <div class="col-12">
        <fieldset class="card card-body">
          <legend class="h6">{t('shares_title')}</legend>
          <div class="row g-2 align-items-end">
            <div class="col-6 col-md-3"><label class="form-label" for="c_share">{t('share_port')}</label><input id="c_share" class="form-control" type="number" min="1" max="65535" bind:value={conn.share_port} /></div>
            <div class="col-6 col-md-9"><div class="form-check mb-2"><input class="form-check-input" id="c_shon" type="checkbox" bind:checked={conn.shares_enabled} /><label class="form-check-label" for="c_shon">{t('shares_enabled')}</label></div></div>
          </div>
          <p class="form-text mb-2">{t('shares_help')}</p>
          <h3 class="h6 mt-2">{t('shares_active')}</h3>
          {#if shares.length === 0}
            <p class="text-body-secondary mb-0">{t('shares_none')}</p>
          {:else}
            <div class="table-responsive">
              <table class="table table-sm align-middle mb-0">
                <thead><tr><th scope="col">{t('shares_kind')}</th><th scope="col">{t('shares_by')}</th><th scope="col">{t('shares_until')}</th><th scope="col">{t('shares_opened')}</th><th scope="col"><span class="visually-hidden">{t('shares_stop')}</span></th></tr></thead>
                <tbody>
                  {#each shares as sh (sh.id)}
                    <tr>
                      <td>{t('shares_kind_' + sh.kind)}</td>
                      <td>{sh.created_by}</td>
                      <td>{fmtDate(sh.expires_at)}</td>
                      <td>{sh.open_count}{#if sh.last_opened_at} · {fmtDate(sh.last_opened_at)}{/if}</td>
                      <td class="text-end"><button type="button" class="btn btn-outline-danger btn-sm" onclick={() => stopShare(sh)}>{t('shares_stop')}</button></td>
                    </tr>
                  {/each}
                </tbody>
              </table>
            </div>
          {/if}
        </fieldset>
      </div>
      <div class="col-12">
        <fieldset class="card card-body">
          <legend class="h6">{t('web_http_title')}</legend>
          <div class="form-check"><input class="form-check-input" id="c_http" type="checkbox" bind:checked={conn.web_plain_http} /><label class="form-check-label" for="c_http">{t('web_http')}</label></div>
          <p class="form-text mb-0">{t('web_http_help')}</p>
        </fieldset>
      </div>
      <div class="col-12"><button class="btn btn-primary" type="submit" disabled={busy === 'connection'}>{t('save')}</button></div>
    </div>
  </form>
{:else if tab === 'region' && region}
  <form class="card card-body" onsubmit={(e) => { e.preventDefault(); saveSection('region', region) }}>
    <div class="row g-3">
      <div class="col-12 col-md-6">
        <label class="form-label" for="r_home">{t('home_country')}</label>
        <select id="r_home" class="form-select" bind:value={region.home_country} aria-describedby="r_home_help">
          <option value="">{t('home_auto')}</option>
          {#each countries as c}<option value={c.code}>{c.name}</option>{/each}
        </select>
        <div id="r_home_help" class="form-text">{t('home_help')}</div>
      </div>
      <div class="col-12 col-md-6">
        <label class="form-label" for="r_cur">{t('currency')}</label>
        <input id="r_cur" class="form-control" list="r_cur_list" bind:value={region.currency} maxlength="3" autocomplete="off" aria-describedby="r_cur_help" style="text-transform: uppercase" />
        <datalist id="r_cur_list">{#each CURRENCIES as c}<option value={c}></option>{/each}</datalist>
        <div id="r_cur_help" class="form-text">{t('currency_help')}</div>
      </div>
      <div class="col-12"><button class="btn btn-primary" type="submit">{t('save')}</button></div>
    </div>
  </form>
{:else if tab === 'locations'}
  <LocationsTab />
{:else if tab === 'lending' && lendingSet}
  <form class="card card-body" onsubmit={(e) => { e.preventDefault(); saveSection('lending', { ...lendingSet, due_soon_days: Number(lendingSet?.due_soon_days) }) }}>
    <p class="text-body-secondary">{t('lend_help')}</p>
    <fieldset class="mb-3">
      <legend class="form-label">{t('lend_period')}</legend>
      <div class="d-flex flex-wrap gap-3">
        {#each ['2w', '1m', '3m'] as p}
          <div class="form-check"><input class="form-check-input" type="radio" name="lend_p" id={'lend_p_' + p} value={p} bind:group={lendingSet.default_period} /><label class="form-check-label" for={'lend_p_' + p}>{t('ln_p_' + p)}</label></div>
        {/each}
      </div>
    </fieldset>
    <div class="mb-3" style="max-width: 30rem">
      <label class="form-label" for="lend_soon">{t('lend_soon')}</label>
      <input id="lend_soon" class="form-control" style="width: 6rem" type="number" min="0" max="30" bind:value={lendingSet.due_soon_days} required />
    </div>
    <div><button class="btn btn-primary" type="submit">{t('save')}</button></div>
  </form>
{:else if tab === 'wishlist' && wishSet}
  <form class="card card-body" onsubmit={(e) => { e.preventDefault(); saveSection('wishlist', wishSet) }}>
    <p class="text-body-secondary">{t('wish_set_help')}</p>
    <fieldset class="mb-3">
      <legend class="form-label">{t('wish_on_add')}</legend>
      {#each ['remove', 'ask', 'keep'] as v}
        <div class="form-check"><input class="form-check-input" type="radio" name="wish_on" id={'wish_on_' + v} value={v} bind:group={wishSet.on_add} /><label class="form-check-label" for={'wish_on_' + v}>{t('wish_on_add_' + v)}</label></div>
      {/each}
    </fieldset>
    <div><button class="btn btn-primary" type="submit">{t('save')}</button></div>
  </form>
{:else if tab === 'offline' && offline}
  <form class="card card-body" onsubmit={(e) => { e.preventDefault(); saveSection('offline', offline) }}>
    <div class="form-check form-switch mb-3"><input class="form-check-input" id="o_on" type="checkbox" role="switch" bind:checked={offline.enabled} /><label class="form-check-label" for="o_on">{t('offline_enabled')}</label></div>
    <div><button class="btn btn-primary" type="submit">{t('save')}</button></div>
  </form>
{:else if tab === 'backups'}
  {#if backups}
    {#if backups.status.warning}<div class="alert alert-warning py-2" role="alert">{backups.status.warning}</div>{/if}
    <div class="card card-body mb-3">
      <p class="mb-1"><strong>{t('bk_last_good')}:</strong> {backups.status.last_good ? fmtDate(backups.status.last_good.created_at) : t('bk_none')}</p>
      <p class="small mb-3">{t('bk_help')}</p>
      <div><button class="btn btn-outline-primary" type="button" onclick={backupNow} disabled={busy === 'backup'}>{#if busy === 'backup'}<span class="spinner-border spinner-border-sm me-1" aria-hidden="true"></span>{/if}{t('bk_now')}</button></div>
    </div>
    {#if backupSet}
      <form class="card card-body mb-3" onsubmit={async (e) => { e.preventDefault(); await saveSection('backup', backupSet); await loadBackups() }}>
        <div class="row g-2 align-items-end">
          <div class="col-sm-4 col-md-3">
            <label class="form-label" for="bk_time">{t('bk_copy_time')}</label>
            <input class="form-control" id="bk_time" type="time" bind:value={backupSet.copy_time} aria-describedby="bk_time_help" required />
          </div>
          <div class="col-auto"><button class="btn btn-primary" type="submit">{t('save')}</button></div>
        </div>
        <div id="bk_time_help" class="form-text">{t('bk_copy_time_help')} {t('bk_next')}: {fmtDate(backups.status.next_copy)}.</div>
      </form>
    {/if}
    <div class="table-responsive">
      <table class="table table-sm align-middle">
        <thead><tr><th scope="col">{t('bk_when')}</th><th scope="col">{t('bk_reason')}</th><th scope="col">{t('bk_items')}</th><th scope="col">{t('bk_size')}</th><th scope="col">{t('bk_check')}</th><th scope="col">{t('bk_file')}</th></tr></thead>
        <tbody>
          {#each backups.backups as b (b.name)}
            <tr>
              <td>{fmtDate(b.created_at)}</td>
              <td>{reasonText(b.reason)}</td>
              <td>{b.integrity === 'ok' ? b.items : ''}</td>
              <td>{Math.max(1, Math.round(b.size / 1024))} KB</td>
              <td>{#if b.integrity === 'ok'}✓ {t('bk_ok')}{:else if b.integrity}<span class="text-danger">{b.integrity}</span>{:else}<span class="text-body-secondary">{t('bk_unchecked')}</span>{/if}</td>
              <td class="small text-break"><code>{b.name}</code></td>
            </tr>
          {:else}
            <tr><td colspan="6">{t('bk_none')}</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
    <details class="card card-body small">
      <summary class="fw-semibold">{t('bk_restore_h')}</summary>
      <ol class="mt-2 mb-0">
        <li>{t('bk_restore_1')}</li>
        <li>{t('bk_restore_2')}</li>
        <li>{t('bk_restore_3')}</li>
        <li>{t('bk_restore_4')}</li>
      </ol>
    </details>
  {:else}
    <p role="status"><span class="spinner-border spinner-border-sm" aria-hidden="true"></span> {t('loading')}</p>
  {/if}
{:else if tab === 'data'}
  <DataTab />
{:else if tab === 'debug' && debug}
  <form class="card card-body mb-3" onsubmit={(e) => { e.preventDefault(); saveSection('debug', debug) }}>
    <div class="form-check form-switch mb-2"><input class="form-check-input" id="d_on" type="checkbox" role="switch" bind:checked={debug.enabled} aria-describedby="d_help" /><label class="form-check-label" for="d_on">{t('debug_enabled')}</label></div>
    <div id="d_help" class="form-text mb-3">{t('debug_help')}</div>
    <div><button class="btn btn-primary" type="submit">{t('save')}</button></div>
  </form>
  <div class="d-flex gap-2 align-items-center mb-2">
    <h2 class="h5 mb-0 me-auto">{t('debug_photos')} ({debugPhotos.length})</h2>
    <button class="btn btn-outline-secondary btn-sm" type="button" onclick={loadDebugPhotos}>{t('debug_reload')}</button>
    <button class="btn btn-outline-danger btn-sm" type="button" onclick={clearDebugPhotos} disabled={!debugPhotos.length}>{t('debug_clear')}</button>
  </div>
  {#each debugPhotos as d (d.id)}
    <div class="card card-body mb-2">
      <div class="row g-3">
        <div class="col-md-3"><a href={'api/v1/debug/photos/' + d.id} target="_blank" rel="noopener"><img class="img-fluid" src={'api/v1/debug/photos/' + d.id} alt={t('debug_photo') + ' ' + d.id} loading="lazy" /></a></div>
        <div class="col-md-9 small">
          <div><strong>{fmtDate(d.at)}</strong> · {d.user} · {d.kind}{d.codes ? ' · ' + d.codes.join(', ') : ''} · {d.found ? t('debug_found') : t('debug_not_found')} · {d.total_ms} ms{d.client_gone ? ' · ' + t('debug_client_gone') : ''}</div>
          <div class="text-body-secondary">{d.width}×{d.height} px, {Math.round(d.bytes / 1024)} KB · {d.id}</div>
          <div>{stepText(d.steps)}</div>
          {#if d.error}<div class="text-danger">{d.error}</div>{/if}
          {#if d.lines}<details><summary>{t('debug_lines')} ({d.lines.length})</summary><pre class="mb-0">{d.lines.join('\n')}</pre></details>{/if}
        </div>
      </div>
    </div>
  {/each}
{/if}
