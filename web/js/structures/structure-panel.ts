import { appendAll, clear, h } from '../core/core-dom.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { gauge } from './structure-card.ts';
import { levelRange, occupancy, seatFacts } from './structure-model-pure.ts';
import type { Seat } from './structure-model-pure.ts';

function field(label: string, ...content: unknown[]): HTMLElement {
  return h('div', { class: 'st-field' }, h('b', { text: label }), content);
}

export function paintPanel(panel: HTMLElement, seat: Seat, holders: Record<string, number> | undefined, onClose: () => void): void {
  clear(panel);
  const requesters = (seat.opens_threads?.on_request_of || []).map((party) => tp(`structures.party_${party}`));
  const range = levelRange(seat.levels);
  appendAll(panel, [
    h('div', { class: 'st-panel-head' },
      h('h2', { text: seat.name }),
      h('button', { class: 'st-close', type: 'button', title: tp('common.close'), 'aria-label': tp('common.close'), text: '×', onclick: onClose })),
    field(tp('structures.brief'), h('p', { class: 'st-brief-full', text: seat.brief || '—' }), h('p', { class: 'st-note', text: tp('structures.brief_note') })),
    field(tp('structures.level'), gauge(seat), h('span', { class: 'st-note', text: range.text })),
    field(tp('structures.held_by'), h('span', { text: occupancy(seat, holders) })),
    field(tp('structures.cell_boost'), h('span', {
      text: seat.reinforce_at === undefined ? tp('structures.boost_none') : tp('structures.boost_full', { count: seat.reinforce_at }),
    })),
    h('hr'),
    h('ul', { class: 'st-rules' },
      seatFacts(seat).map((fact) => h('li', { text: fact.full })),
      requesters.length ? h('li', { text: tp('structures.opens_for', { names: requesters.join(', ') }) }) : null),
  ]);
}
