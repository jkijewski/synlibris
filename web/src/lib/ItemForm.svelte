<script module>
  /** @import { Json } from './types.js' */
  // Details page fields kept in item.extra (CAT-010, LKP-040, CAT-020).
  export const DETAIL_TEXT = ['place', 'dimensions', 'binding', 'illustrations', 'original_language', 'price', 'audience', 'country', 'region', 'age_rating']
  export const DETAIL_COMMA = ['genres', 'subjects', 'classification', 'audio_languages', 'subtitle_languages']
  export const DETAIL_LINES = ['catalogue_notes', 'contents']
  export const DETAIL_KEYS = [...DETAIL_TEXT, ...DETAIL_COMMA, ...DETAIL_LINES, 'tracks']

  // Which detail fields a family shows (a filled field is always shown).
  /** @type {Record<string, string[]>} */
  export const FAMILY_FIELDS = {
    book: ['place', 'dimensions', 'binding', 'genres', 'subjects', 'illustrations', 'original_language', 'price', 'classification', 'audience', 'catalogue_notes', 'contents'],
    music: ['genres', 'country', 'price', 'catalogue_notes', 'contents', 'tracks'],
    film: ['genres', 'country', 'region', 'audio_languages', 'subtitle_languages', 'age_rating', 'original_language', 'audience', 'price', 'catalogue_notes'],
    other: ['place', 'dimensions', 'genres', 'subjects', 'price', 'catalogue_notes', 'contents', 'tracks'],
  }

  /**
   * Extra fields of a lookup record: the NAS sends them ready as "details".
   * @param {Json} r
   */
  export function extraFromRecord(r) {
    if (r?.details) return JSON.parse(JSON.stringify(r.details))
    /** @type {Json} */
    const x = {}
    for (const k of [...DETAIL_KEYS, 'links']) if (r?.[k] && (!Array.isArray(r[k]) || r[k].length)) x[k] = r[k]
    return x
  }

  /**
   * Keeps only filled details; lists from comma-separated or one-per-line text.
   * @param {Json} x
   */
  export function cleanExtra(x) {
    /** @type {Json} */
    const out = { ...(x || {}) }
    for (const [keys, sep] of /** @type {[string[], string][]} */ ([[DETAIL_COMMA, ','], [DETAIL_LINES, '\n']])) {
      for (const k of keys) {
        const v = out[k]
        out[k] = (Array.isArray(v) ? v : String(v || '').split(sep)).map((s) => String(s).trim()).filter(Boolean)
        if (!out[k].length) delete out[k]
      }
    }
    for (const k of DETAIL_TEXT) {
      out[k] = String(out[k] || '').trim()
      if (!out[k]) delete out[k]
    }
    if (Array.isArray(out.tracks)) {
      out.tracks = out.tracks
        .filter((/** @type {Json} */ t) => String(t.title || '').trim())
        .map((/** @type {Json} */ t) => {
          /** @type {Json} */
          const o = { disc: Number(t.disc) || 1, position: String(t.position || '').trim(), title: String(t.title).trim(), length: String(t.length || '').trim() }
          if (String(t.artist || '').trim()) o.artist = String(t.artist).trim()
          for (const k of ['position', 'length']) if (!o[k]) delete o[k]
          return o
        })
    }
    if (!out.tracks?.length) delete out.tracks
    // parts of a box set (CAT-110)
    if (Array.isArray(out.parts)) {
      out.parts = out.parts
        .filter((/** @type {Json} */ p) => String(p.title || '').trim())
        .map((/** @type {Json} */ p) => {
          /** @type {Json} */
          const o = { title: String(p.title).trim() }
          for (const k of ['number', 'code', 'people']) if (String(p[k] || '').trim()) o[k] = String(p[k]).trim()
          return o
        })
    }
    if (!out.parts?.length) delete out.parts
    return out
  }
</script>

<script>
  // Edits the shared item fields; used by Item (edit) and Add (manual or from a lookup).
  import { t, sourceName } from './i18n.js'
  import { media, familyOf, typesOf, kindLabel, kindHelp, ID_KINDS } from './media.svelte.js'

  /** @type {{ value: Json, sources?: Record<string, string> }} */
  let { value = $bindable(), sources = {} } = $props()
  if (!value.contributors) value.contributors = []
  if (!value.identifiers) value.identifiers = []
  if (!value.extra) value.extra = {}
  for (const k of DETAIL_COMMA) if (Array.isArray(value.extra[k])) value.extra[k] = value.extra[k].join(', ')
  for (const k of DETAIL_LINES) if (Array.isArray(value.extra[k])) value.extra[k] = value.extra[k].join('\n')

  if (!Array.isArray(value.extra.tracks)) value.extra.tracks = []
  if (!Array.isArray(value.extra.parts)) value.extra.parts = []

  // a box set's catalogue contents ("one per line") as its parts list
  function partsFromContents() {
    const lines = String(value.extra.contents || '').split('\n').map((l) => l.trim()).filter(Boolean)
    value.extra.parts = lines.map((title) => ({ title, number: '', code: '', people: '' }))
  }

  const text = ['title', 'subtitle', 'original_title', 'publisher', 'language', 'edition', 'series_name', 'series_number']
  const fam = $derived(familyOf(value.media_type) || 'book')
  const label = $derived(/** @type {Record<string, string>} */ ({ series_name: 'series', publisher: fam === 'music' ? 'label' : fam === 'film' ? 'distributor' : 'publisher' }))
  /** @param {string} k */
  const id = (k) => 'f_' + k
  /** show a detail field for this family, or when it has a value */
  /** @param {string} k */
  const shows = (k) => FAMILY_FIELDS[fam]?.includes(k) || (Array.isArray(value.extra[k]) ? value.extra[k].length > 0 : !!value.extra[k])
  /** @param {string} k */
  const src = (k) => (sources[k] ? ' · ' + sources[k] : '')
</script>

<fieldset class="row g-3 mb-3">
  <div class="col-12 col-md-6">
    <label class="form-label" for={id('media_type')}>{t('media')}</label>
    <select class="form-select" id={id('media_type')} bind:value={value.media_type}>
      {#each media.families as f}<optgroup label={f.label}>{#each typesOf(f.name) as m}<option value={m.name}>{m.label}</option>{/each}</optgroup>{/each}
    </select>
  </div>

  {#each text as k}
    <div class="col-12 col-md-6">
      <label class="form-label" for={id(k)}>{t(label[k] || k)}{#if sources[k]}<span class="text-body-secondary small" title={t('source_of')}> · {sourceName(sources[k])}</span>{/if}</label>
      <input class="form-control" id={id(k)} bind:value={value[k]} required={k === 'title'} />
    </div>
  {/each}

  <div class="col-6 col-md-3">
    <label class="form-label" for={id('year')}>{t('year')}{#if sources.published_year}<span class="text-body-secondary small"> · {sources.published_year}</span>{/if}</label>
    <input class="form-control" id={id('year')} type="number" min="0" max="2100" bind:value={value.published_year} />
  </div>
  {#if fam === 'book' || fam === 'other' || value.pages}
    <div class="col-6 col-md-3">
      <label class="form-label" for={id('pages')}>{t('pages')}</label>
      <input class="form-control" id={id('pages')} type="number" min="0" bind:value={value.pages} />
    </div>
  {/if}
  {#if fam === 'music' || fam === 'film' || value.runtime}
    <div class="col-6 col-md-3">
      <label class="form-label" for={id('runtime')}>{t('runtime')}{#if sources.runtime}<span class="text-body-secondary small"> · {sources.runtime}</span>{/if}</label>
      <input class="form-control" id={id('runtime')} type="number" min="0" bind:value={value.runtime} />
    </div>
  {/if}
  {#if fam === 'music' || fam === 'film' || value.format_detail}
    <div class="col-12 col-md-6">
      <label class="form-label" for={id('format_detail')}>{t('format_detail')}{#if sources.format_detail}<span class="text-body-secondary small"> · {sources.format_detail}</span>{/if}</label>
      <input class="form-control" id={id('format_detail')} bind:value={value.format_detail} placeholder={fam === 'music' ? 'CD, Album' : 'DVD, PAL'} />
    </div>
  {/if}
  <div class="col-12">
    <label class="form-label" for={id('description')}>{t('description')}</label>
    <textarea class="form-control" id={id('description')} rows="4" bind:value={value.description}></textarea>
  </div>
  <div class="col-12">
    <label class="form-label" for={id('notes')}>{t('notes')}</label>
    <textarea class="form-control" id={id('notes')} rows="2" bind:value={value.notes}></textarea>
  </div>
  <div class="col-12">
    <div class="form-check">
      <input class="form-check-input" type="checkbox" id={id('never_expose')} bind:checked={value.never_expose} />
      <label class="form-check-label" for={id('never_expose')}>{t('never_expose')} <span class="text-body-secondary">({t('never_expose_help')})</span></label>
    </div>
  </div>
</fieldset>

<fieldset class="border rounded p-3 mb-3">
  <legend class="float-none w-auto px-2 fs-6 fw-semibold">{t('details')}</legend>
  <div class="row g-3">
  {#each DETAIL_TEXT as k}
    {#if shows(k)}
      <div class="col-6 col-md-3">
        <label class="form-label" for={id(k)}>{t(k === 'original_language' && fam === 'film' ? 'film_language' : k)}<span class="text-body-secondary small">{src(k)}</span></label>
        <input class="form-control" id={id(k)} bind:value={value.extra[k]} list={k === 'binding' ? 'bindings' : undefined} placeholder={k === 'dimensions' ? '24 cm' : k === 'region' ? '2' : ''} />
      </div>
    {/if}
  {/each}
  <datalist id="bindings"><option value="hardback"></option><option value="paperback"></option><option value="spiral"></option><option value="board book"></option></datalist>
  {#each DETAIL_COMMA as k}
    {#if shows(k)}
      <div class="col-12 col-md-6">
        <label class="form-label" for={id(k)}>{t(k)}<span class="text-body-secondary small">{src(k)}</span></label>
        <input class="form-control" id={id(k)} bind:value={value.extra[k]} aria-describedby={id('comma_help')} />
      </div>
    {/if}
  {/each}
  <div class="col-12 form-text mt-1" id={id('comma_help')}>{t('comma_separated')}</div>
  {#each DETAIL_LINES as k}
    {#if shows(k)}
      <div class="col-12">
        <label class="form-label" for={id(k)}>{t(k)}<span class="text-body-secondary small">{src(k)}</span></label>
        <textarea class="form-control" id={id(k)} rows={k === 'contents' ? 4 : 2} bind:value={value.extra[k]} aria-describedby={id('lines_help')}></textarea>
      </div>
    {/if}
  {/each}
  <div class="col-12 form-text mt-1" id={id('lines_help')}>{t('one_per_line')}</div>
  </div>
</fieldset>

{#if shows('tracks')}
<fieldset class="border rounded p-3 mb-3">
  <legend class="float-none w-auto px-2 fs-6 fw-semibold">{t('tracks')}<span class="text-body-secondary small fw-normal">{src('tracks')}</span></legend>
  {#each value.extra.tracks as tr, i}
    <div class="row g-2 align-items-end mb-2">
      <div class="col-3 col-sm-1"><label class="form-label small mb-1" for={id('td' + i)}>{t('disc')}</label><input class="form-control" id={id('td' + i)} type="number" min="1" bind:value={tr.disc} /></div>
      <div class="col-3 col-sm-1"><label class="form-label small mb-1" for={id('tp' + i)}>{t('track_no')}</label><input class="form-control" id={id('tp' + i)} bind:value={tr.position} /></div>
      <div class="col-6 col-sm-5"><label class="form-label small mb-1" for={id('tt' + i)}>{t('title')}</label><input class="form-control" id={id('tt' + i)} bind:value={tr.title} /></div>
      <div class="col-4 col-sm-2"><label class="form-label small mb-1" for={id('tl' + i)}>{t('length')}</label><input class="form-control" id={id('tl' + i)} bind:value={tr.length} placeholder="3:45" /></div>
      <div class="col-4 col-sm-2"><label class="form-label small mb-1" for={id('ta' + i)}>{t('track_artist')}</label><input class="form-control" id={id('ta' + i)} bind:value={tr.artist} /></div>
      <div class="col-4 col-sm-1"><button type="button" class="btn btn-outline-danger w-100" aria-label={t('remove_row') + ' ' + (i + 1)} onclick={() => value.extra.tracks.splice(i, 1)}>✕</button></div>
    </div>
  {/each}
  <button type="button" class="btn btn-outline-primary btn-sm" onclick={() => value.extra.tracks.push({ disc: value.extra.tracks.at(-1)?.disc || 1, position: String(value.extra.tracks.length + 1), title: '', length: '' })}>{t('add_track')}</button>
</fieldset>
{/if}

{#if value.media_type === 'box' || value.extra.parts.length}
<fieldset class="border rounded p-3 mb-3">
  <legend class="float-none w-auto px-2 fs-6 fw-semibold">{t('parts')}</legend>
  <p class="form-text mt-0">{t('parts_help')}</p>
  {#each value.extra.parts as p, i}
    <div class="row g-2 align-items-end mb-2">
      <div class="col-3 col-sm-1"><label class="form-label small mb-1" for={id('pn' + i)}>{t('track_no')}</label><input class="form-control" id={id('pn' + i)} bind:value={p.number} /></div>
      <div class="col-9 col-sm-5"><label class="form-label small mb-1" for={id('pt' + i)}>{t('title')}</label><input class="form-control" id={id('pt' + i)} bind:value={p.title} /></div>
      <div class="col-6 col-sm-3"><label class="form-label small mb-1" for={id('pp' + i)}>{t('part_people')}</label><input class="form-control" id={id('pp' + i)} bind:value={p.people} /></div>
      <div class="col-4 col-sm-2"><label class="form-label small mb-1" for={id('pc' + i)}>{t('part_code')}</label><input class="form-control" id={id('pc' + i)} bind:value={p.code} /></div>
      <div class="col-2 col-sm-1"><button type="button" class="btn btn-outline-danger w-100" aria-label={t('remove_row') + ' ' + (i + 1)} onclick={() => value.extra.parts.splice(i, 1)}>✕</button></div>
    </div>
  {/each}
  <div class="d-flex flex-wrap gap-2">
    <button type="button" class="btn btn-outline-primary btn-sm" onclick={() => value.extra.parts.push({ number: String(value.extra.parts.length + 1), title: '', people: '', code: '' })}>{t('add_part')}</button>
    {#if String(value.extra.contents || '').trim() && !value.extra.parts.length}<button type="button" class="btn btn-outline-secondary btn-sm" onclick={partsFromContents}>{t('parts_from_contents')}</button>{/if}
  </div>
</fieldset>
{/if}

<fieldset class="border rounded p-3 mb-3">
  <legend class="float-none w-auto px-2 fs-6 fw-semibold">{t('contributors')}</legend>
  {#each value.contributors as c, i}
    <div class="row g-2 align-items-end mb-2">
      <div class="col-12 col-sm-6"><label class="form-label small mb-1" for={id('cn' + i)}>{t('name')}</label><input class="form-control" id={id('cn' + i)} bind:value={c.name} /></div>
      <div class="col-8 col-sm-4"><label class="form-label small mb-1" for={id('cr' + i)}>{t('role')}</label><input class="form-control" id={id('cr' + i)} bind:value={c.role} list="roles" /></div>
      <div class="col-4 col-sm-2"><button type="button" class="btn btn-outline-danger w-100" onclick={() => value.contributors.splice(i, 1)}>{t('remove_row')}</button></div>
    </div>
  {/each}
  <button type="button" class="btn btn-outline-primary btn-sm" onclick={() => value.contributors.push({ name: '', role: 'author' })}>{t('add_row')}</button>
  <datalist id="roles"><option value="author"></option><option value="translator"></option><option value="illustrator"></option><option value="introduction"></option><option value="editor"></option><option value="artist"></option><option value="performer"></option><option value="director"></option><option value="actor"></option><option value="composer"></option><option value="conductor"></option></datalist>
</fieldset>

<fieldset class="border rounded p-3 mb-3">
  <legend class="float-none w-auto px-2 fs-6 fw-semibold">{t('identifiers')}</legend>
  <p class="small text-body-secondary mb-2" id={id('kinds_help')}>{t('id_types_help')}</p>
  {#each value.identifiers as c, i}
    <div class="row g-2 align-items-end mb-2">
      <div class="col-8 col-sm-4">
        <div class="d-flex align-items-baseline"><label class="form-label small mb-1" for={id('ik' + i)}>{t('id_type')}</label>
          {#if kindHelp(c.kind)}<button type="button" class="info-bubble" data-tip={kindHelp(c.kind)} aria-label={kindLabel(c.kind) + ': ' + kindHelp(c.kind)}>ⓘ</button>{/if}</div>
        <select class="form-select" id={id('ik' + i)} bind:value={c.kind}>
          {#each Object.keys(ID_KINDS) as k}<option value={k}>{kindLabel(k)}</option>{/each}
          {#if !ID_KINDS[c.kind]}<option value={c.kind}>{c.kind}</option>{/if}
        </select>
      </div>
      <div class="col-12 col-sm-6 order-sm-0"><label class="form-label small mb-1" for={id('iv' + i)}>{t('code_value')}</label><input class="form-control" id={id('iv' + i)} bind:value={c.value} /></div>
      <div class="col-4 col-sm-2"><button type="button" class="btn btn-outline-danger w-100" onclick={() => value.identifiers.splice(i, 1)}>{t('remove_row')}</button></div>
    </div>
  {/each}
  <button type="button" class="btn btn-outline-primary btn-sm" onclick={() => value.identifiers.push({ kind: fam === 'book' ? 'isbn13' : fam === 'other' ? 'ean' : 'catalogue_no', value: '' })}>{t('add_row')}</button>
</fieldset>
