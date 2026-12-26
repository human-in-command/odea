// @ts-check

/**
 * @typedef {object} HumanPresence
 * @property {string} [state]
 * @property {boolean} [online]
 * @property {number | null} [since_s]
 * @property {string | null} [last_seen_at]
 */

/**
 * @typedef {object} HumanPresenceLine
 * @property {string} etat
 * @property {string} texte
 */

/**
 * @typedef {object} OverviewThread
 * @property {number} [id]
 * @property {Array.<{user_id?: number|string}>} [human_participants]
 */

/**
 * @typedef {object} LastMessageOptions
 * @property {boolean} [includeEmpty]
 */

import { tp } from '../i18n/i18n-pure.js';

/** @param {number|string|null|undefined} s @returns {string} */
const compactDuration = (s) => {
  const sec = Math.max(0, Number(s) || 0);
  const m = Math.floor(sec / 60);
  if (m < 1) return tp('presence.moins_min');
  if (m < 60) return `${m} min`;
  const h = Math.floor(m / 60);
  if (h < 24) return `${h} h`;
  return tp('hp.days', { n: Math.floor(h / 24) });
};

/** @param {HumanPresence|string|null|undefined} presence @returns {HumanPresenceLine|null} */
export function humanPresenceLine(presence) {
  if (!presence || typeof presence === 'string' || !presence.state) return null;
  if (presence.state === 'online') return { etat: 'online', texte: tp('hp.online') };
  if (presence.state === 'recent') {
    return { etat: 'recent', texte: tp('hp.recent', { duree: compactDuration(presence.since_s) }) };
  }
  return { etat: 'offline', texte: presence.last_seen_at ? tp('hp.offline') : tp('hp.never') };
}

/** @param {string|null|undefined} lastMessageAt @param {number|null|undefined} lastMessageSinceS @param {LastMessageOptions} [opts] @returns {string|null} */
export function humanLastMessageText(lastMessageAt, lastMessageSinceS, { includeEmpty = false } = {}) {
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

/** @param {HumanPresence|null|undefined} presence @returns {boolean} */
export function isHumanOnline(presence) {
  return Boolean(presence && (presence.online === true || presence.state === 'online'));
}

/** @param {HumanPresence|null|undefined} presence @param {number} [t] @returns {number} */
export function presenceHaloOpacity(presence, t = 0) {
  if (!isHumanOnline(presence)) return 0;
  return 0.16 + 0.06 * Math.sin((Number(t) || 0) * 1.6);
}

// Works without any agent or machine of that user.
/** @param {OverviewThread[]|null|undefined} threads @returns {Map<number|string, Set<number>>} */
export function humanThreadIdsByUser(threads) {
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
