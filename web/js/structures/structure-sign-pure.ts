export type SignOrigin = { structure_id: number, kind: string };
export type SignCrew = { crew_id: number, crew_name: string, structure_id: number, structure_name: string };
export type SignSeat = { key: string, name: string };
export type SignedThread = {
  crew?: SignCrew,
  structure_origin?: SignOrigin,
  participants?: Array<SignAuthor & { structure_seat?: SignSeat }> | null,
};
export type SignAuthor = { session_id?: number | null, session_code?: string | null };
export type SeatMark = { label: string, tip: string };

export function structureChipTipKey(thread: SignedThread): string | null {
  if (!thread.crew) return null;
  if (!thread.structure_origin) return 'fil.structure_attached';
  return thread.structure_origin.kind === 'thread' ? 'fil.structure_created' : null;
}

const sessionKey = (line: SignAuthor): string | number | null => line.session_code || line.session_id || null;

export function seatsBySession(thread: SignedThread): Map<string | number, SignSeat> {
  const seats = new Map<string | number, SignSeat>();
  if (!thread.crew) return seats;
  for (const line of thread.participants || []) {
    const key = sessionKey(line);
    if (key != null && line.structure_seat) seats.set(key, line.structure_seat);
  }
  return seats;
}

export function seatOfAuthor(seats: Map<string | number, SignSeat>, author: SignAuthor | null | undefined): SignSeat | undefined {
  const key = author ? sessionKey(author) : null;
  return key == null ? undefined : seats.get(key);
}

const plain = (text: string): string => text.trim().toLocaleLowerCase();

export function seatMark(seat: SignSeat, structureName: string, shownName: string): SeatMark {
  return { label: plain(seat.name) === plain(shownName) ? '' : seat.name, tip: `${seat.name}, ${structureName}` };
}

export function signsSig(thread: SignedThread): string {
  return JSON.stringify([thread.crew?.crew_id, thread.crew?.structure_id, thread.crew?.structure_name,
    thread.structure_origin?.kind, [...seatsBySession(thread)]]);
}
