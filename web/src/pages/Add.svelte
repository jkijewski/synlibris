<script>
  /** @import { Json, Timer } from '../lib/types.js' */
  // Add by code (ADD-010 order on the web: code → catalogue search → manual, the last always visible).
  import { get, newKey, post, qs } from '../lib/api.js'
  import { t } from '../lib/i18n.js'
  import { go } from '../lib/router.svelte.js'
  import ItemForm, { cleanExtra, extraFromRecord } from '../lib/ItemForm.svelte'
  import { afterAdd } from '../lib/wishlist.js'

  let code = $state('')
  let busy = $state(false)
  let error = $state('')
  let result = $state(/** @type {Json | null} */ (null)) // lookup response
  let draft = $state(/** @type {Json | null} */ (null)) // item being added
  let sources = $state(/** @type {Json} */ ({}))
  let searchTitle = $state('')
  let searchAuthor = $state('')
  let searchYear = $state('')
  let searchMedia = $state('book') // which sources: books, music, films (CAT-020)
  let catno = $state('')
  let candidates = $state(/** @type {Json[] | null} */ (null))
  let manual = $state(false)
  let pickedCovers = /** @type {string[] | null} */ (null) // covers of a candidate chosen from a search

  const now = () => new Date().toISOString()

  /** @param {Json} r @param {Json | null} codeObj */
  function fromRecord(r, codeObj) {
    const ids = Object.entries(r.identifiers || {}).map(([kind, value]) => ({ kind, value }))
    if (codeObj) {
      for (const [k, kind] of [['isbn13', 'isbn13'], ['isbn10', 'isbn10'], ['ean13', 'ean'], ['upc12', 'upc'], ['issn', 'issn']]) {
        if (codeObj[k] && !ids.some((i) => i.kind === kind)) ids.push({ kind, value: codeObj[k] })
      }
    }
    return {
      media_type: r.media_type || (codeObj?.class === 'music_or_film' ? (searchMedia === 'film' ? 'dvd' : 'cd') : codeObj?.class === 'periodical' ? 'periodical' : searchMedia === 'music' ? 'cd' : searchMedia === 'film' ? 'dvd' : 'book'),
      title: r.title || '', subtitle: r.subtitle || '', original_title: r.original_title || '', publisher: r.publisher || '',
      published_year: r.year || '', language: r.language || '', edition: r.edition || '', pages: r.pages || '', runtime: r.runtime || '', format_detail: r.format || '',
      description: r.description || '', notes: '', series_name: r.series || '', series_number: r.series_number || '', never_expose: false,
      contributors: (r.people || []).map((/** @type {Json} */ p) => ({ name: p.name, role: p.role || 'author' })),
      identifiers: ids,
      extra: extraFromRecord(r),
    }
  }

  const FS_MAP = /** @type {Record<string, string>} */ ({ year: 'published_year', series: 'series_name', people: 'contributors', format: 'format_detail' })

  /** @param {SubmitEvent} e */
  async function lookup(e) {
    pickedCovers = null
    e.preventDefault()
    busy = true
    error = ''
    result = null
    draft = null
    candidates = null
    manual = false
    try {
      result = await get('lookup' + qs({ code: code.trim() }))
      if (result?.candidate) {
        draft = fromRecord(result.candidate, result.code)
        sources = Object.fromEntries(Object.entries(result.candidate.field_sources || {}).map(([k, v]) => [FS_MAP[k] || k, v]))
      }
    } catch (err) {
      error = err.message
    } finally {
      busy = false
    }
  }

  /** @param {SubmitEvent} e */
  async function searchCatalogues(e) {
    e.preventDefault()
    busy = true
    error = ''
    try {
      candidates = (await get('lookup/search' + qs({ title: searchTitle, author: searchAuthor, year: searchYear, media: searchMedia }))).candidates
    } catch (err) {
      error = err.message
    } finally {
      busy = false
    }
  }

  /** @param {SubmitEvent} e */
  async function lookupCatNo(e) {
    pickedCovers = null
    e.preventDefault()
    busy = true
    error = ''
    draft = null
    candidates = null
    try {
      result = await get('lookup/catno' + qs({ no: catno.trim(), media: searchMedia === 'book' ? '' : searchMedia }))
      if (result?.candidate) {
        draft = fromRecord(result.candidate, null)
        sources = Object.fromEntries(Object.entries(result.candidate.field_sources || {}).map(([k, v]) => [FS_MAP[k] || k, v]))
      }
    } catch (err) {
      error = err.message
    } finally {
      busy = false
    }
  }

  /** @param {Json} r */
  function choose(r) {
    pickedCovers = r.cover_urls || []
    draft = fromRecord(r, result?.valid && result.code?.raw ? result.code : null)
    sources = Object.fromEntries(Object.keys(draft).map((k) => [k, r.source]))
    candidates = null
  }

  function startManual() {
    manual = true
    draft = fromRecord({ title: searchTitle, year: Number(searchYear) || 0, people: searchAuthor ? [{ name: searchAuthor, role: searchMedia === 'music' ? 'artist' : searchMedia === 'film' ? 'director' : 'author' }] : [] }, result?.valid ? result.code : null)
    if (catno.trim()) draft.identifiers.push({ kind: 'catalogue_no', value: catno.trim() })
    sources = {}
  }

  function body() {
    const body = { ...draft }
    for (const k of ['published_year', 'pages', 'runtime']) body[k] = Number(body[k]) || 0
    body.contributors = body.contributors.filter((/** @type {Json} */ c) => c.name.trim())
    body.identifiers = body.identifiers.filter((/** @type {Json} */ c) => c.value.trim())
    body.extra = cleanExtra(body.extra)
    body.entered_by_hand = manual
    if (!manual) {
      body.field_sources = Object.entries(sources).filter(([, v]) => v).map(([field, provider]) => ({ field, provider, fetched_at: now() }))
      body.cover_urls = pickedCovers ?? result?.cover_urls ?? []
    }
    return body
  }

  // WISH-010: a specific item from the catalogues goes on the owner's own wishlist
  async function addWish() {
    if (result?.owned?.state === 'have' && !confirm(t('wish_owned'))) return
    busy = true
    error = ''
    try {
      await post('wishlist', { item: body() })
      go('/wishlist')
    } catch (err) {
      error = err.message
    } finally {
      busy = false
    }
  }

  /** @param {SubmitEvent} e */
  async function save(e) {
    e.preventDefault()
    busy = true
    error = ''
    try {
      const it = await post('items', body(), { 'Idempotency-Key': newKey() })
      await afterAdd(it)
      go('/item/' + it.id)
    } catch (err) {
      error = err.message
    } finally {
      busy = false
    }
  }
</script>

<h1 class="h3 mb-3">{t('add_title')}</h1>
<form class="row g-2 align-items-end mb-3" onsubmit={lookup}>
  <div class="col-12 col-md-6">
    <label class="form-label" for="a_code">{t('code')}</label>
    <input id="a_code" class="form-control" bind:value={code} inputmode="numeric" autocomplete="off" required maxlength="40" />
  </div>
  <div class="col-12 col-md-auto"><button class="btn btn-primary" type="submit" disabled={busy}>{t('lookup')}</button></div>
</form>
<div aria-live="polite">
  {#if busy}<p role="status"><span class="spinner-border spinner-border-sm" aria-hidden="true"></span> {t('lookup_wait')}</p>{/if}
  {#if error}<div class="alert alert-danger" role="alert">{error}</div>{/if}
</div>

{#if result}
  {#if !result.valid}
    <div class="alert alert-danger" role="alert">{t('invalid_code')}</div>
  {:else}
    {#if result.owned}
      <div class="alert alert-info">
        {result.owned.state === 'had' ? t('already_had') : t('already_have')}: <strong>{result.owned.title}</strong>
        {#if result.owned.location} · {result.owned.location}{/if}
        <a class="alert-link ms-2" href={'#/item/' + result.owned.item_id}>{t('open_item')}</a>
      </div>
    {/if}
    <details class="mb-3">
      <summary>{t('attempts')}</summary>
      <ul class="list-unstyled small mt-2">
        {#each result.attempts as a}<li>{a.label}: {t('res_' + a.result)}{a.detail ? ' — ' + a.detail : ''}</li>{/each}
      </ul>
    </details>
    {#if !result.candidate}
      <p>{t('not_found_any')}</p>
    {/if}
  {/if}
{/if}

{#if !draft}
  <section class="card card-body mb-3" aria-labelledby="a_search_h">
  <h2 class="h5" id="a_search_h">{t('no_barcode')}</h2>
  <fieldset class="mb-2">
    <legend class="form-label fs-6 mb-1">{t('search_for')}</legend>
    {#each ['book', 'music', 'film'] as m}
      <div class="form-check form-check-inline"><input class="form-check-input" type="radio" name="a_media" id={'a_m_' + m} value={m} bind:group={searchMedia} onchange={() => (candidates = null)} /><label class="form-check-label" for={'a_m_' + m}>{t('fam_' + m)}</label></div>
    {/each}
  </fieldset>
  <form class="row g-2 align-items-end mb-3" onsubmit={searchCatalogues}>
    <div class="col-12 col-md-5"><label class="form-label" for="a_title">{searchMedia === 'film' ? t('film_title') : t('title')}</label><input id="a_title" class="form-control" bind:value={searchTitle} required /></div>
    {#if searchMedia === 'film'}
      <div class="col-6 col-md-2"><label class="form-label" for="a_year">{t('year')}</label><input id="a_year" class="form-control" type="number" min="1880" max="2100" bind:value={searchYear} /></div>
    {:else}
      <div class="col-12 col-md-4"><label class="form-label" for="a_author">{searchMedia === 'music' ? t('artist') : t('author')}</label><input id="a_author" class="form-control" bind:value={searchAuthor} /></div>
    {/if}
    <div class="col-12 col-md-auto"><button class="btn btn-primary" type="submit" disabled={busy}>{t('search_by_title')}</button></div>
  </form>
  {#if searchMedia !== 'book'}
    <form class="row g-2 align-items-end" onsubmit={lookupCatNo}>
      <div class="col-12 col-md-5"><label class="form-label" for="a_catno">{t('catno')}</label><input id="a_catno" class="form-control" bind:value={catno} maxlength="60" required aria-describedby="a_catno_help" /><div id="a_catno_help" class="form-text">{t('catno_help')}</div></div>
      <div class="col-12 col-md-auto mb-md-4"><button class="btn btn-primary" type="submit" disabled={busy}>{t('lookup_catno')}</button></div>
    </form>
  {/if}
  </section>
  {#if candidates}
    <h2 class="h5">{t('candidates')}</h2>
    {#if !candidates.length}<p>{t('none_found')}</p>{/if}
    <ul class="list-group mb-3">
      {#each candidates as c}
        <li class="list-group-item d-flex flex-wrap gap-2 justify-content-between align-items-center">
          <span><strong>{c.title}</strong> {c.subtitle || ''} · {(c.people || []).slice(0, 3).map((/** @type {Json} */ p) => p.name).join(', ')} · {c.publisher || ''} {c.year || ''}
            {#if c.format}<span class="text-body-secondary small"> · {c.format}</span>{/if}{#if c.identifiers?.catalogue_no}<span class="text-body-secondary small"> · {c.identifiers.catalogue_no}</span>{/if}
            <span class="text-body-secondary small">({c.source})</span></span>
          <button class="btn btn-primary btn-sm" onclick={() => choose(c)}>{t('choose')}</button>
        </li>
      {/each}
    </ul>
  {/if}
  <!-- ADD-010: on the web, manual entry is always offered, below the code look-up and the search (decided 2026-12-20) -->
  <p class="d-flex flex-wrap align-items-center gap-2"><span>{t('manual_hint')}</span><button class="btn btn-outline-primary" onclick={startManual}>{t('manual')}</button></p>
{/if}

{#if draft}
  <form onsubmit={save} class="card card-body">
    {#if result?.candidate?.cover_urls?.length || result?.cover_urls?.length}<p class="text-body-secondary small">{t('cover')}: {result.cover_urls?.length || 0} ↓</p>{/if}
    <ItemForm bind:value={draft} {sources} />
    <div class="d-flex flex-wrap gap-2">
      <button class="btn btn-primary" type="submit" disabled={busy}>{#if busy}<span class="spinner-border spinner-border-sm me-2" aria-hidden="true"></span>{/if}{result?.owned?.state === 'have' ? t('add_another_copy') : t('add_to_library')}</button>
      {#if !manual}<button type="button" class="btn btn-outline-primary" disabled={busy} onclick={addWish}>{t('wish_add')}</button>{/if}
      <button type="button" class="btn btn-outline-secondary" onclick={() => (draft = null)}>{t('cancel')}</button>
    </div>
  </form>
{/if}
