import { appendAll, clear, h } from '../core/core-dom.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { readDuration } from './structure-edit-pure.ts';
import { choice, entry } from './structure-fields.ts';
import { documentName, openers, partyName, wakeupLabel } from './structure-model-pure.ts';
import type { Documents, Participant, Plan, PlanThread, Wakeup } from './structure-model-pure.ts';
import { field, head } from './structure-panel.ts';
import { sameParty } from './structure-plan-pure.ts';
import type { Party } from './structure-plan-pure.ts';
import type { ThreadChange } from './structure-thread-edit-pure.ts';

type Send = (change: ThreadChange) => void;

const removal = (name: string, label: string, onclick: () => void): HTMLElement =>
  h('button', { type: 'button', class: 'st-x', dataset: { field: name }, title: label, 'aria-label': label, text: '×', onclick });

function adder(name: string, label: string, options: readonly (readonly [string, string])[], pick: (value: string) => void): HTMLElement | null {
  if (!options.length) return null;
  const select = h('select', { class: 'st-entry', dataset: { field: name }, 'aria-label': label },
    h('option', { value: '', text: label }), options.map(([value, text]) => h('option', { value, text }))) as HTMLSelectElement;
  select.addEventListener('change', () => { if (select.value) pick(select.value); });
  return select;
}

function chips(name: string, items: readonly (readonly [string, () => void])[], more: HTMLElement | null): HTMLElement {
  return h('div', { class: 'st-line-of' },
    items.map(([text, remove], index) => h('span', { class: 'st-chip' }, text, removal(`${name}:${index}`, `${tp('structures.remove')} ${text}`, remove))),
    more);
}

const seatParty = (seat: string): Party => ({ party: 'seat', seat });
const partyIn = ({ party, seat }: Participant): Party => ({ party, ...(seat ? { seat } : {}) });

function candidates(plan: Plan, thread: PlanThread): [string, string][] {
  return plan.seats.filter((seat) => !thread.participants.some((participant) => participant.seat === seat.key))
    .map((seat) => [seat.key, seat.name]);
}

function wakeupForm(thread: PlanThread, temporary: boolean, plan: Plan, send: Send): HTMLElement | null {
  const present = thread.participants.filter((participant) => participant.party === 'seat' && participant.entry === 'present');
  if (!present.length) return null;
  const when = h('select', { class: 'st-entry', dataset: { field: 'wakeup_kind' }, 'aria-label': tp('structures.wakeup_kind') },
    (temporary ? ['after', 'every'] : ['every', 'at']).map((kind) => h('option', { value: kind, text: tp(`structures.wakeup_kind_${kind}`) }))) as HTMLSelectElement;
  when.value = temporary ? 'after' : 'every';
  const time = entry('wakeup_time', '', tp('structures.wakeup_time'), (text) => text);
  const who = h('select', { class: 'st-entry', dataset: { field: 'wakeup_seat' }, 'aria-label': tp('structures.wakeup_who') },
    present.map((participant) => h('option', { value: participant.seat, text: partyName(participant, plan) }))) as HTMLSelectElement;
  who.value = present[0]?.seat || '';
  const text = entry('wakeup_text', '', tp('structures.wakeup_text'), (typed) => typed);
  text.classList.add('st-grow');
  text.placeholder = tp('structures.wakeup_text');
  const add = (): void => {
    const clock = /^([01]?\d|2[0-3]):([0-5]\d)$/.exec(time.value.trim());
    const moment = when.value === 'at'
      ? clock && { at: `${clock[1]?.padStart(2, '0')}:${clock[2]}` }
      : readDuration(time.value) && { [when.value]: readDuration(time.value) };
    if (!moment || !text.value.trim()) return;
    send({ field: 'wakeup_add', value: { ...moment, seats: [who.value], text: text.value.trim() } as Wakeup });
  };
  return h('div', { class: 'st-wakeup-new' }, when, time, who, text,
    h('button', { type: 'button', class: 'btn small', dataset: { field: 'wakeup_add' }, text: tp('structures.wakeup_add'), onclick: add }));
}

function endFields(thread: PlanThread, temporary: boolean, plan: Plan, send: Send): HTMLElement {
  if (!temporary) return field(tp('structures.thread_end'), h('span', { text: tp('structures.end_never') }));
  const kind = thread.end.kind === 'after_answer' ? 'after_answer' : 'freely';
  const parties: Party[] = [...(thread.end.seats || []).map(seatParty), ...(thread.end.owner ? [{ party: 'owner' as const }] : [])];
  const options = thread.participants.filter((participant) => (participant.party === 'seat' || participant.party === 'owner')
    && !parties.some((party) => sameParty(party, participant)));
  return field(tp('structures.thread_end'),
    choice('end', [[tp('structures.end_freely'), 'freely'], [tp('structures.end_after'), 'after_answer']] as const, kind,
      (value) => send({ field: 'end', value })),
    kind === 'after_answer' ? chips('awaits',
      parties.map((party) => [partyName({ ...party, entry: 'present' }, plan), () => send({ field: 'awaits', party, value: false })] as const),
      adder('awaits_add', tp('structures.add_seat_or_you'), options.map((participant) => [participant.seat || 'owner', partyName(participant, plan)]),
        (value) => send({ field: 'awaits', party: value === 'owner' ? { party: 'owner' } : seatParty(value), value: true }))) : null,
    kind === 'after_answer' ? h('p', { class: 'st-note', text: tp('structures.answer_note') }) : null);
}

function presentRow(participant: Participant, index: number, plan: Plan, send: Send): HTMLElement {
  const party = partyIn(participant);
  const name = partyName(participant, plan);
  return h('li', {}, h('span', { text: name }), h('span', { class: 'st-line-of' },
    participant.party === 'owner' ? null : choice(`woken${index}`, [[tp('structures.yes'), true], [tp('structures.no'), false]] as const,
      participant.woken_by_all, (value) => send({ field: 'woken', party, value })),
    removal(`present:${index}`, `${tp('structures.remove')} ${name}`, () => send({ field: 'leaves', party }))));
}

export function paintThreadForm(panel: HTMLElement, thread: PlanThread, temporary: boolean, plan: Plan, send: Send, onRemove: () => void, onClose: () => void, documents: Documents = {}): void {
  clear(panel);
  const name = entry('name', thread.name, tp('structures.thread_name'), (typed) => {
    send({ field: 'name', value: typed });
    return typed.trim() || thread.name;
  });
  name.classList.add('st-grow');
  const goal = h('textarea', { class: 'st-entry', rows: '3', maxlength: '600', dataset: { field: 'goal' }, 'aria-label': tp('structures.goal') }) as HTMLTextAreaElement;
  goal.value = thread.goal || '';
  goal.addEventListener('change', () => send({ field: 'goal', value: goal.value }));
  const present = thread.participants.filter((participant) => participant.entry === 'present');
  const entering = thread.participants.filter((participant) => participant.entry === 'may_enter');
  const opening = openers(thread, plan);
  appendAll(panel, [
    head(tp('structures.thread'), onClose),
    field(tp('structures.goal'), name, goal),
    field(tp('structures.sort'), choice('temporary', [[tp('structures.stable'), false], [tp('structures.temporary'), true]] as const, temporary,
      (value) => send({ field: 'temporary', value }))),
    temporary ? field(tp('structures.opened_by'), chips('opener',
      opening.map((seat) => [seat.name, () => send({ field: 'opener', seat: seat.key, value: false })] as const),
      adder('opener_add', tp('structures.add_seat_short'),
        plan.seats.filter((seat) => !opening.some((held) => held.key === seat.key)).map((seat) => [seat.key, seat.name]),
        (seat) => send({ field: 'opener', seat, value: true })))) : null,
    field(tp('structures.woken_by_all'), h('ul', { class: 'st-answers' }, present.map((participant, index) => presentRow(participant, index, plan, send)))),
    field(tp('structures.may_enter'), chips('enters',
      entering.map((participant) => [partyName(participant, plan), () => send({ field: 'leaves', party: partyIn(participant) })] as const),
      adder('enters_add', tp('structures.add_seat_short'), candidates(plan, thread), (seat) => send({ field: 'enters', party: seatParty(seat) })))),
    h('hr'),
    field(tp('structures.wakeups_planned'),
      chips('wakeup', (thread.wakeups || []).map((wakeup, index) => [wakeupLabel(wakeup, plan), () => send({ field: 'wakeup_remove', index })] as const), null),
      wakeupForm(thread, temporary, plan, send)),
    field(tp('structures.documents_pinned'), h('span', { text: (thread.documents || []).map((key) => documentName(key, documents)).join(', ') || '—' })),
    endFields(thread, temporary, plan, send),
    h('button', { type: 'button', class: 'btn small danger', dataset: { field: 'remove' }, text: tp('structures.remove_thread'), onclick: onRemove }),
  ]);
}
