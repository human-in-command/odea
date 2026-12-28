export type HumanPresence = {
  state?: string;
  online?: boolean;
  since_s?: number | null;
  last_seen_at?: string | null;
};

export type HumanPresenceLine = {
  etat: string;
  texte: string;
};

export type OverviewThread = {
  id?: number;
  human_participants?: Array<{user_id?: number|string}>;
};

export type LastMessageOptions = {
  includeEmpty?: boolean;
};

import { tp } from '../i18n/i18n-pure.ts';

const compactDuration = (s: number|string|null|undefined): string => {
  const sec = Math.max(0, Number(s) || 0);
  const m = Math.floor(sec / 60);
  if (m < 1) return tp('presence.moins_min');
  if (m < 60) return `${m} min`;
  const h = Math.floor(m / 60);
  if (h < 24) return `${h} h`;
  return tp('hp.days', { n: Math.floor(h / 24) });
};

export function humanPresenceLine(presence: HumanPresence|string|null|undefined): HumanPresenceLine|null {
  if (!presence || typeof presence === 'string' || !presence.state) return null;
  if (presence.state === 'online') return { etat: 'online', texte: tp('hp.online') };
  if (presence.state === 'recent') {
    return { etat: 'recent', texte: tp('hp.recent', { duree: compactDuration(presence.since_s) }) };
  }
  return { etat: 'offline', texte: presence.last_seen_at ? tp('hp.offline') : tp('hp.never') };
}

export function humanLastMessageText(lastMessageAt: string|null|undefined, lastMessageSinceS: number|null|undefined, { includeEmpty = false }: LastMessageOptions = {}): string|null {
  let sinceS = null;
  if (lastMessageSinceS != null && Number.isFinite(Number(lastMessageSinceS))) {
    sinceS = Number(lastMessageSinceS);
  } else if (lastMessageAt) {
    const ms = Date.parse(lastMessageAt);
    if (Number.isFinite(ms)) sinceS = Math.max(0, (Date.now() - ms) / 1000);
  }
  if (sinceS != null) return tp('hp.last_msg', { duree: compactDuration(sinceS) });
  return includeEmpty ? tp('hp.no_msg') : null;
}

export function isHumanOnline(presence: HumanPresence|null|undefined): boolean {
  return Boolean(presence && (presence.online === true || presence.state === 'online'));
}

export function presenceHaloOpacity(presence: HumanPresence|null|undefined, t: number = 0): number {
  if (!isHumanOnline(presence)) return 0;
  return 0.16 + 0.06 * Math.sin((Number(t) || 0) * 1.6);
}

// Works without any agent or machine of that user.
export function humanThreadIdsByUser(threads: OverviewThread[]|null|undefined): Map<number|string, Set<number>> {
  const out = new Map();
  for (const t of threads || []) {
    if (!t || t.id == null) continue;
    for (const p of t.human_participants || []) {
      if (!p || p.user_id == null) continue;
      if (!out.has(p.user_id)) out.set(p.user_id, new Set());
      out.get(p.user_id).add(t.id);
    }
  }
  return out;
}
