import type { ContentManagedGatewayResponse } from '../../../tests/front/types/api.generated.js';
import { actionsList, datesLine, permissionLabel, stateLabel } from '../threads/gateway-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';

export type GuestAccess = Partial<ContentManagedGatewayResponse>;

export type GuestAccessRow = {
  id: number;
  threadId: number;
  name: string;
  thread: string;
  state: string;
  stateText: string;
  permissionText: string;
  endText: string;
  seenText: string;
  canExtend: boolean;
  canRevoke: boolean;
};

type DateText = (iso: string|null|undefined) => string;

function endText(access: GuestAccess, when: DateText): string {
  if (access.state === 'revoked') return '';
  if (access.state === 'active') return tp('pass.until', { d: when(access.expires_on) });
  return datesLine(access, when);
}

export function guestAccessRows(accesses: GuestAccess[], when: DateText): GuestAccessRow[] {
  return accesses.map((access) => {
    const actions = actionsList(access);
    return {
      id: access.id ?? 0,
      threadId: access.thread_id ?? 0,
      name: access.name || '',
      thread: access.thread_subject || `#${access.thread_id}`,
      state: access.state || '',
      stateText: stateLabel(access),
      permissionText: permissionLabel(access.permissions),
      endText: endText(access, when),
      seenText: access.seen_on ? tp('pass.seen_at', { d: when(access.seen_on) }) : tp('people.guests_never_seen'),
      canExtend: actions.includes('prolonger'),
      canRevoke: actions.includes('revoquer'),
    };
  });
}
