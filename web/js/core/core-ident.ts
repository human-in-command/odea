import { h } from './core-dom.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { createTints, LIGHT_BACKGROUNDS, DARK_BACKGROUNDS, SLOT_COLORS_LIGHT, sessionFold } from './tints-pure.ts';
import type { Takeovers } from './tints-pure.ts';
import { displayName } from '../sessions/sessions-pure.ts';
import { externalAgentAddress, externalAgentDisplayName, isExternalAgent } from '../participants/agent-name-pure.ts';
import { TOOLS } from './tools.ts';

export interface IdentOptions {
  compact?: boolean;
  omit?: string[];
  session?: number | string | null;
  meta?: Node;
  extra?: Node;
}

export type Identity = import('../participants/agent-name-pure.ts').AgentNameSource & {
  handle?: string | null;
  agent_handle?: string | null;
  code?: string | null;
  role?: string | null;
  session_code?: string | null;
  session_role?: string | null;
  session_name?: string | null;
  nom?: string | null;
  repo?: string | null;
  machine?: string | null;
  presence?: string | object | null;
  presence_note?: string | null;
  state?: string | null;
  session_id?: number | string | null;
};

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

const NO_REPO = 'aucun';
const isAppType = (t: string | null | undefined): boolean => !!(t && Object.hasOwn(TOOLS, t) && TOOLS[t] && TOOLS[t].free_name);

export function toolName(t: string | null | undefined): string { return t ? ((Object.hasOwn(TOOLS, t) && TOOLS[t] && TOOLS[t].name) || t) : '—'; }
export function hasRepo(repo: string | null | undefined): repo is string { return !!repo && repo !== NO_REPO; }

const tints = createTints((i, pal) => sessionFold(i, DARK_BACKGROUNDS, pal), DARK_BACKGROUNDS);
const lightTints = createTints((i, pal) => sessionFold(i, LIGHT_BACKGROUNDS, pal), LIGHT_BACKGROUNDS, SLOT_COLORS_LIGHT);

export function clearTints(t: { slots?: Record<string, number> | null; colors?: Record<string, string> | null; takeovers?: Takeovers | null; shades?: Record<string, number> | null } | null | undefined) { tints.poser(t); lightTints.poser(t); }

export function sessionStyle(code: string | null | undefined, repo: string | null | undefined): string {
  // Cast: a session without a code uses the fallback color keyed by null/undefined.
  const key = (code as string);
  const encodedRepo = hasRepo(repo) ? encodeURIComponent(repo).replace(/[()\u0027]/g, (char) => '%' + char.charCodeAt(0).toString(16).toUpperCase()) : '';
  const origin = encodedRepo && code ? `;--sess-of:${code} ${encodedRepo}` : '';
  return `--sess:${tints.color(key, repo)};--sess-light:${lightTints.color(key, repo)}${origin}`;
}

export function repaintSessionTints(root: ParentNode = document) {
  for (const el of root.querySelectorAll<HTMLElement>('[style*="--sess-of"]')) {
    const [code, repo] = el.style.getPropertyValue('--sess-of').trim().split(' ');
    if (!code || !repo) continue;
    const decodedRepo = decodeURIComponent(repo);
    el.style.setProperty('--sess', tints.color(code, decodedRepo));
    el.style.setProperty('--sess-light', lightTints.color(code, decodedRepo));
  }
}

export function tag(text: string | null | undefined, cls?: string, titleText?: string | null): HTMLElement { return h('span', { class: `tag ${cls || ''}`, text, title: titleText }); }

function repoLabel(repo: string | null | undefined) {
  return hasRepo(repo) ? h('span', { class: 'ident-repo', text: repo })
    : h('span', { class: 'ident-repo none', text: tp('core.no_repo') });
}

function fact(k: string, v: string | number) {
  return h('span', { class: 'fact' }, h('span', { class: 'k', text: k }), ' ',
    h('span', { class: 'v', text: String(v) }));
}

export function humanAgent(handle: string | null | undefined): string {
  if (!handle) return tp('core.an_agent');
  const name = String(handle).split('@')[0];
  for (const [k, f] of Object.entries(TOOLS)) {
    if (f && f.name && name.endsWith('-' + k)) return `${name.slice(0, -k.length - 1)} · ${f.name}`;
  }
  return name;
}

export const HUMAN_TYPE = 'human';

function sessionName(code: string | null | undefined, roleName: string | null | undefined) {
  return roleName || code || '';
}

function sessionFields(x: Identity | string | null | undefined): { code: string | null; role: string | null; handle: string } {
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

export function doSessionName(x: Identity | string | null | undefined): string {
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

export function sessionAddress(x: Identity | string | null | undefined): string {
  if (typeof x !== 'string' && isExternalAgent(x)) return externalAgentAddress(x);
  const c = sessionFields(x);
  return c.code ? `${c.handle}#${c.code}` : c.handle;
}

export function sessionNameEl(x: Identity | string | null | undefined, cls?: string, titleExtra?: string): HTMLElement {
  const title = [sessionAddress(x), titleExtra].filter(Boolean).join('\n');
  return h('span', { class: 'sess-name' + (cls ? ' ' + cls : ''), title: title, text: doSessionName(x) });
}

export function sessionState(s: { state?: string | null } | null | undefined): 'ecoute' | 'occupee' | 'sans_reponse' | 'injoignable' {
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
export const PL_SESSION_STATE = {
  get ecoute() { return tp('core.st_ecoute'); },
  get occupee() { return tp('core.st_occupee'); },
  get sans_reponse() { return tp('core.st_sans_reponse_pl'); },
  get injoignable() { return tp('core.st_injoignable_pl'); },
};
export const ORDER_STATE = { ecoute: 0, occupee: 1, sans_reponse: 2, injoignable: 3 };

// Same grey as unreachable; label and reason distinguish them.
const stateClass = (state: string): string => (state === 'sans_reponse' ? 'injoignable' : state);

export function statePill(state: 'ecoute' | 'occupee' | 'sans_reponse' | 'injoignable'): HTMLElement {
  return h('span', { class: `etat ${stateClass(state)}`, text: SESSION_STATE[state] || SESSION_STATE.injoignable });
}
export function statePoint(state: string): HTMLElement {
  return h('span', { class: `lm ${stateClass(state) || ''}`, 'aria-hidden': 'true' });
}

const PRESENCE: Record<string, string> = { available: 'core.pres_available', busy: 'core.pres_busy', away: 'core.pres_away' };
export function textPresence(x: Identity | null | undefined): string | null {
  const presence = x && typeof x === 'object' ? x.presence : null;
  if (!x || typeof presence !== 'string' || !PRESENCE[presence]) return null;
  return tp('core.says_presence', { etat: tp(PRESENCE[presence]) }) + (x.presence_note ? ` — ${x.presence_note}` : '');
}

function sessionTag(code: string, roleName: string | null | undefined) {
  return h('span', { class: 'fact', title: roleName ? tp('core.code_quoted', { code }) : '' },
    h('span', { class: 'k', text: 'session' }), ' ',
    h('span', { class: 'v sess-code', text: tp('ev.quoted', { s: sessionName(code, roleName) }) }));
}

export function toolLabel(a: Identity | null | undefined): string {
  if (!a || typeof a !== 'object') return toolName('');
  return isAppType(a.agent_type) && a.name ? a.name : toolName(a.agent_type);
}

export function identText(a: Identity | string | null | undefined, omit?: string[]): string {
  if (!a) return 'Odea';
  if (typeof a === 'string') return a;
  if (typeof a !== 'object') return 'Odea';
  if (isExternalAgent(a)) return externalAgentDisplayName(a);
  const o = new Set(omit || []);
  return [o.has('machine') ? null : a.machine,
    o.has('repo') ? null : (hasRepo(a.repo) ? a.repo : tp('core.no_repo')),
    toolLabel(a)].filter(Boolean).join(' › ');
}

export function ident(a: Identity | null | undefined, o?: IdentOptions): HTMLElement {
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
  const main: HTMLElement[] = [];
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

export function machineLabel(name: string): HTMLElement {
  return h('span', { class: 'machine-label' }, h('span', { class: 'k', text: 'machine' }), ' ',
    h('span', { class: 'machine-name', text: name }));
}

export function byRepo<A extends { repo?: string | null }>(agents: A[]): { repo: string; agents: A[] }[] {
  const groups = new Map<string, A[]>();
  for (const a of agents) {
    const k = hasRepo(a.repo) ? a.repo : NO_REPO;
    if (!groups.has(k)) groups.set(k, []);
    groups.get(k)?.push(a);
  }
  return Array.from(groups, ([repo, list]) => ({ repo, agents: list }))
    .sort((x, y) => Number(x.repo === NO_REPO) - Number(y.repo === NO_REPO) || x.repo.localeCompare(y.repo));
}

export function repoHead(repo: string | null | undefined, count?: number | string): HTMLElement {
  return h('div', { class: 'repo-head' }, hasRepo(repo) ? h('span', { class: 'k', text: tp('core.repo_k') }) : null,
    repoLabel(repo),
    count ? h('span', { class: 'count', text: count }) : null);
}
