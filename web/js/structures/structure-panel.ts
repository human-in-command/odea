import { appendAll, clear, h } from '../core/core-dom.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { gauge } from './structure-card.ts';
import { levelRange, occupancy, openers, partyName, seatFacts, wakeupLabel } from './structure-model-pure.ts';
import type { Plan, PlanThread, Seat } from './structure-model-pure.ts';

export function field(label: string, ...content: unknown[]): HTMLElement {
  return h('div', { class: 'st-field' }, h('b', { text: label }), content);
}

export function head(title: string, onClose: () => void): HTMLElement {
  return h('div', { class: 'st-panel-head' },
    h('h2', { text: title }),
    h('button', { class: 'st-close', type: 'button', title: tp('common.close'), 'aria-label': tp('common.close'), text: '×', onclick: onClose }));
}

const chips = (values: readonly string[]): HTMLElement => (values.length
  ? h('ul', { class: 'st-chips' }, values.map((text) => h('li', { text })))
  : h('span', { class: 'st-note', text: '—' }));

function endText(thread: PlanThread, plan: Plan): string {
  if (thread.end.kind !== 'after_answer') return tp(`structures.end_${thread.end.kind}`);
  const names = (thread.end.seats || []).map((seat) => partyName({ party: 'seat', seat, entry: 'present' }, plan));
  if (thread.end.owner) names.push(tp('structures.party_owner'));
  return tp('structures.end_after_answer', { names: names.join(', ') });
}

export function paintThreadPanel(panel: HTMLElement, thread: PlanThread, temporary: boolean, plan: Plan, onClose: () => void): void {
  clear(panel);
  const present = thread.participants.filter((participant) => participant.entry === 'present' && participant.party !== 'owner');
  const entering = thread.participants.filter((participant) => participant.entry === 'may_enter');
  const wakeups = thread.wakeups || [];
  appendAll(panel, [
    head(tp('structures.thread'), onClose),
    field(tp('structures.goal'), h('p', { class: 'st-brief-full', text: thread.name }),
      thread.goal ? h('p', { class: 'st-brief-full', text: thread.goal }) : null),
    field(tp('structures.sort'), h('span', { text: tp(temporary ? 'structures.temporary' : 'structures.standing') })),
    temporary ? field(tp('structures.opened_by'), chips(openers(thread, plan))) : null,
    field(tp('structures.woken_by_all'), h('ul', { class: 'st-answers' }, present.map((participant) => h('li', {},
      h('span', { text: partyName(participant, plan) }),
      h('b', { text: tp(participant.woken_by_all ? 'structures.yes' : 'structures.no') }))))),
    field(tp('structures.may_enter'), chips(entering.map((participant) => partyName(participant, plan)))),
    h('hr'),
    field(tp('structures.wakeups_planned'), wakeups.length
      ? h('ul', { class: 'st-rules' }, wakeups.map((wakeup) => h('li', {},
        h('b', { text: wakeupLabel(wakeup, plan) }), h('p', { class: 'st-note', text: wakeup.text }))))
      : chips([])),
    field(tp('structures.documents_pinned'), chips(thread.documents || [])),
    field(tp('structures.thread_end'), h('span', { text: endText(thread, plan) }),
      thread.end.kind === 'after_answer' ? h('p', { class: 'st-note', text: tp('structures.answer_note') }) : null),
  ]);
}

export function paintPanel(panel: HTMLElement, seat: Seat, holders: Record<string, number> | undefined, onClose: () => void): void {
  clear(panel);
  const requesters = (seat.opens_threads?.on_request_of || []).map((party) => tp(`structures.party_${party}`));
  const range = levelRange(seat.levels);
  appendAll(panel, [
    head(seat.name, onClose),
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
