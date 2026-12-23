<script>
  /** @import { Json, Timer } from '../lib/types.js' */
  import { get, qs } from '../lib/api.js'
  import { go, route } from '../lib/router.svelte.js'
  import { places, loadPlaces, money } from '../lib/places.svelte.js'
  import { t } from '../lib/i18n.js'
  import { media as mediaList, typesOf, mediaLabel } from '../lib/media.svelte.js'
  import DueCard from '../lib/DueCard.svelte'

  let q = $state(sessionStorage.getItem('lib.q') || '')
  // a link from a report (SRCH-060..090) brings its filters in the address
  const REPORT_KEYS = ['genre', 'person', 'missing', 'added', 'year', 'year_from', 'year_to', 'language']
  const rq = route.query
  let report = $state(Object.fromEntries(REPORT_KEYS.filter((k) => rq.get(k)).map((k) => [k, rq.get(k) || ''])))
  let media = $state(rq.get('media') || '')
  let status = $state(rq.get('status') || 'current')
  let sort = $state('')
  // place and series filters (CAT-080, CAT-100); the series comes from a link
  let location = $state(rq.get('location') || sessionStorage.getItem('lib.location') || '')
  sessionStorage.removeItem('lib.location')
  let series = $state(route.query.get('series') || '')
  // entered values of the listed copies (CAT-120), shown small
  let value = $state(/** @type {Json | null} */ (null))
  loadPlaces()
  let view = $state(localStorage.getItem('lib.view') || 'table')
  let items = $state(/** @type {Json[]} */ ([]))
  let next = $state('')
  let correction = $state('')
  let busy = $state(false)
  let error = $state('')
  let loaded = $state(false)
  // selection for "Re-check items" (LKP-180)
  let picked = $state(new Set())

  async function load(more = false) {
    busy = true
    error = ''
    try {
      const r = await get('items' + qs({ q, media, status, sort, location, series, ...report, cursor: more ? next : '', limit: 60 }))
      items = more ? [...items, ...r.items] : r.items
      if (!more) value = r.value || null
      next = r.next_cursor || ''
      correction = r.correction || ''
      loaded = true
    } catch (e) {
      error = e.message
    } finally {
      busy = false
    }
  }
  load()

  /** @param {SubmitEvent} e */
  function submit(e) {
    e.preventDefault()
    sessionStorage.setItem('lib.q', q)
    load()
  }
  /** @param {string} id */
  function toggle(id) {
    const n = new Set(picked)
    n.has(id) ? n.delete(id) : n.add(id)
    picked = n
  }
  function toggleAll() {
    picked = items.every((it) => picked.has(it.id)) ? new Set() : new Set(items.map((it) => it.id))
  }
  /** @param {string} scope */
  function recheck(scope) {
    const handed = scope === 'selected' ? { scope, item_ids: [...picked] } : { scope, filter: { q, media, status, location, series } }
    sessionStorage.setItem('recheck.scope', JSON.stringify(handed))
    go('/recheck?from=' + Date.now())
  }
  // the report filter in words, e.g. "Genre: Fantasy · Year: 1990–1999"
  const reportText = $derived.by(() => {
    const r = report
    /** @type {string[]} */
    const out = []
    if (r.genre) out.push(t('genres') + ': ' + (r.genre === 'none' ? t('rp_none_value') : r.genre))
    if (r.person) out.push(t('rp_person') + ': ' + r.person)
    if (r.missing) out.push(t('rp_no_' + r.missing))
    if (r.added) out.push(t('sort_added') + ': ' + r.added)
    if (r.year === 'none') out.push(t('year') + ': ' + t('rp_none_value'))
    if (r.year_from || r.year_to) out.push(t('year') + ': ' + (r.year_from === r.year_to ? r.year_from : (r.year_from || '…') + '–' + (r.year_to || '…')))
    if (r.language) out.push(t('language') + ': ' + (r.language === 'none' ? t('rp_none_value') : r.language))
    return out.join(' · ')
  })
  function clearReport() {
    report = {}
    go('/library')
  }
  function clearSeries() {
    series = ''
    go('/library')
    load()
  }
  /** @param {string} v */
  function setView(v) {
    view = v
    localStorage.setItem('lib.view', v)
  }
</script>

<h1 class="h3 mb-3">{t('nav_library')}</h1>
<DueCard />
<form class="row g-2 align-items-end mb-3" onsubmit={submit} role="search">
  <div class="col-12 col-lg">
    <label class="visually-hidden" for="lib_q">{t('search')}</label>
    <div class="input-group">
      <input id="lib_q" class="form-control" type="search" bind:value={q} placeholder={t('search_placeholder')} />
      <button class="btn btn-primary" type="submit">{t('search')}</button>
    </div>
  </div>
  <div class="col-6 col-md-3 col-lg-auto">
    <label class="form-label small mb-1" for="lib_media">{t('media')}</label>
    <select id="lib_media" class="form-select" bind:value={media} onchange={() => load()}>
      <option value="">{t('all')}</option>
      {#each mediaList.families as f}
        <optgroup label={f.label}>
          <option value={'family:' + f.name}>{t('all_of')} — {f.label}</option>
          {#each typesOf(f.name) as m}<option value={m.name}>{m.label}</option>{/each}
        </optgroup>
      {/each}
    </select>
  </div>
  <div class="col-6 col-md-3 col-lg-auto">
    <label class="form-label small mb-1" for="lib_status">{t('status')}</label>
    <select id="lib_status" class="form-select" bind:value={status} onchange={() => load()}>
      <option value="current">{t('st_all')}</option>
      <option value="in_library">{t('st_in_library')}</option>
      <option value="lent_out">{t('st_lent_out')}</option>
      <option value="borrowed">{t('st_borrowed')}</option>
      <option value="former">{t('st_former')}</option>
    </select>
  </div>
  {#if places.list.length}
    <div class="col-6 col-md-3 col-lg-auto">
      <label class="form-label small mb-1" for="lib_loc">{t('location')}</label>
      <select id="lib_loc" class="form-select" bind:value={location} onchange={() => load()}>
        <option value="">{t('all')}</option>
        {#each places.list as p}<option value={p.id}>{p.name}</option>{/each}
        <option value="none">{t('loc_none')}</option>
      </select>
    </div>
  {/if}
  <div class="col-6 col-md-3 col-lg-auto">
    <label class="form-label small mb-1" for="lib_sort">{t('sort')}</label>
    <select id="lib_sort" class="form-select" bind:value={sort} onchange={() => load()}>
      <option value="">{t('sort_relevance')}</option>
      <option value="title">{t('sort_title')}</option>
      <option value="author">{t('sort_author')}</option>
      <option value="year">{t('sort_year')}</option>
      <option value="added">{t('sort_added')}</option>
    </select>
  </div>
  <div class="col-6 col-md-3 col-lg-auto">
    <div class="btn-group w-100" role="group" aria-label="View">
      <button type="button" class={['btn', { 'btn-primary': view === 'table', 'btn-outline-primary': view !== 'table' }]} aria-pressed={view === 'table'} onclick={() => setView('table')}>{t('view_table')}</button>
      <button type="button" class={['btn', { 'btn-primary': view === 'grid', 'btn-outline-primary': view !== 'grid' }]} aria-pressed={view === 'grid'} onclick={() => setView('grid')}>{t('view_grid')}</button>
    </div>
  </div>
</form>

{#if reportText}<p class="mb-2"><span class="badge text-bg-secondary fs-6 fw-normal">{t('rp_filter')}: {reportText} <button type="button" class="btn-close btn-close-white ms-1 align-middle" style="font-size:.6rem" aria-label={t('sr_clear_filter')} onclick={clearReport}></button></span> <a class="small ms-2" href="#/reports">{t('nav_reports')}</a></p>{/if}
{#if series}<p class="mb-2"><span class="badge text-bg-secondary fs-6 fw-normal">{t('series')}: {series} <button type="button" class="btn-close btn-close-white ms-1 align-middle" style="font-size:.6rem" aria-label={t('sr_clear_filter')} onclick={clearSeries}></button></span> <a class="small ms-2" href="#/series">{t('nav_series')}</a></p>{/if}
{#if correction}<p class="note text-success">{t('did_you_mean')} <strong>{correction}</strong></p>{/if}
{#if error}<div class="alert alert-danger" role="alert">{error}</div>{/if}
<div aria-live="polite">
  {#if busy && !items.length}
    <p role="status"><span class="spinner-border spinner-border-sm" aria-hidden="true"></span> {t('loading')}</p>
  {:else if loaded && !items.length}
    <p>{q ? t('none_found') : t('empty_library')}</p>
  {/if}
</div>

{#if items.length}
  <div class="d-flex flex-wrap gap-2 align-items-center mb-2">
    {#if picked.size}
      <span>{picked.size} {t('lib_selected')}</span>
      <button class="btn btn-outline-primary btn-sm" onclick={() => recheck('selected')}>{t('lib_recheck_selected')}</button>
      <button class="btn btn-outline-secondary btn-sm" onclick={() => (picked = new Set())}>{t('lib_clear')}</button>
    {/if}
    <button class="btn btn-outline-secondary btn-sm ms-auto" onclick={() => recheck('filter')}>{t('lib_recheck_filter')}</button>
  </div>
  {#if view === 'table'}
    <div class="table-responsive">
      <table class="list table table-hover align-middle">
        <thead><tr><th scope="col"><input class="form-check-input" type="checkbox" aria-label={t('lib_select') + ' ' + t('all')} checked={items.length > 0 && items.every((it) => picked.has(it.id))} onchange={toggleAll} /></th><th scope="col">{t('title')}</th><th scope="col">{t('people')}</th><th scope="col">{t('year')}</th><th scope="col">{t('media')}</th><th scope="col">{t('status')}</th><th scope="col">{t('copies')}</th></tr></thead>
        <tbody>
          {#each items as it (it.id)}
            <tr>
              <td><input class="form-check-input" type="checkbox" aria-label={t('lib_select') + ' ' + it.title} checked={picked.has(it.id)} onchange={() => toggle(it.id)} /></td>
              <td><a href={'#/item/' + it.id}>{it.title}</a>{#if it.subtitle}<span class="text-body-secondary">{' — ' + it.subtitle}</span>{/if}{#if it.series_name}<span class="small text-body-secondary d-block">{it.series_name}{it.series_number ? ' ' + it.series_number : ''}</span>{/if}</td>
              <td>{it.people || ''}</td>
              <td>{it.published_year || ''}</td>
              <td>{mediaLabel(it.media_type)}</td>
              <td>{(it.statuses || []).map((/** @type {string} */ s) => t('st_' + s)).join(', ')}</td>
              <td>{it.copies}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {:else}
    <ul class="grid">
      {#each items as it (it.id)}
        <li>
          <a href={'#/item/' + it.id}>
            {#if it.has_cover}
              <img src={'api/v1/covers/' + it.id + '?size=thumb'} alt="" loading="lazy" />
            {:else}
              <span class="nocover" aria-hidden="true">{mediaLabel(it.media_type)}</span>
            {/if}
            {#if (it.statuses || []).includes('lent_out')}<span class="badge text-bg-warning loanbadge"><span aria-hidden="true">↗</span> {t('st_lent_out')}</span>{/if}
            {#if (it.statuses || []).includes('borrowed')}<span class="badge text-bg-info loanbadge"><span aria-hidden="true">↙</span> {t('st_borrowed')}</span>{/if}
            <span class="fw-semibold">{it.title}</span>
            <span class="text-body-secondary">{it.people || ''}</span>
          </a>
        </li>
      {/each}
    </ul>
  {/if}
  {#if value?.with_value}<p class="small text-body-secondary mb-2">{t('val_sum')}: {money(value.total, value.currency)} ({value.with_value} {t('val_of')} {value.copies} {t('val_copies')})</p>{/if}
  {#if next}<p><button class="btn btn-outline-primary" onclick={() => load(true)} disabled={busy}>{#if busy}<span class="spinner-border spinner-border-sm me-2" aria-hidden="true"></span>{/if}{t('more')}</button></p>{/if}
{/if}
