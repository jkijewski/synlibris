<script>
  /** @import { Json, Timer } from '../lib/types.js' */
  import { get, post } from '../lib/api.js'
  import { t, fmtDate } from '../lib/i18n.js'
  import { mediaLabel, loadMedia } from '../lib/media.svelte.js'

  // IMP-010..070: upload → mapping and dry run → one batch with undo;
  // lookups and covers then run in the background within source limits.
  let preview = $state(/** @type {Json | null} */ (null))
  let mapping = $state(/** @type {Json} */ ({}))
  let decisions = $state({ existing: 'skip', duplicates: 'copies', problems: 'import' })
  let accept = $state(/** @type {Json} */ ({}))
  let busy = $state('')
  let error = $state('')
  let batches = $state(/** @type {Json[]} */ ([]))
  /** @type {Timer | undefined} */
  let timer
  async function loadBatches() {
    try {
      batches = (await get('imports')).imports
    } catch (e) {
      error = e.message
    }
    clearTimeout(timer)
    // refresh while lookups run (no polling when nothing runs)
    if (batches.some((b) => b.state === 'running')) timer = setTimeout(loadBatches, 5000)
  }
  loadBatches()
  loadMedia()
  $effect(() => () => clearTimeout(timer))

  /** @param {Event & { currentTarget: HTMLInputElement }} e */
  async function upload(e) {
    const input = e.currentTarget // currentTarget is gone after the first await
    const f = input.files?.[0]
    if (!f) return
    error = ''
    busy = t('loading')
    try {
      const xlsx = /\.xlsx?$/i.test(f.name)
      const type = xlsx ? 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' : 'text/csv'
      preview = await post('imports/files?name=' + encodeURIComponent(f.name), f, { 'Content-Type': type })
      mapping = { ...preview.mapping }
      accept = {}
      for (const p of preview.problems) if (p.suggestion) accept[p.row] = false
    } catch (err) {
      error = err.message
      preview = null
    } finally {
      busy = ''
      input.value = ''
    }
  }

  async function remap() {
    error = ''
    busy = t('loading')
    try {
      preview = await post('imports/preview', { token: preview?.token, mapping })
    } catch (err) {
      error = err.message
    } finally {
      busy = ''
    }
  }

  async function commit() {
    error = ''
    busy = t('imp_importing')
    try {
      const accept_fixes = Object.entries(accept).filter(([, v]) => v).map(([k]) => +k)
      await post('imports', { token: preview?.token, mapping, decisions: { ...decisions, accept_fixes } })
      preview = null
      await loadBatches()
    } catch (err) {
      error = err.message
    } finally {
      busy = ''
    }
  }

  /** @param {Json} b @param {string} what */
  async function act(b, what) {
    if (what === 'undo' && !confirm(t('imp_confirm_undo'))) return
    error = ''
    try {
      await post('imports/' + b.id + '/' + what)
      await loadBatches()
    } catch (err) {
      error = err.message
    }
  }

  // IMP-080: bad-ISBN report per batch
  let reports = $state(/** @type {Json} */ ({}))
  /** @param {Json} b */
  async function toggleReport(b) {
    if (reports[b.id]) {
      delete reports[b.id]
      return
    }
    error = ''
    try {
      reports[b.id] = (await get('imports/' + b.id + '/report')).rows
    } catch (err) {
      error = err.message
    }
  }

  /** @param {Json} b @param {Json} r @param {string} [isbn] */
  async function useEdition(b, r, isbn) {
    error = ''
    try {
      const row = await post('imports/' + b.id + '/report/' + r.item_id + '/accept', isbn ? { isbn } : {})
      reports[b.id] = reports[b.id].map((/** @type {Json} */ x) => (x.item_id === r.item_id ? row : x))
      await loadBatches()
    } catch (err) {
      error = err.message
    }
  }

  const changed = $derived(preview && JSON.stringify(mapping) !== JSON.stringify(preview.mapping))
  // a media type column only when the file has more than books
  const showMedia = $derived(!!preview?.rows.some((/** @type {Json} */ r) => r.media_type && r.media_type !== 'book'))
  /** @param {Json} b */
  const pct = (b) => (b.items ? Math.round((100 * b.checked) / b.items) : 100)
</script>

<h1 class="h3 mb-3">{t('imp_title')}</h1>
{#if error}<div class="alert alert-danger" role="alert">{error}</div>{/if}
{#if busy}<p role="status" aria-live="polite"><span class="spinner-border spinner-border-sm" aria-hidden="true"></span> {busy}</p>{/if}

{#if !preview}
  <div class="mb-4">
    <label class="form-label" for="imp-file">{t('imp_file')}</label>
    <input id="imp-file" class="form-control" type="file" accept=".csv,.tsv,.txt,.xlsx,text/csv,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" onchange={upload} disabled={!!busy} />
    <div class="form-text">{t('imp_xlsx_hint')}</div>
  </div>
  <details class="mb-4">
    <summary>{t('imp_how')}</summary>
    <ul class="small mt-2">
      {#each ['synlibris', 'mylibrary', 'goodreads', 'storygraph', 'libib', 'lubimyczytac'] as f}<li>{t('imp_how_' + f)}</li>{/each}
    </ul>
    <p class="small text-body-secondary mb-0">{t('imp_how_skip')}</p>
  </details>
{:else}
  <section class="card card-body mb-3" aria-labelledby="imp-map-h">
    <h2 id="imp-map-h" class="h5">{preview.file_name} · {t('imp_fmt_' + preview.format)} · {preview.total} {t('imp_rows')}</h2>
    <details open={preview.format === 'csv'}>
      <summary>{t('imp_mapping')}</summary>
      <div class="table-responsive mt-2">
        <table class="table table-sm align-middle">
          <thead><tr><th scope="col">{t('imp_column')}</th><th scope="col">{t('imp_field')}</th></tr></thead>
          <tbody>
            {#each preview.header as h}
              <tr>
                <td>{h}</td>
                <td>
                  <select class="form-select form-select-sm" aria-label={h} bind:value={mapping[h]}>
                    {#each preview.fields as f}<option value={f}>{t('fld_' + f)}</option>{/each}
                  </select>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      {#if changed}<button class="btn btn-outline-primary btn-sm" onclick={remap} disabled={!!busy}>{t('imp_apply_mapping')}</button>{/if}
    </details>
  </section>

  <section class="mb-3" aria-labelledby="imp-prev-h">
    <h2 id="imp-prev-h" class="h5">{t('imp_preview')}</h2>
    <div class="table-responsive">
      <table class="table table-sm">
        <thead>
          <tr>
            <th scope="col">#</th><th scope="col">{t('fld_title')}</th>{#if showMedia}<th scope="col">{t('fld_media_type')}</th>{/if}<th scope="col">{t('fld_authors')}</th><th scope="col">{t('fld_publisher')}</th>
            <th scope="col">{t('fld_year')}</th><th scope="col">{t('fld_isbn')}</th><th scope="col">{t('fld_series')}</th>
          </tr>
        </thead>
        <tbody>
          {#each preview.rows as r}
            <tr>
              <td>{r.row}</td>
              <td>{r.title}{#if r.subtitle}<span class="text-body-secondary"> : {r.subtitle}</span>{/if}</td>
              {#if showMedia}<td>{mediaLabel(r.media_type)}</td>{/if}
              <td>{(r.authors || []).join(', ')}</td>
              <td>{r.publisher || ''}</td>
              <td>{r.year || ''}</td>
              <td>{r.isbn || r.isbn_raw || ''}{#if r.problem}<span class="badge text-bg-warning ms-1">{t('pr_' + r.problem)}</span>{/if}</td>
              <td>{r.series || ''}{#if r.series_number}{' #' + r.series_number}{/if}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  </section>

  <section class="card card-body mb-3" aria-labelledby="imp-dry-h">
    <h2 id="imp-dry-h" class="h5">{t('imp_summary')}</h2>
    <ul class="list-unstyled mb-3">
      <li>{t('imp_new')}: <strong>{preview.new}</strong> · {t('imp_no_isbn')}: {preview.no_isbn}</li>
      {#if preview.loans}<li>{t('imp_loans')}: {preview.loans}</li>{/if}
    </ul>

    {#if preview.skipped?.length}
      <details class="mb-3">
        <summary>{t('imp_skipped')}: {preview.skipped.length}</summary>
        <ul class="small mt-2">{#each preview.skipped as x}<li>#{x.row} {x.title} — {t('skip_' + x.reason)}</li>{/each}</ul>
      </details>
    {/if}

    {#if preview.existing.length}
      <fieldset class="mb-3">
        <legend class="h6">{t('imp_existing')}: {preview.existing.length}</legend>
        <ul class="small">{#each preview.existing as e}<li>#{e.row} → <a href={'#/item/' + e.item_id}>{e.title}</a></li>{/each}</ul>
        <div class="form-check form-check-inline"><input class="form-check-input" type="radio" id="ex-skip" value="skip" bind:group={decisions.existing} /><label class="form-check-label" for="ex-skip">{t('imp_existing_skip')}</label></div>
        <div class="form-check form-check-inline"><input class="form-check-input" type="radio" id="ex-copy" value="copy" bind:group={decisions.existing} /><label class="form-check-label" for="ex-copy">{t('imp_existing_copy')}</label></div>
        <div class="form-check form-check-inline"><input class="form-check-input" type="radio" id="ex-fill" value="fill" bind:group={decisions.existing} /><label class="form-check-label" for="ex-fill">{t('imp_existing_fill')}</label></div>
        {#if decisions.existing === 'fill'}<div class="form-text">{t('imp_fill_note')}</div>{/if}
      </fieldset>
    {/if}

    {#if preview.duplicates.length}
      <fieldset class="mb-3">
        <legend class="h6">{t('imp_dups')}: {preview.duplicates.length}</legend>
        <ul class="small">
          {#each preview.duplicates as g}<li>{t('imp_rows')} {g.map((/** @type {number} */ n) => '#' + n).join(', ')}</li>{/each}
        </ul>
        <div class="form-check form-check-inline"><input class="form-check-input" type="radio" id="du-copies" value="copies" bind:group={decisions.duplicates} /><label class="form-check-label" for="du-copies">{t('imp_dups_copies')}</label></div>
        <div class="form-check form-check-inline"><input class="form-check-input" type="radio" id="du-one" value="one" bind:group={decisions.duplicates} /><label class="form-check-label" for="du-one">{t('imp_dups_one')}</label></div>
      </fieldset>
    {/if}

    {#if preview.problems.length}
      <fieldset class="mb-3">
        <legend class="h6">{t('imp_problems')}: {preview.problems.length}</legend>
        <ul class="small list-unstyled">
          {#each preview.problems as p}
            <li class="mb-1">
              #{p.row} {p.title} — <code>{p.value}</code> <span class="badge text-bg-warning">{t('pr_' + p.problem)}</span>
              {#if p.suggestion}
                <span class="form-check form-check-inline ms-2">
                  <input class="form-check-input" type="checkbox" id={'fix-' + p.row} bind:checked={accept[p.row]} />
                  <label class="form-check-label" for={'fix-' + p.row}>{t('imp_accept')} {p.suggestion}</label>
                </span>
              {/if}
            </li>
          {/each}
        </ul>
        <div class="form-check form-check-inline"><input class="form-check-input" type="radio" id="pr-imp" value="import" bind:group={decisions.problems} /><label class="form-check-label" for="pr-imp">{t('imp_problems_import')}</label></div>
        <div class="form-check form-check-inline"><input class="form-check-input" type="radio" id="pr-skip" value="skip" bind:group={decisions.problems} /><label class="form-check-label" for="pr-skip">{t('imp_problems_skip')}</label></div>
      </fieldset>
    {/if}

    <p class="small text-body-secondary">{t('imp_bg_note')}</p>
    <div class="d-flex gap-2">
      <button class="btn btn-primary" onclick={commit} disabled={!!busy || changed}>{t('imp_go')} ({preview.total})</button>
      <button class="btn btn-outline-secondary" onclick={() => (preview = null)} disabled={!!busy}>{t('cancel')}</button>
    </div>
  </section>
{/if}

<section aria-labelledby="imp-hist-h" class="mt-4">
  <h2 id="imp-hist-h" class="h5">{t('imp_history')}</h2>
  {#if !batches.length}<p class="text-body-secondary">{t('imp_none')}</p>{/if}
  {#each batches as b (b.id)}
    <div class="card card-body mb-2">
      <div class="d-flex flex-wrap justify-content-between gap-2">
        <div>
          <strong>{b.file_name}</strong> · {fmtDate(b.created_at)} · {b.items} {t('imp_new').toLowerCase()}{#if b.copies}, +{b.copies} {t('copies').toLowerCase()}{/if}{#if b.filled}, {b.filled} {t('imp_filled')}{/if}{#if b.loans}, {b.loans} {t('imp_loans_done')}{/if}{#if b.skipped}, {b.skipped} {t('imp_skipped_done')}{/if}
          <span class="badge text-bg-secondary ms-1">{t('imp_state_' + (b.state === 'done' && b.postponed ? 'waiting' : b.state))}</span>
        </div>
        <div class="d-flex gap-2">
          {#if b.state === 'running'}<button class="btn btn-outline-secondary btn-sm" onclick={() => act(b, 'pause')}>{t('imp_pause')}</button>{/if}
          {#if b.state === 'paused' || (b.state === 'done' && b.postponed)}<button class="btn btn-outline-primary btn-sm" onclick={() => act(b, 'resume')}>{t('imp_resume')}</button>{/if}
          {#if b.state !== 'undone' && (b.repaired || b.bad_isbn)}<button class="btn btn-outline-secondary btn-sm" aria-expanded={!!reports[b.id]} onclick={() => toggleReport(b)}>{reports[b.id] ? t('imp_report_hide') : t('imp_report')}</button>{/if}
          {#if b.state === 'done'}<button class="btn btn-outline-secondary btn-sm" onclick={() => act(b, 'recheck')}>{t('imp_recheck')}</button>{/if}
          {#if b.state !== 'undone'}<button class="btn btn-outline-danger btn-sm" onclick={() => act(b, 'undo')}>{t('imp_undo')}</button>{/if}
        </div>
      </div>
      {#if b.state !== 'undone' && b.items}
        <div class="mt-2">
          <div class="progress" role="progressbar" aria-label={t('imp_progress')} aria-valuenow={pct(b)} aria-valuemin="0" aria-valuemax="100">
            <div class="progress-bar" style="width: {pct(b)}%"></div>
          </div>
          <p class="small mb-0 mt-1">
            {t('imp_progress')}: {b.checked} / {b.items} {t('imp_checked')} · {b.found} {t('imp_found')} · {b.not_found} {t('imp_not_found')} · {b.no_code} {t('imp_no_code')}{#if b.postponed}{' · ' + b.postponed + ' ' + t('imp_postponed')}{/if}{#if b.repaired}{' · ' + b.repaired + ' ' + t('imp_repaired')}{/if}{#if b.bad_isbn}{' · ' + b.bad_isbn + ' ' + t('imp_bad_isbn')}{/if}{' · ' + t('imp_covers') + ': ' + b.covers + ' / ' + b.items}
            {#if Object.keys(b.sources || {}).length}<br /><span class="text-body-secondary">{Object.entries(b.sources).map(([k, v]) => k + ' ' + v).join(' · ')}</span>{/if}
          </p>
          {#if b.undo_until}<p class="small text-body-secondary mb-0">{t('imp_undo_until')} {fmtDate(b.undo_until)}</p>{/if}
        </div>
      {/if}
      {#if reports[b.id]}
        <div class="mt-3">
          <h3 class="h6">{t('imp_report')}</h3>
          <p class="small text-body-secondary">{t('imp_report_note')}</p>
          {#if !reports[b.id].length}<p class="small">{t('imp_report_empty')}</p>{:else}
            <div class="table-responsive">
              <table class="table table-sm small align-top">
                <thead><tr><th scope="col">{t('imp_rep_row')}</th><th scope="col">{t('imp_rep_item')}</th><th scope="col">{t('imp_rep_imported')}</th><th scope="col">{t('imp_rep_result')}</th></tr></thead>
                <tbody>
                  {#each reports[b.id] as r (r.item_id)}
                    <tr>
                      <td>{r.row}</td>
                      <td><a href={'#/item/' + r.item_id}>{r.title}</a>{#if r.authors}<br /><span class="text-body-secondary">{r.authors}</span>{/if}</td>
                      <td><code>{r.imported || '—'}</code><br /><span class="text-body-secondary">{t('rep_pr_' + r.problem)}</span></td>
                      <td>
                        <span class="badge {r.outcome === 'repaired' ? 'text-bg-success' : r.outcome === 'proposed' ? 'text-bg-primary' : 'text-bg-warning'}">{t('rep_' + r.outcome)}</span>
                        {#if r.isbn}<code class="ms-1">{r.isbn}</code>{#if r.source}<span class="text-body-secondary"> ({r.source})</span>{/if}{/if}
                        {#if r.how}<br /><span class="text-body-secondary">{t('rep_how_' + r.how)}</span>{/if}
                        {#if r.outcome === 'proposed'}<br /><button class="btn btn-outline-primary btn-sm mt-1" onclick={() => useEdition(b, r)}>{t('rep_use')} {r.isbn}</button>{/if}
                        {#if r.catalogue_title}<br />{t('rep_catalogue_says')}: <em>{r.catalogue_title}</em>{/if}
                        {#if r.outcome === 'unresolved'}
                          {#if r.candidates?.length}
                            <br />{t('rep_editions')}:
                            <ul class="mb-0">{#each r.candidates as c (c.isbn)}<li><code>{c.isbn}</code> {c.title}{#if c.publisher}, {c.publisher}{/if}{#if c.year} {c.year}{/if} <span class="text-body-secondary">({c.source})</span> <button class="btn btn-link btn-sm p-0 align-baseline" onclick={() => useEdition(b, r, c.isbn)}>{t('rep_use')}<span class="visually-hidden"> {c.isbn}</span></button></li>{/each}</ul>
                          {:else}<br /><span class="text-body-secondary">{t('rep_none_found')}</span>{/if}
                        {/if}
                      </td>
                    </tr>
                  {/each}
                </tbody>
              </table>
            </div>
          {/if}
        </div>
      {/if}
    </div>
  {/each}
</section>
