<script>
  // "Due soon / overdue" card at the top of Library (LEND-080): worded on the NAS.
  /** @import { Json } from './types.js' */
  import { get } from './api.js'
  import { t } from './i18n.js'

  let due = $state(/** @type {Json | null} */ (null))
  get('loans/due').then((d) => (due = d)).catch(() => {})
</script>

{#if due && (due.overdue.length || due.due_soon.length)}
  <section class="card border-warning mb-3" aria-labelledby="due_h">
    <div class="card-body py-2">
      <h2 id="due_h" class="h6 mb-2">{t('ln_due_title')}</h2>
      <ul class="list-unstyled mb-0">
        {#each due.overdue as n (n.id)}
          <li><span class="badge text-bg-danger me-1">{t('ln_overdue')}</span><a href={'#/item/' + n.item_id}>{n.text}</a></li>
        {/each}
        {#each due.due_soon as n (n.id)}
          <li><span class="badge text-bg-warning me-1">{t('ln_due_soon')}</span><a href={'#/item/' + n.item_id}>{n.text}</a></li>
        {/each}
      </ul>
      <a class="small" href="#/loans">{t('nav_loans')} →</a>
    </div>
  </section>
{/if}
