<script>
  // Reports (SRCH-060..100: basic reports only): loans,
  // the library by genre, year, language and media type, missing data and a
  // few extras. Every number opens the matching Library list; every report
  // downloads as CSV or XLSX and prints without the menus.
  /** @import { Json } from '../lib/types.js' */
  import { get, qs } from '../lib/api.js'
  import { t } from '../lib/i18n.js'
  import { go, route } from '../lib/router.svelte.js'
  import { media as mediaList, typesOf } from '../lib/media.svelte.js'
  import { money } from '../lib/places.svelte.js'

  /** @type {[string, string[]][]} */
  const GROUPS = [
    ['rp_g_loans', ['lent_out', 'borrowed', 'friends']],
    ['rp_g_library', ['genre', 'year', 'language', 'media']],
    ['rp_g_more', ['missing', 'added', 'location', 'people', 'value']],
  ]
  const LOANS = ['lent_out', 'borrowed', 'friends']
  const MISSING = ['cover', 'code', 'year', 'genre']

  const name = $derived(route.parts[1] || sessionStorage.getItem('rp.name') || 'lent_out')
  let media = $state(sessionStorage.getItem('rp.media') || '')
  let status = $state(sessionStorage.getItem('rp.status') || 'current')
  let rep = $state(/** @type {Json | null} */ (null))
  let busy = $state(false)
  let error = $state('')
  let open = $state(new Set())

  const params = $derived(LOANS.includes(name) ? { media } : { media, status })

  async function load() {
    busy = true
    error = ''
    try {
      rep = await get('reports/' + name + qs(params))
      open = new Set()
    } catch (e) {
      error = e.message
      rep = null
    } finally {
      busy = false
    }
  }
  $effect(() => {
    sessionStorage.setItem('rp.name', name)
    sessionStorage.setItem('rp.media', media)
    sessionStorage.setItem('rp.status', status)
    load()
  })

  /** @param {string} n */
  function pick(n) {
    go('/reports/' + n)
  }

  /** where a row's click goes: the Library with the same filters, an item or a friend
   * @param {Json} row */
  function href(row) {
    if (row.item) return '#/item/' + row.item
    if (row.filter) return '#/library' + qs({ media, status, ...row.filter })
    if (row.friend) return '#/friend/' + row.friend
    return ''
  }

  /** @param {Json} col @param {any} v */
  function show(col, v) {
    if (v === null || v === undefined || v === '') return ''
    if (col.kind === 'money') return money(v, rep?.currency)
    if (col.kind === 'date') return new Date(v + 'T00:00').toLocaleDateString('en-GB', { dateStyle: 'medium' })
    return v
  }

  /** @param {number} i */
  function toggle(i) {
    const n = new Set(open)
    n.has(i) ? n.delete(i) : n.add(i)
    open = n
  }

  const missingCounts = $derived.by(() => {
    /** @type {Record<string, number>} */
    const c = {}
    for (const r of rep?.rows || []) for (const k of r.missing || []) c[k] = (c[k] || 0) + 1
    return c
  })

  /** @param {string} f */
  const file = (f) => 'api/v1/reports/' + name + qs({ ...params, format: f })
</script>

<h1 class="h3 mb-3">{t('nav_reports')}</h1>
<div class="row g-3">
  <nav class="col-12 col-md-3 no-print" aria-label={t('nav_reports')}>
    {#each GROUPS as [g, names]}
      <h2 class="h6 text-body-secondary mt-2 mb-1">{t(g)}</h2>
      <div class="list-group mb-2">
        {#each names as n}
          <button type="button" class={['list-group-item list-group-item-action', { active: n === name }]} aria-current={n === name ? 'page' : undefined} onclick={() => pick(n)}>{t('rp_' + n)}</button>
        {/each}
      </div>
    {/each}
  </nav>

  <section class="col-12 col-md-9" aria-live="polite">
    <div class="row g-2 align-items-end mb-3 no-print">
      <div class="col-6 col-lg-auto">
        <label class="form-label small mb-1" for="rp_media">{t('media')}</label>
        <select id="rp_media" class="form-select" bind:value={media}>
          <option value="">{t('all')}</option>
          {#each mediaList.families as f}
            <optgroup label={f.label}>
              <option value={'family:' + f.name}>{t('all_of')} — {f.label}</option>
              {#each typesOf(f.name) as m}<option value={m.name}>{m.label}</option>{/each}
            </optgroup>
          {/each}
        </select>
      </div>
      {#if !LOANS.includes(name)}
        <div class="col-6 col-lg-auto">
          <label class="form-label small mb-1" for="rp_status">{t('status')}</label>
          <select id="rp_status" class="form-select" bind:value={status}>
            <option value="current">{t('st_all')}</option>
            <option value="owned">{t('rp_owned')}</option>
            <option value="in_library">{t('st_in_library')}</option>
            <option value="lent_out">{t('st_lent_out')}</option>
            <option value="borrowed">{t('st_borrowed')}</option>
            <option value="former">{t('st_former')}</option>
          </select>
        </div>
      {/if}
      <div class="col-12 col-lg-auto ms-lg-auto d-flex gap-2">
        <a class="btn btn-outline-secondary" href={file('csv')} download>{t('rp_csv')}</a>
        <a class="btn btn-outline-secondary" href={file('xlsx')} download>{t('rp_xlsx')}</a>
        <button type="button" class="btn btn-outline-secondary" onclick={() => window.print()}>{t('rp_print')}</button>
      </div>
    </div>

    {#if error}<div class="alert alert-danger" role="alert">{error}</div>{/if}
    {#if busy && !rep}
      <p role="status"><span class="spinner-border spinner-border-sm" aria-hidden="true"></span> {t('loading')}</p>
    {:else if rep}
      <h2 class="h4">{rep.title}</h2>
      <p class="small text-body-secondary mb-2">
        {#if !LOANS.includes(name)}{t('rp_covers')} {rep.total} {t('rp_items')}.{/if}
        {#if rep.note && name !== 'missing'} {rep.note}{/if}
      </p>
      {#if name === 'missing' && rep.rows.length}
        <p class="d-flex flex-wrap gap-2">
          {#each MISSING as k}
            {#if missingCounts[k]}<a class="btn btn-sm btn-outline-primary" href={'#/library' + qs({ media, status, missing: k })}>{t('rp_no_' + k)}: {missingCounts[k]}</a>{/if}
          {/each}
        </p>
      {/if}
      {#if !rep.rows.length}
        <p>{t(LOANS.includes(name) ? 'rp_none_loans' : 'rp_none')}</p>
      {:else}
        <div class="table-responsive">
          <table class="table table-sm table-hover align-middle">
            <thead>
              <tr>
                {#each rep.columns as c, ci}
                  {#if !(name === 'year' && ci === 1)}<th scope="col" class={{ 'text-end': c.kind === 'count' || c.kind === 'money' }}>{c.label}</th>{/if}
                {/each}
              </tr>
            </thead>
            <tbody>
              {#each rep.rows as row, i}
                {@render line(row, i, false)}
                {#if row.children && open.has(i)}
                  {#each row.children as ch}{@render line(ch, i, true)}{/each}
                {/if}
              {/each}
            </tbody>
          </table>
        </div>
      {/if}
    {/if}
  </section>
</div>

{#snippet line(/** @type {Json} */ row, /** @type {number} */ i, /** @type {boolean} */ child)}
  <tr class={{ 'table-light': child, 'fw-semibold': !href(row) }}>
    {#each rep?.columns || [] as c, ci}
      {#if name === 'year' && ci === 1}
        <!-- the year sits in the first column of its decade's line -->
      {:else if ci === 0}
        <td class="text-nowrap">
          {#if row.children}
            <button type="button" class="btn btn-sm btn-link p-0 me-1 no-print" aria-expanded={open.has(i)} aria-label={(open.has(i) ? t('rp_hide_years') : t('rp_show_years')) + ' ' + row.cells[0]} onclick={() => toggle(i)}>{open.has(i) ? '▾' : '▸'}</button>
          {/if}
          {#if href(row)}<a class={{ 'ps-4': child }} href={href(row)}>{child ? row.cells[1] : show(c, row.cells[0])}</a>{:else}{show(c, row.cells[0])}{/if}
        </td>
      {:else if c.key === 'friend' && row.friend}
        <td class="text-nowrap"><a href={'#/friend/' + row.friend}>{row.cells[ci]}</a></td>
      {:else}
        <td class={{ 'text-end': c.kind === 'count' || c.kind === 'money', 'text-nowrap': c.kind === 'date' || c.kind === 'money', 'text-danger': c.key === 'overdue' && row.cells[ci] }}>{show(c, row.cells[ci])}</td>
      {/if}
    {/each}
  </tr>
{/snippet}
