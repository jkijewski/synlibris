<script>
  // Lend (LEND-030) or record a borrowed copy (LEND-050): friend → return date.
  /** @import { Json, Timer } from './types.js' */
  import { get, post, qs } from './api.js'
  import { t } from './i18n.js'
  import { PERIODS } from './lending.js'

  /** @type {{ itemId: string, copyId?: string, direction: 'out' | 'in', onDone: (loan: Json) => void, onCancel: () => void }} */
  let { itemId, copyId = '', direction, onDone, onCancel } = $props()

  let name = $state('')
  let friends = $state(/** @type {Json[]} */ ([]))
  let friendId = $state('')
  let period = $state('1m')
  let date = $state('')
  let note = $state('')
  let busy = $state(false)
  let error = $state('')
  const uid = Math.random().toString(36).slice(2, 8)

  get('loans/defaults').then((d) => (period = d.default_period)).catch(() => {})

  /** @type {Timer | undefined} */
  let timer
  function suggest() {
    clearTimeout(timer)
    timer = setTimeout(async () => {
      try {
        friends = (await get('friends' + qs({ q: name.trim(), limit: 8 }))).friends
      } catch {}
    }, 150)
  }
  suggest()

  /** @param {SubmitEvent} e */
  async function submit(e) {
    e.preventDefault()
    error = ''
    /** @type {Json} */
    const body = { direction, due: period === 'date' ? date : period, note }
    if (copyId) body.copy_id = copyId
    else body.item_id = itemId
    if (friendId === 'new') {
      if (!name.trim()) {
        error = t('ln_friend_ph')
        return
      }
      body.friend = { name: name.trim() }
    } else if (friendId) {
      body.friend_id = friendId
    } else {
      error = t('ln_friend') + '?'
      return
    }
    busy = true
    try {
      onDone(await post('loans', body))
    } catch (err) {
      error = err.message
    } finally {
      busy = false
    }
  }
</script>

<form class="card card-body mt-2" onsubmit={submit}>
  <h3 class="h6">{direction === 'out' ? t('ln_lend_title') : t('ln_borrow_title')}</h3>
  <fieldset class="mb-3">
    <legend class="form-label small mb-1">{t('ln_friend')}</legend>
    <label class="visually-hidden" for={'fq_' + uid}>{t('ln_friend')}</label>
    <input id={'fq_' + uid} class="form-control form-control-sm mb-2" type="text" autocomplete="off" placeholder={t('ln_friend_ph')} bind:value={name} oninput={() => { if (friendId !== 'new') friendId = ''; suggest() }} />
    {#each friends as f (f.id)}
      <div class="form-check"><input class="form-check-input" type="radio" name={'fr_' + uid} id={'fr_' + uid + f.id} value={f.id} bind:group={friendId} /><label class="form-check-label" for={'fr_' + uid + f.id}>{f.name}</label></div>
    {/each}
    <div class="form-check"><input class="form-check-input" type="radio" name={'fr_' + uid} id={'fr_' + uid + 'new'} value="new" bind:group={friendId} /><label class="form-check-label" for={'fr_' + uid + 'new'}>{t('ln_new_friend')}{name.trim() ? ': ' + name.trim() : ''}</label></div>
  </fieldset>
  <fieldset class="mb-3">
    <legend class="form-label small mb-1">{t('ln_period')}</legend>
    <div class="d-flex flex-wrap gap-3">
      {#each [...PERIODS, 'date'] as p}
        <div class="form-check"><input class="form-check-input" type="radio" name={'pd_' + uid} id={'pd_' + uid + p} value={p} bind:group={period} /><label class="form-check-label" for={'pd_' + uid + p}>{t('ln_p_' + p)}</label></div>
      {/each}
    </div>
    {#if period === 'date'}<label class="visually-hidden" for={'pdd_' + uid}>{t('ln_p_date')}</label><input id={'pdd_' + uid} class="form-control form-control-sm mt-2" style="max-width: 12rem" type="date" bind:value={date} required />{/if}
  </fieldset>
  <div class="mb-3">
    <label class="form-label small mb-1" for={'nt_' + uid}>{t('ln_note')}</label>
    <input id={'nt_' + uid} class="form-control form-control-sm" type="text" maxlength="500" bind:value={note} />
  </div>
  {#if error}<div class="alert alert-danger py-2" role="alert">{error}</div>{/if}
  <div class="d-flex gap-2">
    <button class="btn btn-primary btn-sm" type="submit" disabled={busy}>{#if busy}<span class="spinner-border spinner-border-sm me-1" aria-hidden="true"></span>{/if}{direction === 'out' ? t('ln_lend') : t('save')}</button>
    <button class="btn btn-outline-secondary btn-sm" type="button" onclick={onCancel}>{t('cancel')}</button>
  </div>
</form>
