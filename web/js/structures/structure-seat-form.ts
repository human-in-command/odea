import { appendAll, clear, h } from '../core/core-dom.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { readCount, readDuration } from './structure-edit-pure.ts';
import type { SeatChange } from './structure-edit-pure.ts';
import { LEVELS, duration } from './structure-model-pure.ts';
import type { Level, Seat } from './structure-model-pure.ts';
import { field, head } from './structure-panel.ts';

type Send = (change: SeatChange) => void;

function choice<Value>(name: string, options: readonly (readonly [string, Value])[], current: Value, pick: (value: Value) => void): HTMLElement {
  return h('div', { class: 'seg' }, options.map(([text, value], index) => h('button', {
    type: 'button', text, class: value === current ? 'on' : '', 'aria-pressed': String(value === current),
    dataset: { field: `${name}:${index}` }, onclick: () => pick(value),
  })));
}

function entry(name: string, value: string, label: string, take: (text: string) => string): HTMLInputElement {
  const input = h('input', { class: 'st-entry', type: 'text', value, dataset: { field: name }, 'aria-label': label }) as HTMLInputElement;
  input.addEventListener('change', () => { input.value = take(input.value); });
  return input;
}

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
  return h('div', { class: 'st-line-of' },
    choice('held_by', [[tp('structures.held_one'), 'one'], [tp('structures.held_most'), 'most'], [tp('structures.unlimited'), 'unlimited']] as const,
      mode, (next) => send({ field: 'held_by', value: values[next] })),
    mode === 'most' ? entry('held_by', String(most), tp('structures.held_by'), (text) => {
      const count = readCount(text, 2) ?? most;
      send({ field: 'held_by', value: count });
      return String(count);
    }) : null);
}

function opens(seat: Seat, send: Send): HTMLElement {
  const total = seat.opens_threads?.total ?? 0;
  const mode = total === 'unlimited' ? 'unlimited' : total === 0 ? 'never' : 'most';
  const most = typeof total === 'number' && total > 0 ? total : 1;
  const values = { never: 0, most, unlimited: 'unlimited' } as const;
  return h('div', { class: 'st-line-of' }, tp('structures.opens_threads'),
    choice('opens', [[tp('structures.opens_never'), 'never'], [tp('structures.opens_at_most'), 'most'], [tp('structures.unlimited'), 'unlimited']] as const,
      mode, (next) => send({ field: 'opens', value: values[next] })),
    mode === 'most' ? entry('opens', String(most), tp('structures.opens_threads'), (text) => {
      const count = readCount(text, 1) ?? most;
      send({ field: 'opens', value: count });
      return String(count);
    }) : null);
}

export function paintSeatForm(panel: HTMLElement, seat: Seat, send: Send, onClose: () => void): void {
  clear(panel);
  const brief = h('textarea', { class: 'st-entry', rows: '4', maxlength: '1500', dataset: { field: 'brief' }, 'aria-label': tp('structures.brief') }) as HTMLTextAreaElement;
  brief.value = seat.brief || '';
  brief.addEventListener('change', () => send({ field: 'brief', value: brief.value }));
  let within = seat.answer_within;
  appendAll(panel, [
    head(seat.name, onClose),
    field(tp('structures.brief'), brief, h('p', { class: 'st-note', text: tp('structures.brief_note') })),
    field(tp('structures.level'), h('div', { class: 'st-line-of' },
      levelSelect('lowest', seat.levels.lowest || '', send), levelSelect('highest', seat.levels.highest, send))),
    field(tp('structures.held_by'), heldBy(seat, send)),
    seat.held_by === 1 ? null : field(tp('structures.boost_optional'), h('div', { class: 'st-line-of' },
      tp('structures.boost_before'), counter('reinforce_at', seat, 1, tp('structures.boost_optional'), send), tp('structures.boost_after'))),
    h('hr'),
    opens(seat, send),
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
  ]);
}
