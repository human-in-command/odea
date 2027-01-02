import { appendAll, clear, h } from '../core/core-dom.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { LEVELS, closing, counted, duration, levelRange, limitText, occupancy, seatFacts, wokenParts } from './structure-model-pure.ts';
import type { LoadBadge } from './structure-figures-pure.ts';
import type { Plan, PlanThread, Seat } from './structure-model-pure.ts';
import type { ZoomLevel } from './structure-zoom-pure.ts';

const PIPS_MOST = 8;

export function gauge(seat: Seat): HTMLElement {
  const range = levelRange(seat.levels);
  const title = tp('structures.level_is', { level: range.text });
  return h('div', { class: 'st-gauge', title, role: 'img', 'aria-label': title },
    h('span', { class: 'st-bars' }, LEVELS.map((_, index) => h('i', { class: index >= range.from && index <= range.to ? 'in' : '' }))),
    range.text);
}

function pips(seat: Seat, holders?: Record<string, number>): HTMLElement | null {
  if (!holders || seat.held_by === 'unlimited' || seat.held_by > PIPS_MOST) return null;
  const held = holders[seat.key] || 0;
  return h('span', { class: 'st-pips', 'aria-hidden': 'true' },
    Array.from({ length: seat.held_by }, (_, index) => h('i', { class: index < held ? 'full' : '' })));
}

function cell(label: string, value: string, wide = false): HTMLElement {
  return h('div', { class: wide ? 'st-wide' : '' }, h('small', { text: label }), h('span', { text: value }));
}

export function cells(seat: Seat, holders?: Record<string, number>): HTMLElement {
  const facts = new Map(seatFacts(seat).map((fact) => [fact.id, fact]));
  const value = (id: 'threads' | 'questions'): string => facts.get(id)?.short || '';
  return h('div', { class: 'st-cells' },
    cell(tp('structures.agents'), occupancy(seat, holders)),
    cell(tp('structures.cell_boost'), seat.reinforce_at === undefined ? '—' : tp('structures.from_count', { count: seat.reinforce_at })),
    cell(tp('structures.cell_answer'), duration(seat.answer_within)),
    cell(tp('structures.cell_threads'), value('threads')),
    cell(tp('structures.cell_under'), limitText(seat.sessions_under)),
    cell(tp('structures.cell_questions'), value('questions')),
    cell(tp('structures.cell_end'), tp(seat.sessions_end === 'when_delivered' ? 'structures.cell_delivered' : 'structures.ends_stopped'), true));
}

export function paintSeat(box: HTMLElement, seat: Seat, level: ZoomLevel, holders?: Record<string, number>, load?: LoadBadge | null): void {
  clear(box);
  if (level === 'far') {
    appendAll(box, [h('b', { class: 'st-name', text: seat.name }), h('strong', { text: occupancy(seat, holders) })]);
    return;
  }
  const head = h('div', { class: 'st-head' }, h('b', { class: 'st-name', text: seat.name }), pips(seat, holders));
  const brief = h('div', { class: 'st-brief', text: seat.brief || '' });
  const boost = seat.reinforce_at === undefined ? null : seat.reinforce_at;
  const pill = load ? h('span', { class: load.strong ? 'st-load st-strong' : 'st-load', text: load.text }) : null;
  if (level === 'near') {
    appendAll(box, [head, gauge(seat), brief, pill, cells(seat, holders)]);
    return;
  }
  appendAll(box, [head, gauge(seat),
    h('div', { class: 'st-occ' }, h('strong', { text: occupancy(seat, holders) }),
      h('small', { text: tp(holders ? 'structures.agents' : 'structures.agents_most') }),
      boost === null ? null : h('em', { title: tp('structures.boost_full', { count: boost }), text: tp('structures.boost', { count: boost }) })),
    brief,
    pill,
    h('div', { class: 'st-facts' }, seatFacts(seat).map((fact) => h('span', { class: `st-f-${fact.icon}`, title: fact.full, 'aria-label': fact.full, text: fact.short })))]);
}

export function paintThread(pill: HTMLElement, thread: PlanThread, temporary: boolean, level: ZoomLevel, plan: Plan): void {
  clear(pill);
  pill.title = thread.goal ? `${thread.name} — ${thread.goal}` : thread.name;
  appendAll(pill, [h('b', { class: 'st-name', text: thread.name })]);
  if (level === 'far') return;
  const wake = wokenParts(thread, plan);
  const kind = tp(temporary ? 'structures.temporary' : 'structures.standing');
  const wakeups = thread.wakeups?.length || 0;
  const documents = thread.documents?.length || 0;
  const sign = (id: string, short: string, full: string): HTMLElement => h('span', { class: `st-f-${id}`, title: full, 'aria-label': full, text: short });
  const wakeSign = (w: NonNullable<typeof wake>): HTMLElement => h('span', { class: 'st-f-wake', title: w.full, 'aria-label': w.full },
    h('span', { class: 'st-wake-name', text: w.first }),
    w.more ? h('span', { class: 'st-wake-more', text: w.more }) : null);
  const end = closing(thread, plan);
  appendAll(pill, level === 'near'
    ? [thread.goal ? h('span', { class: 'st-goal', text: thread.goal }) : null,
      h('span', { class: 'st-signs' }, h('span', { text: kind }), h('span', { text: counted('documents', documents) }), h('span', { text: counted('wakeups', wakeups) })),
      wake ? h('span', { class: 'st-signs' }, h('span', { title: wake.full, text: tp('structures.message_wakes', { names: wake.short }) })) : null]
    : [h('span', { class: 'st-signs' },
      sign(temporary ? 'temporary' : 'standing', kind, kind),
      wakeups ? sign('wakeups', String(wakeups), counted('wakeups', wakeups)) : null,
      documents ? sign('documents', String(documents), counted('documents', documents)) : null,
      wake ? wakeSign(wake) : null)]);
  if (end) appendAll(pill, [h('span', { class: 'st-signs' }, h('span', { class: 'st-end', title: end, text: end }))]);
}
