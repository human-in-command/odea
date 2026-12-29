import type { DeckBlock } from './decks-blocks-pure.ts';
import type { DeckChoice } from './decks-choices-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { WORDS } from '../documents/documents-pure.ts';
import { DEFAULT_CHOICE, statusLabel } from './decks-choices-pure.ts';
import { headerBody, headerTitle } from './decks-blocks-pure.ts';
import { CAPTION_MAX } from './decks-attachments-pure.ts';
import { SECTION_DESCRIPTION_MAX, SECTION_TITLE_MAX } from './decks-filing-pure.ts';

export type DiffKind = 'saut' | 'ajout' | 'retrait' | 'contexte';

export type DiffLine = { kind: DiffKind, text: string };

export type CorrectionTarget = {
  type?: string,
  caption?: string | null,
  content?: string | null,
  version?: number,
} | null | undefined;

export type CorrectionBody = { version?: number, content?: string, caption?: string };

export type VersionItem = {
  by?: unknown,
  operation: string,
  status?: string | null,
  proposal?: number | null,
};

export const CONTENT_MAX = 100000;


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
): { error: string } | { body: CorrectionBody } {
  const field = correctedField(b);
  const t = field === 'caption' ? String(text || '').trim() : String(text || '').replace(/\r\n?/g, '\n');
  if (t.trim() === textToCorrect(b).replace(/\r\n?/g, '\n').trim()) return { error: tp('trv.corr_unchanged') };
  if (field === 'content' && !t.trim()) return { error: tp('trv.corr_empty') };
  if (field === 'content' && t.length > CONTENT_MAX) return { error: tp('trv.corr_text_long', { n: t.length, max: CONTENT_MAX }) };
  if (field === 'caption' && t.length > CAPTION_MAX) return { error: tp('trv.corr_caption_long', { n: t.length, max: CAPTION_MAX }) };
  if (b && b.type === 'section') {
    const r = sectionRefusal(t);
    if (r) return { error: r };
  }
  const version = b?.version;
  return { body: { version, [field]: t } };
}


export function diffSummary(lines: readonly DiffLine[]): { additions: number, removals: number } {
  return { additions: lines.filter((l) => l.kind === 'ajout').length, removals: lines.filter((l) => l.kind === 'retrait').length };
}


export function blockLineDiff(oldText: unknown, newText: unknown): { additions: number, removals: number, lines: DiffLine[] } {
  const a = String(oldText || '').replace(/\r\n?/g, '\n').split('\n');
  const b = String(newText || '').replace(/\r\n?/g, '\n').split('\n');
  if (a.length === b.length && a.every((l, i) => l === b[i])) {
    return { additions: 0, removals: 0, lines: [] };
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
    for (let i = p; i <= sa; i++) lines.push({ kind: 'retrait', text: a[i] });
    for (let j = p; j <= sb; j++) lines.push({ kind: 'ajout', text: b[j] });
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
    if (a[i] === b[j]) { raw.push({ kind: 'contexte', text: a[i] }); i++; j++; }
    else if (dp[i + 1][j] >= dp[i][j + 1]) { raw.push({ kind: 'retrait', text: a[i] }); i++; }
    else { raw.push({ kind: 'ajout', text: b[j] }); j++; }
  }
  while (i < m) raw.push({ kind: 'retrait', text: a[i++] });
  while (j < n) raw.push({ kind: 'ajout', text: b[j++] });
  const keep = new Set<number>();
  for (let k = 0; k < raw.length; k++) {
    if (raw[k].kind !== 'contexte') {
      if (k > 0) keep.add(k - 1);
      keep.add(k);
      if (k + 1 < raw.length) keep.add(k + 1);
    }
  }
  const lines: DiffLine[] = [];
  let prevIdx = -1;
  for (let k = 0; k < raw.length; k++) {
    if (!keep.has(k)) continue;
    if (prevIdx !== -1 && k > prevIdx + 1) lines.push({ kind: 'saut', text: '' });
    lines.push(raw[k]);
    prevIdx = k;
  }
  return { ...diffSummary(lines), lines };
}

export const correctionPath = (tid: number | string, id: number | string): string => `/api/v3/ui/threads/${tid}/blocks/${id}`;


export type CorrectionFailure = { status?: number, message?: string, body?: { error?: string, why?: string } | null } | null | undefined;

const REFUSALS: Record<string, string> = { secret_refuse: 'trv.err_text_secret', stale_version: 'trv.err_block_changed', block_archived: 'trv.err_block_archived_edit' };


export function correctionRefusal(e: CorrectionFailure, m: { le: string, Ce: string } = WORDS.document): string {
  if (e && e.status === 0) return tp('trv.err_no_reply');
  const code = e?.body?.error || '';
  if (code === 'thread_closed') return tp('trv.err_closed_write', { le: m.le });
  if (code === 'document_archived') return tp('trv.err_archived_write', { ce: m.Ce });
  if (REFUSALS[code]) return tp(REFUSALS[code]);
  return e?.body?.why || e?.message || tp('trv.err_action_failed');
}


export function correctedPanels(blocks: readonly DeckBlock[] | null | undefined): number {
  return (blocks || []).filter((b) => !b.archived && !!b.correction).length;
}


export function textBeforeCorrection(b: DeckBlock | null | undefined): string | null {
  const c = b?.correction;
  if (!b || !c || c.rewritten) return null;
  return String((correctedField(b) === 'caption' ? c.caption : c.content) || '');
}


export function titleCorrected(b: DeckBlock | null | undefined): boolean {
  const before = textBeforeCorrection(b);
  if (!b || before === null || b.type === 'attachment') return false;
  return headerTitle({ ...b, content: before, heading: undefined }) !== headerTitle(b);
}


export function captionCorrected(b: DeckBlock | null | undefined): boolean {
  const before = textBeforeCorrection(b);
  return !!b && before !== null && isCaptionCorrection(b) && before !== textToCorrect(b);
}


export function shownTextBefore(b: DeckBlock | null | undefined, shown: string | undefined): string | null {
  const before = textBeforeCorrection(b);
  if (!b || before === null || b.type === 'attachment') return null;
  return shown === b.content ? before : headerBody({ ...b, content: before, description: undefined });
}


export function sectionAttachmentKey(b: DeckBlock): string {
  const attached = b.attachment;
  return `s${b.id}|${attached?.id}|${attached?.deleted ? 'x' : ''}|${captionCorrected(b) ? 'gold' : ''}|${b.caption || ''}`;
}


const VERSION_ACTIONS: Record<string, string> = { add: 'trv.ver_added', edit: 'trv.ver_edited', move: 'trv.ver_moved', archive: 'trv.ver_archived', restore: 'trv.ver_restored' };


export function versionLine(
  v: VersionItem,
  nameIt?: ((by: unknown) => unknown) | null,
  choice: readonly DeckChoice[] | null = DEFAULT_CHOICE,
): { what: string, proposal: string | null } {
  let who = '';
  try { who = v && v.by && nameIt ? String(nameIt(v.by) || '').trim() : ''; } catch (_x) { who = ''; }
  let action = VERSION_ACTIONS[v.operation] ? tp(VERSION_ACTIONS[v.operation]) : v.operation;
  if (v.operation === 'status') action = v.status === 'to_review' ? tp('trv.ver_reset_to_see') : statusLabel(v.status || '', choice);
  return { what: who ? tp('trv.ver_by', { geste: action, qui: who }) : action,
    proposal: Number.isInteger(v.proposal) ? tp('trv.ver_from_prop', { n: v.proposal }) : null };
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
