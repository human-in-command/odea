import { api, clear, errorBox, h, navigate } from '../core/core.ts';
import { errorStatus, missedTick } from '../core/core-pure.ts';
import { unfilteredPath } from '../core/context-filter-pure.ts';
import { formatShortDateTime } from '../core/formats-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { DEFAULT_DURATION, DURATIONS, partitionGateways } from '../threads/gateway-pure.ts';
import { guestAccessRows } from './people-guests-pure.ts';

import type { Reply } from '../../../tests/front/types/api.generated.js';
import type { ReadOptions } from '../core/core-pure.ts';
import type { GuestAccess, GuestAccessRow } from './people-guests-pure.ts';

let extendHours = DEFAULT_DURATION;

export async function readGuestAccesses(previous: GuestAccess[] | null, opts?: ReadOptions): Promise<GuestAccess[] | null> {
  try {
    const reply = await (api('GET', unfilteredPath('/api/v3/ui/gateways'), undefined, opts) as Promise<Reply<'GET /api/v3/ui/gateways'>>);
    return reply.gateways || [];
  } catch (e) {
    return missedTick(e) ? previous : null;
  }
}

export function openAccessCount(accesses: GuestAccess[] | null): number | string {
  return accesses ? partitionGateways(accesses).active.length : '?';
}

const when = (iso: string | null | undefined) => (iso ? formatShortDateTime(new Date(iso)) : '');

function accessRow(row: GuestAccessRow, reload: () => unknown, status: HTMLElement) {
  const act = async (verb: 'extend' | 'revoke', body?: { duration_h: number }) => {
    clear(status);
    try {
      await api('POST', `/api/v3/ui/threads/${row.threadId}/gateways/${row.id}/${verb}`, body);
      await reload();
    } catch (e) { if (errorStatus(e) !== 401) status.appendChild(errorBox(e)); }
  };
  return h('li', { class: `card pp-guest pp-guest-${row.state}` },
    h('div', { class: 'pp-guest-main' },
      h('div', { class: 'pp-guest-head' },
        h('strong', { text: row.name }),
        h('span', { class: 'pp-guest-state', text: row.stateText }),
        h('span', { class: 'faint', text: row.permissionText })),
      h('button', { class: 'link pp-guest-thread', type: 'button', text: row.thread,
        onclick: () => navigate(`/threads/${row.threadId}`) }),
      h('div', { class: 'faint', text: [row.endText, row.seenText].filter(Boolean).join(' · ') })),
    h('div', { class: 'pp-guest-actions' },
      row.canExtend ? h('button', { class: 'btn small', type: 'button', text: tp('pass.extend'), title: tp('pass.extend_tip'),
        onclick: () => act('extend', { duration_h: extendHours }) }) : null,
      row.canRevoke ? h('button', { class: 'btn small pp-guest-revoke', type: 'button', text: tp('pass.revoke'),
        onclick: () => act('revoke') }) : null));
}

export function guestsTabView(accesses: GuestAccess[] | null, reload: () => unknown) {
  if (!accesses) return h('div', { class: 'error-line', role: 'status', text: tp('people.guests_unread') });
  const status = h('div', { role: 'status' });
  const rows = guestAccessRows(accesses, when);
  const duration = h('select', { 'aria-label': tp('pass.dur_aria') },
    DURATIONS.map((d) => h('option', { value: String(d.h), text: d.label,
      ...(d.h === extendHours ? { selected: 'selected' } : {}) })));
  duration.addEventListener('change', () => { extendHours = Number(duration.value); });
  return h('div', { class: 'pp-guests-pane' },
    h('div', { class: 'pp-guests-bar' },
      h('p', { class: 'hint', text: tp('people.guests_hint') }),
      rows.some((row) => row.canExtend) ? duration : null),
    status,
    rows.length
      ? h('ul', { class: 'pp-guests' }, rows.map((row) => accessRow(row, reload, status)))
      : h('div', { class: 'empty', text: tp('people.guests_none') }));
}
