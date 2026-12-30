import { $, api, clear, h, tag, when } from '../core/core.ts';
import { missedTick } from '../core/core-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { JOURNAL_KINDS, journalKind, journalLine, journalPath } from './admin-console-journal-pure.ts';
import type { JournalKind, JournalReply } from './admin-console-journal-pure.ts';

type JournalPage = { kind: JournalKind|'', reply: JournalReply };

let filter: JournalKind|'' = '';

export function readJournalTab(opts?: import('../core/core-pure.ts').ReadOptions): Promise<unknown> {
  const kind = filter;
  return (api('GET', journalPath(kind), undefined, opts) as Promise<JournalReply>)
    .then((reply): JournalPage => ({ kind, reply }))
    .catch((e) => (missedTick(e) ? Promise.reject(e) : null));
}

export function drawJournalTab(panel: HTMLElement, extra: unknown) {
  if (!panel.firstChild) mount(panel);
  const page = extra as JournalPage|null;
  if (page && page.kind === filter) drawEntries($('[data-adm-zone="journal"]', panel) as HTMLElement, page.reply);
}

function mount(panel: HTMLElement) {
  const select = h('select', { class: 'adm-sort', 'aria-label': tp('adm.journal_filter'),
    onchange: (ev: Event) => {
      filter = journalKind((ev.currentTarget as HTMLSelectElement).value);
      clear($('[data-adm-zone="journal"]', panel) as HTMLElement);
      void readJournalTab().then((extra) => drawJournalTab(panel, extra));
    } },
  h('option', { value: '', text: tp('adm.journal_all') }),
  JOURNAL_KINDS.map((kind) => h('option', { value: kind, text: tp('adm.journal_kind_' + kind) })));
  (select as HTMLSelectElement).value = filter;
  panel.appendChild(h('section', { class: 'panel adm-section', 'aria-label': tp('adm.journal_title') },
    h('div', { class: 'section-title' }, h('span', { text: tp('adm.journal_title') })),
    h('div', { class: 'adm-controls' }, select),
    h('div', { 'data-adm-zone': 'journal' })));
}

function drawEntries(zone: HTMLElement, reply: JournalReply) {
  clear(zone);
  const items = reply.items || [];
  if (!items.length) {
    zone.appendChild(h('div', { class: 'empty', text: tp('adm.journal_empty') }));
    return;
  }
  zone.appendChild(h('div', { class: 'card cx-journal' }, items.map((entry) => {
    const line = journalLine(entry);
    return h('div', { class: `decision cx-line${line.tone === 'warn' ? ' ko' : ''}` },
      h('div', { class: 'row' },
        h('span', { class: 'mono cx-time', text: when(entry.at) }),
        tag(line.label, line.tone),
        h('span', { class: 'cx-who', text: line.who })),
      line.details.length ? h('div', { class: 'meta' }, line.details.map((text) => h('span', { text }))) : null);
  })));
}
