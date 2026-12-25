// @ts-check

import { projectMachines } from './repositories-machines-pure.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3ProjectView} ProjectView */
/** @typedef {Partial<ProjectView>} Project */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3MachineOverview} Machine */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3MachineRepository} MachineRepository */
/** @typedef {MachineRepository & {machine: string, host: Machine}} SheetlessRepository */
/** @typedef {{kind: string, referred_by: string[], score: number}} WhoHandlesMatch */
/** @typedef {(key: string, vars?: Record<string, unknown>) => string} Translate */
/** @typedef {(key: string, n: number) => string} TranslateCount */

export const FILTERS = ['all', 'active', 'to_review', 'stale', 'archived'];

/**
 * @param {Project | null | undefined} repo
 * @param {string} filter
 * @returns {boolean}
 */
export function matchesFilter(repo, filter) {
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

/**
 * @param {Project | null | undefined} repo
 */
export function repoActivityScore(repo) {
  if (!repo) return 0;
  if (typeof repo.activity_score === 'number') return repo.activity_score;
  if (repo.activity && typeof repo.activity.score === 'number') return repo.activity.score;
  return 0;
}

/**
 * @template {Project} P
 * @param {P[] | null | undefined} items
 * @returns {P[]}
 */
export function sortRepositoriesByActivity(items) {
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

/**
 * @param {Project | null | undefined} repo
 * @param {Machine[] | null | undefined} machines
 */
export function cardMachines(repo, machines) {
  const byMachine = new Map((machines || []).map((host) => [host.machine, host]));
  const seen = new Set();
  /** @type {{machine: string, online: boolean, path: string, role: string}[]} */
  const out = [];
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

/**
 * @param {Project} project
 * @param {Machine[] | null | undefined} machines
 * @returns {string}
 */
function machineSignature(project, machines) {
  return cardMachines(project, machines)
    .map((m) => `${m.machine.toLowerCase()}:${m.online ? 'online' : 'offline'}`)
    .sort()
    .join('\n');
}

/**
 * Omit host chips when every catalog project shares identical online machines;
 * `projects` must be unfiltered.
 * @param {Project} project
 * @param {Machine[] | null | undefined} machines
 * @param {Project[]} [projects]
 * @returns {Array<{kind: string, machine?: string, online?: boolean, path?: string}>}
 */
export function cardMachineChips(project, machines, projects = [project]) {
  const hosts = cardMachines(project, machines);
  if (hosts.length === 0) return [{ kind: 'none' }];
  if (!hosts.some((host) => host.online)) return [{ kind: 'offline' }];
  const signature = machineSignature(project, machines);
  const uniform = (projects || []).every((p) => machineSignature(p, machines) === signature);
  if (uniform && hosts.every((host) => host.online)) return [];
  return hosts.map((host) => ({ kind: 'host', machine: host.machine, online: host.online, path: host.path }));
}

/**
 * @param {Project | null | undefined} repo
 * @param {TranslateCount} tnFn
 */
export function formatActivitySummary(repo, tnFn) {
  const act = repo && repo.activity;
  if (!act) return '';
  const parts = [];
  if (act.live_sessions > 0) parts.push(tnFn('repos.activity_live', act.live_sessions));
  else if (act.recent_sessions > 0) parts.push(tnFn('repos.activity_sessions', act.recent_sessions));
  if (act.open_threads > 0) parts.push(tnFn('repos.activity_threads', act.open_threads));
  else if (act.recent_threads > 0) parts.push(tnFn('repos.activity_recent_threads', act.recent_threads));
  return parts.join(' · ');
}

/**
 * @template {Project} P
 * @param {P[] | null | undefined} items
 * @param {string} filter
 * @param {string} query
 * @returns {P[]}
 */
export function filterRepositories(items, filter, query) {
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

/**
 * @template {Project} P
 * @param {P[] | null | undefined} items
 * @param {Partial<import('../../../tests/front/types/api.generated.js').Apiv3WhoHandlesResponse> | null | undefined} whResponse
 * @param {string} filter
 * @param {string} query
 * @returns {(P & {_match?: WhoHandlesMatch})[]}
 */
export function mergeWhoHandlesResults(items, whResponse, filter, query) {
  const q = String(query || '').trim();
  if (!q || !whResponse || !Array.isArray(whResponse.results) || whResponse.results.length === 0) {
    return filterRepositories(items, filter, query);
  }
  const byId = new Map((items || []).map((r) => [r.id, r]));
  const seen = new Set();
  /** @type {(P & {_match?: WhoHandlesMatch})[]} */
  const out = [];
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

/**
 * @param {Project | null | undefined} repo
 * @param {Machine[] | null | undefined} machines
 */
export function projectLaunchPrefill(repo, machines) {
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

/**
 * @param {Project[] | null | undefined} items
 */
export function filterCounts(items) {
  const list = items || [];
  return {
    all: list.filter((r) => matchesFilter(r, 'all')).length,
    active: list.filter((r) => matchesFilter(r, 'active')).length,
    to_review: list.filter((r) => matchesFilter(r, 'to_review')).length,
    stale: list.filter((r) => matchesFilter(r, 'stale')).length,
    archived: list.filter((r) => matchesFilter(r, 'archived')).length,
  };
}

/**
 * @param {string | null | undefined} text
 */
export function parseLines(text) {
  return String(text || '')
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter(Boolean);
}

/**
 * @param {string[] | null | undefined} items
 */
export function joinLines(items) {
  return (items || []).filter(Boolean).join('\n');
}

/**
 * @param {string | null | undefined} text
 */
export function parseReferenceLines(text) {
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

/**
 * @param {Partial<import('../../../tests/front/types/api.generated.js').Apiv3ReferenceEntry>[] | null | undefined} refs
 */
export function formatReferenceLines(refs) {
  return (refs || []).map((r) => {
    const topic = String((r && r.topic) || '').trim();
    const target = String((r && r.target_display_name) || '').trim();
    return target ? `${topic} | ${target}` : topic;
  }).filter(Boolean).join('\n');
}

/**
 * @param {Project | null | undefined} repo
 */
export function repoBadges(repo) {
  if (!repo) return [];
  /** @type {{kind: string, tone: string}[]} */
  const out = [];
  if (repo.status === 'archived') out.push({ kind: 'archived', tone: 'muted' });
  if (repo.current_version === 0) out.push({ kind: 'no_sheet', tone: 'warn' });
  if (repo.mark === 'to_review') out.push({ kind: 'to_review', tone: 'bad' });
  if (repo.mark === 'disputed') out.push({ kind: 'disputed', tone: 'bad' });
  if (repo.stale && Number(repo.current_version) > 0 && repo.status === 'active') {
    out.push({ kind: 'stale', tone: 'warn' });
  }
  return out;
}

/**
 * @param {Project | null | undefined} repo
 */
export function cardHeading(repo) {
  if (!repo) return '';
  const title = repo.sheet && repo.sheet.title ? String(repo.sheet.title).trim() : '';
  return title || repo.display_name || '';
}

const HEADING_SEPARATORS = [' — ', ' – ', ' - ', ' : ', ': ', ' | '];

/**
 * Strip tagline suffix on cards because description shows it and full title sits in tooltip.
 * @param {Project | null | undefined} repo
 */
export function cardShortHeading(repo) {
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

/**
 * @param {string | null | undefined} field
 * @param {Translate} tFn
 */
export function formatPreflightField(field, tFn) {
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

/**
 * @param {Partial<import('../../../tests/front/types/api.generated.js').Apiv3PreflightIssue> | null | undefined} issue
 * @param {Translate} tFn
 */
export function formatPreflightIssue(issue, tFn) {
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

/**
 * @param {string | null | undefined} raw
 * @param {Translate} tFn
 * @param {TranslateCount} [tnFn]
 */
export function formatMarkReason(raw, tFn, tnFn) {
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

/**
 * @param {number | string | undefined} id
 */
export const projectPath = (id) => `/projects/${id}`;

/**
 * @param {string} machine
 * @param {string | null | undefined} key
 */
export function sheetlessPath(machine, key) {
  return `/projects/sans-fiche/${encodeURIComponent(machine)}/${encodeURIComponent(/** @type {string} */ (key))}`; // encodeURIComponent coerces null/undefined to string
}

/**
 * @param {string[] | null | undefined} segments
 */
export function projectsTarget(segments) {
  const parts = segments || [];
  if (parts.length === 1 && /^\d+$/.test(parts[0])) return { id: Number(parts[0]) };
  if (parts[0] === 'sans-fiche' && parts.length === 3) {
    return { machine: decodeURIComponent(parts[1]), key: decodeURIComponent(parts[2]) };
  }
  return null;
}

/**
 * @param {unknown} val
 * @param {string} [emptyLabel]
 */
export function formatDiffValue(val, emptyLabel = '(empty)') {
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

/**
 * @param {Partial<import('../../../tests/front/types/api.generated.js').ForYouProjectAlertJSON> | null | undefined} alert
 * @param {Translate} tFn
 */
export function formatProjectAlertSummary(alert, tFn) {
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

/**
 * @param {Project | null | undefined} repo
 */
export function activeMandate(repo) {
  const m = repo && repo.mandate;
  if (!m || !m.active || !String(m.scope || '').trim()) return null;
  return m;
}

/**
 * @param {Project | null | undefined} repo
 */
export function revokedMandates(repo) {
  const list = (repo && Array.isArray(repo.mandate_history)) ? repo.mandate_history : [];
  return list.filter((m) => m && !m.active);
}
