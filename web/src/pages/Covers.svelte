<script>
  /** @import { Json, Timer } from '../lib/types.js' */
  import { get, post } from '../lib/api.js'
  import { t, fmtDate } from '../lib/i18n.js'
  import { media as mediaList, typesOf } from '../lib/media.svelte.js'

  // LKP-160: the owner's slow "Fetch missing covers" run. One item at a time,
  // at the chosen pace, within each source's limits; never replaces a cover.
  let status = $state(/** @type {Json | null} */ (null))
  let error = $state('')
  let busy = $state(false)
  let opts = $state({ media_type: '', added_after: '', added_before: '', include_checked: false, pace_seconds: 60 })
  /** @type {Timer | undefined} */
  let timer
  async function load() {
    try {
      status = await get('admin/cover-fetch')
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
    error = ''
    busy = true
    try {
      await post('admin/cover-fetch', { ...opts, pace_seconds: +opts.pace_seconds })
      await load()
    } catch (e) {
      error = e.message
    } finally {
      busy = false
    }
  }

  /** @param {string} what */
  async function act(what) {
    if (what === 'cancel' && !confirm(t('cov_confirm_cancel'))) return
    error = ''
    try {
      await post('admin/cover-fetch/' + what)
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
  /** @type {Record<string, string>} */
  const SOURCE = { eisbn: 'e-ISBN', googlebooks: 'Google Books', openlibrary: 'Open Library' }
</script>

<h1 class="h3 mb-3">{t('cov_title')}</h1>
{#if error}<div class="alert alert-danger" role="alert">{error}</div>{/if}
{#if !status}
  <p role="status" aria-live="polite"><span class="spinner-border spinner-border-sm" aria-hidden="true"></span> {t('loading')}</p>
{:else}
  <p>{t('cov_missing')}: <strong>{status.missing}</strong></p>

  {#if run}
    <section class="card card-body mb-4" aria-labelledby="cov-run-h">
      <h2 id="cov-run-h" class="h5">{t('cov_run')} · {t('cov_state_' + run.state)}</h2>
      <div class="progress mb-2" role="progressbar" aria-label={t('cov_progress')} aria-valuenow={pct} aria-valuemin="0" aria-valuemax="100">
        <div class="progress-bar" class:progress-bar-striped={run.state === 'running'} class:progress-bar-animated={run.state === 'running'} style={'width:' + pct + '%'}></div>
      </div>
      <p class="mb-1" aria-live="polite">
        {run.checked} {t('cov_of')} {run.total} {t('cov_checked')}, {run.found} {t('cov_found')}
        {#if Object.keys(run.found_by).length}({Object.entries(run.found_by).map(([s, n]) => (SOURCE[s] || s) + ' ' + n).join(', ')}){/if}
        {#if active && run.eta_seconds} · {t('cov_eta')} {eta(run.eta_seconds)}{/if}
      </p>
      {#if run.skipped && Object.keys(run.skipped).length}
        <p class="small text-body-secondary mb-1">{t('cov_skipped')}: {Object.entries(run.skipped).map(([s, why]) => (SOURCE[s] || s) + ' (' + why + ')').join(', ')}</p>
      {/if}
      <p class="small text-body-secondary mb-2">{t('cov_started')} {fmtDate(run.started_at)}{#if run.finished_at} · {t('cov_finished')} {fmtDate(run.finished_at)}{/if}</p>
      {#if run.state === 'done'}<p class="mb-2">{t('cov_done_note')}</p>{/if}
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
    <section class="card card-body" aria-labelledby="cov-start-h">
      <h2 id="cov-start-h" class="h5">{t('cov_start_h')}</h2>
      <p class="small text-body-secondary">{t('cov_note')}</p>
      <div class="row g-3 mb-3">
        <div class="col-sm-6 col-lg-3">
          <label class="form-label" for="cov-mt">{t('media')}</label>
          <select id="cov-mt" class="form-select" bind:value={opts.media_type}>
            <option value="">{t('cov_all')}</option>
            {#each mediaList.types as m}<option value={m.name}>{m.label}</option>{/each}
          </select>
        </div>
        <div class="col-sm-6 col-lg-3">
          <label class="form-label" for="cov-after">{t('cov_added_after')}</label>
          <input id="cov-after" class="form-control" type="date" bind:value={opts.added_after} />
        </div>
        <div class="col-sm-6 col-lg-3">
          <label class="form-label" for="cov-before">{t('cov_added_before')}</label>
          <input id="cov-before" class="form-control" type="date" bind:value={opts.added_before} />
        </div>
        <div class="col-sm-6 col-lg-3">
          <label class="form-label" for="cov-pace">{t('cov_pace')}</label>
          <select id="cov-pace" class="form-select" bind:value={opts.pace_seconds}>
            <option value={10}>{t('cov_pace_10')}</option>
            <option value={30}>{t('cov_pace_30')}</option>
            <option value={60}>{t('cov_pace_60')}</option>
            <option value={300}>{t('cov_pace_300')}</option>
          </select>
        </div>
      </div>
      <div class="form-check mb-3">
        <input id="cov-inc" class="form-check-input" type="checkbox" bind:checked={opts.include_checked} />
        <label class="form-check-label" for="cov-inc">{t('cov_include_checked')}</label>
      </div>
      <div><button class="btn btn-primary" onclick={start} disabled={busy || !status.missing}>{t('cov_start')}</button></div>
    </section>
  {/if}
{/if}
