<script>
  // Your own wishlist (WISH-010, WISH-040, WISH-050). Private: nobody else
  // sees it, and it is shared only from the phone, as a whole (SHARE-045).
  /** @import { Json } from '../lib/types.js' */
  import { get, post, api } from '../lib/api.js'
  import { t, fmtDate } from '../lib/i18n.js'
  import { go } from '../lib/router.svelte.js'

  let tab = $state(sessionStorage.getItem('wish.tab') || 'open')
  let entries = $state(/** @type {Json[]} */ ([]))
  let busy = $state(false)
  let error = $state('')
  let msg = $state('')
  let editing = $state(/** @type {Json} */ ({}))

  async function load() {
    busy = true
    error = ''
    try {
      entries = (await get('wishlist' + (tab === 'closed' ? '?state=closed' : ''))).entries
    } catch (e) {
      error = e.message
    } finally {
      busy = false
    }
  }
  load()

  /** @param {string} k */
  function show(k) {
    tab = k
    msg = ''
    sessionStorage.setItem('wish.tab', k)
    load()
  }

  /** @param {() => Promise<any>} f @param {string} [done] */
  async function act(f, done) {
    error = ''
    msg = ''
    try {
      await f()
      if (done) msg = done
      await load()
    } catch (e) {
      error = e.message
    }
  }

  /** @param {Json} e */
  async function toLibrary(e) {
    error = ''
    try {
      const it = await post('wishlist/' + e.id + '/to-library')
      go('/item/' + it.id)
    } catch (err) {
      error = err.message
    }
  }

  /** @param {SubmitEvent} ev */
  async function saveEdit(ev) {
    ev.preventDefault()
    const e = editing
    await act(() => api('PATCH', 'wishlist/' + e.id, { priority: Number(e.priority), note: e.note || '', where_seen: e.where_seen || '', price: e.price || '' }), t('saved'))
    editing = {}
  }

  /** @param {number} n */
  const stars = (n) => '★★★'.slice(0, n) + '☆☆☆'.slice(0, 3 - n)
</script>

<h1 class="h3 mb-1">{t('nav_wishlist')}</h1>
<p class="text-body-secondary">{t('wish_help')}</p>
<ul class="nav nav-tabs mb-3" role="tablist">
  {#each ['open', 'closed'] as k}
    <li class="nav-item" role="presentation">
      <button class={['nav-link', { active: tab === k }]} role="tab" aria-selected={tab === k} onclick={() => show(k)}>{t(k === 'open' ? 'wish_open' : 'wish_closed')}</button>
    </li>
  {/each}
</ul>
{#if error}<div class="alert alert-danger" role="alert">{error}</div>{/if}
{#if msg}<div class="alert alert-success py-2" role="status">{msg}</div>{/if}
{#if busy}<p role="status"><span class="spinner-border spinner-border-sm" aria-hidden="true"></span> {t('loading')}</p>{/if}
{#if !busy && !entries.length}<p>{t(tab === 'open' ? 'wish_none' : 'wish_none_closed')} {#if tab === 'open'}<a href="#/add">{t('nav_add')}</a>{/if}</p>{/if}

<ul class="list-group">
  {#each entries as e (e.id)}
    <li class="list-group-item d-flex gap-3">
      {#if e.has_cover}<img class="rounded flex-shrink-0" src={'api/v1/wishlist/' + e.id + '/cover?size=thumb'} alt="" width="52" height="74" style="object-fit: cover" />
      {:else}<div class="rounded bg-body-secondary flex-shrink-0 small text-body-secondary d-flex align-items-center justify-content-center" style="width: 52px; height: 74px">{t('mt_' + e.media_type)}</div>{/if}
      <div class="flex-grow-1" style="min-width: 0">
        <div class="d-flex flex-wrap gap-2 align-items-baseline">
          <span class="text-warning" aria-label={e.priority + ' / 3'}>{stars(e.priority)}</span>
          <strong>{e.title}</strong>
          {#if e.in_library && !e.closed_at}<span class="badge text-bg-info">{t('wish_in_library')}</span>{/if}
          {#if e.closed_reason}<span class="badge text-bg-secondary">{t('wish_r_' + e.closed_reason)} {fmtDate(e.closed_at)}</span>{/if}
        </div>
        {#if e.people}<div>{e.people}</div>{/if}
        <div class="small text-body-secondary">{[t('mt_' + e.media_type), e.format, e.edition, e.publisher, e.year || ''].filter(Boolean).join(' · ')}{#if e.codes.length} · {e.codes.join(', ')}{/if}</div>
        {#if e.note}<div class="small fst-italic">“{e.note}”</div>{/if}
        {#if e.where_seen || e.price}<div class="small text-body-secondary">{#if e.where_seen}{t('wish_where')}: {e.where_seen}{/if}{#if e.where_seen && e.price} · {/if}{#if e.price}{t('wish_price')}: {e.price}{/if}</div>{/if}

        {#if editing.id === e.id}
          <form class="row g-2 mt-1" onsubmit={saveEdit}>
            <div class="col-12 col-md-3">
              <label class="form-label small" for={'w_p_' + e.id}>{t('wish_priority')}</label>
              <select id={'w_p_' + e.id} class="form-select form-select-sm" bind:value={editing.priority}>
                {#each [3, 2, 1] as p}<option value={p}>{stars(p)}</option>{/each}
              </select>
            </div>
            <div class="col-12 col-md-9"><label class="form-label small" for={'w_n_' + e.id}>{t('wish_note')}</label><input id={'w_n_' + e.id} class="form-control form-control-sm" maxlength="500" bind:value={editing.note} /></div>
            <div class="col-12 col-md-6"><label class="form-label small" for={'w_w_' + e.id}>{t('wish_where')}</label><input id={'w_w_' + e.id} class="form-control form-control-sm" maxlength="300" bind:value={editing.where_seen} /></div>
            <div class="col-12 col-md-3"><label class="form-label small" for={'w_pr_' + e.id}>{t('wish_price')}</label><input id={'w_pr_' + e.id} class="form-control form-control-sm" maxlength="50" bind:value={editing.price} /></div>
            <div class="col-12 d-flex gap-2"><button class="btn btn-primary btn-sm" type="submit">{t('save')}</button><button class="btn btn-outline-secondary btn-sm" type="button" onclick={() => (editing = {})}>{t('cancel')}</button></div>
          </form>
        {:else}
          <div class="d-flex flex-wrap gap-2 mt-2">
            {#if e.closed_at}
              <button class="btn btn-outline-primary btn-sm" onclick={() => act(() => post('wishlist/' + e.id + '/restore'), t('wish_restored'))}>{t('wish_restore')}</button>
              {#if e.closed_item_id}<a class="btn btn-link btn-sm" href={'#/item/' + e.closed_item_id}>{t('open_item')}</a>{/if}
            {:else}
              <button class="btn btn-primary btn-sm" onclick={() => toLibrary(e)}>{t('wish_to_library')}</button>
              <button class="btn btn-outline-secondary btn-sm" onclick={() => act(() => post('wishlist/' + e.id + '/close', { reason: 'got' }), t('wish_closed_got'))}>{t('wish_got')}</button>
              <button class="btn btn-outline-secondary btn-sm" onclick={() => (editing = { ...e })}>{t('edit')}</button>
              <button class="btn btn-outline-danger btn-sm" onclick={() => act(() => post('wishlist/' + e.id + '/close', { reason: 'removed' }), t('wish_closed_removed'))}>{t('wish_remove')}</button>
            {/if}
          </div>
        {/if}
      </div>
    </li>
  {/each}
</ul>
