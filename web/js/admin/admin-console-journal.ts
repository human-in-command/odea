import { $, api, h } from '../core/core.ts';
import { missedTick } from '../core/core-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { drawLoginJournal } from '../account/login-journal.ts';
import type { Reply } from '../../../tests/front/types/api.generated.js';

export function readJournalTab(opts?: import('../core/core-pure.ts').ReadOptions): Promise<unknown> {
  return (api('GET', '/api/v3/ui/logins?limit=200', undefined, opts) as Promise<Reply<'GET /api/v3/ui/logins'>>)
    .catch((e) => (missedTick(e) ? Promise.reject(e) : null));
}

export function drawJournalTab(panel: HTMLElement, extra: unknown) {
  if (!panel.firstChild) {
    panel.appendChild(h('section', { class: 'panel adm-section', 'aria-label': tp('admin.journal_title') },
      h('div', { 'data-adm-zone': 'logins' })));
  }
  if (extra) drawLoginJournal($('[data-adm-zone="logins"]', panel) as HTMLElement, extra as Reply<'GET /api/v3/ui/logins'>);
}
