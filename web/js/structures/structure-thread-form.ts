import { appendAll, clear, h } from '../core/core-dom.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { readDuration } from './structure-edit-pure.ts';
import { adder, chips, choice, entry, removal, toggles } from './structure-fields.ts';
import { WEEKDAYS, documentName, openers, partyName, wakeupLabel } from './structure-model-pure.ts';
import type { Documents, Participant, Plan, PlanThread, Wakeup } from './structure-model-pure.ts';
import { field, head } from './structure-panel.ts';
import { partyOf, sameParty } from './structure-plan-pure.ts';
import type { Party } from './structure-plan-pure.ts';
import type { Pinnable } from './structure-source.ts';
import type { ThreadChange } from './structure-thread-edit-pure.ts';

type Send = (change: ThreadChange) => void;

const OUTSIDERS = ['owner', 'owner_agents', 'outside'] as const;

const seatParty = (seat: string): Party => ({ party: 'seat', seat });
const partyIn = ({ party, seat }: Participant): Party => ({ party, ...(seat ? { seat } : {}) });

function absent(plan: Plan, thread: PlanThread): [string, string][] {
  const parties: Party[] = [...plan.seats.map((seat) => seatParty(seat.key)), ...OUTSIDERS.map((party) => ({ party }))];
  return parties.filter((party) => !thread.participants.some((participant) => sameParty(participant, party)))
    .map((party) => [party.seat ? `seat:${party.seat}` : party.party, partyName({ ...party, entry: 'present' }, plan)]);
}

function expandable(existing: HTMLElement | null, openField: string, editor: ((close: () => void) => HTMLElement) | null): HTMLElement {
  const host = h('div', { class: 'st-field' }) as HTMLElement;
  const current = existing || h('span', { class: 'st-note', text: tp('structures.none') });
  if (!editor) {
    host.appendChild(current);
    return host;
  }
  const open = h('button', { type: 'button', class: 'btn small', dataset: { field: openField }, text: tp('structures.add') });
  const closed = existing ? h('div', { class: 'st-line-of' }, open) : h('div', { class: 'st-line-of' }, current, open);
  const paintClosed = (): void => {
    clear(host);
    if (existing) host.appendChild(existing);
    host.appendChild(closed);
  };
  open.addEventListener('click', () => {
    clear(host);
    host.appendChild(current);
    host.appendChild(editor(paintClosed));
  });
  paintClosed();
  return host;
}

function wakeupForm(present: readonly Participant[], temporary: boolean, plan: Plan, send: Send, onCancel: () => void): HTMLElement {
  const when = h('select', { class: 'st-entry', dataset: { field: 'wakeup_kind' }, 'aria-label': tp('structures.wakeup_kind') },
    (temporary ? ['after', 'every'] : ['every', 'at']).map((kind) => h('option', { value: kind,
      text: tp(kind === 'at' ? 'structures.wakeup_fixed' : `structures.wakeup_kind_${kind}`) }))) as HTMLSelectElement;
  when.value = temporary ? 'after' : 'every';
  const time = entry('wakeup_time', '', tp('structures.wakeup_time'), (text) => text);
  const days = new Set<string>(WEEKDAYS);
  const weekly = h('div', { class: 'st-field', hidden: true }, h('span', { class: 'st-note', text: tp('structures.which_days') }),
    toggles('wakeup_day', WEEKDAYS.map((day) => [day, tp(`structures.day_short_${day}`)]), days)) as HTMLElement;
  when.addEventListener('change', () => { weekly.hidden = when.value !== 'at'; });
  const who = new Set<string>(present[0]?.seat ? [present[0].seat] : []);
  const woken = toggles('wakeup_seat', present.map((participant) => [participant.seat || '', partyName(participant, plan)]), who);
  const text = entry('wakeup_text', '', tp('structures.wakeup_text'), (typed) => typed);
  text.classList.add('st-grow');
  text.placeholder = tp('structures.wakeup_text');
  const add = (): void => {
    const clock = /^([01]?\d|2[0-3]):([0-5]\d)$/.exec(time.value.trim());
    const delay = readDuration(time.value);
    const moment = when.value === 'at'
      ? clock && days.size > 0 && { at: `${clock[1]?.padStart(2, '0')}:${clock[2]}`, days: WEEKDAYS.filter((day) => days.has(day)) }
      : delay && { [when.value]: delay };
    const seats = present.map((participant) => participant.seat || '').filter((seat) => who.has(seat));
    if (!moment || !seats.length || !text.value.trim()) return;
    onCancel();
    send({ field: 'wakeup_add', value: { ...moment, seats, text: text.value.trim() } as Wakeup });
  };
  return h('div', { class: 'st-wakeup-new' }, when, time, weekly,
    h('span', { class: 'st-note', text: tp('structures.whom_to_wake') }), woken, text,
    h('div', { class: 'st-line-of' },
      h('button', { type: 'button', class: 'btn small', dataset: { field: 'wakeup_add' }, text: tp('structures.wakeup_add'), onclick: add }),
      h('button', { type: 'button', class: 'btn small', dataset: { field: 'wakeup_cancel' }, text: tp('common.cancel'), onclick: onCancel }))) as HTMLElement;
}

function wakeupsSection(thread: PlanThread, temporary: boolean, plan: Plan, send: Send): HTMLElement {
  const present = thread.participants.filter((participant) => participant.party === 'seat' && participant.entry === 'present');
  const wakeups = thread.wakeups || [];
  const existing = wakeups.length
    ? chips('wakeup', wakeups.map((wakeup, index) => [wakeupLabel(wakeup, plan), () => send({ field: 'wakeup_remove', index })] as const), null)
    : null;
  return expandable(existing, 'wakeup_open', present.length ? (close) => wakeupForm(present, temporary, plan, send, close) : null);
}

function pinned(thread: PlanThread, documents: Documents, library: readonly Pinnable[], send: Send, pin: (found: Pinnable) => void): HTMLElement {
  const keys = thread.documents || [];
  const taken = new Set(keys.map((key) => documents[key]?.id));
  const available = library.filter((found) => !taken.has(found.id));
  const existing = keys.length
    ? chips('unpin', keys.map((key) => [documentName(key, documents), () => send({ field: 'unpin', document: key })] as const), null)
    : null;
  return expandable(existing, 'pin_open', available.length ? (close) => h('div', { class: 'st-line-of' },
    adder('pin_add', tp('structures.pin_document'), available.map((found) => [String(found.id), found.title]), (value) => {
      const found = library.find((candidate) => String(candidate.id) === value);
      if (!found) return;
      close();
      pin(found);
    }),
    h('button', { type: 'button', class: 'btn small', dataset: { field: 'pin_cancel' }, text: tp('common.cancel'), onclick: close })) : null);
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

export function paintThreadForm(panel: HTMLElement, thread: PlanThread, temporary: boolean, plan: Plan, send: Send, onRemove: () => void, onClose: () => void,
  documents: Documents, library: readonly Pinnable[], pin: (found: Pinnable) => void): void {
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
    field(tp('structures.woken_by_all'), h('ul', { class: 'st-answers' }, present.map((participant, index) => presentRow(participant, index, plan, send))),
      adder('joins_add', tp('structures.add_participant'), absent(plan, thread), (node) => {
        const party = partyOf(node);
        if (party) send({ field: 'joins', party });
      })),
    field(tp('structures.may_enter'), chips('enters',
      entering.map((participant) => [partyName(participant, plan), () => send({ field: 'leaves', party: partyIn(participant) })] as const),
      adder('enters_add', tp('structures.add_seat_short'), absent(plan, thread), (node) => {
        const party = partyOf(node);
        if (party) send({ field: 'enters', party });
      }))),
    h('hr'),
    field(tp('structures.wakeups_planned'), wakeupsSection(thread, temporary, plan, send)),
    field(tp('structures.documents_pinned'), pinned(thread, documents, library, send, pin)),
    endFields(thread, temporary, plan, send),
    h('button', { type: 'button', class: 'btn small danger', dataset: { field: 'remove' }, text: tp('structures.remove_thread'), onclick: onRemove }),
  ]);
}
