<script>
  // Settings → Locations (CAT-080): flat place labels such as "B3". Optional:
  // until the first one exists, no screen shows a location field. Rename
  // into an existing name merges the two; a place is deleted only when no
  // copy is on it. Places never appear in shared lists.
  import { api, post, del } from './api.js'
  import { t } from './i18n.js'
  import { places, loadPlaces } from './places.svelte.js'

  let name = $state('')
  let renaming = $state('')
  let newName = $state('')
  let msg = $state('')
  let error = $state('')
  loadPlaces()

  /** @param {SubmitEvent} e */
  async function add(e) {
    e.preventDefault()
    error = ''
    try {
      await post('locations', { name })
      name = ''
      msg = t('saved')
      await loadPlaces()
    } catch (err) {
      error = err.message
    }
  }
  /** @param {SubmitEvent} e @param {string} id */
  async function rename(e, id) {
    e.preventDefault()
    error = ''
    try {
      await api('PATCH', 'locations/' + id, { name: newName })
      renaming = ''
      msg = t('saved')
      await loadPlaces()
    } catch (err) {
      error = err.message
    }
  }
  /** @param {string} id */
  async function remove(id) {
    error = ''
    try {
      await del('locations/' + id)
      msg = t('deleted')
      await loadPlaces()
    } catch (err) {
      error = err.message
    }
  }
</script>

<div class="card card-body">
  <p class="text-body-secondary">{t('loc_help')}</p>
  <div aria-live="polite">
    {#if msg}<div class="alert alert-success py-2" role="status">{msg}</div>{/if}
    {#if error}<div class="alert alert-danger py-2" role="alert">{error}</div>{/if}
  </div>
  <form class="row g-2 align-items-end mb-3" onsubmit={add}>
    <div class="col-12 col-md-6">
      <label class="form-label" for="loc_new">{t('loc_new')}</label>
      <input id="loc_new" class="form-control" bind:value={name} maxlength="80" required placeholder="B3" />
    </div>
    <div class="col-auto"><button class="btn btn-primary" type="submit">{t('loc_add')}</button></div>
  </form>
  {#if places.list.length}
    <ul class="list-group">
      {#each places.list as p (p.id)}
        <li class="list-group-item d-flex flex-wrap align-items-center gap-2">
          {#if renaming === p.id}
            <form class="d-flex flex-wrap gap-2 align-items-end flex-grow-1" onsubmit={(e) => rename(e, p.id)}>
              <label class="visually-hidden" for={'loc_r_' + p.id}>{t('loc_rename')}</label>
              <input id={'loc_r_' + p.id} class="form-control form-control-sm w-auto" bind:value={newName} maxlength="80" required />
              <button class="btn btn-primary btn-sm" type="submit">{t('save')}</button>
              <button class="btn btn-outline-secondary btn-sm" type="button" onclick={() => (renaming = '')}>{t('cancel')}</button>
            </form>
          {:else}
            <a class="flex-grow-1" href={'#/library'} onclick={() => sessionStorage.setItem('lib.location', p.id)}>{p.name}</a>
            <span class="text-body-secondary small">{p.copies} {t('copies').toLowerCase()}</span>
            <button class="btn btn-outline-primary btn-sm" onclick={() => { renaming = p.id; newName = p.name }}>{t('loc_rename')}</button>
            <button class="btn btn-outline-danger btn-sm" disabled={p.copies > 0} title={p.copies > 0 ? t('loc_in_use') : ''} onclick={() => remove(p.id)}>{t('delete')}</button>
          {/if}
        </li>
      {/each}
    </ul>
    <p class="form-text">{t('loc_rename_help')}</p>
  {/if}
</div>
