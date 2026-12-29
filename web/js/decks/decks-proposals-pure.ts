
import type { DeckBlock } from './decks-blocks-pure.ts';
import type { DeckChoice } from './decks-choices-pure.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import { WORDS } from '../documents/documents-pure.ts';
import { DEFAULT_CHOICE, statusLabel } from './decks-choices-pure.ts';
import { CAPTION_MAX } from './decks-attachments-pure.ts';
import { SECTION_DESCRIPTION_MAX, SECTION_TITLE_MAX } from './decks-filing-pure.ts';

export type DiffKind = 'saut' | 'ajout' | 'retrait' | 'contexte';

export type DiffLine = { genre: DiffKind, texte: string };

export type ProposalFailureBody = {
  error?: string,
  state?: string,
  why?: string,
  block?: DeckBlock | null,
  current_version?: number,
};

export type ProposalFailure = {
  status?: number,
  message?: string,
  body?: ProposalFailureBody | null,
} | null | undefined;

export type CorrectionTarget = {
  type?: string,
  caption?: string | null,
  content?: string | null,
  version?: number,
} | null | undefined;

export type VersionItem = {
  by?: unknown,
  operation: string,
  status?: string | null,
  proposal?: number | null,
};

export const CONTENT_MAX = 100000;


export const REASON_MAX = 500;


export function proposable(b: { open_proposals?: unknown[] } | null | undefined): b is { open_proposals: unknown[] } {
  return !!b && Array.isArray(b.open_proposals);
}


export function openOnesOf(b: { open_proposals?: unknown[] } | null | undefined): number[] {
  return proposable(b) ? b.open_proposals.filter((x): x is number => Number.isInteger(x)) : [];
}


export function documentProposals(doc: { open_proposals?: unknown } | null | undefined): number {
  return doc && Number.isInteger(doc.open_proposals) ? (doc.open_proposals as number) : 0;
}


export function proposalsLabel(n: number): string { return tn('trv.proposals', n); }


export const correctPath = (tid: number | string, id: number | string): string => `/api/v3/ui/threads/${tid}/blocks/${id}/proposals`;


export const proposalPath = (tid: number | string, p: number | string): string => `/api/v3/threads/${tid}/proposals/${p}`;


export const decidePath = (tid: number | string, p: number | string, action: string): string => `/api/v3/ui/threads/${tid}/proposals/${p}/${action}`;


export const versionsPath = (tid: number | string, id: number | string): string => `/api/v3/threads/${tid}/blocks/${id}/versions`;


export function correctedField(b: { type?: string } | null | undefined): 'caption' | 'content' {
  return b && b.type === 'attachment' ? 'caption' : 'content';
}

export function isCaptionCorrection(b: { type?: string } | null | undefined): boolean { return correctedField(b) === 'caption'; }


export function textToCorrect(b: { type?: string, caption?: string | null, content?: string | null } | null | undefined): string {
  if (!b) return '';
  return String((correctedField(b) === 'caption' ? b.caption : b.content) || '');
}


function sectionRefusal(t: string): string | null {
  const l = t.split('\n');
  const i = l.findIndex((x) => x.trim());
  const title = i < 0 ? '' : l[i].replace(/^\s{0,3}#{1,6}\s*/, '').replace(/\s+#+\s*$/, '').replace(/\s+/g, ' ').trim();
  const desc = i < 0 ? '' : l.slice(i + 1).join('\n').trim();
  if (!title) return tp('trv.sec_title_first_line');
  if (title.length > SECTION_TITLE_MAX) return tp('trv.sec_title_long', { n: title.length, max: SECTION_TITLE_MAX });
  if (desc.length > SECTION_DESCRIPTION_MAX) {
    return tp('trv.sec_desc_long', { n: desc.length, max: SECTION_DESCRIPTION_MAX });
  }
  return null;
}


export function correctionBody(
  b: CorrectionTarget,
  text: unknown,
  reason?: unknown,
): { erreur: string } | { corps: Record<string, unknown> } {
  const field = correctedField(b);
  const t = field === 'caption' ? String(text || '').trim() : String(text || '').replace(/\r\n?/g, '\n');
  const m = String(reason || '').trim();
  if (t.trim() === textToCorrect(b).replace(/\r\n?/g, '\n').trim()) return { erreur: tp('trv.corr_unchanged') };
  if (field === 'content' && !t.trim()) return { erreur: tp('trv.corr_empty') };
  if (field === 'content' && t.length > CONTENT_MAX) return { erreur: tp('trv.corr_text_long', { n: t.length, max: CONTENT_MAX }) };
  if (field === 'caption' && t.length > CAPTION_MAX) return { erreur: tp('trv.corr_caption_long', { n: t.length, max: CAPTION_MAX }) };
  if (b && b.type === 'section') {
    const r = sectionRefusal(t);
    if (r) return { erreur: r };
  }
  if (m.length > REASON_MAX) return { erreur: tp('trv.corr_reason_long', { n: m.length, max: REASON_MAX }) };
  const version = b?.version;
  return { corps: m ? { version, [field]: t, reason: m } : { version, [field]: t } };
}


export function diffLines(diff: unknown): DiffLine[] {
  const out: DiffLine[] = [];
  let chunkList = 0;
  for (const l of String(diff || '').replace(/\r\n?/g, '\n').split('\n')) {
    if (!l || l.startsWith('--- ') || l.startsWith('+++ ') || l.startsWith('\\')) continue;
    if (l.startsWith('@@')) {
      if (chunkList++) out.push({ genre: 'saut', texte: '' });
      continue;
    }
    const c = l[0];
    out.push({ genre: c === '+' ? 'ajout' : c === '-' ? 'retrait' : 'contexte', texte: l.slice(1) });
  }
  const row: DiffLine[] = [];
  for (let i = 0; i <= out.length; i++) {
    const x = out[i];
    if (x && (x.genre === 'ajout' || x.genre === 'retrait')) continue;
    let j = i - 1;
    while (j >= 0 && (out[j].genre === 'ajout' || out[j].genre === 'retrait')) j--;
    const run = out.slice(j + 1, i);
    row.push(...run.filter((y) => y.genre === 'retrait'), ...run.filter((y) => y.genre === 'ajout'));
    if (x) row.push(x);
  }
  return row;
}


export function diffSummary(lines: readonly DiffLine[]): { ajouts: number, retraits: number } {
  return { ajouts: lines.filter((l) => l.genre === 'ajout').length, retraits: lines.filter((l) => l.genre === 'retrait').length };
}


export function blockLineDiff(oldText: unknown, newText: unknown): { ajouts: number, retraits: number, lines: DiffLine[] } {
  const a = String(oldText || '').replace(/\r\n?/g, '\n').split('\n');
  const b = String(newText || '').replace(/\r\n?/g, '\n').split('\n');
  if (a.length === b.length && a.every((l, i) => l === b[i])) {
    return { ajouts: 0, retraits: 0, lines: [] };
  }
  const m = a.length;
  const n = b.length;
  // Avoid quadratic DP cost on blocks over 200 lines.
  if (m * n > 40000) {
    let p = 0;
    while (p < m && p < n && a[p] === b[p]) p++;
    let sa = m - 1;
    let sb = n - 1;
    while (sa >= p && sb >= p && a[sa] === b[sb]) { sa--; sb--; }
    const lines: DiffLine[] = [];
    for (let i = p; i <= sa; i++) lines.push({ genre: 'retrait', texte: a[i] });
    for (let j = p; j <= sb; j++) lines.push({ genre: 'ajout', texte: b[j] });
    return { ...diffSummary(lines), lines };
  }
  const dp = Array.from({ length: m + 1 }, () => new Uint16Array(n + 1));
  for (let i = m - 1; i >= 0; i--) {
    for (let j = n - 1; j >= 0; j--) {
      dp[i][j] = a[i] === b[j] ? dp[i + 1][j + 1] + 1 : Math.max(dp[i + 1][j], dp[i][j + 1]);
    }
  }
  const raw: DiffLine[] = [];
  let i = 0;
  let j = 0;
  while (i < m && j < n) {
    if (a[i] === b[j]) { raw.push({ genre: 'contexte', texte: a[i] }); i++; j++; }
    else if (dp[i + 1][j] >= dp[i][j + 1]) { raw.push({ genre: 'retrait', texte: a[i] }); i++; }
    else { raw.push({ genre: 'ajout', texte: b[j] }); j++; }
  }
  while (i < m) raw.push({ genre: 'retrait', texte: a[i++] });
  while (j < n) raw.push({ genre: 'ajout', texte: b[j++] });
  const keep = new Set<number>();
  for (let k = 0; k < raw.length; k++) {
    if (raw[k].genre !== 'contexte') {
      if (k > 0) keep.add(k - 1);
      keep.add(k);
      if (k + 1 < raw.length) keep.add(k + 1);
    }
  }
  const lines: DiffLine[] = [];
  let prevIdx = -1;
  for (let k = 0; k < raw.length; k++) {
    if (!keep.has(k)) continue;
    if (prevIdx !== -1 && k > prevIdx + 1) lines.push({ genre: 'saut', texte: '' });
    lines.push(raw[k]);
    prevIdx = k;
  }
  return { ...diffSummary(lines), lines };
}


export function proposalTitle(
  p: { author?: unknown, operation?: string } | null | undefined,
  nameIt?: ((author: unknown) => unknown) | null,
): string {
  let who = '';
  try { who = p && p.author && nameIt ? String(nameIt(p.author) || '').trim() : ''; } catch (_x) { who = ''; }
  return tp(p && p.operation === 'archive' ? 'trv.prop_archive' : 'trv.prop_edit', { qui: who || tp('trv.someone_cap') });
}


export function staleNotice(
  p: { stale?: boolean, base_version?: number, block_version?: number } | null | undefined,
): string | null {
  if (!p || !p.stale) return null;
  return tp('trv.prop_stale', { base: p.base_version, cur: p.block_version });
}


export function decidableItem(p: { state?: string } | null | undefined): boolean { return !!p && p.state === 'open'; }


const CLOSED_STATES: Record<string, string> = { accepted: 'trv.prop_accepted', rejected: 'trv.prop_refused', withdrawn: 'trv.prop_withdrawn' };


export function proposalRefusal(e: ProposalFailure, m: { le: string, Ce: string } = WORDS.document): string {
  const b: ProposalFailureBody = (e && e.body) || {};
  if (e && e.status === 0) return tp('trv.err_no_reply');
  if (b.error === 'secret_refuse') return tp('trv.err_text_secret');
  if (b.error === 'proposal_closed') return tp('trv.err_prop_closed', { etat: tp(CLOSED_STATES[b.state || ''] || 'trv.prop_decided'), le: m.le });
  if (b.error === 'stale_version' || b.error === 'proposal_stale') return tp('trv.err_block_changed');
  if (b.error === 'thread_closed') return tp('trv.err_closed_write', { le: m.le });
  if (b.error === 'document_archived') return tp('trv.err_archived_write', { ce: m.Ce });
  if (b.error === 'block_archived') return tp('trv.err_block_archived_edit');
  if (e && (e.status === 404 || e.status === 405) && (!b.error || b.error === 'not_found' || b.error === 'method_not_allowed')) {
    return tp('trv.err_no_props_srv');
  }
  return b.why || (e && e.message) || tp('trv.err_action_failed');
}


export function staleState(e: ProposalFailure): { bloc: DeckBlock, version: number } | null {
  const b = e && e.body;
  if (!e || e.status !== 409 || !b || !b.block || !['stale_version', 'proposal_stale'].includes(b.error || '')) return null;
  return { bloc: b.block, version: Number.isInteger(b.current_version) ? (b.current_version as number) : (b.block.version as number) };
}


const VERSION_ACTIONS: Record<string, string> = { add: 'trv.ver_added', edit: 'trv.ver_edited', move: 'trv.ver_moved', archive: 'trv.ver_archived', restore: 'trv.ver_restored' };


export function versionLine(
  v: VersionItem,
  nameIt?: ((by: unknown) => unknown) | null,
  choice: readonly DeckChoice[] | null = DEFAULT_CHOICE,
): { quoi: string, proposition: string | null } {
  let who = '';
  try { who = v && v.by && nameIt ? String(nameIt(v.by) || '').trim() : ''; } catch (_x) { who = ''; }
  let action = VERSION_ACTIONS[v.operation] ? tp(VERSION_ACTIONS[v.operation]) : v.operation;
  if (v.operation === 'status') action = v.status === 'to_review' ? tp('trv.ver_reset_to_see') : statusLabel(v.status || '', choice);
  return { quoi: who ? tp('trv.ver_by', { geste: action, qui: who }) : action,
    proposition: Number.isInteger(v.proposal) ? tp('trv.ver_from_prop', { n: v.proposal }) : null };
}


export function recentVersions<T extends { version: number }>(versions: readonly T[] | null | undefined): T[] {
  return [...(versions || [])].sort((a, b) => b.version - a.version);
}

export function responseVersions<T>(response: { versions?: T[], items?: T[] } | null | undefined): T[] {
  return (response && (response.versions || response.items)) || [];
}

export function versionHasAttachment(version: { attachment?: unknown, piece_id?: unknown } | null | undefined): boolean {
  return !!version && (version.attachment != null || version.piece_id != null);
}
