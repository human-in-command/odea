import { appendAll, clear, h } from '../core/core-dom.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import type { Crew, SeatedSession } from './structure-lists-pure.ts';
import type { Seat } from './structure-model-pure.ts';
import { field } from './structure-panel.ts';
import type { Running } from './structure-source.ts';
import { readyText, waitingTitle } from './structure-waiting-pure.ts';

export interface SeatActions {
  launch(): void;
  running(): Promise<Running[]>;
  place(session: number): Promise<string>;
  remove?: (session: number) => Promise<string>;
}

const SHOWN = 3;

const button = (act: string, text: string, onclick: () => void, extra = ''): HTMLButtonElement => h('button', {
  type: 'button', class: `btn small ${extra}`.trim(), dataset: { act }, text: tp(text), onclick,
}) as HTMLButtonElement;

const STATES: Record<string, string> = { busy: 'structures.state_busy', listening: 'structures.state_listening', unreachable: 'structures.state_unreachable',
  hibernated: 'structures.state_hibernated', inactive: 'structures.state_inactive', will_not_answer: 'structures.state_will_not_answer' };

const stateText = (state: string): string => (STATES[state] ? tp(STATES[state]) : '');

function seatedCard(session: SeatedSession, remove: SeatActions['remove'], note: HTMLElement): HTMLElement {
  const head = h('div', { class: 'st-card-head' }, h('strong', { text: session.display_name || session.code })) as HTMLElement;
  if (remove) {
    const acts = h('div', { class: 'st-card-acts' }) as HTMLElement;
    const clearNote = (): void => { note.textContent = ''; note.hidden = true; };
    const idle = (): void => {
      clear(acts);
      acts.appendChild(button('seat-unseat', 'structures.unseat', () => {
        clearNote();
        const confirm = button('seat-unseat-confirm', 'structures.remove', () => {
          confirm.disabled = true;
          cancel.disabled = true;
          clearNote();
          void remove(session.id).then((why) => {
            if (!why) return;
            note.textContent = why;
            note.hidden = false;
            confirm.disabled = false;
            cancel.disabled = false;
          });
        });
        const cancel = button('seat-unseat-cancel', 'common.cancel', () => {
          clearNote();
          idle();
        });
        clear(acts);
        appendAll(acts, [confirm, cancel]);
      }));
    };
    idle();
    head.appendChild(acts);
  }
  const meta = [session.repo, session.machine, stateText(session.state)].filter(Boolean).join(' · ');
  return h('li', { class: 'st-card' }, head, meta ? h('p', { class: 'st-meta', text: meta }) : null) as HTMLElement;
}

function seatedBlock(seated: readonly SeatedSession[], remove: SeatActions['remove']): HTMLElement | null {
  if (!seated.length) return null;
  const box = h('div', { class: 'st-field st-seated' }) as HTMLElement;
  const note = h('p', { class: 'st-note', role: 'status', hidden: true }) as HTMLElement;
  let expanded = false;
  const paint = (): void => {
    const visible = expanded ? seated : seated.slice(0, SHOWN);
    const hidden = seated.length - visible.length;
    clear(box);
    appendAll(box, [
      h('ul', { class: 'st-list' }, visible.map((session) => seatedCard(session, remove, note))),
      hidden > 0 ? h('button', {
        type: 'button', class: 'btn small', dataset: { act: 'seat-more' }, text: tn('structures.see_more', hidden),
        onclick: () => { expanded = true; paint(); },
      }) : null,
      note,
    ]);
  };
  paint();
  return box;
}

export function crewField(crew: Crew, ...content: (Node | null)[]): HTMLElement {
  return h('div', {}, field(tp('structures.in_crew', { name: crew.name }), ...content), h('hr')) as HTMLElement;
}

export function crewSeat(crew: Crew, seat: Seat, actions: SeatActions): HTMLElement {
  const inPlace = crew.holders?.[seat.key] || 0;
  const full = typeof seat.held_by === 'number' && inPlace >= seat.held_by;
  const closedSeat = full && crew.mode === 'block';
  const warning = closedSeat ? 'structures.seat_full' : 'structures.seat_full_over';
  const line = tn('structures.in_place', inPlace);
  const count = typeof seat.held_by === 'number' ? tp('structures.held_of', { held: line, most: seat.held_by }) : tp('structures.held_unlimited', { held: line });
  const body = h('div', { class: 'st-field' }) as HTMLElement;
  const closed = (): void => {
    const launch = button('seat-launch', 'structures.launch_agent', actions.launch, closedSeat ? '' : 'primary');
    const place = button('seat-place', 'structures.place_running', () => void choosing());
    launch.disabled = closedSeat;
    place.disabled = closedSeat;
    clear(body);
    appendAll(body, [h('div', { class: 'st-card-acts' }, launch, place), full ? h('p', { class: 'st-note', text: tp(warning) }) : null]);
  };
  const choosing = async (): Promise<void> => {
    const note = h('p', { class: 'st-note', role: 'status' }) as HTMLElement;
    const cancel = button('seat-cancel', 'common.cancel', closed);
    let running: Running[];
    try {
      running = await actions.running();
    } catch {
      note.textContent = tp('structures.problem_failed');
      clear(body);
      appendAll(body, [note, cancel]);
      return;
    }
    clear(body);
    appendAll(body, [
      h('p', { class: 'st-note', text: tp(running.length ? 'structures.which_agent' : 'structures.no_running') }),
      h('ul', { class: 'st-list' }, running.map((found) => {
        const pick = button('seat-pick', 'structures.place', () => {
          pick.disabled = true;
          note.textContent = '';
          void actions.place(found.id).then((why) => {
            note.textContent = why;
            pick.disabled = false;
          });
        });
        return h('li', { class: 'st-card' }, h('div', { class: 'st-card-head' }, h('strong', { text: found.name }), pick),
          h('p', { class: 'st-meta', text: [found.repo, found.machine, stateText(found.state)].filter(Boolean).join(' · ') }));
      })),
      note, cancel,
    ]);
  };
  closed();
  const awaited = crew.waiting_change?.seats?.find((held) => held.seat === seat.key);
  const waiting = awaited && crew.waiting_change ? h('p', { class: 'st-note', text: `${waitingTitle(crew.waiting_change)} · ${readyText(awaited)}` }) : null;
  return crewField(crew, h('p', { text: count }), waiting, seatedBlock(crew.seated?.[seat.key] || [], actions.remove), body);
}
