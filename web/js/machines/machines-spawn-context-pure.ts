import { tp } from '../i18n/i18n-pure.ts';
import { RE_EFFORT_LABEL } from './machines-model-variants-pure.ts';
import { connectedMachines, foldCard, machineRepos, repoIndex } from './machines-participants-pure.ts';
import type { OfferRepos, RepoEntry } from './machines-participants-pure.ts';

export type OfferIn = OfferRepos & { deprecated?: boolean };
export type ParticipantIn = {
  agent_type?: string | null;
  session_id?: unknown;
  session_ended_at?: unknown;
  repo?: string | null;
  machine?: string | null;
};
export type DraftIn = {
  repo?: string | null;
  folder?: string | object | null;
  machine?: string | null;
  tool?: string | null;
  role?: string | null;
  brief?: string | null;
  touched?: boolean;
};
export type SessionIn = {
  repo?: string | null;
};
export type ThreadIn = {
  id?: string | number | null;
  repos?: string[] | null;
  depots?: string[] | null;
  participants?: Array<{ repo?: string | null } | null> | null;
  sujet?: string | null;
  subject?: string | null;
};

export function threadContext(participants: ParticipantIn[] | null | undefined, offers: OfferIn[] | null | undefined): { repo: string; machine: string } {
  const offs = (offers || []).filter((o) => o && o.machine && o.tool);
  const machineList = connectedMachines(offs);
  const byMachine: Map<string, Set<string>> = new Map<string, Set<string>>(machineList.map((m) => [m, new Set(machineRepos(offs, m).map((d) => d.nom))]));
  const candidates = (participants || []).filter((p) => p && p.agent_type && p.agent_type !== 'human');
  const score = (aliveOnly: boolean) => {
    const accounts: Map<string, number> = new Map();
    for (const p of candidates) {
      const aliveOne = p.session_id != null && !p.session_ended_at;
      if (aliveOnly && !aliveOne) continue;
      const repo = typeof p.repo === 'string' && p.repo.trim() && p.repo !== 'aucun' ? p.repo.trim() : '';
      const machineRef = typeof p.machine === 'string' ? p.machine.trim() : '';
      const ownRepos = byMachine.get(machineRef);
      if (repo && machineRef && ownRepos && ownRepos.has(repo)) {
        const key = `${machineRef}|${repo}`;
        accounts.set(key, (accounts.get(key) || 0) + 1);
      } else if (repo) {
        const m = machineForRepo(offs, repo, '', machineRef);
        const mRepos = m ? byMachine.get(m) : undefined;
        if (m && mRepos && mRepos.has(repo)) {
          const key = `${m}|${repo}`;
          accounts.set(key, (accounts.get(key) || 0) + 1);
        }
      }
    }
    let best: { cle: string; n: number } | null = null;
    for (const [key, n] of accounts.entries()) {
      if (!best || n > best.n) best = { cle: key, n };
    }
    if (!best) return null;
    const [machineName, repo] = best.cle.split('|');
    return { repo: repo, machine: machineName };
  };
  const found = score(true) || score(false);
  if (found) return found;
  const soleMachine = candidates.map((p) => p.machine).find((m) => m != null && machineList.includes(m)) || '';
  return { repo: '', machine: soleMachine };
}

export function orderedRepos(offers: OfferIn[] | null | undefined, recentOnes: unknown[] | null | undefined) {
  const all = repoIndex(offers).depots;
  const byName = new Map<string, RepoEntry>(all.map((d) => [d.nom, d]));
  const head: Array<RepoEntry & { recent: boolean }> = [];
  const seenOnes: Set<string> = new Set();
  for (const r of recentOnes || []) {
    const name = typeof r === 'string' ? r.trim() : '';
    const d = name && byName.get(name);
    if (!d || d.manquant || seenOnes.has(name)) continue;
    seenOnes.add(name);
    head.push({ ...d, recent: true });
  }
  const next = all.filter((d) => !seenOnes.has(d.nom)).map((d) => ({ ...d, recent: false }));
  return [...head, ...next];
}

/**
 * Avoid alphabetical bias by picking the machine with the most spawnable tools.
 */
export function machineForRepo(offers: OfferIn[] | null | undefined, repo: string | null | undefined, currentOne: string | null | undefined = '', preferredOne: string | null | undefined = ''): string {
  const offs = (offers || []).filter((o) => o && o.machine && o.tool);
  const idx = repoIndex(offs);
  const d = repo ? idx.depots.find((x) => x.nom === repo) : null;
  const allowedOnes = d ? d.machines : connectedMachines(offs);
  if (!allowedOnes.length) return '';
  if (allowedOnes.length === 1) return allowedOnes[0];
  if (preferredOne && allowedOnes.includes(preferredOne)) return preferredOne;
  if (currentOne && allowedOnes.includes(currentOne)) return currentOne;
  const toolCount = (m: string) => offs.filter((o) => o.machine === m && !o.deprecated
    && (!repo || (o.repositories || []).some((x) => x === repo || (typeof x === 'object' && x !== null && x.name === repo))
      || (o.repository_details || []).some((x) => x && x.name === repo))).length;
  return allowedOnes.slice().sort((a, b) => toolCount(b) - toolCount(a))[0];
}

export function autoLaunchRole({ role: roleName, toolLabel, modelLabel, repo, folder, subject }: { role?: string | null; toolLabel?: string | null; modelLabel?: string | null; repo?: string | null; folder?: string | null; subject?: string | null } = {}): string {
  const typed = String(roleName || '').replace(/[\r\n]+/g, ' ').trim();
  if (typed) return typed.slice(0, 60);
  // Labels come from chosenModelLabel and toolLabel: strip using the same keys regardless of language.
  const fallback = tp('machines.tool_default');
  const escaped = (txt: string) => txt.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  const end = (txt: string) => new RegExp(`${escaped(txt)}$`, 'i');
  const mod = String(modelLabel || '')
    .replace(new RegExp(`^${escaped(fallback)}\\s*·\\s*`, 'i'), '')
    .replace(end(tp('machines.model_agora_default').replace('{nom}', '')), '')
    .replace(end(tp('machines.model_default').replace('{nom}', '')), '')
    .replace(RE_EFFORT_LABEL, '')
    .trim();
  const who = (mod && mod !== fallback ? mod : String(toolLabel || 'Agent').trim())
    .replace(end(tp('machines.tool_deprecated').replace('{nom}', '')), '');
  const folderName = folder ? String(folder).replace(/[\\/]+$/, '').split(/[\\/]/).pop() : '';
  const place = String(repo || folderName || subject || '').replace(/[\r\n]+/g, ' ').trim();
  const base = place ? `${who} · ${place}` : who;
  return base.slice(0, 60).trim() || 'Session';
}

export function completeDraft(draft: DraftIn | null | undefined, offers: OfferIn[] | null | undefined): boolean {
  const b: DraftIn = draft || {};
  if (!b.repo && !b.folder) return false;
  return (offers || []).some((o) => o && o.machine === b.machine && o.tool === b.tool);
}

export function includeAutoDraft({ door, linesCount = 0, draft, offers }: { door?: string | null; linesCount?: number; draft?: DraftIn | null; offers?: OfferIn[] | null } = {}): boolean {
  if (!completeDraft(draft, offers)) return false;
  const b: DraftIn = draft || {};
  const explicit = Boolean(String(b.role || '').trim() || String(b.brief || '').trim());
  if (door === 'lancer') return linesCount === 0 || !!b.touched || explicit;
  return explicit;
}

export function splitSessionsByRepo<T extends SessionIn>(aliveOnes: T[] | null | undefined, repo: string | null | undefined): { ofRepo: T[]; others: T[] } {
  const d = String(repo || '').trim().toLowerCase();
  if (!d) return { ofRepo: [], others: aliveOnes || [] };
  const ofRepo: T[] = [];
  const others: T[] = [];
  for (const x of aliveOnes || []) {
    if (String(x.repo || '').trim().toLowerCase() === d) ofRepo.push(x);
    else others.push(x);
  }
  return { ofRepo, others };
}

export function sortThreadsByRepo<T extends ThreadIn>(threads: T[] | null | undefined, repo: string | null | undefined): Array<{ thread: T; sameRepo: boolean }> {
  const d = String(repo || '').trim().toLowerCase();
  const list = (threads || []).slice();
  if (!d) return list.map((thread) => ({ thread, sameRepo: false }));
  const matches = (f: ThreadIn) => {
    const idle = (f.repos || f.depots || []).map((r) => String(r || '').toLowerCase());
    if (idle.includes(d)) return true;
    const shares = (f.participants || []).map((p) => String((p && p.repo) || '').toLowerCase());
    if (shares.includes(d)) return true;
    return foldCard(f.sujet || f.subject || '').includes(foldCard(d));
  };
  const yes: Array<{ thread: T; sameRepo: boolean }> = [];
  const no: Array<{ thread: T; sameRepo: boolean }> = [];
  for (const thread of list) {
    if (matches(thread)) yes.push({ thread, sameRepo: true });
    else no.push({ thread, sameRepo: false });
  }
  return [...yes, ...no];
}
