<script>
  // Series and volumes (CAT-100): every series with the volumes the family
  // has, the missing whole numbers, and (greyed) the ones after the last
  // owned volume when the series' number of volumes is known. Rename merges
  // spellings from different catalogues.
  /** @import { Json } from '../lib/types.js' */
  import { api, get } from '../lib/api.js'
  import { t } from '../lib/i18n.js'

  let list = $state(/** @type {Json[]} */ ([]))
  let loaded = $state(false)
  let error = $state('')
  let msg = $state('')
  let filter = $state('')
  let onlyGaps = $state(false)
  let open = $state('')
  // the series being edited: its name now, the new name and the total
  let editing = $state('')
  let newName = $state('')
  let total = $state(/** @type {number | string} */ (''))

  async function load() {
    try {
      list = (await get('series')).series
      loaded = true
    } catch (e) {
      error = e.message
    }
  }
  load()

  const shown = $derived(list.filter((s) => (!filter || s.name.toLowerCase().includes(filter.toLowerCase())) && (!onlyGaps || s.missing.length || s.missing_after.length)))

  /** @param {Json} s */
  function edit(s) {
    editing = s.name
    newName = s.name
    total = s.total || ''
    msg = ''
  }

  /** @param {SubmitEvent} e */
  async function save(e) {
    e.preventDefault()
    if (!editing) return
    /** @type {Json} */
    const body = { name: editing, total: Number(total) || 0 }
    if (newName.trim() && newName.trim() !== editing) body.new_name = newName.trim()
    try {
      await api('PATCH', 'series', body)
      editing = ''
      msg = t('saved')
      await load()
    } catch (err) {
      error = err.message
    }
  }
</script>

<h1 class="h3 mb-3">{t('nav_series')}</h1>
<p class="text-body-secondary">{t('sr_help')}</p>
{#if error}<div class="alert alert-danger" role="alert">{error}</div>{/if}
{#if msg}<div class="alert alert-success py-2" role="status">{msg}</div>{/if}

<div class="row g-2 align-items-end mb-3">
  <div class="col-12 col-md-6">
    <label class="form-label small mb-1" for="sr_q">{t('search')}</label>
    <input id="sr_q" class="form-control" type="search" bind:value={filter} />
  </div>
  <div class="col-auto">
    <div class="form-check mb-2"><input class="form-check-input" type="checkbox" id="sr_gaps" bind:checked={onlyGaps} /><label class="form-check-label" for="sr_gaps">{t('sr_only_gaps')}</label></div>
  </div>
</div>

{#if !loaded && !error}
  <p role="status"><span class="spinner-border spinner-border-sm" aria-hidden="true"></span> {t('loading')}</p>
{:else if loaded && !list.length}
  <p>{t('sr_none')}</p>
{:else}
  <div class="table-responsive">
    <table class="list table align-middle">
      <thead><tr><th scope="col">{t('series')}</th><th scope="col">{t('sr_have')}</th><th scope="col">{t('sr_missing')}</th><th scope="col">{t('sr_total')}</th><th scope="col"><span class="visually-hidden">{t('edit')}</span></th></tr></thead>
      <tbody>
        {#each shown as s (s.name)}
          <tr>
            <td>
              <a href={'#/library?series=' + encodeURIComponent(s.name)}>{s.name}</a>
              <button class="btn btn-link btn-sm p-0 ms-2" aria-expanded={open === s.name} onclick={() => (open = open === s.name ? '' : s.name)}>{s.volumes.length} {t('sr_items')}</button>
            </td>
            <td>{s.owned_text || '–'}</td>
            <td>{s.missing_text}{#if s.after_text}<span class="greyed">{s.missing_text ? ', ' : ''}{s.after_text}</span>{/if}</td>
            <td>{s.total || ''}</td>
            <td class="text-end"><button class="btn btn-outline-primary btn-sm" onclick={() => edit(s)}>{t('edit')}</button></td>
          </tr>
          {#if open === s.name}
            <tr><td colspan="5">
              <ul class="list-unstyled small mb-0 ms-3">
                {#each s.volumes as v}<li><span class="text-body-secondary">{v.number || '–'}</span> <a href={'#/item/' + v.item_id}>{v.title}</a>{#if !v.owned}<span class="text-body-secondary"> ({t('sr_not_owned')})</span>{/if}{#if v.number && !v.n}<span class="text-body-secondary"> · {t('sr_unchecked')}</span>{/if}</li>{/each}
              </ul>
            </td></tr>
          {/if}
          {#if editing === s.name}
            <tr><td colspan="5">
              <form class="row g-2 align-items-end" onsubmit={save}>
                <div class="col-12 col-md-6">
                  <label class="form-label small mb-1" for="sr_name">{t('sr_rename')}</label>
                  <input id="sr_name" class="form-control form-control-sm" bind:value={newName} maxlength="300" aria-describedby="sr_name_help" />
                  <div id="sr_name_help" class="form-text">{t('sr_rename_help')}</div>
                </div>
                <div class="col-6 col-md-2">
                  <label class="form-label small mb-1" for="sr_total">{t('sr_total')}</label>
                  <input id="sr_total" class="form-control form-control-sm" type="number" min="0" max="9999" bind:value={total} aria-describedby="sr_total_help" />
                </div>
                <div class="col-6 col-md-4 d-flex gap-2">
                  <button class="btn btn-primary btn-sm" type="submit">{t('save')}</button>
                  <button class="btn btn-outline-secondary btn-sm" type="button" onclick={() => (editing = '')}>{t('cancel')}</button>
                </div>
                <div id="sr_total_help" class="col-12 form-text mt-0">{t('sr_total_help')}</div>
              </form>
            </td></tr>
          {/if}
        {/each}
      </tbody>
    </table>
  </div>
{/if}
