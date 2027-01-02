import { fingerprint, inventedText } from './names-hidden-texts-pure.ts';
import type { Say, TextKind } from './names-hidden-texts-pure.ts';
import type { NameKind } from './names-hidden-words-pure.ts';

export interface PublicNames {
  tools: Iterable<string>;
  toolLabels: Iterable<string>;
  providers: Iterable<string>;
  models: Iterable<string>;
}

export type Dict = Record<string, unknown>;
export type Named = (kind: NameKind, real: string) => string;
export type Rule = (text: string, among: Dict, named: Named) => string;

const NO_PROJECT = 'aucun';
const PEOPLE_TYPES = ['human', 'guest'];
const SEPARATORS = /([\s@.\-_]+)/;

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

function agentRule(tools: Set<string>, toolLabels: Set<string>): Rule {
  const bySize = [...tools].sort((one, two) => two.length - one.length);
  return (text, _among, named) => {
    const fallback = /^(agent of )(.+?)( · .+)?$/.exec(text);
    const label = text.includes(' · ') ? text.slice(text.lastIndexOf(' · ') + 3) : '';
    const tail = toolLabels.has(label) ? ` · ${label}` : '';
    if (fallback) return fallback[1] + person(fallback[2], {}, named) + tail;
    if (/^external agent( · |$)/.test(text)) return text.slice(0, 14) + tail;
    const at = text.lastIndexOf('@');
    if (at < 0 && (tail || /\s/.test(text))) return withCaseOf(text, named('agent', tail ? text.slice(0, -tail.length) : text)) + tail;
    const left = at < 0 ? text : text.slice(0, at), machine = at < 0 ? '' : `@${named('machine', text.slice(at + 1))}`;
    const tool = bySize.find((id) => left.endsWith(`-${id}`));
    return (tool ? `${project(left.slice(0, -tool.length - 1), {}, named)}-${tool}` : project(left, {}, named)) + machine;
  };
}

export function namingRules(publicNames: PublicNames, say: Say): Record<string, Rule> {
  const tools = new Set([...publicNames.tools, ...PEOPLE_TYPES]);
  const toolLabels = new Set(publicNames.toolLabels), providers = new Set(publicNames.providers);
  const models = new Set(publicNames.models);
  const agent = agentRule(tools, toolLabels);
  const someone: Rule = (text, among, named) => (
    PEOPLE_TYPES.includes(String(among.agent_type)) || among.human === true || among.author_code === null
      ? person : agent)(text, among, named);
  const written = (kind: TextKind): Rule => (text) => inventedText(kind, text, say);
  const sessionName: Rule = (text, among, named) => {
    if (text === among.code) return named('code', text);
    if (typeof among.code === 'string' && text === `${among.repo} · ${among.code}`) {
      return `${project(String(among.repo), {}, named)} · ${named('code', among.code)}`;
    }
    return inventedText('role', text, say);
  };
  const tool: Rule = (text, _among, named) => (tools.has(text) ? text : named('label', text));
  const provider: Rule = (text, _among, named) => (providers.has(text) ? text : named('label', text));
  const model: Rule = (text, _among, named) => {
    const parts = text.replace(/\[1m\]$/, '').split('/');
    const last = (parts.pop() || '').replace(/-\d{8}$/, '');
    return models.has(last) && parts.every((part) => providers.has(part)) ? text : named('label', text);
  };
  const token: Rule = (text) => fingerprint(text).toString(36) + fingerprint(`${text} `).toString(36);
  const zone: Rule = (text) => {
    try { new Intl.DateTimeFormat(undefined, { timeZone: text }); return text; } catch { return 'UTC'; }
  };

  return {
    place_key: plain('place'), repo: project, project, scope_project: project, context_projects: project,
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
    'crew.crew_name': cased('team'), 'crew.structure_name': cased('team'),
    'structure_seat.key': plain('label'), 'structure_seat.name': written('role'),
    organization: cased('team'), machine: plain('machine'),
    account_label: cased('label'), spaces: plain('label'), context_tags: cased('label'), label: cased('label'),
    'items.key': plain('label'),
    role: written('role'), session_role: written('role'),
    subject: written('subject'), thread_subject: written('subject'), goal: written('subject'),
    activity_rev: token, next_cursor: token,
    agent_type: tool, tool, adapter: tool, tools: tool, provider, model, timezone: zone,
  };
}
