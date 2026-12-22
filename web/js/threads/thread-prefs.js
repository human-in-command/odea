/*
 * Odea v2 — thread-prefs.js:
 * Shared leaf helpers for threads: thread icons (`ic`), header tags/pills (`accessPill`,
 * `scopePill`, `spaceHeadPill`, `threadTagsHead`), participation checks (`iTakePart`,
 * `threadWithoutAgent`), and preserved re-exports from `thread-cards.js`.
 *
 * Native ES module, no build tool; leaf module imported by thread*.js.
 */

import { ago, h, HUMAN_TYPE, tag, THREAD_STATE } from '../core/core.js';
import { accessLabel, accessTooltip } from './access-pure.js';
import { currentSpaces } from '../core/context-filter.js';
import { spaceBadgeView, spacesCatalogSig } from '../core/context-filter-pure.js';
import { t as tr } from '../i18n/i18n.js';

/**
 * The thread fields a list row and a sheet do not both declare in the generated types.
 * @typedef {{team_id?: number|null, team_name?: string|null, organization_name?: string|null}} ThreadTeamAliases
 * @typedef {import('../../../tests/front/types/api.generated.js').MessagingThreadDetailResponse & ThreadTeamAliases} ThreadDetail
 * @typedef {import('../../../tests/front/types/api.generated.js').Apiv3ThreadListItem & ThreadTeamAliases} ThreadRow
 * @typedef {ThreadDetail|ThreadRow} AnyThread
 *
 * The thread column and its drawer carry the state of the open sheet on their elements.
 * @typedef {HTMLElement & {__veil?: HTMLElement, __menuBtn?: HTMLElement, __jumpWho?: HTMLElement,
 *   __jumpDocs?: HTMLElement}} RailElement
 *
 * The open sheet the heartbeat keeps up to date. `after`: the last message read; `struct`:
 * the fingerprint a change of which reloads the sheet.
 * @typedef {object} TrackedThread
 * @property {number} id
 * @property {ThreadDetail} thread
 * @property {HTMLElement} col
 * @property {HTMLElement} box the messages
 * @property {HTMLElement & {__stuck?: boolean, __questionRepliedAt?: number}} stream
 * @property {HTMLElement & {__n?: number}} fresh the "new messages" pill
 * @property {RailElement} rail
 * @property {import('./thread-panels.js').AccessPanel|null} access
 * @property {import('./thread-panels.js').ActionPanel|null} gateway
 * @property {HTMLElement} perms
 * @property {HTMLElement} secrets
 * @property {HTMLElement} bubbles
 * @property {number} after
 * @property {string} struct
 * @property {boolean} [questionsStale]
 * @property {(putDown: boolean) => void} [updateQuestions]
 */

export {
  foldedSection,
  getHumanHandle,
  isTracking,
  keepThread,
  markRead,
  markSeen,
  newPill,
  pin,
  sectionHeader,
  setHuman,
  threadDraft,
  toggleTracking,
  tracked,
  unreadThread,
  waitingLine,
} from './thread-cards.js';

// -- open thread icons, line style (24 x 24) ----------------------------------------------

/** @type {Record<string, string[]>} */
const STROKES = {
  retour: ['m15 6-6 6 6 6'],
  points: ['M5 12h.01M12 12h.01M19 12h.01'],
  plus: ['M12 5v14M5 12h14'],
  envoi: ['M12 19V5M6 11l6-6 6 6'],
  qui: ['M9 5.8a3.2 3.2 0 1 1 0 6.4 3.2 3.2 0 0 1 0-6.4Z',
    'M3 19c.9-3 3.2-4.5 6-4.5s5.1 1.5 6 4.5M16 6.5a3 3 0 0 1 0 5.6M18 14.8c1.4.6 2.4 2 3 4.2'],
  reveil: ['M12 6a7 7 0 1 1 0 14 7 7 0 0 1 0-14Z', 'M12 9.5V13l2.5 2M5 4 2.5 6.5M19 4l2.5 2.5'],
  balance: ['M12 4v16M7 20h10M5 8h14M5 8l-2.5 6a3 3 0 0 0 5 0zM19 8l-2.5 6a3 3 0 0 0 5 0z'],
  info: ['M12 3a9 9 0 1 1 0 18 9 9 0 0 1 0-18Z', 'M12 11v6M12 7.5v.5'],
  eclair: ['M13 3 5 14h6l-1 7 8-11h-6z'],
  bas: ['m6 9 6 6 6-6'],
  croix: ['M6 6l12 12M18 6 6 18'],
  ajout: ['M12 21V4', 'M6.5 9.5 12 4l5.5 5.5', 'M4.5 16v4h15v-4'],
};

/**
 * @param {string} name
 * @returns {SVGSVGElement}
 */
export function ic(name) {
  const NS = 'http://www.w3.org/2000/svg';
  const svg = document.createElementNS(NS, 'svg');
  for (const [k, v] of [['viewBox', '0 0 24 24'], ['width', '16'], ['height', '16'],
    ['aria-hidden', 'true'], ['class', `ic ic-${name}`]]) svg.setAttribute(k, v);
  for (const d of STROKES[name]) {
    const p = document.createElementNS(NS, 'path');
    for (const [k, v] of [['d', d], ['fill', 'none'], ['stroke', 'currentColor'],
      ['stroke-width', name === 'points' ? '2.6' : '1.7'], ['stroke-linecap', 'round'],
      ['stroke-linejoin', 'round']]) p.setAttribute(k, v);
    svg.appendChild(p);
  }
  return svg;
}

// -- thread tags, pills & predicates ------------------------------------------------------

/**
 * Quiet space badge in the open thread meta bar: resolved labels or dashed "Tous"/"All".
 * @param {AnyThread} t
 */
function spaceHeadPill(t) {
  const badge = spaceBadgeView(t, 'thread-head', currentSpaces());
  if (!badge) return null;
  return h('span', {
    class: 'tag space-tag' + (badge.isAll ? ' is-all' : ''),
    title: badge.tooltip,
    text: badge.label,
  });
}

/** @param {ThreadDetail} t */
export function threadTagsSig(t) {
  const sp = Array.isArray(t.spaces) ? t.spaces.join(',') : '';
  return `${t.state}|${t.tier}|${t.type}|${t.scope}|${t.team_id}|${t.access}|${t.access_editable}|${t.access_reason}|${sp}|${!!t.all_spaces}|${spacesCatalogSig(currentSpaces())}|${tr('threads.tag_open_access')}`;
}

/**
 * Whether a thread belongs to a team (by scope or team_id).
 * @param {AnyThread|null|undefined} t
 */
export function isTeamThread(t) {
  return !!(t && (t.scope === 'team' || t.team_id != null));
}

/**
 * Human-readable team scope label ("Team · <name>" or "Team").
 * @param {AnyThread} t
 */
export function teamScopeLabel(t) {
  const eq = t && t.team;
  const name = eq?.name || (t && t.team_name) || '';
  return name ? tr('threads.team_badge', { nom: name }) : tr('threads.tag_team');
}

/**
 * The access pill, "Libre" or "Sur invitation", with its tooltip; null for team threads.
 * @param {AnyThread} t
 */
export function accessPill(t) {
  if (isTeamThread(t)) return null;
  const lib = accessLabel(t);
  if (!lib) return null;
  const txt = t.access === 'free' ? tr('threads.tag_open_access') : tr('threads.tag_invite_access');
  return tag(txt, 'acces', accessTooltip(t));
}

/**
 * The scope pill of a shared thread; nothing for a personal thread.
 * @param {AnyThread} t
 */
export function scopePill(t) {
  if (!isTeamThread(t)) return null;
  const eq = t.team;
  const name = eq?.name || t.team_name || '';
  const org = eq?.organization || t.organization_name || '';
  const place = [org, name].filter(Boolean).join(' › ');
  const label = teamScopeLabel(t);
  return tag(label, 'equipe th-team-pill',
    place ? tr('threads.team_tip', { lieu: place }) : tr('threads.team_tip_bare'));
}

/**
 * Tags row under the open thread title (factored out for incremental poll redraws).
 * @param {ThreadDetail} t
 * @param {{skipScope?: boolean}} [opts]
 */
export function threadTagsHead(t, opts) {
  const el = h('div', { class: 'head-tags' },
    t.state !== 'open' ? tag(tr('threads.state_' + t.state) || THREAD_STATE[/** @type {keyof typeof THREAD_STATE} */ (t.state)] || t.state) : null,
    opts && opts.skipScope ? null : scopePill(t),
    accessPill(t),
    h('span', { class: 'mono', text: `#${t.id}` }),
    spaceHeadPill(t));
  el.dataset.sig = threadTagsSig(t);
  return el;
}

/**
 * A thread without agents (humans among themselves).
 * @param {AnyThread} t
 */
export function threadWithoutAgent(t) {
  return !(t.participants || []).some((/** @type {{agent_type: string}} */ p) => p.agent_type !== HUMAN_TYPE);
}

/**
 * Whether the current human participates in the thread.
 * @param {AnyThread} t
 */
export function iTakePart(t) {
  if (t.scope === 'team') return !!t.me_participant;
  return (t.participants || []).some((/** @type {{agent_type: string}} */ p) => p.agent_type === HUMAN_TYPE);
}

/**
 * "active ..." in the line under the title.
 * @param {AnyThread} t
 */
export function threadEssence(t) {
  return tr('time.active_ago', { ago: ago(t.last_activity_at) });
}
