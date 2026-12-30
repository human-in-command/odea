
import { tn, tp } from '../i18n/i18n-pure.ts';
import { DEFAULT_CHOICE, statusClass, statusLabel } from './decks-choices-pure.ts';
import { commentedByHuman, withPanels } from './decks-blocks-pure.ts';

export type DeckBlock = import('./decks-blocks-pure.ts').DeckBlock;
export type BlockRemark = import('./decks-blocks-pure.ts').BlockRemark;
export type DeckChoice = import('./decks-choices-pure.ts').DeckChoice;

export type DeckEventData = { deck?: unknown, files?: unknown, action?: string, archive_action?: unknown, pin_action?: unknown, document_id?: number | null, title?: string, last_at?: string, handoff?: { stage?: string, hibernated?: boolean } | null };

export type ThreadMessage = { id: number, kind?: string, event?: string, created_at?: string, event_data?: DeckEventData | null };

export type DeckLineMessage = ThreadMessage & { event_data: DeckEventData };

export type RemarkSource = { id?: number, block?: number | null, block_id?: number | null, body?: string, author?: unknown, by?: unknown, created_at?: string | null, at?: string | null, anchor?: { quote?: unknown } | null, anchor_version?: number | null, anchor_state?: string | null, resolved_at?: string | null, resolved_by?: unknown };

export type ConflictRefusal = { status?: number, body?: { error?: string, block?: DeckBlock | null } | null } | null | undefined;

// Single-block endpoints omit previous_verdict/open_proposals and send empty remarks;
// preserve known values unless incoming carries non-empty replacements.
export function mergeBlockUpdate(known: DeckBlock | null | undefined, incoming: DeckBlock | null | undefined, { preserveProposals = false }: { preserveProposals?: boolean } = {}): DeckBlock | null | undefined {
  if (!incoming) return known;
  if (!known || known.id !== incoming.id) return incoming;
  const incomingRemarks = Array.isArray(incoming.remarks) ? incoming.remarks : [];
  const knownRemarks = Array.isArray(known.remarks) ? known.remarks : [];
  const merged: DeckBlock = { ...incoming };
  if (!incomingRemarks.length && knownRemarks.length) merged.remarks = knownRemarks;
  if (merged.previous_verdict == null && known.previous_verdict != null) {
    merged.previous_verdict = known.previous_verdict;
  }
  if (!merged.correction && known.correction && known.content === merged.content && known.caption === merged.caption) merged.correction = known.correction;
  // Block-level replies never say the favorite: only a deck read and a mark do.
  if (known.favorite) merged.favorite = true;
  if (preserveProposals) {
    const incomingProps = Array.isArray(incoming.open_proposals) ? incoming.open_proposals : [];
    const knownProps = Array.isArray(known.open_proposals) ? known.open_proposals : [];
    if (!incomingProps.length && knownProps.length) merged.open_proposals = knownProps;
  }
  return merged;
}


export function mergeBlockRemark(known: DeckBlock | null | undefined, incomingBlock: DeckBlock | null | undefined, remark: BlockRemark | null | undefined): DeckBlock | null | undefined {
  const base = incomingBlock ? mergeBlockUpdate(known, incomingBlock, { preserveProposals: true }) : known;
  if (!base) return incomingBlock || null;
  if (!remark) return base;
  const rs: BlockRemark[] = Array.isArray(base.remarks) ? base.remarks : [];
  if (remark.id != null && rs.some((r) => r && r.id === remark.id)) return base;
  return { ...base, remarks: [...rs, remark] };
}


export function replaceBlock(blocks: DeckBlock[], block: DeckBlock | null | undefined): DeckBlock[] {
  if (!block) return blocks;
  return withPanels(blocks.map((b) => (b.id === block.id ? (mergeBlockUpdate(b, block) as DeckBlock) : b)));
}


// Build human-readable copy here instead of showing server why (written for agents).
export function conflict(e: ConflictRefusal, nameIt: ((who: unknown) => string) | null | undefined, choice: readonly DeckChoice[] = DEFAULT_CHOICE): { block: DeckBlock, message: string } | null {
  const c = e && e.body;
  if (!e || e.status !== 409 || !c || c.error !== 'stale_version' || !c.block) return null;
  const s = statusLabel(c.block.status || 'to_review', choice);
  let who = '';
  try { who = c.block.modified_by && nameIt ? String(nameIt(c.block.modified_by) || '').trim() : ''; } catch (x) { who = ''; }
  return { block: c.block,
    message: tp('trv.conflict_msg', { qui: who || tp('trv.someone_cap'), s: String(s).toLowerCase() }) };
}


export function mergeConflict(known: DeckBlock | null | undefined, refusal: DeckBlock | null | undefined): DeckBlock | null | undefined {
  return mergeBlockUpdate(known, refusal);
}


export function isDeckLine(m: ThreadMessage | null | undefined): m is DeckLineMessage {
  return !!m && m.kind === 'system' && m.event === 'document'
    && !!(m.event_data && (m.event_data.deck || m.event_data.files || m.event_data.action === 'ready'))
    && !m.event_data.archive_action && !m.event_data.pin_action;
}


export function documentVersionBadge({ versionMax = null, round = null }: { versionMax?: number | null, round?: number | null } = {}): { cls: 'ver' | 'round', text: string } | null {
  if (round) return { cls: 'round', text: tp('docs.round_n', { n: round }) };
  if (versionMax) return { cls: 'ver', text: `v${versionMax}` };
  return null;
}


export function lineDocument(m: ThreadMessage | null | undefined, docList: { id: number, title?: string, created_at?: string }[] | null | undefined): number | null {
  if (!isDeckLine(m)) return null;
  if (m.event_data.document_id) return m.event_data.document_id;
  const sameOnes = (docList || []).filter((d) => d.title === m.event_data.title);
  const same = sameOnes.find((d) => d.created_at === m.created_at);
  if (same) return same.id;
  return sameOnes.length ? sameOnes[sameOnes.length - 1].id : null;
}


export function summaryLabel(b: { decided: number, total: number }): string { return `${b.decided} / ${b.total}`; }


export function remarksLabel(n: number): string {
  if (!n) return tp('trv.no_remark');
  return tn('docs.remarks', n);
}


export function blockSign(b: DeckBlock | null | undefined, choice: readonly DeckChoice[] = DEFAULT_CHOICE): { key: string, label: string } | null {
  if (!b || b.archived) return null;
  if (b.status === 'to_review' && commentedByHuman(b)) return { key: 'commente', label: tp('trv.st_commented') };
  if (b.status && b.status !== 'to_review') return { key: statusClass(b.status), label: statusLabel(b.status, choice) };
  return null;
}


export function chipLabel(blockId: number | string): string {
  return tp('trv.on_block', { id: blockId });
}


export function onBlockLabel(id: number | string, title: unknown): string {
  const t = String(title || '').trim();
  return t ? `${tp('trv.on_block', { id })} · ${t}` : tp('trv.on_block', { id });
}


export function remarkPath(tid: string | number, docId: string | number, blockId: string | number | null | undefined): string {
  if (blockId) return `/api/v3/ui/threads/${tid}/blocks/${blockId}/remarks`;
  return `/api/v3/ui/threads/${tid}/decks/${docId}/remarks`;
}


export function remarkListPath(tid: string | number, docId: string | number): string {
  return `/api/v3/threads/${tid}/decks/${docId}/remarks`;
}


export function remarkList(r: RemarkSource | null | undefined): BlockRemark | null {
  if (!r) return null;
  const block = r.block !== undefined && r.block !== null ? r.block
    : (r.block_id !== undefined && r.block_id !== null ? r.block_id : null);
  const anchor = r.anchor && typeof r.anchor.quote === 'string' ? r.anchor : null;
  return {
    id: r.id, block, body: r.body || '',
    author: r.author || r.by || null,
    created_at: r.created_at || r.at || null,
    ...(anchor ? { anchor, anchor_version: r.anchor_version ?? null, anchor_state: r.anchor_state || null } : {}),
    // Preserve resolved_at key presence as the server capability flag.
    ...('resolved_at' in r ? { resolved_at: r.resolved_at || null, resolved_by: r.resolved_by || null } : {}),
  };
}


export function positionLabel<T>(ids: T[], id: T): string {
  const i = ids.indexOf(id);
  return `${i < 0 ? '—' : i + 1} / ${ids.length}`;
}
