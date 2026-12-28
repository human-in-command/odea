import { projectMachines } from './repositories-machines-pure.ts';

export type ProjectView = import('../../../tests/front/types/api.generated.js').Apiv3ProjectView;
export type Project = Partial<ProjectView>;
export type Machine = import('../../../tests/front/types/api.generated.js').Apiv3MachineOverview;
export type MachineRepository = import('../../../tests/front/types/api.generated.js').Apiv3MachineRepository;
export type SheetlessRepository = MachineRepository & {machine: string, host: Machine};
export type WhoHandlesMatch = {kind: string, referred_by: string[], score: number};
export type Translate = (key: string, vars?: Record<string, unknown>) => string;
export type TranslateCount = (key: string, n: number) => string;

export const FILTERS = ['all', 'active', 'to_review', 'stale', 'archived'];

export function matchesFilter(repo: Project | null | undefined, filter: string): boolean {
  if (!repo) return false;
  switch (filter) {
    case 'active':
      return repo.status === 'active';
    case 'to_review':
      return repo.mark === 'to_review' || repo.mark === 'disputed' || repo.current_version === 0;
    case 'stale':
      return Boolean(repo.stale) && repo.status === 'active';
    case 'archived':
      return repo.status === 'archived';
    case 'all':
    default:
      return repo.status !== 'archived';
  }
}

export function repoActivityScore(repo: Project | null | undefined) {
  if (!repo) return 0;
  if (typeof repo.activity_score === 'number') return repo.activity_score;
  if (repo.activity && typeof repo.activity.score === 'number') return repo.activity.score;
  return 0;
}

export function sortRepositoriesByActivity<P extends Project>(items: P[] | null | undefined): P[] {

  return [...(items || [])].sort((a, b) => {
    const sa = a && a.status === 'active' ? 0 : 1;
    const sb = b && b.status === 'active' ? 0 : 1;
    if (sa !== sb) return sa - sb;
    const scoreDiff = repoActivityScore(b) - repoActivityScore(a);
    if (scoreDiff !== 0) return scoreDiff;
    const la = (a && a.activity && a.activity.last_activity_at) || '';
    const lb = (b && b.activity && b.activity.last_activity_at) || '';
    if (la !== lb) return lb.localeCompare(la);
    return String((a && a.display_name) || '').toLowerCase()
      .localeCompare(String((b && b.display_name) || '').toLowerCase());
  });
}

export function cardMachines(repo: Project | null | undefined, machines: Machine[] | null | undefined) {
  const byMachine = new Map((machines || []).map((host) => [host.machine, host]));
  const seen = new Set();
  const out: {machine: string, online: boolean, path: string, role: string}[] = [];
  for (const p of (repo && repo.presences) || []) {
    if (!p || p.archived_at || !p.machine || seen.has(p.machine)) continue;
    seen.add(p.machine);
    const host = byMachine.get(p.machine) || null;
    const online = typeof p.machine_online === 'boolean'
      ? p.machine_online
      : Boolean(host && host.connector && host.connector.alive);
    out.push({
      machine: p.machine,
      online,
      path: p.path || '',
      role: p.role || '',
    });
  }
  return out.sort((a, b) => {
    if (a.online !== b.online) return a.online ? -1 : 1;
    return a.machine.toLowerCase().localeCompare(b.machine.toLowerCase());
  });
}

function machineSignature(project: Project, machines: Machine[] | null | undefined): string {
  return cardMachines(project, machines)
    .map((m) => `${m.machine.toLowerCase()}:${m.online ? 'online' : 'offline'}`)
    .sort()
    .join('\n');
}

/**
 * Omit host chips when every catalog project shares identical online machines;
 * `projects` must be unfiltered.
 */
export function cardMachineChips(project: Project, machines: Machine[] | null | undefined, projects: Project[] = [project]): Array<{kind: string, machine?: string, online?: boolean, path?: string}> {
  const hosts = cardMachines(project, machines);
  if (hosts.length === 0) return [{ kind: 'none' }];
  if (!hosts.some((host) => host.online)) return [{ kind: 'offline' }];
  const signature = machineSignature(project, machines);
  const uniform = (projects || []).every((p) => machineSignature(p, machines) === signature);
  if (uniform && hosts.every((host) => host.online)) return [];
  return hosts.map((host) => ({ kind: 'host', machine: host.machine, online: host.online, path: host.path }));
}

export function formatActivitySummary(repo: Project | null | undefined, tnFn: TranslateCount) {
  const act = repo && repo.activity;
  if (!act) return '';
  const parts = [];
  if (act.live_sessions > 0) parts.push(tnFn('repos.activity_live', act.live_sessions));
  else if (act.recent_sessions > 0) parts.push(tnFn('repos.activity_sessions', act.recent_sessions));
  if (act.open_threads > 0) parts.push(tnFn('repos.activity_threads', act.open_threads));
  else if (act.recent_threads > 0) parts.push(tnFn('repos.activity_recent_threads', act.recent_threads));
  return parts.join(' · ');
}

export function filterRepositories<P extends Project>(items: P[] | null | undefined, filter: string, query: string): P[] {

  const q = String(query || '').trim().toLowerCase();
  const filtered = (items || []).filter((r) => {
    if (!matchesFilter(r, filter)) return false;
    if (!q) return true;
    const sh = r.sheet;
    const hay = [
      r.display_name || '',
      (sh && sh.title) || '',
      (sh && sh.mission) || '',
      (sh && sh.purpose) || '',
      (sh && sh.project_key) || '',
      ...(r.active_agents || []).map((a) => a.handle),
      ...(r.presences || []).filter((p) => !p.archived_at).map((p) => p.machine),
    ].join(' ').toLowerCase();
    return hay.includes(q);
  });
  return sortRepositoriesByActivity(filtered);
}

export function mergeWhoHandlesResults<P extends Project>(items: P[] | null | undefined, whResponse: Partial<import('../../../tests/front/types/api.generated.js').Apiv3WhoHandlesResponse> | null | undefined, filter: string, query: string): (P & {_match?: WhoHandlesMatch})[] {

  const q = String(query || '').trim();
  if (!q || !whResponse || !Array.isArray(whResponse.results) || whResponse.results.length === 0) {
    return filterRepositories(items, filter, query);
  }
  const byId = new Map((items || []).map((r) => [r.id, r]));
  const seen = new Set();
  const out: (P & {_match?: WhoHandlesMatch})[] = [];
  for (const hit of whResponse.results) {
    if (!hit) continue;
    const repo = byId.get(hit.repository_id);
    if (!repo || seen.has(repo.id) || !matchesFilter(repo, filter)) continue;
    seen.add(repo.id);
    out.push({
      ...repo,
      _match: {
        kind: hit.match_kind || 'handles',
        referred_by: Array.isArray(hit.referred_by) ? hit.referred_by : [],
        score: hit.score || 0,
      },
    });
  }
  for (const repo of filterRepositories(items, filter, query)) {
    if (!seen.has(repo.id)) {
      seen.add(repo.id);
      out.push(repo);
    }
  }
  return out;
}

export function projectLaunchPrefill(repo: Project | null | undefined, machines: Machine[] | null | undefined) {
  if (!repo) return { initialRepo: '', initialMachine: '' };
  const hosts = cardMachines(repo, machines);
  const preferred = hosts.find((host) => host.online) || hosts[0] || null;
  const entries = projectMachines(repo, machines);
  const matchingEntry = preferred
    ? entries.find((e) => e.machine === preferred.machine)
    : entries[0];
  const declaredName = matchingEntry
    && Array.isArray(matchingEntry.repositories)
    && matchingEntry.repositories[0]
    && matchingEntry.repositories[0].name;
  const fallbackName = String(repo.display_name || '').trim().split('/').filter(Boolean).pop() || '';
  return {
    initialRepo: String(declaredName || fallbackName || ''),
    initialMachine: preferred ? preferred.machine : '',
  };
}

export function filterCounts(items: Project[] | null | undefined) {
  const list = items || [];
  return {
    all: list.filter((r) => matchesFilter(r, 'all')).length,
    active: list.filter((r) => matchesFilter(r, 'active')).length,
    to_review: list.filter((r) => matchesFilter(r, 'to_review')).length,
    stale: list.filter((r) => matchesFilter(r, 'stale')).length,
    archived: list.filter((r) => matchesFilter(r, 'archived')).length,
  };
}

export function parseLines(text: string | null | undefined) {
  return String(text || '')
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter(Boolean);
}

export function joinLines(items: string[] | null | undefined) {
  return (items || []).filter(Boolean).join('\n');
}

export function parseReferenceLines(text: string | null | undefined) {
  return parseLines(text).map((line) => {
    const idx = line.indexOf('|');
    if (idx < 0) return { topic: line, target_display_name: '', note: '' };
    return {
      topic: line.slice(0, idx).trim(),
      target_display_name: line.slice(idx + 1).trim(),
      note: '',
    };
  }).filter((r) => r.topic || r.target_display_name);
}

export function formatReferenceLines(refs: Partial<import('../../../tests/front/types/api.generated.js').Apiv3ReferenceEntry>[] | null | undefined) {
  return (refs || []).map((r) => {
    const topic = String((r && r.topic) || '').trim();
    const target = String((r && r.target_display_name) || '').trim();
    return target ? `${topic} | ${target}` : topic;
  }).filter(Boolean).join('\n');
}

export function repoBadges(repo: Project | null | undefined) {
  if (!repo) return [];
  const out: {kind: string, tone: string}[] = [];
  if (repo.status === 'archived') out.push({ kind: 'archived', tone: 'muted' });
  if (repo.current_version === 0) out.push({ kind: 'no_sheet', tone: 'warn' });
  if (repo.mark === 'to_review') out.push({ kind: 'to_review', tone: 'bad' });
  if (repo.mark === 'disputed') out.push({ kind: 'disputed', tone: 'bad' });
  if (repo.stale && Number(repo.current_version) > 0 && repo.status === 'active') {
    out.push({ kind: 'stale', tone: 'warn' });
  }
  return out;
}

export function cardHeading(repo: Project | null | undefined) {
  if (!repo) return '';
  const title = repo.sheet && repo.sheet.title ? String(repo.sheet.title).trim() : '';
  return title || repo.display_name || '';
}

const HEADING_SEPARATORS = [' — ', ' – ', ' - ', ' : ', ': ', ' | '];

/** Strip tagline suffix on cards because description shows it and full title sits in tooltip. */
export function cardShortHeading(repo: Project | null | undefined) {
  const full = cardHeading(repo);
  let cut = -1;
  for (const sep of HEADING_SEPARATORS) {
    const i = full.indexOf(sep);
    if (i > 0 && (cut < 0 || i < cut)) cut = i;
  }
  const short = cut > 0 ? full.slice(0, cut).trim() : full;
  return short || full;
}

const KNOWN_PF_KINDS = new Set([
  'agent_handle',
  'other_repository',
  'repository_key',
  'forge_host',
  'machine_name',
  'ip_address',
  'port',
  'path',
  'domain',
]);

const KNOWN_PF_FIELDS = new Set([
  'title',
  'mission',
  'purpose',
  'responsibilities',
  'what_to_ask',
  'out_of_scope',
]);

export function formatPreflightField(field: string | null | undefined, tFn: Translate) {
  const raw = String(field || '').trim();
  if (!raw) return '';
  const m = /^([a-z_]+)\[(\d+)\]$/.exec(raw);
  if (m && KNOWN_PF_FIELDS.has(m[1])) {
    return `${tFn(`repos.pf_field_${m[1]}`)} [${Number(m[2]) + 1}]`;
  }
  if (KNOWN_PF_FIELDS.has(raw)) {
    return tFn(`repos.pf_field_${raw}`);
  }
  return raw;
}

export function formatPreflightIssue(issue: Partial<import('../../../tests/front/types/api.generated.js').Apiv3PreflightIssue> | null | undefined, tFn: Translate) {
  if (!issue) return { field: '', message: '', suggestion: '' };
  const field = formatPreflightField(issue.field, tFn);
  const kind = String(issue.kind || '').trim();
  const matched = String(issue.matched || '').trim();
  if (!KNOWN_PF_KINDS.has(kind)) {
    return {
      field,
      message: String(issue.message || ''),
      suggestion: String(issue.suggestion || ''),
    };
  }
  let subKind = kind;
  if (kind === 'ip_address' && matched.toLowerCase() === 'localhost') {
    subKind = 'localhost';
  } else if (kind === 'domain' && /^https?:\/\//i.test(matched)) {
    subKind = 'url';
  }
  const vars = { matched };
  return {
    field,
    message: tFn(`repos.pf_msg_${subKind}`, vars),
    suggestion: tFn(`repos.pf_sug_${subKind}`, vars),
  };
}

export function formatMarkReason(raw: string | null | undefined, tFn: Translate, tnFn?: TranslateCount) {
  const text = String(raw || '').trim();
  if (!text) return '';
  return text
    .split(';')
    .map((part) => {
      const s = part.trim();
      if (!s) return '';
      const pf = /^(\d+)\s+pre-flight issue\(s\) to reformulate$/i.exec(s);
      if (pf) {
        const n = Number(pf[1]);
        return tnFn ? tnFn('repos.mark_preflight', n) : tFn(n <= 1 ? 'repos.mark_preflight_one' : 'repos.mark_preflight_many', { n });
      }
      if (/^title must be written manually for a pro repository before external sharing$/i.test(s)) {
        return tFn('repos.mark_pro_title');
      }
      const rest = /^Restored from v(\d+) with (\d+) pre-flight issue\(s\) or empty title$/i.exec(s);
      if (rest) {
        return tFn('repos.mark_restored_issues', { v: Number(rest[1]), n: Number(rest[2]) });
      }
      return s;
    })
    .filter(Boolean)
    .join(' · ');
}

export const projectPath = (id: number | string | undefined) => `/projects/${id}`;

export function sheetlessPath(machine: string, key: string | null | undefined) {
  return `/projects/sans-fiche/${encodeURIComponent(machine)}/${encodeURIComponent((key as string))}`; // encodeURIComponent coerces null/undefined to string
}

export function projectsTarget(segments: string[] | null | undefined) {
  const parts = segments || [];
  if (parts.length === 1 && /^\d+$/.test(parts[0])) return { id: Number(parts[0]) };
  if (parts[0] === 'sans-fiche' && parts.length === 3) {
    return { machine: decodeURIComponent(parts[1]), key: decodeURIComponent(parts[2]) };
  }
  return null;
}

export function formatDiffValue(val: unknown, emptyLabel: string = '(empty)') {
  if (val === null || val === undefined || val === '') return emptyLabel;
  if (Array.isArray(val)) {
    if (val.length === 0) return emptyLabel;
    return val.map((item) => {
      if (item && typeof item === 'object') {
        const topic = String(item.topic || '').trim();
        const target = String(item.target_display_name || '').trim();
        return target ? `${topic} → ${target}` : topic;
      }
      return String(item);
    }).join(' · ');
  }
  return String(val);
}

export function formatProjectAlertSummary(alert: Partial<import('../../../tests/front/types/api.generated.js').ForYouProjectAlertJSON> | null | undefined, tFn: Translate) {
  if (!alert) return '';
  if (alert.kind === 'human_version_modified') {
    return tFn('pt.project_alert_human', {
      actor: alert.actor_label || 'agent',
      base: alert.base_version,
      new: alert.new_version,
    });
  }
  if (alert.kind === 'conflicting_edits') {
    return tFn('pt.project_alert_conflict', {
      base: alert.base_version,
      base_author: alert.base_author || 'agent',
      new: alert.new_version,
      new_author: alert.new_author || alert.actor_label || 'agent',
    });
  }
  return tFn('pt.project_alert_dispute', {
    actor: alert.actor_label || 'agent',
    reason: alert.reason || '—',
  });
}

export function activeMandate(repo: Project | null | undefined) {
  const m = repo && repo.mandate;
  if (!m || !m.active || !String(m.scope || '').trim()) return null;
  return m;
}

export function revokedMandates(repo: Project | null | undefined) {
  const list = (repo && Array.isArray(repo.mandate_history)) ? repo.mandate_history : [];
  return list.filter((m) => m && !m.active);
}
