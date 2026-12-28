import { tp } from '../i18n/i18n-pure.js';
import type { Apiv3LaunchRefusalDetails } from '../../../tests/front/types/api.generated.js';

export type RepoIn = {
  key?: string | null;
  path?: string | null;
  name?: string | null;
  state?: string | null;
  checked?: boolean;
  declared?: boolean;
  under_root?: string | null;
  tools?: string[] | null;
  missing?: boolean;
  ignored?: boolean;
  to_approve?: boolean;
};

export type RootIn = {
  path?: string | null;
  state?: string | null;
  trust_new?: boolean;
};

export type RefusalError = {
  status?: number;
  body?: { error?: string; why?: unknown; details?: unknown } | null;
};

export type RepoGroup = {
  racine: RootIn | null;
  aApprouver: RepoIn[];
  approuves: RepoIn[];
  ignores: RepoIn[];
  depots: RepoIn[];
};

// Box is authoritative: unchecking a repo under a trusted root excludes it so the root no longer approves it.
const RE_READER = /^[A-Za-z]:/;
function comparable(filePath: string | null | undefined): string {
  let c = String(filePath || '');
  if (RE_READER.test(c)) c = c.replace(/\//g, '\\').toLowerCase();
  while (c.length > 1 && /[\\/]$/.test(c) && !/^[a-z]:\\$/.test(c)) c = c.slice(0, -1);
  return c;
}

export function underRoot(filePath: string | null | undefined, roots: Array<string | null | undefined> | null | undefined): string | null {
  const c = comparable(filePath);
  if (!c) return null;
  let better: string | null = null;
  for (const r of roots || []) {
    const k = comparable(r);
    if (!k) continue;
    const separator = RE_READER.test(k) ? '\\' : '/';
    const within = c === k || c.startsWith(k.endsWith(separator) ? k : k + separator);
    if (within && (!better || k.length > comparable(better).length)) better = r ?? null;
  }
  return better;
}

export function trustedRoots(roots: RootIn[] | null | undefined): string[] {
  return (roots || []).filter((r) => r && r.state === 'confirmed' && r.trust_new)
    .flatMap((r) => (r.path ? [r.path] : []));
}

export function repoSlot(d: RepoIn, trust: string[] | null | undefined) {
  const checked = !!d.checked;
  const declare = d.declared !== false;
  const tools = (d.tools || []).join(', ') || tp('machines.the_tool');
  let tagLabel: [string, string] | null = null;
  let note: string | null = null;
  let help: string;
  if (checked && d.under_root) {
    note = tp('machines.depot_by_root', { racine: d.under_root });
    help = tp('machines.depot_by_root_tip', { racine: d.under_root, outils: tools });
  } else if (checked) {
    help = tp('machines.depot_checked_tip', { outils: tools });
  } else if (d.state === 'excluded') {
    tagLabel = [tp('machines.depot_unchecked'), 'faint'];
    const r = underRoot(d.key || d.path, trust);
    if (r) note = tp('machines.depot_excluded_from_root', { racine: r });
    help = tp('machines.depot_unchecked_tip', { outils: tools, malgre: r ? tp('machines.depot_despite_root', { racine: r }) : '' });
  } else {
    tagLabel = declare ? [tp('machines.depot_to_approve'), 'nonoff'] : null;
    help = tp('machines.depot_unapproved_tip');
  }
  if (d.missing) {
    return { coche: checked, vers: checked ? 'excluded' : 'confirmed', classe: 'manquant', etiquette: null,
      note: tp('machines.missing_note'),
      aide: tp('machines.missing_tip') };
  }
  if (!declare) {
    tagLabel = [tp('machines.depot_no_longer'), 'faint'];
    help += tp('machines.depot_no_longer_more');
  }
  const cssClass = !declare || d.state === 'excluded' ? 'exclu' : (checked ? '' : 'a-confirmer');
  return { coche: checked, vers: checked ? 'excluded' : 'confirmed', classe: cssClass, etiquette: tagLabel, note, aide: help };
}

export function missingRefusal(err: RefusalError | null | undefined, body: { machine?: string | null; repository?: string | null; folder?: string | null } | null | undefined): string | null {
  const b = err && err.body;
  if (!err || err.status !== 409 || !b || b.error !== 'depot_manquant') return null;
  const c = body || {};
  const key = typeof b.why === 'string' ? (/le dépôt (.+?) est coché sur/.exec(b.why) || [])[1] : null;
  const what = c.repository ? tp('machines.missing_repo_named', { depot: c.repository })
    : c.folder ? tp('machines.missing_repo_folder', { dossier: c.folder })
      : key ? tp('machines.missing_repo_key', { depot: key }) : tp('machines.missing_repo_this');
  return tp('machines.missing_repo_msg', { quoi: what,
    machine: c.machine ? tp('machines.missing_on_machine', { machine: c.machine }) : '' });
}

export function rootOption(r: RootIn | null | undefined) {
  if (!r || r.state !== 'confirmed') return null;
  const checked = !!r.trust_new;
  return { coche: checked, vers: checked ? 'excluded' : 'confirmed',
    libelle: tp('machines.trust_new'),
    note: checked ? tp('machines.trust_new_note') : null,
    aide: tp('machines.trust_new_tip', { racine: r.path }) };
}

export function repoGroups(repos: RepoIn[] | null | undefined, roots: RootIn[] | null | undefined): RepoGroup[] {
  const hasPath = (r: RootIn | null | undefined): r is RootIn & { path: string } => !!r && !!r.path && r.state !== 'absent';
  const rs = (roots || []).filter(hasPath);
  const par: Map<string, RepoIn[]> = new Map();
  for (const r of rs) par.set(r.path, []);
  const outside: RepoIn[] = [];
  for (const d of repos || []) {
    const r = underRoot(d.key || d.path, rs.map((x) => x.path));
    const bucket = r === null ? outside : par.get(r);
    if (bucket) bucket.push(d);
  }
  const relegated = (d: RepoIn) => d.declared === false && !d.missing;
  const sortBy = (a: RepoIn, b: RepoIn) => Number(relegated(a)) - Number(relegated(b))
    || String(a.name).localeCompare(String(b.name), 'fr', { sensitivity: 'base' });
  const group = (root: RootIn | null, l: RepoIn[]): RepoGroup => {
    const ignored = (d: RepoIn) => !!d.ignored && !d.checked;
    const pendingWait = (d: RepoIn) => d.declared !== false && !d.checked;
    const toApprove = l.filter((d) => !ignored(d) && pendingWait(d)).sort(sortBy);
    const approved = l.filter((d) => !ignored(d) && !pendingWait(d)).sort(sortBy);
    const ignoredOnes = l.filter(ignored).sort(sortBy);
    return { racine: root, aApprouver: toApprove, approuves: approved, ignores: ignoredOnes, depots: [...toApprove, ...approved] };
  };
  const out = rs.filter((r) => (par.get(r.path) || []).length || r.state === 'confirmed')
    .map((r) => group(r, par.get(r.path) || []));
  if (outside.length) out.push(group(null, outside));
  return out;
}

export function approvalRequested(err: RefusalError | null | undefined) {
  const b = err && err.body;
  if (!err || err.status !== 409 || !b || b.error !== 'repository_needs_approval') return null;
  // body.details is typed unknown; launch-refusal shape is asserted here.
  const d = (b.details || {}) as Apiv3LaunchRefusalDetails;
  if (!d.machine_id || !d.key) return null;
  return { machine_id: d.machine_id, machine: d.machine, tool: d.tool || null, repository: d.repository || null, key: d.key,
    path: d.path || d.key };
}

export function approvalBody(a: { machine_id: string | number; key: string }) {
  return { machine_id: a.machine_id, kind: 'repository', key: a.key, state: 'confirmed' };
}

export function folderApproval(filePath: string | null | undefined, details: Array<{ path?: string | null; to_approve?: boolean }> | null | undefined, chosen: { to_approve?: boolean; repository?: boolean | string | null } | null | undefined): boolean | null {
  const withIt = (details || []).filter((d) => d && d.path);
  const r = underRoot(filePath, withIt.map((d) => d.path));
  if (r !== null) {
    const found = withIt.find((d) => d.path === r);
    return !!(found && found.to_approve);
  }
  if (chosen && chosen.repository) return !!chosen.to_approve;
  return null;
}

// Neutral note because 409 offers to approve on launch.
export const toApproveNote = () => tp('machines.note_approve');
