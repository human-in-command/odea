// @ts-check

/**
 * @typedef {object} GuestGateway
 * @property {string | null} [name]
 * @property {string | null} [state]
 * @property {string | null} [permissions]
 * @property {{state?: string, since_s?: number|null, pace_s?: number|null, read_up_to?: number|string|null} | null} [presence]
 */

/**
 * @typedef {object} GuestPresence
 * @property {string | null} [etat]
 * @property {number | null} [depuis_s]
 * @property {number | null} [rythme_s]
 * @property {number|string | null} [lu_jusqu]
 * @property {string | null} [state]
 * @property {number | null} [since_s]
 * @property {number | null} [pace_s]
 * @property {number|string | null} [read_up_to]
 */

/**
 * @typedef {object} GuestPresenceLine
 * @property {string} etat
 * @property {string} texte
 */

/**
 * @typedef {object} GuestParticipant
 * @property {string | null} [agent_type]
 * @property {string | null} [machine]
 * @property {string | null} [handle]
 */

import { tp } from '../i18n/i18n-pure.js';

// The Network view serves the guest presence under English keys and values; a thread view
// serves it as the server stores it. Both read the same way.
/** @type {Record<string, string>} */
const NETWORK_STATE = { listening: 'ecoute', active: 'actif', seen: 'vu', silent: 'muet', never: 'jamais' };

/** @param {GuestGateway|null|undefined} i @returns {GuestPresence} */
function presenceOf(i) {
  const p = (i && i.presence) || {};
  if (!p.state) return p;
  return { etat: NETWORK_STATE[p.state] || p.state, depuis_s: p.since_s, rythme_s: p.pace_s, lu_jusqu: p.read_up_to };
}

/** @param {number|string|null|undefined} s @returns {string} */
const duration = (s) => {
  const m = Math.round((Number(s) || 0) / 60);
  if (m < 1) return tp('presence.moins_min');
  if (m < 60) return `${m} min`;
  const h = Math.floor(m / 60);
  if (h >= 24) return tp('hp.days', { n: Math.floor(h / 24) });
  return m % 60 ? `${h} h ${String(m % 60).padStart(2, '0')}` : `${h} h`;
};

/** @param {string|null|undefined} raw @returns {boolean} */
const isOnDemandPermission = (raw) => {
  const p = String(raw || '').trim().toLowerCase();
  return p === 'read_ask' || p === 'write_only';
};

// Uses calm "Last call X ago" phrasing instead of alarmist "silent" when inactive or on demand.
/** @param {GuestGateway|null|undefined} i @returns {GuestPresenceLine} */
export function presenceLine(i) {
  const p = presenceOf(i);
  if (i && (i.state === 'to_activate' || i.state === 'a_activer')) return { etat: 'jamais', texte: tp('presence.code_unused') };
  const chunkList = [];
  if (p.etat === 'ecoute') chunkList.push(tp('presence.ecoute'));
  else if (p.etat === 'actif') chunkList.push(tp('presence.actif'));
  else if (p.etat === 'vu' || p.etat === 'muet') chunkList.push(tp('presence.last_call', { duree: duration(p.depuis_s) }));
  else chunkList.push(tp('presence.jamais'));
  const onDemand = isOnDemandPermission(i && i.permissions);
  const activelyPolling = p.etat === 'ecoute' || p.etat === 'actif';
  if (!onDemand && activelyPolling && p.rythme_s != null && p.rythme_s >= 5 && p.rythme_s < 90) {
    chunkList.push(tp('presence.rythme', { n: Math.max(1, Math.round(p.rythme_s)) }));
  }
  if (p.lu_jusqu) chunkList.push(tp('presence.lu', { n: p.lu_jusqu }));
  return { etat: p.etat || 'jamais', texte: chunkList.join(' · ') };
}

// Exclude technical guest-gateway rows (already in thread.guests) so the sidebar never duplicates them as guest-<hex>.
/** @param {GuestParticipant|null|undefined} p @returns {boolean} */
export function isGatewayParticipant(p) {
  if (!p) return false;
  const t = String(p.agent_type || '').trim().toLowerCase();
  if (t === 'guest' || t === 'gateway') return true;
  if (String(p.machine || '').trim().toLowerCase() === 'gateway') return true;
  const handle = String(p.handle || '').trim().toLowerCase();
  return handle.endsWith('@gateway');
}

// Fingerprint of visible guest rendering: stays stable across 5 s ticks when nothing visible changed.
/** @param {GuestGateway[]|null|undefined} guests @returns {string} */
export function guestsSig(guests) {
  const l = Array.isArray(guests) ? guests : [];
  if (!l.length) return '';
  return JSON.stringify(l.map((i) => {
    const p = presenceLine(i);
    return [i && i.name, i && i.state, p.etat, p.texte];
  }));
}
