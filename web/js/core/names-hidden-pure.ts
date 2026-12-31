import { createNameBook } from './names-hidden-book-pure.ts';
import type { KnownPlaces } from './names-hidden-book-pure.ts';
import { CLOSED_VALUES } from './names-hidden-closed-pure.ts';
import { fingerprint, inventedText } from './names-hidden-texts-pure.ts';
import type { NameKind } from './names-hidden-words-pure.ts';

/** Public names, read from the catalog: tools, their labels, providers and models. */
export interface PublicNames {
  tools: Iterable<string>;
  toolLabels: Iterable<string>;
  providers: Iterable<string>;
  models: Iterable<string>;
}

type Dict = Record<string, unknown>;
type Named = (kind: NameKind, real: string) => string;
type Rule = (text: string, among: Dict, named: Named) => string;

export interface NameMask {
  masked: (reply: unknown) => unknown;
  text: (field: string, real: string) => string;
  key: (real: string) => string;
  original: (shown: string) => string | null;
  places: () => KnownPlaces;
}

const NO_PROJECT = 'aucun';
const PEOPLE_TYPES = ['human', 'guest'];
const SEPARATORS = /([\s@.\-_]+)/;
const DATE = /^\d{4}-\d\d-\d\d(T\d\d:\d\d(:\d\d(\.\d+)?)?(Z|[+-]\d\d:?\d\d)?)?$/;
const COLOR = /^#[0-9a-f]{6}$/i;
const NUMBER = /^\d+$/;

/** Structures a reply may hold; any other one is dropped whole. */
const STRUCTURES = new Set(`
  activity agents answer auto_handoff background_job_agents cache_lifetime children closed compaction_requested
  context context_half_hours context_projects context_tags counts deliveries delivery_blocked disconnection effort
  efforts end external guests handoff handoff_codes human_members human_participants humans items last3 last_activity
  last_hour launch_thread liaisons lifetime lives machines members messages metrics next_wakeup open organizations
  origin presence proposed reader_codes recent recent_series requested requested_effort requested_end resume roots
  scheduled_wakeups series sessions sessions_by_type shades shared_threads sharing slices slots spaces takeover_of
  takeovers team teams threads thresholds tokens tools trees unread usage user wakeup why_not window work_half_hours
  working_agents working_threads zcode`.trim().split(/\s+/));

const KEYED_BY_CODE = ['shades', 'takeovers'];
const KEYED_BY_NUMBER = ['working_threads'];

/** Keys of the scene: a session by its handle and code, a person by their handle. */
const KEY = /^(?:(s:)(.*)#([^#]*)|(h:)(.*?)(\|clos)?)$/;

function through(key: string, change: (field: string, part: string) => string | null): string | null {
  const [, session, handle, code, human, who, end] = KEY.exec(key) || [];
  const parts = session ? [change('agent_handle', handle), change('code', code)] : human ? [change('person', who)] : [null];
  if (parts.includes(null)) return null;
  return session ? `s:${parts[0]}#${parts[1]}` : `h:${parts[0]}${end || ''}`;
}

const withCaseOf = (real: string, shown: string): string => (/^\p{Lu}/u.test(real) ? shown.charAt(0).toUpperCase() + shown.slice(1) : shown);

const cased = (kind: NameKind): Rule => (text, _among, named) => withCaseOf(text, named(kind, text));
const plain = (kind: NameKind): Rule => (text, _among, named) => named(kind, text);
const project: Rule = (text, _among, named) => (text === NO_PROJECT ? text : named('project', text));

const person: Rule = (text, among, named) => {
  const at = text.lastIndexOf('@');
  if (at > 0 && !/\s/.test(text.slice(at))) return `${person(text.slice(0, at), among, named)}@${named('machine', text.slice(at + 1))}`;
  let first = true;
  return text.split(SEPARATORS).map((part, rank) => {
    if (rank % 2 || !part) return part;
    const kind = first ? 'who' : 'family';
    first = false;
    return withCaseOf(part, named(kind, part.toLowerCase()));
  }).join('');
};

export function createNameMask(publicNames: PublicNames, language: () => string, known?: KnownPlaces): NameMask {
  const book = createNameBook(known);
  const tools = new Set([...publicNames.tools, ...PEOPLE_TYPES]);
  const toolLabels = new Set(publicNames.toolLabels), providers = new Set(publicNames.providers);
  const models = new Set(publicNames.models);
  const bySize = [...tools].sort((one, two) => two.length - one.length);
  const originals = new Map<string, string>();
  const replies = new WeakMap<object, unknown>();

  const agent: Rule = (text, _among, named) => {
    const fallback = /^(agent of )(.+?)( · .+)?$/.exec(text);
    const label = text.includes(' · ') ? text.slice(text.lastIndexOf(' · ') + 3) : '';
    const tail = toolLabels.has(label) ? ` · ${label}` : '';
    if (fallback) return fallback[1] + person(fallback[2], {}, named) + tail;
    if (text === 'external agent' || text === `external agent${tail}`) return text;
    const at = text.lastIndexOf('@');
    if (at < 0 && (tail || /\s/.test(text))) return withCaseOf(text, named('agent', tail ? text.slice(0, -tail.length) : text)) + tail;
    const left = at < 0 ? text : text.slice(0, at), machine = at < 0 ? '' : `@${named('machine', text.slice(at + 1))}`;
    const tool = bySize.find((id) => left.endsWith(`-${id}`));
    return (tool ? `${project(left.slice(0, -tool.length - 1), {}, named)}-${tool}` : project(left, {}, named)) + machine;
  };
  const someone: Rule = (text, among, named) => (
    PEOPLE_TYPES.includes(String(among.agent_type)) || among.human === true || among.author_human === true
      ? person : agent)(text, among, named);
  const written = (kind: 'role' | 'subject' | 'message'): Rule => (text) => inventedText(kind, text, language());
  const sessionName: Rule = (text, among, named) => {
    if (text === among.code) return named('code', text);
    if (typeof among.code === 'string' && text === `${among.repo} · ${among.code}`) {
      return `${project(String(among.repo), {}, named)} · ${named('code', among.code)}`;
    }
    return inventedText('role', text, language());
  };
  const tool: Rule = (text, _among, named) => (tools.has(text) ? text : named('label', text));
  const provider: Rule = (text, _among, named) => (providers.has(text) ? text : named('label', text));
  const model: Rule = (text, _among, named) => {
    const parts = text.replace(/\[1m\]$/, '').replace(/:free$/, '').split('/');
    const last = (parts.pop() || '').replace(/-\d{8}$/, '');
    return models.has(last) && parts.every((part) => providers.has(part)) ? text : named('label', text);
  };
  const token: Rule = (text) => fingerprint(text).toString(36) + fingerprint(`${text} `).toString(36);
  const zone: Rule = (text) => {
    try { new Intl.DateTimeFormat('en', { timeZone: text }); return text; } catch { return 'UTC'; }
  };

  const rules: Record<string, Rule> = {
    repo: project, project, scope_project: project, context_projects: project,
    code: plain('code'), chain: plain('code'), handoff_codes: plain('code'), launcher_code: plain('code'),
    live_launcher_code: plain('code'), spawn_parent_code: plain('code'), session_code: plain('code'),
    author_code: plain('code'), reader_codes: plain('code'), successor_code: plain('code'),
    members: plain('code'), relaunch_of_code: plain('code'), from: plain('code'),
    launcher: (text, among, named) => (among.launcher_human === true ? person : plain('code'))(text, among, named),
    person, login: person, email: person, owner: person, owner_display_name: person, set_by: person,
    display_name: person, 'sessions.display_name': sessionName,
    handle: someone, author: someone, author_name: someone, 'human_members.handle': person,
    'humans.handle': person, 'guests.handle': person,
    agent, agent_handle: agent, agent_name: agent, agents: agent, working_agents: agent,
    background_job_agents: agent, via: agent,
    name: written('role'), 'sessions.name': sessionName, 'humans.name': person, 'guests.name': person,
    'external.name': someone, 'agents.name': agent, 'items.name': agent, 'teams.name': cased('team'),
    'team.name': cased('team'), 'liaisons.name': cased('team'), 'organizations.name': cased('team'),
    organization: cased('team'), machine: plain('machine'),
    account_label: cased('label'), spaces: plain('label'), context_tags: cased('label'), label: cased('label'),
    'items.key': plain('label'),
    role: written('role'), session_role: written('role'),
    subject: written('subject'), thread_subject: written('subject'), goal: written('subject'),
    activity_rev: token, next_cursor: token,
    agent_type: tool, tool, adapter: tool, tools: tool, provider, model, timezone: zone,
  };

  function shownText(field: string, parent: string, text: string, among: Dict, named: Named): string {
    if (!text) return text;
    const closed = Object.hasOwn(CLOSED_VALUES, field) ? CLOSED_VALUES[field] : null;
    if (closed && Object.hasOwn(closed, text)) return text;
    if (closed) return named('label', text);
    const from = `${parent}.${field}`;
    if (Object.hasOwn(rules, from)) return rules[from](text, among, named);
    if (Object.hasOwn(rules, field)) return rules[field](text, among, named);
    return DATE.test(text) || (field.startsWith('color') && COLOR.test(text)) ? text : inventedText('message', text, language());
  }

  const shown: Named = (kind, real) => book.shown(kind, real);

  function remember(real: string, out: string) {
    originals.set(out, real);
    if (!originals.has(out.toLowerCase())) originals.set(out.toLowerCase(), real.toLowerCase());
  }

  function walk(value: unknown, field: string, parent: string, among: Dict, named: Named): unknown {
    if (typeof value === 'string') {
      const out = shownText(field, parent, value, among, named);
      if (named === shown) remember(value, out);
      return out;
    }
    if (Array.isArray(value)) return value.map((item) => walk(item, field, parent, among, named));
    if (!value || typeof value !== 'object') return value;
    const out: Dict = {}, dict = value as Dict;
    for (const [key, held] of Object.entries(dict)) {
      if (KEYED_BY_CODE.includes(field)) out[named('code', key)] = walk(held, 'session', field, dict, named);
      else if (KEYED_BY_NUMBER.includes(field)) { if (NUMBER.test(key)) out[key] = walk(held, 'thread', field, dict, named); }
      else if (!held || typeof held !== 'object' || STRUCTURES.has(key)) out[key] = walk(held, key, field, dict, named);
    }
    return out;
  }

  function learn(visit: (named: Named) => unknown) {
    const met = new Map<NameKind, Set<string>>();
    visit((kind, real) => {
      let names = met.get(kind);
      if (!names) met.set(kind, names = new Set());
      names.add(real);
      return real;
    });
    for (const [kind, names] of met) book.learn(kind, names);
  }

  function text(field: string, real: string): string {
    const visit = (named: Named) => shownText(field, '', real, {}, named);
    learn(visit);
    const out = visit(shown);
    remember(real, out);
    return out;
  }

  return {
    masked(reply) {
      if (!reply || typeof reply !== 'object') return reply;
      if (!replies.has(reply)) {
        learn((named) => walk(reply, '', '', {}, named));
        replies.set(reply, walk(reply, '', '', {}, shown));
      }
      return replies.get(reply);
    },
    text,
    key: (real) => through(real, (field, part) => text(field, part)) ?? real,
    original: (value) => (KEY.test(value) ? through(value, (_field, part) => originals.get(part) ?? null) : originals.get(value) ?? null),
    places: book.places,
  };
}
