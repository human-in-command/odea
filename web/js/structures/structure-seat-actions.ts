import { openSeatLaunch } from '../participants/participant-picker.ts';
import { flawOf } from './structure-acts.ts';
import type { Crew } from './structure-lists-pure.ts';
import type { Seat } from './structure-model-pure.ts';
import type { SeatActions } from './structure-seat-crew.ts';
import { source } from './structure-source.ts';

export function seatActions(crew: Crew, seat: Seat, filled: () => Promise<void>): SeatActions {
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
  };
}
