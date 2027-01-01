export type SignOrigin = { structure_id: number, kind: string };
export type SignCrew = { crew_id: number, crew_name: string, structure_id: number, structure_name: string };
export type SignSeat = { key: string, name: string };
export type SignedThread = {
  crew?: SignCrew,
  structure_origin?: SignOrigin,
  participants?: Array<{ session_id?: number | null, structure_seat?: SignSeat }> | null,
};
export type SeatMark = { label: string, tip: string };

export function structureChipTipKey(thread: SignedThread): string | null {
  if (!thread.crew) return null;
  if (!thread.structure_origin) return 'fil.structure_attached';
  return thread.structure_origin.kind === 'thread' ? 'fil.structure_created' : null;
}

export function seatsBySession(thread: SignedThread): Map<number, SignSeat> {
  const seats = new Map<number, SignSeat>();
  if (!thread.crew) return seats;
  for (const line of thread.participants || []) {
    if (line.session_id != null && line.structure_seat) seats.set(line.session_id, line.structure_seat);
  }
  return seats;
}

const plain = (text: string): string => text.trim().toLocaleLowerCase();

export function seatMark(seat: SignSeat, structureName: string, shownName: string): SeatMark {
  return { label: plain(seat.name) === plain(shownName) ? '' : seat.name, tip: `${seat.name}, ${structureName}` };
}

export function signsSig(thread: SignedThread): string {
  return JSON.stringify([thread.crew?.crew_id, thread.crew?.structure_id, thread.crew?.structure_name,
    thread.structure_origin?.kind, [...seatsBySession(thread)]]);
}
