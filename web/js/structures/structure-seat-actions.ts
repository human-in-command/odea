import { clear, h } from '../core/core-dom.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { openSeatLaunch } from '../participants/participant-picker.ts';
import { flawOf } from './structure-acts.ts';
import type { Crew } from './structure-lists-pure.ts';
import type { Seat } from './structure-model-pure.ts';
import { crewField, crewSeat, type SeatActions } from './structure-seat-crew.ts';
import { type Loaded, source } from './structure-source.ts';

const followedPlans = new Map<string, readonly Seat[]>();

export function seatOfCrew(view: Loaded, unsaved: boolean, crew: Crew, drawn: Seat, filled: () => Promise<void>, canRemove = true): HTMLElement {
  const box = h('div', {}) as HTMLElement;
  const paint = (seats: readonly Seat[]): void => {
    const seat = seats.find((held) => held.key === drawn.key);
    clear(box).appendChild(seat ? crewSeat(crew, seat, seatActions(crew, seat, filled, canRemove))
      : crewField(crew, h('p', { class: 'st-note', text: tp('structures.seat_unplanned', { number: crew.version }) }) as HTMLElement));
  };
  const followed = `${view.id}:${crew.version}`;
  const known = crew.version === view.version && !unsaved ? view.structure.plan.seats : followedPlans.get(followed);
  if (known) {
    paint(known);
    return box;
  }
  void source.version(view.id, crew.version).then(({ structure }) => {
    followedPlans.set(followed, structure.plan.seats);
    paint(structure.plan.seats);
  }).catch(() => {
    box.appendChild(crewField(crew, h('p', { class: 'st-note', role: 'status', text: tp('structures.problem_failed') }) as HTMLElement));
  });
  return box;
}

export function seatActions(crew: Crew, seat: Seat, filled: () => Promise<void>, canRemove = true): SeatActions {
  return {
    launch: () => {
      void source.repositories().catch((): Record<number, string> => ({})).then((names) => openSeatLaunch({
        crew: crew.id, crewName: crew.name, seat: seat.key, seatName: seat.name,
        repository: crew.repository_id === undefined ? '' : names[crew.repository_id] || '',
      }, () => void filled()));
    },
    running: () => source.running(),
    place: async (session) => {
      try {
        await source.place(crew.id, seat.key, session);
      } catch (error) {
        return flawOf(error).why;
      }
      await filled();
      return '';
    },
    ...(canRemove ? {
      remove: async (session) => {
        try {
          await source.unseat(crew.id, seat.key, session);
        } catch (error) {
          return flawOf(error).why;
        }
        await filled();
        return '';
      },
    } : {}),
  };
}
