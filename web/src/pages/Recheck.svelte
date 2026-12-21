<script>
  /** @import { Json, Timer } from '../lib/types.js' */
  import { get, post } from '../lib/api.js'
  import { t, fmtDate } from '../lib/i18n.js'

  // LKP-180: the owner's slow "Re-check items" run. Items already in the
  // library are looked up again by their code, one at a time at the chosen
  // pace, within each source's limits. "Fill empty fields" never changes a
  // filled field; "Overwrite" lets the catalogue's values replace the item's
  // catalogue fields. Notes, copies, marks and covers are never touched.
  let status = $state(/** @type {Json | null} */ (null))
  let error = $state('')
  let busy = $state(false)
  /** @type {Timer | undefined} */
  let timer
  // scope handed over by the library page (selected items or its filter)
  let handed = null
  try {
    handed = JSON.parse(sessionStorage.getItem('recheck.scope') || 'null')
  } catch {}
  let opts = $state({ mode: 'append', scope: handed?.scope || 'all', pace_seconds: 60 })
  const selected = handed?.item_ids || []
  const filter = handed?.filter || null

  async function load() {
    try {
      status = await get('admin/recheck')
    } catch (e) {
      error = e.message
    }
    clearTimeout(timer)
    // refresh only while a run is going (no polling otherwise)
    if (status?.run?.state === 'running') timer = setTimeout(load, 10000)
  }
  load()
  $effect(() => () => clearTimeout(timer))

  async function start() {
    if (opts.mode === 'overwrite' && !confirm(t('rc_confirm_overwrite'))) return
    error = ''
    busy = true
    try {
      /** @type {Json} */
      const body = { mode: opts.mode, scope: opts.scope, pace_seconds: +opts.pace_seconds }
      if (opts.scope === 'selected') body.item_ids = selected
      if (opts.scope === 'filter') body.filter = filter
      await post('admin/recheck', body)
      sessionStorage.removeItem('recheck.scope')
      await load()
    } catch (e) {
      error = e.message
    } finally {
      busy = false
    }
  }

  /** @param {string} what */
  async function act(what) {
    if (what === 'cancel' && !confirm(t('rc_confirm_cancel'))) return
    error = ''
    try {
      await post('admin/recheck/' + what)
      await load()
    } catch (e) {
      error = e.message
    }
  }

  const run = $derived(status?.run)
  const active = $derived(run && (run.state === 'running' || run.state === 'paused'))
  const pct = $derived(run && run.total ? Math.round((100 * run.checked) / run.total) : 100)
  /** @param {number} s */
  function eta(s) {
    if (!s) return ''
    const h = Math.floor(s / 3600), m = Math.round((s % 3600) / 60)
    return h ? `${h} h ${m} min` : `${m} min`
  }
  const RESULTS = ['updated', 'unchanged', 'not_found', 'no_code', 'other_item', 'postponed', 'deleted']
  /** @param {Json} f */
  function filterText(f) {
    if (!f) return ''
    return [f.q && '“' + f.q + '”', f.media && f.media.replace('family:', ''), f.status && t('st_' + f.status)].filter(Boolean).join(', ') || t('st_in_library')
  }
  /** @param {string} f */
  const fieldName = (f) => (f === 'details' ? t('rc_details') : f === 'contributors' ? t('contributors') : f === 'series_name' ? t('series') : f === 'published_year' ? t('year') : t(f))
</script>

<h1 class="h3 mb-3">{t('rc_title')}</h1>
{#if error}<div class="alert alert-danger" role="alert">{error}</div>{/if}
{#if !status}
  <p role="status" aria-live="polite"><span class="spinner-border spinner-border-sm" aria-hidden="true"></span> {t('loading')}</p>
{:else}
  {#if run}
    <section class="card card-body mb-4" aria-labelledby="rc-run-h">
      <h2 id="rc-run-h" class="h5">{t('rc_run')} · {t('rc_mode_' + run.mode)} · {t('cov_state_' + run.state)}</h2>
      <p class="small text-body-secondary mb-2">{t('rc_scope_' + run.scope)}{#if run.scope_note}: {run.scope_note}{/if}</p>
      <div class="progress mb-2" role="progressbar" aria-label={t('cov_progress')} aria-valuenow={pct} aria-valuemin="0" aria-valuemax="100">
        <div class="progress-bar" class:progress-bar-striped={run.state === 'running'} class:progress-bar-animated={run.state === 'running'} style={'width:' + pct + '%'}></div>
      </div>
      <p class="mb-1" aria-live="polite">
        {run.checked} {t('cov_of')} {run.total} {t('cov_checked')}
        {#if active && run.eta_seconds} · {t('cov_eta')} {eta(run.eta_seconds)}{/if}
      </p>
      {#if Object.keys(run.counts).length}
        <p class="mb-1">{RESULTS.filter((r) => run.counts[r]).map((r) => run.counts[r] + ' ' + t('rc_r_' + r)).join(' · ')}</p>
      {/if}
      {#if run.waiting && run.state === 'running'}<p class="small text-body-secondary mb-1">{t('rc_waiting')}</p>{/if}
      <p class="small text-body-secondary mb-2">{t('cov_started')} {fmtDate(run.started_at)}{#if run.finished_at} · {t('cov_finished')} {fmtDate(run.finished_at)}{/if}</p>
      {#if active}
        <div class="d-flex gap-2">
          {#if run.state === 'running'}<button class="btn btn-outline-secondary btn-sm" onclick={() => act('pause')}>{t('cov_pause')}</button>
          {:else}<button class="btn btn-outline-primary btn-sm" onclick={() => act('resume')}>{t('cov_resume')}</button>{/if}
          <button class="btn btn-outline-danger btn-sm" onclick={() => act('cancel')}>{t('cov_cancel')}</button>
        </div>
      {/if}
    </section>
  {/if}

  {#if !active}
    <section class="card card-body mb-4" aria-labelledby="rc-start-h">
      <h2 id="rc-start-h" class="h5">{t('rc_start_h')}</h2>
      <p class="small text-body-secondary">{t('rc_note')}</p>
      <fieldset class="mb-3">
        <legend class="form-label fs-6">{t('rc_which')}</legend>
        <div class="form-check">
          <input class="form-check-input" type="radio" id="rc-all" value="all" bind:group={opts.scope} />
          <label class="form-check-label" for="rc-all">{t('rc_scope_all')} ({status.items})</label>
        </div>
        <div class="form-check">
          <input class="form-check-input" type="radio" id="rc-filter" value="filter" bind:group={opts.scope} disabled={!filter} />
          <label class="form-check-label" for="rc-filter">{t('rc_scope_filter')}{#if filter}: {filterText(filter)}{:else}{' '}<span class="text-body-secondary">({t('rc_from_library')})</span>{/if}</label>
        </div>
        <div class="form-check">
          <input class="form-check-input" type="radio" id="rc-sel" value="selected" bind:group={opts.scope} disabled={!selected.length} />
          <label class="form-check-label" for="rc-sel">{t('rc_scope_selected')}{#if selected.length}{' '}({selected.length}){:else}{' '}<span class="text-body-secondary">({t('rc_from_library')})</span>{/if}</label>
        </div>
      </fieldset>
      <fieldset class="mb-3">
        <legend class="form-label fs-6">{t('rc_mode')}</legend>
        <div class="form-check">
          <input class="form-check-input" type="radio" id="rc-append" value="append" bind:group={opts.mode} aria-describedby="rc-append-help" />
          <label class="form-check-label" for="rc-append">{t('rc_mode_append')}</label>
          <div id="rc-append-help" class="form-text mt-0">{t('rc_mode_append_help')}</div>
        </div>
        <div class="form-check">
          <input class="form-check-input" type="radio" id="rc-over" value="overwrite" bind:group={opts.mode} aria-describedby="rc-over-help" />
          <label class="form-check-label" for="rc-over">{t('rc_mode_overwrite')}</label>
          <div id="rc-over-help" class="form-text mt-0">{t('rc_mode_overwrite_help')}</div>
        </div>
      </fieldset>
      <div class="row g-3 mb-3">
        <div class="col-sm-6 col-lg-4">
          <label class="form-label" for="rc-pace">{t('cov_pace')}</label>
          <select id="rc-pace" class="form-select" bind:value={opts.pace_seconds}>
            <option value={10}>{t('cov_pace_10')}</option>
            <option value={30}>{t('cov_pace_30')}</option>
            <option value={60}>{t('cov_pace_60')}</option>
            <option value={300}>{t('cov_pace_300')}</option>
          </select>
        </div>
      </div>
      <div><button class="btn btn-primary" onclick={start} disabled={busy || !status.items}>{t('cov_start')}</button></div>
    </section>
  {/if}

  {#if status.results?.length}
    <section aria-labelledby="rc-res-h">
      <h2 id="rc-res-h" class="h5">{t('rc_results')}</h2>
      <div class="table-responsive">
        <table class="list table table-sm align-middle">
          <thead><tr><th scope="col">{t('title')}</th><th scope="col">{t('rc_result')}</th><th scope="col">{t('rc_changed')}</th><th scope="col">{t('source_of')}</th></tr></thead>
          <tbody>
            {#each status.results as r (r.item_id + r.checked_at)}
              <tr>
                <td><a href={'#/item/' + r.item_id}>{r.title || r.item_id}</a></td>
                <td>{t('rc_r_' + r.result)}</td>
                <td>{(r.fields || []).map(fieldName).join(', ')}</td>
                <td>{r.source || ''}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      <p class="small text-body-secondary">{t('rc_history_note')}</p>
    </section>
  {/if}
{/if}
