type GatewayRow = {
  state?: string;
  expires_on?: string|null;
  activated_at?: string|null;
  seen_on?: string|null;
  revoked_on?: string|null;
  revoked_by?: string|null;
};

type InvitationRow = GatewayRow & {link?: string|null, code?: string|null, doc_link?: string|null};

type GatewayDateFmt = (iso: string|null|undefined) => string;

import { tp } from '../i18n/i18n-pure.js';
export const DURATIONS = [
  { h: 1, get label() { return tp('pass.dur_1h'); } },
  { h: 4, get label() { return tp('pass.dur_4h'); } },
  { h: 24, get label() { return tp('pass.dur_24h'); } },
  { h: 72, get label() { return tp('pass.dur_3d'); } },
  { h: 168, get label() { return tp('pass.dur_7d'); } },
  { h: 720, get label() { return tp('pass.dur_30d'); } },
  { h: 2160, get label() { return tp('pass.dur_90d'); } },
  { h: 8760, get label() { return tp('pass.dur_365d'); } },
];
export const DEFAULT_DURATION = 24;

export const PERMISSIONS = [
  { key: 'read_write', get label() { return tp('pass.perm_read_write'); } },
  { key: 'read_only', get label() { return tp('pass.perm_read_only'); } },
  { key: 'write_only', get label() { return tp('pass.perm_write_only'); } },
  { key: 'read_ask', get label() { return tp('pass.perm_read_ask'); } },
];
export const DEFAULT_PERMISSION = 'read_write';

const PERM_KEYS: Record<string, string> = {
  read_write: 'pass.perm_read_write',
  read_only: 'pass.perm_read_only',
  write_only: 'pass.perm_write_only',
  read_ask: 'pass.perm_read_ask',
};

export function normalizePermissions(raw: string|null|undefined): string {
  const k = String(raw || '').trim().toLowerCase();
  return PERM_KEYS[k] ? k : DEFAULT_PERMISSION;
}

export function permissionLabel(raw: string|null|undefined): string {
  return tp(PERM_KEYS[normalizePermissions(raw)]);
}

const STATES: Record<string, string> = { to_activate: 'pass.st_pending', active: 'pass.st_active', expired: 'pass.st_expired', revoked: 'pass.st_revoked' };

export function stateLabel(p: GatewayRow|null|undefined): string {
  const k = STATES[p?.state || ''];
  return k ? tp(k) : '—';
}

export function datesLine(p: GatewayRow|null|undefined, fmt: GatewayDateFmt): string {
  if (!p) return '';
  const f = (iso: string|null|undefined) => (iso ? fmt(iso) : '');
  if (p.state === 'to_activate') return tp('pass.valid_until', { d: f(p.expires_on) });
  if (p.state === 'active') {
    return [tp('pass.joined_on', { d: f(p.activated_at) }), p.seen_on ? tp('pass.seen_at', { d: f(p.seen_on) }) : null,
      tp('pass.until', { d: f(p.expires_on) })].filter(Boolean).join(' · ');
  }
  if (p.state === 'revoked') return p.revoked_by
    ? tp('pass.revoked_by', { d: f(p.revoked_on), par: p.revoked_by })
    : tp('pass.revoked_on', { d: f(p.revoked_on) });
  return tp('pass.expired_on', { d: f(p.expires_on) });
}

export function actionsList(p: GatewayRow|null|undefined): string[] {
  if (!p) return [];
  if (p.state === 'to_activate') return ['copier_envoi', 'copier_code', 'revoquer'];
  if (p.state === 'active') return ['prolonger', 'revoquer', 'rearmer'];
  if (p.state === 'expired') return ['prolonger', 'rearmer'];
  return ['rearmer'];
}

export function validName(name: string|null|undefined): boolean {
  const n = String(name || '').trim().replace(/\s+/g, ' ');
  return n.length >= 2 && n.length <= 40;
}

export function partitionGateways<G extends GatewayRow>(gateways: G[]|null|undefined): {active: G[], history: G[]} {
  const active: G[] = [];
  const history: G[] = [];
  for (const g of gateways || []) {
    if (!g) continue;
    if (g.state === 'revoked' || g.state === 'expired') history.push(g);
    else active.push(g);
  }
  return { active, history };
}

/** Used by both invitation copy points; to_send stays in the API for programs. */
export function invitationMessage(gw: InvitationRow|null|undefined, fmt: GatewayDateFmt): string {
  if (!gw) return '';
  const until = gw.expires_on ? fmt(gw.expires_on) : '';
  return [
    tp('pass.msg_what'),
    gw.link || '',
    gw.code ? tp('pass.msg_code', { code: gw.code }) : '',
    until ? tp('pass.msg_once', { quand: until }) : tp('pass.msg_once_nodate'),
    gw.doc_link ? tp('pass.msg_guide', { lien: gw.doc_link }) : '',
  ].filter(Boolean).join('\n');
}
