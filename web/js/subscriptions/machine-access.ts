import { h, when } from '../core/core.ts';
import { machineChoiceButton } from './managed-key.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { reconnectZone } from '../for-you/for-you-system-reconnect.ts';
import { balanceNotice, globalCredentialFailure, isUnverified, machineAccessRows } from './machine-access-pure.ts';
import type { AccessAccount, AccessRow } from './machine-access-pure.ts';

function unverifiedBadge(c: AccessAccount) {
  return isUnverified(c)
    ? h('span', { class: 'sp-badge', title: tp('abonnements.unverified_tip'), text: tp('abonnements.unverified') })
    : null;
}

export function accessCardBadges(c: AccessAccount): HTMLElement|null {
  const rows = machineAccessRows(c);
  const balance = balanceNotice(c);
  if (!rows.length && !balance && !isUnverified(c)) return null;
  return h('div', { class: 'sp-card-badges sp-card-access' },
    unverifiedBadge(c),
    balance ? h('span', { class: `sp-badge is-${balance.kind === 'read_error' ? 'warn' : 'stale'}`, text: balance.text }) : null,
    rows.map((r) => h('span', {
      class: `sp-badge is-${r.tone}`,
      title: [r.reasonText, r.scopeText].filter(Boolean).join(' · ') || null,
      text: `${r.machine} · ${r.stateText}`,
    })));
}

function accessRow(c: AccessAccount & {id: number}, row: AccessRow, onReload: () => Promise<void>) {
  return h('li', { class: 'sp-access-row' },
    h('div', { class: 'sp-access-head' },
      h('b', { text: row.machine }),
      h('span', { class: `sp-badge is-${row.tone}`, text: row.stateText }),
      machineChoiceButton(c, row, onReload)),
    row.reasonText ? h('div', { class: 'sp-access-cause', text: `${row.scopeText} · ${row.reasonText}` }) : null,
    row.checkedAt ? h('div', { class: 'sp-access-cause', text: tp('abonnements.access_checked', { when: when(row.checkedAt) }) }) : null,
    row.reconnect ? reconnectZone({ ...row.reconnect, reconnectable: true }, () => { onReload(); },
      { zone: `#view-abonnements .pt-reconnect[data-flow="${row.reconnect.id}"]`, removable: false }) : null);
}

export function accessDrawerSection(c: AccessAccount & {id: number}, onReload: () => Promise<void>): HTMLElement|null {
  const rows = machineAccessRows(c);
  const global = globalCredentialFailure(c);
  const balance = balanceNotice(c);
  if (!rows.length && !global && !balance && !isUnverified(c)) return null;
  return h('div', { class: 'sp-dr-sec sp-access' },
    h('div', { class: 'sp-dr-sec-h' }, h('span', { text: tp('abonnements.access_title') }), unverifiedBadge(c)),
    global ? h('div', { class: 'error-line', role: 'status', text: tp('abonnements.access_global', { cause: global }) }) : null,
    balance ? h('div', { class: balance.kind === 'read_error' ? 'warn-line' : 'cp-unmeasured', text: balance.text }) : null,
    rows.length ? h('ul', { class: 'sp-access-list' }, rows.map((r) => accessRow(c, r, onReload))) : null);
}
