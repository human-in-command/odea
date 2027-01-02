import { appendAll, clear, h } from '../core/core-dom.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { REQUESTERS, readCount, readDuration } from './structure-edit-pure.ts';
import type { Requester, SeatChange } from './structure-edit-pure.ts';
import { adder, chips, choice, entry, removal } from './structure-fields.ts';
import { LEVELS, duration, opensToOutside } from './structure-model-pure.ts';
import type { Level, Plan, Seat } from './structure-model-pure.ts';
import { field, head } from './structure-panel.ts';

type Send = (change: SeatChange) => void;

function counter(name: 'reinforce_at' | 'sessions_under', seat: Seat, least: number, label: string, send: Send): HTMLInputElement {
  return entry(name, seat[name] === undefined ? '' : String(seat[name]), label, (text) => {
    const count = readCount(text, least);
    send({ field: name, value: count });
    return count === undefined ? '' : String(count);
  });
}

function levelSelect(name: 'lowest' | 'highest', current: Level | '', send: Send): HTMLElement {
  const values: (Level | '')[] = name === 'lowest' ? ['', ...LEVELS] : [...LEVELS];
  const select = h('select', { class: 'st-entry', dataset: { field: name }, 'aria-label': tp(`structures.level_${name}`) },
    values.map((level) => h('option', { value: level, selected: level === current, text: level ? tp(`structures.level_${level}`) : tp('structures.none') }))) as HTMLSelectElement;
  select.addEventListener('change', () => send({ field: name, value: select.value as Level }));
  return h('label', {}, tp(`structures.level_${name}`), select);
}

function heldBy(seat: Seat, send: Send): HTMLElement {
  const mode = seat.held_by === 'unlimited' ? 'unlimited' : seat.held_by === 1 ? 'one' : 'most';
  const most = typeof seat.held_by === 'number' && seat.held_by > 1 ? seat.held_by : 2;
  const values = { one: 1, most, unlimited: 'unlimited' } as const;
  return h('div', { class: 'st-line-of st-tight' },
    choice('held_by', [[tp('structures.held_one'), 'one'], [tp('structures.held_most'), 'most'], [tp('structures.unlimited'), 'unlimited']] as const,
      mode, (next) => send({ field: 'held_by', value: values[next] })),
    mode === 'most' ? entry('held_by', String(most), tp('structures.held_by'), (text) => {
      const count = readCount(text, 2) ?? most;
      send({ field: 'held_by', value: count });
      return String(count);
    }) : null);
}

function opens(seat: Seat, send: Send): HTMLElement {
  const total = seat.opens_threads?.total ?? 'unlimited';
  const mode = total === 'unlimited' ? 'unlimited' : total === 0 ? 'never' : 'most';
  const most = typeof total === 'number' && total > 0 ? total : 1;
  const values = { never: 0, most, unlimited: 'unlimited' } as const;
  return h('div', { class: 'st-line-of st-tight' },
    choice('opens', [[tp('structures.opens_never'), 'never'], [tp('structures.opens_at_most'), 'most'], [tp('structures.unlimited'), 'unlimited']] as const,
      mode, (next) => send({ field: 'opens', value: values[next] })),
    mode === 'most' ? entry('opens', String(most), tp('structures.opens_threads'), (text) => {
      const count = readCount(text, 1) ?? most;
      send({ field: 'opens', value: count });
      return String(count);
    }) : null);
}

function aboveSelect(seat: Seat, plan: Plan, send: Send): HTMLElement {
  const options = [['', tp('structures.party_owner')], ...plan.seats.filter((other) => other.key !== seat.key).map((other) => [other.key, other.name])];
  const select = h('select', { class: 'st-entry st-grow', dataset: { field: 'above' }, 'aria-label': tp('structures.above') },
    options.map(([value, text]) => h('option', { value, selected: value === (seat.above || ''), text }))) as HTMLSelectElement;
  select.value = seat.above || '';
  select.addEventListener('change', () => send({ field: 'above', value: select.value }));
  return select;
}

function temporaryRows(seat: Seat, plan: Plan, send: Send): unknown[] {
  const opened = seat.opens_threads?.templates || [];
  const requesting = seat.opens_threads?.on_request_of || [];
  if (seat.opens_threads?.total === 0 && !opened.length && !requesting.length) return [];
  const templates = plan.templates || [];
  const nameOf = (key: string): string => templates.find((thread) => thread.key === key)?.name || key;
  const requesterName = (requester: Requester): string => tp(`structures.party_${requester}`);
  return [
    opened.map(({ template, at_most }, index) => {
      const label = `${tp('structures.at_most')} ${nameOf(template)}`;
      const count = entry(`at_most:${index}`, at_most === undefined ? '' : String(at_most), label, (text) => {
        const read = readCount(text, 1);
        send({ field: 'at_most', template, value: read });
        return read === undefined ? '' : String(read);
      });
      count.placeholder = tp('structures.unlimited');
      return h('div', { class: 'st-line-of st-tight st-temporary' }, h('span', { class: 'st-grow', text: nameOf(template) }),
        h('span', { text: tp('structures.at_most') }), count,
        removal(`temporary:${index}`, `${tp('structures.remove')} ${nameOf(template)}`, () => send({ field: 'temporary', template, value: false })));
    }),
    adder('temporary_add', tp('structures.add_temporary'),
      templates.filter((thread) => !opened.some((held) => held.template === thread.key)).map((thread) => [thread.key, thread.name]),
      (template) => send({ field: 'temporary', template, value: true })),
    h('p', { class: 'st-note', text: tp('structures.who_asks') }),
    chips('requester', requesting.map((requester) => [requesterName(requester), () => send({ field: 'requester', requester, value: false })] as const),
      adder('requester_add', tp('structures.add'), REQUESTERS.filter((requester) => !requesting.includes(requester))
        .map((requester) => [requester, requesterName(requester)]), (requester) => send({ field: 'requester', requester: requester as Requester, value: true }))),
    opensToOutside(seat, plan) ? h('p', { class: 'st-note', text: tp('structures.outside_writes') }) : null,
  ];
}

export function paintSeatForm(panel: HTMLElement, seat: Seat, send: Send, onRemove: (() => void) | null, onClose: () => void, plan: Plan,
  inCrew: HTMLElement | null = null): void {
  clear(panel);
  const brief = h('textarea', { class: 'st-entry', rows: '4', maxlength: '1500', dataset: { field: 'brief' }, 'aria-label': tp('structures.brief') }) as HTMLTextAreaElement;
  brief.value = seat.brief || '';
  brief.addEventListener('change', () => send({ field: 'brief', value: brief.value }));
  let within = seat.answer_within;
  const name = entry('name', seat.name, tp('structures.seat_name'), (typed) => {
    send({ field: 'name', value: typed });
    return typed.trim() || seat.name;
  });
  name.classList.add('st-grow');
  appendAll(panel, [
    head(seat.name, onClose),
    inCrew,
    field(tp('structures.seat_name'), name),
    field(tp('structures.above'), aboveSelect(seat, plan, send)),
    field(tp('structures.brief'), brief, h('p', { class: 'st-note', text: tp('structures.brief_note') })),
    field(tp('structures.level'), h('div', { class: 'st-line-of' },
      levelSelect('lowest', seat.levels.lowest || '', send), levelSelect('highest', seat.levels.highest, send))),
    field(tp('structures.held_by'), heldBy(seat, send)),
    seat.held_by === 1 ? null : field(tp('structures.boost_optional'), h('div', { class: 'st-line-of' },
      tp('structures.boost_before'), counter('reinforce_at', seat, 1, tp('structures.boost_optional'), send), tp('structures.boost_after'))),
    h('hr'),
    field(tp('structures.opens_threads'), opens(seat, send), temporaryRows(seat, plan, send)),
    h('div', { class: 'st-line-of' }, tp('structures.under_before'),
      counter('sessions_under', seat, 0, tp('structures.cell_under'), send), tp('structures.under_after')),
    h('div', { class: 'st-line-of' }, tp('structures.asks_you'),
      choice('questions', [[tp('structures.yes'), true], [tp('structures.no'), false]] as const, seat.questions_owner,
        (value) => send({ field: 'questions_owner', value }))),
    h('div', { class: 'st-line-of' }, tp('structures.within_before'),
      entry('answer_within', duration(within), tp('structures.cell_answer'), (text) => {
        const read = readDuration(text);
        if (read) {
          within = read;
          send({ field: 'answer_within', value: read });
        }
        return duration(within);
      }), tp('structures.within_after')),
    field(tp('structures.cell_end'), choice('sessions_end',
      [[tp('structures.ends_stopped'), 'when_stopped'], [tp('structures.ends_delivered'), 'when_delivered']] as const, seat.sessions_end,
      (value) => send({ field: 'sessions_end', value }))),
    h('button', { type: 'button', class: 'btn small danger', dataset: { field: 'remove' }, disabled: !onRemove, text: tp('structures.remove_seat'),
      title: onRemove ? '' : tp('structures.remove_top'), onclick: () => onRemove?.() }),
  ]);
}
