<script>
  /** @import { Json, Timer } from '../lib/types.js' */
  import { api, apiBlob, get, post, put, del, ApiError, safeUrl } from '../lib/api.js'
  import { t, fmtDate, sourceName, languageName } from '../lib/i18n.js'
  import CopyEditor from '../lib/CopyEditor.svelte'
  import { places, loadPlaces, money } from '../lib/places.svelte.js'
  import ItemForm, { cleanExtra, DETAIL_KEYS } from '../lib/ItemForm.svelte'
  import { familyOf, familyInfo, mediaLabel, kindLabel, kindHelp } from '../lib/media.svelte.js'
  import LoanDialog from '../lib/LoanDialog.svelte'
  import LoanRow from '../lib/LoanRow.svelte'
  import { afterAdd } from '../lib/wishlist.js'

  let { id } = $props()
  let item = $state(/** @type {Json | null} */ (null))
  let etag = ''
  let error = $state('')
  let conflict = $state(/** @type {Json | null} */ (null))
  let editing = $state(false)
  let draft = $state(/** @type {Json | null} */ (null))
  let busy = $state(false)
  let msg = $state('')
  let history = $state(/** @type {Json[]} */ ([]))
  let showHistory = $state(false)
  let refresh = $state(/** @type {Json | null} */ (null))
  let removing = $state(/** @type {Json | null} */ (null))
  // lending (LEND-030, LEND-050): which copy the Lend form is open for, or 'in'
  let lending = $state('')
  // CAT-080: the copy whose place is being saved from the dropdown next to Lend
  let placing = $state('')
  let placeError = $state('')

  /** @param {any} c @param {string} name */
  async function setPlace(c, name) {
    placing = c.id
    placeError = ''
    try {
      item = (await api('PATCH', 'copies/' + c.id, { location: name }, { 'If-Match': '"v' + c.version + '"' })).data
      loadPlaces()
    } catch (err) {
      placeError = err.message
      load()
    } finally {
      placing = ''
    }
  }
  // the copy whose own fields are being edited (CAT-120)
  let editingCopy = $state('')
  loadPlaces()
  /** @param {string} copyId */
  const openLoan = (copyId) => (item?.loans || []).find((/** @type {Json} */ l) => l.copy_id === copyId && l.state !== 'returned')
  const pastLoans = $derived((item?.loans || []).filter((/** @type {Json} */ l) => l.state === 'returned'))
  let coverKey = $state(0)
  let tab = $state(location.hash.endsWith('/details') ? 'details' : 'overview')
  const x = $derived(item?.extra || {})
  const parts = $derived(Array.isArray(x.parts) ? x.parts : [])
  const others = $derived((item?.series?.volumes || []).filter((/** @type {Json} */ v) => v.item_id !== id))
  const srcOf = $derived(Object.fromEntries((item?.field_sources || []).map((/** @type {Json} */ f) => [f.field, f.provider])))
  const hasDetails = $derived(DETAIL_KEYS.some((k) => (Array.isArray(x[k]) ? x[k].length : x[k])) || Object.keys(x.links || {}).length > 0)
  const LINK_LABEL = /** @type {Record<string, string>} */ ({ bn: 'Biblioteka Narodowa', dnb: 'Deutsche Nationalbibliothek', bnf: 'Bibliothèque nationale de France', openlibrary: 'Open Library', googlebooks: 'Google Books', discogs: 'Discogs', musicbrainz: 'MusicBrainz', tmdb: 'TMDB' })
  const fam = $derived(familyOf(item?.media_type) || 'book')
  const words = $derived(familyInfo(fam))
  const tracks = $derived(Array.isArray(x.tracks) ? x.tracks : [])
  const discs = $derived(new Set(tracks.map((/** @type {Json} */ tr) => tr.disc || 1)).size)
  /** @param {string} k */
  function showTab(k) {
    tab = k
    window.history.replaceState(null, '', '#/item/' + id + (k === 'details' ? '/details' : ''))
  }

  const FIELDS = ['media_type', 'title', 'subtitle', 'original_title', 'publisher', 'published_year', 'language', 'edition', 'format_detail', 'pages', 'runtime', 'description', 'notes', 'series_name', 'series_number', 'never_expose', 'contributors', 'identifiers', 'extra']

  async function load() {
    error = ''
    try {
      const r = await api('GET', 'items/' + id)
      item = r.data
      etag = r.etag
    } catch (e) {
      error = e.message
    }
  }
  load()

  function startEdit() {
    draft = JSON.parse(JSON.stringify(Object.fromEntries(FIELDS.map((k) => [k, item?.[k] ?? (k === 'contributors' || k === 'identifiers' ? [] : k === 'extra' ? {} : '')]))))
    editing = true
    conflict = null
  }

  /** @param {SubmitEvent} e */
  async function save(e) {
    e.preventDefault()
    busy = true
    msg = ''
    try {
      const patch = { ...draft }
      for (const k of ['published_year', 'pages', 'runtime']) patch[k] = Number(patch[k]) || 0
      patch.contributors = patch.contributors.filter((/** @type {Json} */ c) => c.name.trim())
      patch.identifiers = patch.identifiers.filter((/** @type {Json} */ c) => c.value.trim())
      patch.extra = cleanExtra(patch.extra)
      const r = await api('PATCH', 'items/' + id, patch, { 'If-Match': etag })
      item = r.data
      etag = r.etag
      editing = false
      msg = t('saved')
    } catch (err) {
      if (err instanceof ApiError && err.status === 412) conflict = err.details
      else msg = err.message
    } finally {
      busy = false
    }
  }

  async function remove() {
    if (!confirm(t('confirm_delete'))) return
    try {
      await del('items/' + id)
      await load()
      msg = t('deleted')
    } catch (e) {
      msg = e.message
    }
  }

  async function restore() {
    item = await post('items/' + id + '/restore')
    await load()
  }

  async function loadHistory() {
    showHistory = !showHistory
    if (showHistory) history = (await get('items/' + id + '/history')).entries
  }

  /** @param {number} seq */
  async function undo(seq) {
    try {
      await post('history/' + seq + '/undo')
      await load()
      history = (await get('items/' + id + '/history')).entries
    } catch (e) {
      msg = e.message
    }
  }

  /** @param {Event & { currentTarget: HTMLInputElement }} e */
  // ADD-155: the photo as chosen and the NAS's straightened version, to pick from
  /** @type {{orig: Blob, straight: Blob, origUrl: string, straightUrl: string} | null} */
  let coverChoice = $state(null)
  let useStraight = $state(true)

  /** @param {Event & {currentTarget: HTMLInputElement}} e */
  async function uploadCover(e) {
    const f = e.currentTarget.files?.[0]
    e.currentTarget.value = ''
    if (!f) return
    busy = true
    try {
      const fd = new FormData()
      fd.append('photo', f)
      const straight = await apiBlob('POST', 'photos/straighten', fd).catch(() => null)
      if (straight) {
        coverChoice = { orig: f, straight, origUrl: URL.createObjectURL(f), straightUrl: URL.createObjectURL(straight) }
        useStraight = true
      } else {
        await saveCover(f)
      }
    } catch (err) {
      msg = err.message
    } finally {
      busy = false
    }
  }

  /** @param {Blob} b */
  async function saveCover(b) {
    const fd = new FormData()
    fd.append('photo', b, 'cover.jpg')
    item = (await api('PUT', 'items/' + id + '/cover', fd)).data
    coverKey++
  }

  async function chooseCover() {
    if (!coverChoice) return
    busy = true
    try {
      await saveCover(useStraight ? coverChoice.straight : coverChoice.orig)
      closeChoice()
    } catch (err) {
      msg = err.message
    } finally {
      busy = false
    }
  }

  function closeChoice() {
    if (coverChoice) {
      URL.revokeObjectURL(coverChoice.origUrl)
      URL.revokeObjectURL(coverChoice.straightUrl)
    }
    coverChoice = null
  }

  async function checkCatalogues() {
    busy = true
    refresh = null
    try {
      refresh = await post('items/' + id + '/refresh')
    } catch (e) {
      msg = e.message
    } finally {
      busy = false
    }
  }

  async function applyRefresh() {
    startEdit()
    for (const [k, [, nv]] of Object.entries(refresh?.changes || {})) {
      if (k.startsWith('extra.')) /** @type {Json} */ (draft).extra[k.slice(6)] = nv
      else /** @type {Json} */ (draft)[k] = nv
    }
    refresh = null
  }

  /** @param {Json} m */
  async function setMarks(m) {
    try {
      item = await put('items/' + id + '/marks', { ...(item?.my_marks || {}), user_id: undefined, user_name: undefined, ...m })
    } catch (e) {
      msg = e.message
    }
  }

  /** @param {SubmitEvent} e */
  async function confirmRemove(e) {
    e.preventDefault()
    if (!removing) return
    const r = removing
    try {
      item = await post('copies/' + r.copy.id + '/remove', { reason: r.reason, date: r.date || '', to: r.to || '' })
      removing = null
      await load()
    } catch (err) {
      msg = err.message
    }
  }

  async function addCopy() {
    item = await post('items/' + id + '/copies', {})
    await afterAdd(item)
    await load()
  }

  /** @param {any} v */
  function show(v) {
    if (Array.isArray(v) && v.length && typeof v[0] === 'object') v = v.map((o) => o.title || JSON.stringify(o))
    if (Array.isArray(v)) return v.length > 6 ? v.slice(0, 6).join('; ') + ` … (+${v.length - 6})` : v.join('; ')
    if (v && typeof v === 'object') return Object.keys(v).join(', ')
    return v
  }

  /** @param {Json} it */
  function people(it) {
    return (it.contributors || []).map((/** @type {Json} */ c) => c.name + (c.role && c.role !== 'author' ? ` (${c.role})` : '')).join(', ')
  }
</script>

<nav aria-label="breadcrumb"><ol class="breadcrumb"><li class="breadcrumb-item"><a href="#/library">{t('nav_library')}</a></li>{#if item}<li class="breadcrumb-item active" aria-current="page">{item.title}</li>{/if}</ol></nav>
{#if error}<div class="alert alert-danger" role="alert">{error}</div>{/if}
{#if msg}<div class="note alert alert-success py-2" role="status">{msg}</div>{/if}

{#if !item && !error}
  <p role="status"><span class="spinner-border spinner-border-sm" aria-hidden="true"></span> {t('loading')}</p>
{:else if item}
  <article class="item row g-4">
    <div class="cover col-12 col-md-4 col-lg-3">
      {#if item.has_cover}
        {#key coverKey}<img src={'api/v1/covers/' + item.id + '?v=' + coverKey} alt={t('cover') + ': ' + item.title} />{/key}
        {#if item.cover_source}<p class="text-body-secondary small">{t('source_of')}: {sourceName(item.cover_source)}</p>{/if}
      {:else}
        <div class="nocover big" aria-hidden="true">{mediaLabel(item.media_type)}</div>
      {/if}
      <label class="btn btn-outline-primary btn-sm mt-2">{t('upload_cover')}<input class="visually-hidden" type="file" accept="image/jpeg,image/png,image/webp" onchange={uploadCover} /></label>
      {#if coverChoice}
        <fieldset class="coverchoice mt-2">
          <legend class="small fw-semibold">{t('cover_choose')}</legend>
          <div class="d-flex gap-2">
            <label class={['choice', { picked: useStraight }]}>
              <img src={coverChoice.straightUrl} alt={t('cover_straight')} />
              <span><input class="form-check-input me-1" type="radio" name="coverpick" checked={useStraight} onchange={() => (useStraight = true)} />{t('cover_straight')}</span>
            </label>
            <label class={['choice', { picked: !useStraight }]}>
              <img src={coverChoice.origUrl} alt={t('cover_as_taken')} />
              <span><input class="form-check-input me-1" type="radio" name="coverpick" checked={!useStraight} onchange={() => (useStraight = false)} />{t('cover_as_taken')}</span>
            </label>
          </div>
          <div class="d-flex gap-2 mt-2">
            <button class="btn btn-primary btn-sm" onclick={chooseCover} disabled={busy}>{t('save')}</button>
            <button class="btn btn-outline-secondary btn-sm" onclick={closeChoice}>{t('cancel')}</button>
          </div>
        </fieldset>
      {/if}
    </div>

    <div class="col-12 col-md-8 col-lg-9">
      {#if item.deleted_at}
        <div class="alert alert-danger d-flex align-items-center gap-3">{t('deleted')} <button class="btn btn-sm btn-danger" onclick={restore}>{t('restore')}</button></div>
      {/if}

      {#if conflict}
        <div class="alert alert-warning" role="alert">
          <p>{t('changed_by')}: <strong>{conflict.changed_by}</strong>, {fmtDate(conflict.changed_at)}.</p>
          <button class="btn btn-warning btn-sm" onclick={() => { load(); editing = false; conflict = null }}>{t('reload')}</button>
        </div>
      {/if}

      {#if editing && draft}
        <form onsubmit={save}>
          <ItemForm bind:value={draft} />
          <div class="d-flex flex-wrap gap-2">
            <button class="btn btn-primary" type="submit" disabled={busy}>{#if busy}<span class="spinner-border spinner-border-sm me-2" aria-hidden="true"></span>{/if}{t('save')}</button>
            <button type="button" class="btn btn-outline-secondary" onclick={() => (editing = false)}>{t('cancel')}</button>
          </div>
        </form>
      {:else}
        <h1 class="h3">{item.title}{#if item.subtitle}<small class="text-body-secondary fw-normal"> {item.subtitle}</small>{/if}</h1>
        <p class="lead">{people(item)}</p>
        <ul class="nav nav-tabs mb-3" role="tablist">
          <li class="nav-item" role="presentation"><button class={['nav-link', { active: tab === 'overview' }]} id="tab_overview" role="tab" aria-selected={tab === 'overview'} aria-controls="pane_overview" onclick={() => showTab('overview')}>{t('overview')}</button></li>
          <li class="nav-item" role="presentation"><button class={['nav-link', { active: tab === 'details' }]} id="tab_details" role="tab" aria-selected={tab === 'details'} aria-controls="pane_details" onclick={() => showTab('details')}>{t('details')}</button></li>
        </ul>
        {#if tab === 'details'}
        <div id="pane_details" role="tabpanel" aria-labelledby="tab_details">
          {#if !hasDetails && !item.cover_licence}<p class="text-body-secondary">{t('no_details')}</p>{/if}
          <dl class="row">
            {#each ['place', 'country', 'dimensions', 'binding', 'illustrations', 'original_language', 'region', 'age_rating', 'price', 'audience'] as k}
              {#if x[k]}<dt class="col-sm-4 col-lg-3 text-body-secondary fw-normal">{t(k === 'original_language' && fam === 'film' ? 'film_language' : k)}</dt><dd class="col-sm-8 col-lg-9">{x[k]}{#if srcOf[k]}<span class="text-body-secondary small ms-1">· {sourceName(srcOf[k])}</span>{/if}</dd>{/if}
            {/each}
            {#if x.genres?.length}<dt class="col-sm-4 col-lg-3 text-body-secondary fw-normal">{t('genres')}</dt><dd class="col-sm-8 col-lg-9">{#each x.genres as g}<span class="badge text-bg-secondary me-1">{g}</span>{/each}</dd>{/if}
            {#if x.subjects?.length}<dt class="col-sm-4 col-lg-3 text-body-secondary fw-normal">{t('subjects')}</dt><dd class="col-sm-8 col-lg-9">{x.subjects.join(', ')}</dd>{/if}
            {#each ['audio_languages', 'subtitle_languages'] as k}
              {#if x[k]?.length}<dt class="col-sm-4 col-lg-3 text-body-secondary fw-normal">{t(k)}</dt><dd class="col-sm-8 col-lg-9">{x[k].join(', ')}</dd>{/if}
            {/each}
            {#if x.classification?.length}<dt class="col-sm-4 col-lg-3 text-body-secondary fw-normal">{t('classification')}</dt><dd class="col-sm-8 col-lg-9">{x.classification.join(', ')}</dd>{/if}
            {#if x.catalogue_notes?.length}<dt class="col-sm-4 col-lg-3 text-body-secondary fw-normal">{t('catalogue_notes')}</dt><dd class="col-sm-8 col-lg-9">{#each x.catalogue_notes as n}<p class="mb-1">{n}</p>{/each}</dd>{/if}
            {#if Object.keys(x.links || {}).length}<dt class="col-sm-4 col-lg-3 text-body-secondary fw-normal">{t('catalogue_links')}</dt><dd class="col-sm-8 col-lg-9">{#each Object.entries(x.links) as [s, u]}{#if safeUrl(u)}<a class="me-3" href={safeUrl(u)} target="_blank" rel="noopener noreferrer">{LINK_LABEL[s] || s}</a>{/if}{/each}</dd>{/if}
          </dl>
          {#if x.contents?.length}<h2 class="h6">{t('contents')}</h2><ol class="small">{#each x.contents as c}<li>{c}</li>{/each}</ol>{/if}
          {#if item.attributions?.length}<p class="small text-body-secondary">{t('attribution')}: {item.attributions.join(' ')}</p>{/if}
          {#if item.cover_licence}
            <h2 class="h6">{t('cover_licence')}</h2>
            <p class="small mb-1">{item.cover_licence.note}</p>
            <p class="small text-body-secondary">{item.cover_licence.source}{#if item.cover_licence.fetched_at} · {t('cover_licence_fetched')} {fmtDate(item.cover_licence.fetched_at)}{/if}{#if safeUrl(item.cover_licence.source_url)} · <a href={safeUrl(item.cover_licence.source_url)} target="_blank" rel="noopener noreferrer">{t('cover_licence_record')}</a>{/if}{#if safeUrl(item.cover_licence.image_url)} · <a href={safeUrl(item.cover_licence.image_url)} target="_blank" rel="noopener noreferrer">{t('cover_licence_image')}</a>{/if}{#if item.cover_licence.px} · {t(item.cover_licence.px < 400 ? 'cover_small' : 'cover_size').replace('{n}', String(item.cover_licence.px))}{/if}</p>
          {/if}
        </div>
        {:else}
        <div id="pane_overview" role="tabpanel" aria-labelledby="tab_overview">
        <dl class="row">
          <dt class="col-sm-4 col-lg-3 text-body-secondary fw-normal">{t('media')}</dt><dd class="col-sm-8 col-lg-9">{mediaLabel(item.media_type)}{#if discs > 1} · {discs} {t('disc').toLowerCase()}s{/if}</dd>
          {#if item.format_detail}<dt class="col-sm-4 col-lg-3 text-body-secondary fw-normal">{t('format_detail')}</dt><dd class="col-sm-8 col-lg-9">{item.format_detail}</dd>{/if}
          {#if item.runtime}<dt class="col-sm-4 col-lg-3 text-body-secondary fw-normal">{t('runtime')}</dt><dd class="col-sm-8 col-lg-9">{item.runtime}</dd>{/if}
          {#if item.publisher}<dt class="col-sm-4 col-lg-3 text-body-secondary fw-normal">{t(fam === 'music' ? 'label' : fam === 'film' ? 'distributor' : 'publisher')}</dt><dd class="col-sm-8 col-lg-9">{item.publisher}</dd>{/if}
          {#if item.published_year}<dt class="col-sm-4 col-lg-3 text-body-secondary fw-normal">{t('year')}</dt><dd class="col-sm-8 col-lg-9">{item.published_year}</dd>{/if}
          {#if item.original_title}<dt class="col-sm-4 col-lg-3 text-body-secondary fw-normal">{t('original_title')}</dt><dd class="col-sm-8 col-lg-9">{item.original_title}</dd>{/if}
          {#if item.language}<dt class="col-sm-4 col-lg-3 text-body-secondary fw-normal">{t('language')}</dt><dd class="col-sm-8 col-lg-9">{languageName(item.language)}</dd>{/if}
          {#if item.pages}<dt class="col-sm-4 col-lg-3 text-body-secondary fw-normal">{t('pages')}</dt><dd class="col-sm-8 col-lg-9">{item.pages}</dd>{/if}
          {#if item.series_name}<dt class="col-sm-4 col-lg-3 text-body-secondary fw-normal">{t('series')}</dt><dd class="col-sm-8 col-lg-9"><a href={'#/library?series=' + encodeURIComponent(item.series_name)}>{item.series_name}</a> {item.series_number}
            {#if item.series?.owned_text}<span class="small text-body-secondary d-block">{t('sr_have')} {item.series.owned_text}{#if item.series.missing_text} · {t('sr_missing')} {item.series.missing_text}{/if}{#if item.series.after_text} · <span class="greyed">{t('sr_after')} {item.series.after_text}</span>{/if}</span>{/if}</dd>{/if}
          {#if item.edition}<dt class="col-sm-4 col-lg-3 text-body-secondary fw-normal">{t('edition')}</dt><dd class="col-sm-8 col-lg-9">{item.edition}</dd>{/if}
          {#each item.identifiers || [] as i}<dt class="col-sm-4 col-lg-3 text-body-secondary fw-normal">{kindLabel(i.kind)}{#if kindHelp(i.kind)}<button type="button" class="info-bubble" data-tip={kindHelp(i.kind)} aria-label={kindLabel(i.kind) + ': ' + kindHelp(i.kind)}>ⓘ</button>{/if}</dt><dd class="col-sm-8 col-lg-9">{i.value}</dd>{/each}
          {#if item.never_expose}<dt class="col-sm-4 col-lg-3 text-body-secondary fw-normal">{t('never_expose')}</dt><dd class="col-sm-8 col-lg-9">✓</dd>{/if}
        </dl>
        {#if tracks.length}
          <h2 class="h6">{t('tracks')}</h2>
          <div class="table-responsive"><table class="table table-sm tracks w-auto">
            <tbody>{#each tracks as tr, i}
              {#if discs > 1 && (i === 0 || (tracks[i - 1].disc || 1) !== (tr.disc || 1))}<tr><th colspan="3" scope="rowgroup">{t('disc')} {tr.disc || 1}</th></tr>{/if}
              <tr><td class="text-body-secondary">{tr.position || i + 1}</td><td>{tr.title}{#if tr.artist}<span class="text-body-secondary"> — {tr.artist}</span>{/if}</td><td class="len text-end text-body-secondary">{tr.length || ''}</td></tr>
            {/each}</tbody>
          </table></div>
        {/if}
        {#if parts.length}
          <h2 class="h6">{t('parts')} ({parts.length})</h2>
          <ol class="parts small">{#each parts as p}<li>{p.title}{#if p.people}<span class="text-body-secondary"> — {p.people}</span>{/if}{#if p.number}<span class="text-body-secondary"> · {p.number}</span>{/if}{#if p.code}<span class="text-body-secondary"> · {p.code}</span>{/if}</li>{/each}</ol>
        {/if}
        {#if others.length}
          <h2 class="h6">{t('sr_other_volumes')}</h2>
          <ul class="list-unstyled small volumes">{#each others as v}<li><span class="text-body-secondary">{v.number || '–'}</span> <a href={'#/item/' + v.item_id}>{v.title}</a>{#if !v.owned}<span class="text-body-secondary"> ({t('sr_not_owned')})</span>{/if}</li>{/each}</ul>
        {/if}
        {#if item.description}<p class="desc">{item.description}</p>{/if}
        {#if item.notes}<p class="notes"><strong>{t('notes')}:</strong> {item.notes}</p>{/if}
        {#if item.field_sources?.length}
          <p class="text-body-secondary small">{t('source_of')}: {[...new Set(item.field_sources.map((/** @type {Json} */ f) => sourceName(f.provider)))].join(', ')}{#if item.attributions?.length}. {item.attributions.join(' ')}{/if}</p>
        {/if}
        </div>
        {/if}

        <div class="d-flex flex-wrap align-items-end gap-3 my-3" role="group" aria-label={t('marks')}>
          <div>
            <label class="form-label small mb-1" for="i_rs">{fam === 'book' ? t('read_status') : t('status')}</label>
            <select id="i_rs" class="form-select" value={item.my_marks?.status || 'not_read'} onchange={(e) => setMarks({ status: e.currentTarget.value })}>
              <option value="not_read">{words.not_done}</option><option value="partly">{words.partly}</option><option value="read">{words.done}</option>
            </select>
          </div>
          <span role="radiogroup" aria-label={t('rating')}>
            {#each [1, 2, 3, 4, 5] as n}
              <button class="btn btn-link heart text-decoration-none" role="radio" aria-checked={(item.my_marks?.rating || 0) === n} aria-label={n + ' / 5'} onclick={() => setMarks({ rating: item?.my_marks?.rating === n ? 0 : n })}>{(item.my_marks?.rating || 0) >= n ? '♥' : '♡'}</button>
            {/each}
          </span>
          <button class={['btn', { 'btn-primary': !!item.my_marks?.favourite, 'btn-outline-primary': !item.my_marks?.favourite }]} aria-pressed={!!item.my_marks?.favourite} onclick={() => setMarks({ favourite: !item?.my_marks?.favourite })}>{item.my_marks?.favourite ? '★' : '☆'} {t('favourite')}</button>
        </div>

        <div class="d-flex flex-wrap gap-2 mb-3">
          <button class="btn btn-primary" onclick={startEdit}>{t('edit')}</button>
          <button class="btn btn-outline-primary" onclick={checkCatalogues} disabled={busy}>{#if busy}<span class="spinner-border spinner-border-sm me-2" aria-hidden="true"></span>{/if}{t('refresh')}</button>
          <button class="btn btn-outline-primary" onclick={loadHistory} aria-expanded={showHistory}>{t('history')}</button>
          {#if !item.deleted_at}<button class="btn btn-outline-danger" onclick={remove}>{t('delete')}</button>{/if}
        </div>
      {/if}

      {#if refresh}
        <section class="card card-body mb-3">
          {#if Object.keys(refresh.changes).length}
            <div class="table-responsive">
              <table class="list table table-sm"><thead><tr><th scope="col"></th><th scope="col">{t('now')}</th><th scope="col">{refresh.lookup?.candidate?.sources?.join(', ')}</th></tr></thead>
                <tbody>{#each Object.entries(refresh.changes) as [k, [o, n]]}<tr><th scope="row">{t(k.replace('extra.', ''))}</th><td>{show(o)}</td><td>{show(n)}</td></tr>{/each}</tbody></table>
            </div>
          {:else}
            <p>✓ {t('none_found')}</p>
          {/if}
          <div class="d-flex gap-2">
            {#if Object.keys(refresh.changes).length}<button class="btn btn-primary btn-sm" onclick={applyRefresh}>{t('edit')}</button>{/if}
            <button class="btn btn-outline-secondary btn-sm" onclick={() => (refresh = null)}>{t('close')}</button>
          </div>
        </section>
      {/if}

      <h2 class="h5 mt-4">{t('copies')}</h2>
      <ul class="list-group mb-2">
        {#each item.copies || [] as c (c.id)}
          <li class="list-group-item d-flex flex-wrap align-items-end gap-3">
            <strong>{t('st_' + c.status)}</strong>{#if c.former_reason} — {t('reason_' + c.former_reason)} {c.former_date}{/if}
            {#if openLoan(c.id)}
              <div class="w-100"><LoanRow loan={openLoan(c.id)} showTitle={false} onChange={() => load()} /></div>
            {/if}
            {#if c.status === 'in_library'}
              <button class="btn btn-outline-primary btn-sm" onclick={() => (lending = lending === c.id ? '' : c.id)} aria-expanded={lending === c.id}>{t('ln_lend')}</button>
            {/if}
            {#if places.list.length && c.status !== 'former'}
              <select class="form-select form-select-sm w-auto" aria-label={t('location')} title={t('location')} value={c.location || ''} disabled={placing === c.id} onchange={(e) => setPlace(c, e.currentTarget.value)}>
                <option value="">⌂ {t('loc_none')}</option>
                {#each places.list as p (p.id)}<option value={p.name}>⌂ {p.name}</option>{/each}
                {#if c.location && !places.list.some((p) => p.name === c.location)}<option value={c.location}>⌂ {c.location}</option>{/if}
              </select>
            {:else if c.location}<span class="badge text-bg-light border" title={t('location')}>⌂ {c.location}</span>{/if}
            {#if c.condition}<span class="small text-body-secondary">{t('cond_' + c.condition)}</span>{/if}
            {#if c.current_value != null || c.purchase_price != null}<span class="small text-body-secondary">{#if c.current_value != null}{t('current_value')}: {money(c.current_value, item.currency)}{/if}{#if c.purchase_price != null}{c.current_value != null ? ' · ' : ''}{t('purchase_price')}: {money(c.purchase_price, item.currency)}{/if}{#if c.purchase_date} ({c.purchase_date}){/if}</span>{/if}
            {#if c.notes}<span class="small fst-italic">{c.notes}</span>{/if}
            <button class="btn btn-link btn-sm" onclick={() => (editingCopy = editingCopy === c.id ? '' : c.id)} aria-expanded={editingCopy === c.id}>{t('edit_copy')}</button>
            {#if c.status !== 'former'}
              <button class="btn btn-link btn-sm" onclick={() => (removing = { copy: c, reason: 'sold' })}>{t('remove_copy')}</button>
            {/if}
            {#if editingCopy === c.id}
              <CopyEditor copy={c} currency={item.currency || places.currency} onSaved={(it) => { item = it; editingCopy = '' }} onCancel={() => (editingCopy = '')} />
            {/if}
            {#if lending === c.id}
              <div class="w-100"><LoanDialog itemId={id} copyId={c.id} direction="out" onDone={() => { lending = ''; load() }} onCancel={() => (lending = '')} /></div>
            {/if}
          </li>
        {/each}
      </ul>
      {#if placeError}<div class="alert alert-danger py-1 small" role="alert">{placeError}</div>{/if}
      <div class="d-flex flex-wrap gap-2">
        <button class="btn btn-outline-primary btn-sm" onclick={addCopy}>{t('add_another_copy')}</button>
        <button class="btn btn-outline-secondary btn-sm" onclick={() => (lending = lending === 'in' ? '' : 'in')} aria-expanded={lending === 'in'}>{t('ln_borrow')}</button>
      </div>
      {#if lending === 'in'}
        <LoanDialog itemId={id} direction="in" onDone={() => { lending = ''; load() }} onCancel={() => (lending = '')} />
      {/if}
      {#if pastLoans.length}
        <h2 class="h6 mt-3">{t('ln_loans_of_item')}</h2>
        <ul class="list-group mb-2">
          {#each pastLoans as l (l.id)}<li class="list-group-item"><LoanRow loan={l} showTitle={false} onChange={() => load()} /></li>{/each}
        </ul>
      {/if}

      {#if removing}
        <form class="card card-body mt-3" onsubmit={confirmRemove}>
          <fieldset class="mb-3"><legend class="h6">{t('remove_copy')}</legend>
            {#each ['sold', 'given_away', 'lost', 'discarded', 'delete_record'] as r}
              <div class="form-check"><input class="form-check-input" id={'rr_' + r} type="radio" name="reason" value={r} bind:group={removing.reason} /><label class="form-check-label" for={'rr_' + r}>{t('reason_' + r)}</label></div>
            {/each}
          </fieldset>
          <div class="d-flex gap-2">
            <button class="btn btn-primary" type="submit">{t('save')}</button>
            <button type="button" class="btn btn-outline-secondary" onclick={() => (removing = null)}>{t('cancel')}</button>
          </div>
        </form>
      {/if}

      {#if showHistory}
        <h2 class="h5 mt-4">{t('history')}</h2>
        <ol class="list-group list-group-numbered">
          {#each history as h (h.seq)}
            <li class="list-group-item d-flex flex-wrap justify-content-between gap-2">
              <span>{fmtDate(h.changed_at)} · {h.user_name || '?'}{h.device ? ' (' + h.device + ')' : ''} · {h.entity} {h.op}</span>
              {#if (h.entity === 'item' && ['update', 'delete', 'never_expose'].includes(h.op)) || (h.entity === 'copy' && h.op === 'former')}<button class="btn btn-link btn-sm p-0" onclick={() => undo(h.seq)}>{t('undo')}</button>{/if}
            </li>
          {/each}
        </ol>
      {/if}
    </div>
  </article>
{/if}
