<script>
  // One loan with its actions: returned, extend, reminder text, reminder rule
  // (LEND-040, LEND-060, LEND-080, LEND-090).
  /** @import { Json } from './types.js' */
  import { api, copyText, post } from './api.js'
  import { t, CONDITIONS } from './i18n.js'
  import { dueText, stateClass, fmtDay } from './lending.js'

  /** @type {{ loan: Json, showTitle?: boolean, showFriend?: boolean, onChange: (loan: Json) => void }} */
  let { loan, showTitle = true, showFriend = true, onChange } = $props()

  let panel = $state('')
  let cond = $state('')
  let text = $state(/** @type {Json | null} */ (null))
  let copied = $state(false)
  let error = $state('')
  let busy = $state(false)
  let dueDate = $state('')
  const open = $derived(loan.state !== 'returned')

  /** @param {() => Promise<Json>} fn */
  async function act(fn) {
    error = ''
    busy = true
    try {
      const l = await fn()
      panel = ''
      onChange(l)
    } catch (e) {
      error = e.message
    } finally {
      busy = false
    }
  }
  const giveBack = () => act(() => post('loans/' + loan.id + '/return', cond ? { condition: cond } : {}))
  const extend = () => act(() => post('loans/' + loan.id + '/extend', { by: '2w' }))
  const setDate = () => act(() => api('PATCH', 'loans/' + loan.id, { due: dueDate || 'none' }).then((r) => r.data))
  /** @param {Json} p */
  const patch = (p) => act(() => api('PATCH', 'loans/' + loan.id, p).then((r) => r.data))

  /** @param {string} kind */
  async function showText(kind) {
    error = ''
    copied = false
    try {
      text = await post('loans/' + loan.id + '/text', { kind })
      panel = 'text'
    } catch (e) {
      error = e.message
    }
  }
  async function copy() {
    try {
      await copyText(text?.text || '')
      copied = true
    } catch (e) {
      error = /** @type {Error} */ (e).message
    }
  }
</script>

<div class="d-flex flex-wrap align-items-center gap-2">
  {#if loan.has_cover && showTitle}<img src={'api/v1/covers/' + loan.item_id + '?size=thumb'} alt="" width="40" loading="lazy" />{/if}
  <div class="me-auto">
    {#if showTitle}<a class="fw-semibold" href={'#/item/' + loan.item_id}>{loan.title}</a><br />{/if}
    {#if showFriend}
      <span>{loan.direction === 'out' ? t('ln_to') : t('ln_from')} <a href={'#/friend/' + loan.friend_id}>{loan.friend_name}</a></span>
    {/if}
    <span class="badge {stateClass(loan.state)} ms-1">{loan.state === 'overdue' ? t('ln_overdue') : loan.state === 'due_soon' ? t('ln_due_soon') : ''}</span>
    <span class="small">{dueText(loan)}</span>
    <span class="small text-body-secondary">· {t('ln_since')} {fmtDay(loan.started_on)}{loan.created_by ? ', ' + (loan.direction === 'out' ? t('ln_lent_by') : t('ln_borrowed_by')) + ' ' + loan.created_by : ''}{loan.returned_by ? ' · ' + t('ln_returned_by') + ' ' + loan.returned_by : ''}{loan.closed_reason && loan.closed_reason !== 'returned' ? ' · ' + t('ln_closed_reason') + ': ' + t('reason_' + loan.closed_reason) : ''}</span>
    {#if loan.note}<div class="small text-body-secondary">{loan.note}</div>{/if}
  </div>
  {#if open}
    <div class="btn-group btn-group-sm flex-wrap" role="group">
      <button class="btn btn-outline-primary" onclick={() => (panel = panel === 'return' ? '' : 'return')} aria-expanded={panel === 'return'}>{loan.direction === 'out' ? t('ln_return') : t('ln_given_back')}</button>
      <button class="btn btn-outline-secondary" onclick={extend} disabled={busy}>{t('ln_extend')}</button>
      <button class="btn btn-outline-secondary" onclick={() => showText('remind')} aria-expanded={panel === 'text'}>{t('ln_remind')}</button>
      <button class="btn btn-outline-secondary" onclick={() => { dueDate = loan.due_on || ''; panel = panel === 'more' ? '' : 'more' }} aria-expanded={panel === 'more'}>{t('ln_more')}</button>
    </div>
  {/if}
</div>

{#if panel === 'return'}
  <div class="card card-body mt-2">
    <p class="mb-2">{loan.direction === 'out' ? t('ln_return_q') : t('ln_given_back_q')} {loan.friend_name}?</p>
    <div class="d-flex flex-wrap gap-2 align-items-end">
      <div>
        <label class="form-label small mb-1" for={'rc_' + loan.id}>{t('ln_condition_opt')}</label>
        <select id={'rc_' + loan.id} class="form-select form-select-sm" bind:value={cond}><option value="">—</option>{#each CONDITIONS as k}<option value={k}>{k}</option>{/each}</select>
      </div>
      <button class="btn btn-primary btn-sm" onclick={giveBack} disabled={busy}>{t('ln_confirm')}</button>
      <button class="btn btn-outline-secondary btn-sm" onclick={() => (panel = '')}>{t('cancel')}</button>
    </div>
  </div>
{:else if panel === 'text' && text}
  <div class="card card-body mt-2">
    <p class="mb-2">{text.text}</p>
    <p class="small mb-2">{text.friend}{text.phone ? ' · ' + t('ln_phone') + ': ' + text.phone : ''}{text.email ? ' · ' + t('ln_email') + ': ' + text.email : ''}</p>
    <div class="d-flex flex-wrap gap-2 align-items-center">
      <button class="btn btn-primary btn-sm" onclick={copy}>{t('ln_copy')}</button>
      {#if text.mailto}<a class="btn btn-outline-secondary btn-sm" href={text.mailto}>{t('ln_mailto')}</a>{/if}
      <button class="btn btn-outline-secondary btn-sm" onclick={() => showText('lend')}>{t('ln_message')}</button>
      <button class="btn btn-outline-secondary btn-sm" onclick={() => (panel = '')}>{t('close')}</button>
      <span role="status">{copied ? t('ln_copied') : ''}</span>
    </div>
  </div>
{:else if panel === 'more'}
  <div class="card card-body mt-2">
    <div class="d-flex flex-wrap gap-3 align-items-end">
      <div>
        <label class="form-label small mb-1" for={'dd_' + loan.id}>{t('ln_extend_to')}</label>
        <div class="input-group input-group-sm"><input id={'dd_' + loan.id} class="form-control" type="date" bind:value={dueDate} /><button class="btn btn-outline-primary" onclick={setDate} disabled={busy}>{t('save')}</button></div>
      </div>
      <div class="form-check form-switch"><input class="form-check-input" id={'rm_' + loan.id} type="checkbox" role="switch" checked={loan.reminders} onchange={(e) => patch({ reminders: e.currentTarget.checked })} /><label class="form-check-label" for={'rm_' + loan.id}>{t('ln_reminders')}</label></div>
      <div>
        <label class="form-label small mb-1" for={'sd_' + loan.id}>{t('ln_soon_days')}</label>
        <input id={'sd_' + loan.id} class="form-control form-control-sm" style="width: 6rem" type="number" min="0" max="30" value={loan.due_soon_days} onchange={(e) => patch({ due_soon_days: Number(e.currentTarget.value) })} />
      </div>
    </div>
    {#if loan.last_reminded_at}<p class="small text-body-secondary mt-2 mb-0">{t('ln_last_reminded')}: {fmtDay(loan.last_reminded_at.slice(0, 10))}</p>{/if}
  </div>
{/if}
{#if error}<div class="alert alert-danger py-2 mt-2" role="alert">{error}</div>{/if}
