
import type { DeckBlock } from './decks-blocks-pure.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import { WORDS } from '../documents/documents-pure.ts';
import type { DiffLine } from './decks-correction-pure.ts';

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


export const proposalPath = (tid: number | string, p: number | string): string => `/api/v3/threads/${tid}/proposals/${p}`;


export const decidePath = (tid: number | string, p: number | string, action: string): string => `/api/v3/ui/threads/${tid}/proposals/${p}/${action}`;


export function diffLines(diff: unknown): DiffLine[] {
  const out: DiffLine[] = [];
  let chunkList = 0;
  for (const l of String(diff || '').replace(/\r\n?/g, '\n').split('\n')) {
    if (!l || l.startsWith('--- ') || l.startsWith('+++ ') || l.startsWith('\\')) continue;
    if (l.startsWith('@@')) {
      if (chunkList++) out.push({ kind: 'saut', text: '' });
      continue;
    }
    const c = l[0];
    out.push({ kind: c === '+' ? 'ajout' : c === '-' ? 'retrait' : 'contexte', text: l.slice(1) });
  }
  const row: DiffLine[] = [];
  for (let i = 0; i <= out.length; i++) {
    const x = out[i];
    if (x && (x.kind === 'ajout' || x.kind === 'retrait')) continue;
    let j = i - 1;
    while (j >= 0 && (out[j].kind === 'ajout' || out[j].kind === 'retrait')) j--;
    const run = out.slice(j + 1, i);
    row.push(...run.filter((y) => y.kind === 'retrait'), ...run.filter((y) => y.kind === 'ajout'));
    if (x) row.push(x);
  }
  return row;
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
  return tp('trv.prop_stale');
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
