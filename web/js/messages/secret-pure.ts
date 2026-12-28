// Never expose or copy the secret; server never returns it.

import { tn, tp } from '../i18n/i18n-pure.js';
import { formatInteger } from '../core/formats-pure.ts';
import { readableName } from '../events/events-pure.ts';

export type SecretBlock = {
  recipients?: number;
  destinataires?: number;
  received?: number;
  recus?: number;
  state?: string;
  etat?: string;
  reason?: string|null;
  raison?: string;
};
export type HumanSecretItem = {
  id?: string|number;
  status?: string;
  consumed_at?: string;
  destroyed_at?: string;
  expires_at?: string;
  label?: string;
  author_role?: string;
  author_handle?: string;
};

export const SECRET_MAX = 8000;
export const NOTE_MAX = 200;

const sessions = (n: number): string => tn('secret.n_sessions', n);

export function refusalBeforeSend(secret: string|null|undefined, note: string|null|undefined): string|null {
  const s = String(secret || '').trim();
  if (!s) return tp('secret.empty');
  if (s.length > SECRET_MAX) return tp('secret.too_long', { max: formatInteger(SECRET_MAX) });
  const n = String(note || '');
  if (/[\r\n]/.test(n)) return tp('secret.note_one_line');
  if (n.trim().replace(/\s+/g, ' ').length > NOTE_MAX) return tp('secret.note_too_long', { max: NOTE_MAX });
  return null;
}

export function secretState(s: SecretBlock|null|undefined): string|null {
  if (!s) return null;
  const n = Number(s.recipients != null ? s.recipients : s.destinataires) || 0;
  const k = Number(s.received != null ? s.received : s.recus) || 0;
  const state = s.state != null ? s.state : s.etat;
  const reason = s.reason != null ? s.reason : s.raison;
  if (state !== 'erased' && state !== 'efface') {
    return k ? tp('secret.waiting_received', { recus: sessions(k), total: n })
      : tp('secret.waiting', { total: sessions(n) });
  }
  if (reason === 'delivered' || reason === 'livre') return tp('secret.delivered_erased', { recus: sessions(k) });
  const delivered = tp(k ? 'secret.delivered_of' : 'secret.delivered_none', { recus: sessions(k), total: n });
  if (reason === 'timeout' || reason === 'delai') return tp('secret.erased_after', { livre: delivered });
  if (reason === 'sessions_closed' || reason === 'sessions_closes') return tp('secret.erased_sessions', { livre: delivered });
  if (reason === 'message_deleted' || reason === 'message_supprime') return tp('secret.erased_message', { livre: delivered });
  return tp('secret.erased', { livre: delivered });
}

// Mask via CSS text field outside <form> with manager-ignore attrs so browsers do not offer to save.
export function fieldAttributes(allow: boolean, hidingCss: boolean = true): Record<string, string> {
  const common = { spellcheck: 'false', autocapitalize: 'off', autocorrect: 'off' };
  if (allow) return { ...common, type: 'password', autocomplete: 'new-password', name: 'secret-confie' };
  return { ...common, type: hidingCss ? 'text' : 'password', autocomplete: 'off', name: 'confie',
    'data-lpignore': 'true', 'data-1p-ignore': 'true', 'data-bwignore': 'true',
    'data-form-type': 'other' };
}

export function withoutLockEmoji(text: string|null|undefined): string {
  return String(text == null ? '' : text).replace(/^\u{1F512}\uFE0F?\s*/u, '');
}

export function activeHumanSecrets(items: unknown, nowMs: number = Date.now()): HumanSecretItem[] {
  if (!Array.isArray(items)) return [];
  return items
    .filter((s) => {
      if (!s || s.status !== 'available') return false;
      if (s.consumed_at || s.destroyed_at) return false;
      if (s.expires_at) {
        const exp = Date.parse(s.expires_at);
        if (Number.isFinite(exp) && exp <= nowMs) return false;
      }
      return true;
    })
    .sort((a, b) => Number(a.id || 0) - Number(b.id || 0));
}

export function remainingTtlLabel(expiresAt: string|null|undefined, nowMs: number = Date.now()): string {
  if (!expiresAt) return '';
  const exp = Date.parse(expiresAt);
  if (!Number.isFinite(exp)) return '';
  const diffMs = exp - nowMs;
  if (diffMs <= 0) return '';
  if (diffMs < 60000) return tp('secret.for_human_expires_soon');
  const mins = Math.ceil(diffMs / 60000);
  if (mins < 60) return tn('secret.for_human_expires_min', mins);
  const hours = Math.round(mins / 60);
  return tn('secret.for_human_expires_hour', hours);
}

export function secretAuthorLabel(item: HumanSecretItem|null|undefined): string {
  if (!item) return '';
  const role = item.author_role != null ? String(item.author_role).trim() : '';
  if (role) return role;
  const handle = item.author_handle != null ? String(item.author_handle).trim() : '';
  return handle ? readableName(handle) : '';
}

export function humanSecretsSignature(items: unknown, nowMs: number = Date.now()): string {
  return JSON.stringify(
    activeHumanSecrets(items, nowMs).map((s) => [
      s.id,
      s.label || '',
      secretAuthorLabel(s),
      remainingTtlLabel(s.expires_at, nowMs),
    ]),
  );
}

export function maskedSecretDisplay(): string {
  return '••••••••••••';
}
