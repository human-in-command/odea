/*
 * Odea v2 — core-ident.js:
 * Shared UI labels, session tints, agent/session identity formatters, three-state session
 * status helpers, presence text, and repository/machine headers.
 *
 * Native ES module, no build tool; re-exported by `core.js`.
 */

import { h } from './core-dom.js';
import { tp } from '../i18n/i18n-pure.js';
import { createTints, LIGHT_BACKGROUNDS, DARK_BACKGROUNDS, sessionFold } from './tints-pure.js';
import { displayName } from '../sessions/sessions-pure.js';
import { externalAgentAddress, externalAgentDisplayName, isExternalAgent } from '../participants/agent-name-pure.js';
import { TOOLS } from './tools.js';

/**
 * The options of `ident`: compact form, hidden parts, a session number, an extra node.
 * @typedef {{ compact?: boolean, omit?: string[], session?: number | string | null,
 *   meta?: Node, extra?: Node }} IdentOptions
 */

/**
 * The identity-like object these helpers read: an author, a participant, a Network, Machines
 * or pulse session. Each view carries a subset of the fields.
 * @typedef {import('../participants/agent-name-pure.js').AgentNameSource & {
 *   handle?: string | null, agent_handle?: string | null, code?: string | null,
 *   role?: string | null, session_code?: string | null, session_role?: string | null,
 *   session_name?: string | null, nom?: string | null, repo?: string | null,
 *   machine?: string | null, presence?: string | object | null, presence_note?: string | null,
 *   state?: string | null, session_id?: number | string | null }} Identity
 */

// -- labels --------------------------------------------------------------------------------

export const THREAD_STATE = {
  get open() { return tp('core.thread_open'); },
  get closed() { return tp('core.thread_closed'); },
  get archived() { return tp('core.thread_archived'); },
};
export const DECISION_KIND = {
  get decision() { return tp('core.dec_decision'); },
  get mandate() { return tp('core.dec_mandate'); },
  get rename() { return tp('core.dec_rename'); },
  get close() { return tp('core.dec_close'); },
  get reopen() { return tp('core.dec_reopen'); },
};
export const ENROLL_STATE = {
  get pending() { return tp('core.enroll_pending'); },
  get approved() { return tp('core.enroll_approved'); },
  get rejected() { return tp('core.enroll_denied'); },
  get delivered() { return tp('core.enroll_delivered'); },
  get expired() { return tp('core.enroll_expired'); },
};

// The agent type in plain words (`agent_types` configuration): the `nom` of the tool sheet;
// a type without a name is displayed as is.
const NO_REPO = 'aucun'; // repository explicitly declared absent
// the only type with a free name: `free_name` of the sheet
/** @param {string | null | undefined} t @returns {boolean} */
const isAppType = (t) => !!(t && Object.hasOwn(TOOLS, t) && TOOLS[t] && TOOLS[t].free_name);

/**
 * @param {string | null | undefined} t
 * @returns {string}
 */
export function toolName(t) { return t ? ((Object.hasOwn(TOOLS, t) && TOOLS[t] && TOOLS[t].name) || t) : '—'; }
/**
 * @param {string | null | undefined} repo
 * @returns {repo is string}
 */
export function hasRepo(repo) { return !!repo && repo !== NO_REPO; }

// Color of a session in a thread: that of its REPOSITORY in the Network view
// (`tints-pure.js`: same palette slot, or its free color, which wins; shades between
// sessions of one repository, a handoff keeps the shade of the replaced session).
/**
 * Returns the 14 `--scene-depot-<slot>` colors from CSS when the Editorial palette is active,
 * or `null` for all other palettes so they keep `SLOT_COLORS` unchanged.
 */
export function editorialSlotColors() {
  if (typeof document === 'undefined' || typeof getComputedStyle !== 'function') return null;
  const root = document.documentElement;
  if (!root || root.dataset.palette !== 'editorial') return null;
  const cs = getComputedStyle(root);
  /** @type {string[]} */
  const out = [];
  for (let i = 0; i < 14; i += 1) {
    const v = cs.getPropertyValue(`--scene-depot-${i}`).trim();
    if (/^#[0-9a-f]{6}$/i.test(v)) out.push(v.toLowerCase());
  }
  return out.length ? out : null;
}

const tints = createTints((i, pal) => sessionFold(i, DARK_BACKGROUNDS, pal), DARK_BACKGROUNDS, editorialSlotColors);
const lightTints = createTints((i, pal) => sessionFold(i, LIGHT_BACKGROUNDS, pal), LIGHT_BACKGROUNDS, editorialSlotColors);

/**
 * The register restarts at zero when a thread loads (`loadThread`), with the `teintes` field
 * of its sheet (repository slots, free colors, handoff links).
 * @param {{ slots?: Record<string, number>, colors?: Record<string, string>, takeovers?: Record<string, { de?: string, repo?: string }> } | null | undefined} t
 */
export function clearTints(t) { tints.poser(t); lightTints.poser(t); }

/**
 * The colors of a thread session (its code and repository, `author.repo`), as style
 * declarations: `--sess` (dark) and `--sess-light`.
 * @param {string | null | undefined} code
 * @param {string | null | undefined} repo
 * @returns {string}
 */
export function sessionStyle(code, repo) {
  // cast: a session without a code takes the fallback color, `couleur` keys it as it is
  const key = /** @type {string} */ (code);
  return `--sess:${tints.couleur(key, repo)};--sess-light:${lightTints.couleur(key, repo)}`;
}

/**
 * @param {string | null | undefined} text
 * @param {string} [cls]
 * @param {string | null} [titleText]
 * @returns {HTMLElement}
 */
export function tag(text, cls, titleText) { return h('span', { class: `tag ${cls || ''}`, text, title: titleText }); }

// -- identity of an agent -----------------------------------------------------------------

/**
 * The repository of an identity (or "no repository").
 * @param {string | null | undefined} repo
 */
function repoLabel(repo) {
  return hasRepo(repo) ? h('span', { class: 'ident-repo', text: repo })
    : h('span', { class: 'ident-repo none', text: tp('core.no_repo') });
}

/**
 * A labelled fact, in small: "session no. 12".
 * @param {string} k
 * @param {string | number} v
 */
function fact(k, v) {
  return h('span', { class: 'fact' }, h('span', { class: 'k', text: k }), ' ',
    h('span', { class: 'v', text: String(v) }));
}

/**
 * @param {string | null | undefined} handle
 * @returns {string}
 */
export function humanAgent(handle) {
  if (!handle) return tp('core.an_agent');
  const name = String(handle).split('@')[0];
  for (const [k, f] of Object.entries(TOOLS)) {
    if (f && f.name && name.endsWith('-' + k)) return `${name.slice(0, -k.length - 1)} · ${f.name}`;
  }
  return name;
}

export const HUMAN_TYPE = 'human';

/**
 * A session has ONE name: its role when it has one, otherwise the auto-generated code until
 * it names itself. The code no longer appears next to the role (it stays on hover).
 * @param {string | null | undefined} code
 * @param {string | null | undefined} roleName
 */
function sessionName(code, roleName) {
  return roleName || code || '';
}

// -- ONE name and THREE states for a session, everywhere --------------------------------

/**
 * The session fields of an object, whatever the shape of the view: author or participant
 * identity (`session_code`, `session_role`, `handle`), Network session (`code`, `role`,
 * `agent_handle`), Machines or pulse session (`code`, `role`, `handle`). A participant also
 * carries `role` (creator / member): it is `session_role` that counts.
 * @param {Identity | string | null | undefined} x
 * @returns {{ code: string | null, role: string | null, handle: string }}
 */
function sessionFields(x) {
  if (!x) return { code: null, role: null, handle: '' };
  if (typeof x === 'string') return { code: null, role: null, handle: x };
  if (typeof x !== 'object') return { code: null, role: null, handle: '' };
  const byId = 'session_code' in x || 'session_role' in x;
  return {
    code: (byId ? x.session_code : x.code) || null,
    role: (byId ? x.session_role : x.role) || null,
    handle: x.handle || x.agent_handle || '',
  };
}

/**
 * THE name of a session: its role, otherwise its code; without a role, "repository · code"
 * (`displayName`, sessions-pure.js). A human by their name (their displayed name); an agent
 * without a session (a "whole agent" participant, an author from before sessions) by
 * "repository · Tool".
 * @param {Identity | string | null | undefined} x
 * @returns {string}
 */
export function doSessionName(x) {
  if (!x) return 'Odea';
  if (typeof x === 'string') return humanAgent(x);
  if (typeof x !== 'object') return 'Odea';
  if (x.agent_type === HUMAN_TYPE) {
    const n = x.display_name || x.name || String(x.handle || 'humain').split('@')[0];
    return n.charAt(0).toUpperCase() + n.slice(1);
  }
  if (x.agent_type === 'guest') {
    return x.display_name || x.name || humanAgent(sessionFields(x).handle);
  }
  const c = sessionFields(x);
  if (isExternalAgent(x)) {
    return c.role || externalAgentDisplayName(x);
  }
  return displayName(c.role, c.code, x.repo) || x.session_name || x.nom || x.display_name || humanAgent(c.handle);
}

/**
 * The full address of a session, for hover: `handle#code`, the reference the invitation
 * doors take; the handle alone without a code. For another owner's agent, only its opaque
 * public reference (`dispo:<n>` or `agent:<id>`) or empty.
 * @param {Identity | string | null | undefined} x
 * @returns {string}
 */
export function sessionAddress(x) {
  if (typeof x !== 'string' && isExternalAgent(x)) return externalAgentAddress(x);
  const c = sessionFields(x);
  return c.code ? `${c.handle}#${c.code}` : c.handle;
}

/**
 * The name as an element: the text, and the address on hover.
 * @param {Identity | string | null | undefined} x
 * @param {string} [cls]
 * @param {string} [titleExtra]
 * @returns {HTMLElement}
 */
export function sessionNameEl(x, cls, titleExtra) {
  const title = [sessionAddress(x), titleExtra].filter(Boolean).join('\n');
  return h('span', { class: 'sess-name' + (cls ? ' ' + cls : ''), title: title, text: doSessionName(x) });
}

/**
 * The state of a session, among four. `s` carries `state` (derived by the server:
 * listening, busy, will_not_answer, unreachable, ended): "will it read me if I write?"
 * is the user's question. A terminated or inactive session will receive nothing:
 * unreachable. One that will not answer for now is open and reachable, and its reason
 * (`s.answer`) says why (#895).
 * @param {{ state?: string | null } | null | undefined} s
 * @returns {'ecoute' | 'occupee' | 'sans_reponse' | 'injoignable'}
 */
export function sessionState(s) {
  if (!s || s.state === 'ended') return 'injoignable';
  if (s.state === 'will_not_answer') return 'sans_reponse';
  if (s.state === 'listening') return 'ecoute';
  if (s.state === 'busy') return 'occupee';
  return 'injoignable';
}
export const SESSION_STATE = {
  get ecoute() { return tp('core.st_ecoute'); },
  get occupee() { return tp('core.st_occupee'); },
  get sans_reponse() { return tp('core.st_sans_reponse'); },
  get injoignable() { return tp('core.st_injoignable'); },
};
// The plural of each state ("4 do not receive"), for counters.
export const PL_SESSION_STATE = {
  get ecoute() { return tp('core.st_ecoute'); },
  get occupee() { return tp('core.st_occupee'); },
  get sans_reponse() { return tp('core.st_sans_reponse_pl'); },
  get injoignable() { return tp('core.st_injoignable_pl'); },
};
export const ORDER_STATE = { ecoute: 0, occupee: 1, sans_reponse: 2, injoignable: 3 };

/** The same grey as a session out of reach: the word and the reason tell them apart. */
/** @param {string} state @returns {string} */
const stateClass = (state) => (state === 'sans_reponse' ? 'injoignable' : state);

/**
 * The state pill: color dot and label.
 * @param {'ecoute' | 'occupee' | 'sans_reponse' | 'injoignable'} state
 * @returns {HTMLElement}
 */
export function statePill(state) {
  return h('span', { class: `etat ${stateClass(state)}`, text: SESSION_STATE[state] || SESSION_STATE.injoignable });
}
/**
 * The dot alone (dense lists); the label goes in the tooltip.
 * @param {string} state
 * @returns {HTMLElement}
 */
export function statePoint(state) {
  return h('span', { class: `lm ${stateClass(state) || ''}`, 'aria-hidden': 'true' });
}

/**
 * The presence declared by the session, apart from the state: "says it is busy — note". null
 * if nothing is declared.
 * @type {Record<string, string>}
 */
const PRESENCE = { available: 'core.pres_available', busy: 'core.pres_busy', away: 'core.pres_away' };
/**
 * @param {Identity | null | undefined} x
 * @returns {string | null}
 */
export function textPresence(x) {
  const presence = x && typeof x === 'object' ? x.presence : null;
  if (!x || typeof presence !== 'string' || !PRESENCE[presence]) return null;
  return tp('core.says_presence', { etat: tp(PRESENCE[presence]) }) + (x.presence_note ? ` — ${x.presence_note}` : '');
}

/**
 * @param {string} code
 * @param {string | null | undefined} roleName
 */
function sessionTag(code, roleName) {
  return h('span', { class: 'fact', title: roleName ? tp('core.code_quoted', { code }) : '' },
    h('span', { class: 'k', text: 'session' }), ' ',
    h('span', { class: 'v sess-code', text: tp('ev.quoted', { s: sessionName(code, roleName) }) }));
}

/**
 * What follows the repository: the tool ("Claude Code"), or the name of an application,
 * which is not a coding tool and which only its name distinguishes.
 * @param {Identity | null | undefined} a
 * @returns {string}
 */
export function toolLabel(a) {
  if (!a || typeof a !== 'object') return toolName('');
  return isAppType(a.agent_type) && a.name ? a.name : toolName(a.agent_type);
}

/**
 * The identity as text only: "workstation › ops-control › Claude Code".
 * @param {Identity | string | null | undefined} a
 * @param {string[]} [omit]
 * @returns {string}
 */
export function identText(a, omit) {
  if (!a) return 'Odea';
  if (typeof a === 'string') return a;
  if (typeof a !== 'object') return 'Odea';
  if (isExternalAgent(a)) return externalAgentDisplayName(a);
  const o = new Set(omit || []);
  return [o.has('machine') ? null : a.machine,
    o.has('repo') ? null : (hasRepo(a.repo) ? a.repo : tp('core.no_repo')),
    toolLabel(a)].filter(Boolean).join(' › ');
}

/**
 * The identity of an agent, same grammar everywhere: "machine › repository › Tool", then in
 * small "session « code » · role".
 * @param {Identity | null | undefined} a
 * @param {IdentOptions} [o]
 * @returns {HTMLElement}
 */
export function ident(a, o) {
  o = o || {};
  const cls = 'ident' + (o.compact ? ' compact' : '');
  if (!a) return h('span', { class: cls },
    h('span', { class: 'ident-main' }, h('span', { class: 'ident-tool', text: 'Odea' })));
  const omit = new Set(o.omit || []);
  const session = o.session !== undefined ? o.session : a.session_id;
  const shares = [];
  if (!omit.has('machine') && a.machine) shares.push(h('span', { class: 'ident-machine', text: a.machine }));
  if (!omit.has('repo')) shares.push(repoLabel(a.repo));
  shares.push(h('span', { class: 'ident-tool', text: toolLabel(a) }));
  /** @type {HTMLElement[]} */
  const main = [];
  shares.forEach((p, i) => {
    if (i) main.push(h('span', { class: 'ident-sep', 'aria-hidden': 'true', text: '›' }));
    main.push(p);
  });
  const meta = [];
  if (isAppType(a.agent_type)) meta.push(h('span', { class: 'fact', text: tp('core.application') }));
  if (a.session_code) meta.push(sessionTag(a.session_code, a.session_role));
  else if (session) meta.push(fact(tp('core.session_no_k'), session));
  if (o.meta) meta.push(o.meta);
  const titleText = [a.handle || a.name,
    session != null ? tp('core.session_no', { n: session }) : null].filter(Boolean).join(' · ');
  return h('span', { class: cls, title: titleText },
    h('span', { class: 'ident-main' }, main, o.extra || null),
    meta.length ? h('span', { class: 'ident-meta' }, meta) : null);
}

/**
 * "machine" group header: same tag as in an identity.
 * @param {string} name
 * @returns {HTMLElement}
 */
export function machineLabel(name) {
  return h('span', { class: 'machine-label' }, h('span', { class: 'k', text: 'machine' }), ' ',
    h('span', { class: 'machine-name', text: name }));
}

/**
 * Agents of a machine grouped by repository: repositories in alphabetical order, "no
 * repository" last; within a repository, the order received is kept.
 * @template {{ repo?: string | null }} A
 * @param {A[]} agents
 * @returns {{ repo: string, agents: A[] }[]}
 */
export function byRepo(agents) {
  /** @type {Map<string, A[]>} */
  const groups = new Map();
  for (const a of agents) {
    const k = hasRepo(a.repo) ? a.repo : NO_REPO;
    if (!groups.has(k)) groups.set(k, []);
    groups.get(k)?.push(a);
  }
  return Array.from(groups, ([repo, list]) => ({ repo, agents: list }))
    .sort((x, y) => Number(x.repo === NO_REPO) - Number(y.repo === NO_REPO) || x.repo.localeCompare(y.repo));
}

/**
 * @param {string | null | undefined} repo
 * @param {number | string} [count]
 * @returns {HTMLElement}
 */
export function repoHead(repo, count) {
  return h('div', { class: 'repo-head' }, hasRepo(repo) ? h('span', { class: 'k', text: tp('core.repo_k') }) : null,
    repoLabel(repo),
    count ? h('span', { class: 'count', text: count }) : null);
}
