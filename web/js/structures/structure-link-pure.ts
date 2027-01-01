import { tp } from '../i18n/i18n-pure.ts';

export interface LinkReader { party: string; seat?: string; seat_name?: string; entry: 'present' | 'may_enter'; sessions: readonly string[] | null }

export interface LinkParticipant { id: number; handle: string; party: string; foreseen: boolean }

export interface LinkCard {
  thread_id: number;
  subject: string;
  crew_id: number;
  structure_id: number;
  version: number;
  key: string;
  readers: readonly LinkReader[] | null;
  participants: readonly LinkParticipant[] | null;
  lost_invitations: number;
  replaced_thread?: { id: number; subject: string; closes: boolean };
}

export interface OpenThread { id: number; subject: string; scope: string; state: string; messages_count: number; last_activity_at: string }

export interface Row { name: string; role: string }

export function linkable(threads: readonly OpenThread[], typed: string): OpenThread[] {
  const wanted = typed.trim().toLowerCase();
  return threads
    .filter((thread) => thread.scope === 'personal' && thread.state === 'open')
    .filter((thread) => !wanted || thread.subject.toLowerCase().includes(wanted) || `#${thread.id}`.includes(wanted))
    .sort((first, second) => second.last_activity_at.localeCompare(first.last_activity_at));
}

export function readerRows(card: LinkCard): Row[] {
  const guests = (card.participants || []).filter((held) => held.party === 'outside');
  const planned = (card.readers || []).filter((reader) => reader.party !== 'outside' || !guests.length).map((reader) => ({
    name: reader.party === 'seat' ? reader.seat_name || reader.seat || '' : tp(`structures.party_${reader.party}`),
    role: tp(reader.entry === 'may_enter' ? 'structures.link_may_enter' : 'structures.link_seat'),
  }));
  return [...planned, ...guests.map((guest) => ({ name: guest.handle, role: tp('structures.link_guest') }))];
}

export const linkApproval = (card: LinkCard) => ({
  thread_id: card.thread_id,
  structure_id: card.structure_id,
  version: card.version,
  readers: (card.readers || []).map(({ party, seat }) => ({ party, ...(seat ? { seat } : {}) })),
  participants: (card.participants || []).map((held) => held.id),
  lost_invitations: card.lost_invitations,
});
