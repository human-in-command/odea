
import { tn, tp } from '../i18n/i18n-pure.ts';
import { GENERIC, SIZE_MAX, readableSize, refusalBeforeSend } from '../attachments/attachments-pure.js';
import { HEADING, headerTitle, isHeader, isSection, isCard, isContent, cardTitle, lines } from './decks-blocks-pure.ts';
import { isDeckLine } from './decks-merge-pure.ts';

export type DeckBlock = import('./decks-blocks-pure.ts').DeckBlock;
export type DeckAttachment = import('./decks-blocks-pure.ts').DeckAttachment;
export type ThreadMessage = import('./decks-merge-pure.ts').ThreadMessage;
export type DeckLineMessage = import('./decks-merge-pure.ts').DeckLineMessage;

export type DeckFile = { id: number | string, name?: string, type?: string, size?: number };

export type DeckImage = DeckFile & { titre: string | null, auteur: unknown, created_at?: string, bloc: number };

export type ReadingGroup = { kind: string | null, blocks: DeckBlock[] };

export type DepositItem = { name?: string, size?: number, before?: boolean, state?: string };

export type SendProgress = { text: string, waiting: number, sending: number, ok: number, refused: number, total: number, finished: boolean };

export type ReadingItem = { key: string, top: number };

export type ReadingMarker = { key: string, top: number, rank: number };

export type KeptRenders = { take: (key: string, run: () => unknown) => unknown, render: (drawing: () => void) => void, readonly size: number };

export const ACK_MS = 4000;


export function fileOf(a: DeckAttachment): DeckFile {
  return { id: a.id, name: a.name, type: a.type, size: a.size };
}


export type ContentKind = 'deleted' | 'image' | 'video' | 'audio' | 'html' | 'markdown' | 'text' | 'file';

const BY_EXTENSION = ([
  ['image', /\.(?:png|jpe?g|gif|webp)$/], ['video', /\.(?:mp4|m4v|mov|webm)$/], ['audio', /\.(?:mp3|wav|m4a|m4b|ogg|oga|opus|flac)$/],
] as const);

export function classifyDeckAttachment(a: DeckAttachment | null | undefined): ContentKind {
  if (!a || a.deleted) return 'deleted';
  const type = String(a.type || '').toLowerCase().split(';')[0].trim();
  const name = String(a.name || '').toLowerCase().trim();
  if (type.startsWith('image/')) return 'image';
  if (type.startsWith('video/')) return 'video';
  if (type.startsWith('audio/')) return 'audio';
  const media = !type || type === GENERIC ? BY_EXTENSION.find(([, ext]) => ext.test(name)) : undefined;
  if (media) return media[0];
  if (type === 'text/html' || /\.(?:html|htm)$/.test(name)) return 'html';
  if (type === 'text/markdown' || /\.(?:md|markdown)$/.test(name)) return 'markdown';
  if (type.startsWith('text/') || type === 'application/json'
    || /\.(?:txt|json|ya?ml|csv|toml|xml|log|ini|conf|sh|py|js|ts|go|css)$/.test(name)) return 'text';
  return 'file';
}


export function deckContents(blocks: DeckBlock[] | null | undefined): { block: DeckBlock, file: DeckAttachment, kind: ContentKind }[] {
  return (blocks || []).flatMap((block) => {
    const file = block && (block.type === 'attachment' || isSection(block)) && !block.archived ? block.attachment : null;
    return file ? [{ block, file, kind: classifyDeckAttachment(file) }] : [];
  });
}


// Browser player needs explicit video/mp4 when upload MIME is generic.
const VIDEO_TYPE = 'video/mp4';

export type DeckSlide = DeckImage & { kind: ContentKind | 'written', block: DeckBlock, panelId: number | null, rank: number | null, total: number };

export function deckSlides(blocks: DeckBlock[] | null | undefined): DeckSlide[] {
  const all = (blocks || []).filter((b) => b && !b.archived);
  const byId = new Map(all.map((b) => [b.id, b]));
  const ranks = new Map(all.filter(isCard).map((b, i) => [b.id, i + 1]));
  const files = new Map(deckContents(all).map((c) => [c.block.id, c]));
  const childMediaPanels = new Set(all.filter((b) => isContent(b) && files.has(b.id)).map((b) => b.panel));
  return all.filter((b) => (isCard(b) && !childMediaPanels.has(b.id)) || isContent(b) || files.has(b.id)).map((b) => {
    const c = files.get(b.id);
    const kind = c ? c.kind : 'written';
    const file = c ? fileOf(c.file) : { id: `b${b.id}`, name: `#${b.id}`, type: '', size: 0 };
    const parent = isContent(b) ? byId.get((b.panel as number)) || null : null;
    const panelId = isHeader(b) ? null : isContent(b) ? (b.panel as number) : b.id;
    // Never fall back to the raw filename for slide titles.
    const title = b.caption || (isSection(b) ? headerTitle(b) : isContent(b) ? cardTitle(parent) : c ? null : cardTitle(b)) || null;
    return { ...file, ...(kind === 'video' && !/^video\//.test(file.type || '') ? { type: VIDEO_TYPE } : null),
      titre: title, auteur: b.author, created_at: b.modified_at || b.created_at, bloc: b.id, kind, block: b,
      panelId, rank: panelId != null ? (ranks.get(panelId) ?? null) : null, total: ranks.size };
  });
}


export function slideIndexForBlock(slides: readonly DeckSlide[] | null | undefined, blockId: number | null | undefined, panelId: number | null | undefined = blockId): number {
  if (!Array.isArray(slides)) return 0;
  if (blockId != null) {
    const direct = slides.findIndex((s) => s.bloc === blockId);
    if (direct >= 0) return direct;
  }
  if (panelId != null) {
    const byPanel = slides.findIndex((s) => s.panelId === panelId);
    if (byPanel >= 0) return byPanel;
  }
  return 0;
}


export function slideRemarksCount(block: DeckBlock | null | undefined, panel?: DeckBlock | null | undefined): number {
  const own = block ? (block.remarks || []).length : 0;
  const parent = panel && panel !== block ? (panel.remarks || []).length : 0;
  return own + parent;
}


export function attachmentKind(b: DeckBlock | null | undefined): string | null {
  const p = b && b.type === 'attachment' && !b.archived ? b.attachment : null;
  if (!p || p.deleted) return null;
  if (/^image\//.test(p.type || '')) return 'image';
  return p.type === 'application/pdf' || p.type === 'application/zip' || p.type === GENERIC
    ? 'fichier' : null;
}


export const MOSAIC_MAX = 3;


export function readingGroups(blocks: DeckBlock[] | null | undefined): ReadingGroup[] {
  const out: ReadingGroup[] = [];
  for (const b of blocks || []) {
    const g = attachmentKind(b);
    const der = out[out.length - 1];
    if (g && der && der.kind === g && der.blocks.length < (g === 'image' ? MOSAIC_MAX : 2)) der.blocks.push(b);
    else out.push({ kind: g, blocks: [b] });
  }
  return out.map((x) => (x.blocks.length > 1 ? x : { kind: null, blocks: x.blocks }));
}


export const CAPTION_MAX = 500;


export function fileDepositPath(tid: string | number, docId: string | number, name: string | null | undefined, caption: unknown): string {
  const leg = String(caption || '').replace(/\s+/g, ' ').trim();
  return `/api/v3/ui/threads/${tid}/decks/${docId}/files?name=${encodeURIComponent(name || '')}`
    + (leg ? `&caption=${encodeURIComponent(leg)}` : '');
}


function refusalText(code: string | undefined, name: string, size?: number | null): string | null {
  switch (code) {
    case 'type_refuse':
      return tp('trv.ref_type', { nom: name });
    case 'attachment_too_large':
      return size
        ? tp('trv.ref_too_big_sz', { nom: name, taille: readableSize(size), max: readableSize(SIZE_MAX) })
        : tp('trv.ref_too_big', { nom: name, max: readableSize(SIZE_MAX) });
    case 'empty_attachment':
      return tp('trv.ref_empty', { nom: name });
    default:
      return null;
  }
}


export function refusalBeforeDeposit(f: { name?: string, type?: string, size?: number } | null | undefined): string | null {
  const r = refusalBeforeSend(f);
  if (!r) return null;
  const name = (f && f.name) || tp('trv.this_file');
  if (!f || !f.size) return refusalText('empty_attachment', name);
  if (f.size > SIZE_MAX) return refusalText('attachment_too_large', name, f.size);
  return r;
}


// Omit size when <= SIZE_MAX to avoid contradictory "194 KB: max 100 MB" messages.
export function depositRefusal(e: { status?: number, message?: string, body?: { error?: string, why?: string, fields?: unknown } | null } | null | undefined, name: string, size?: number | null): string {
  const b = (e && e.body) || {};
  const code = b.error;
  const known = refusalText(code, name, size != null && size > SIZE_MAX ? size : null);
  if (known) return known;
  const fields = JSON.stringify(b.fields || '');
  if (code === 'invalid_field') {
    return /caption/.test(fields)
      ? tp('trv.ref_caption_long', { nom: name, max: CAPTION_MAX })
      : tp('trv.ref_bad_name', { nom: name });
  }
  if (code === 'secret_refuse') {
    return tp('trv.ref_secret', { nom: name });
  }
  if (code === 'thread_closed') return tp('trv.ref_thread_closed', { nom: name });
  if (code === 'document_archived') {
    return tp('trv.ref_archived', { nom: name });
  }
  if (e && e.status === 404) return tp('trv.ref_not_found', { nom: name });
  if (e && e.status === 0) return tp('trv.ref_offline', { nom: name });
  return tp('trv.ref_other', { nom: name, why: b.why || (e && e.message) || tp('trv.unexpected_err') });
}


export function files(n: number): string { return tn('trv.files_n', n); }


export function progression(list: DepositItem[] | null | undefined): SendProgress {
  const n: Record<string, number> = { attente: 0, envoi: 0, ok: 0, refus: 0 };
  let before = 0;
  for (const x of list || []) {
    if (x.before) before++;
    else if (x.state) n[x.state] = (n[x.state] || 0) + 1;
  }
  const total = n.attente + n.envoi + n.ok + n.refus;
  const refusal = n.refus + before;
  const sentOnes = tn('trv.sent_of', n.ok, { total });
  const refused = (k: number) => tn('trv.refused_n', k);
  const inProgress = (list || []).find((x) => x.state === 'envoi');
  const done = n.ok + n.refus;
  let text;
  if (inProgress) text = tp('trv.sending_file', { envoyes: sentOnes, nom: inProgress.name });
  else if (!done) {
    text = [n.attente ? tp('trv.files_to_add', { f: files(n.attente) }) : null, before ? (n.attente ? refused(before)
      : tn('trv.files_refused', before)) : null].filter(Boolean).join(' · ') || tp('trv.no_file_dot');
  } else if (n.attente) text = `${sentOnes} · ${tp('trv.files_to_add', { f: files(n.attente) })}`;
  else {
    const added = n.ok ? tn('trv.files_added', n.ok) : tp('trv.no_file_added');
    text = refusal ? `${added}, ${refused(refusal)}` : added;
  }
  return {
    text, waiting: n.attente, sending: n.envoi, ok: n.ok, refused: refusal, total,
    finished: !n.attente && !n.envoi && done > 0,
  };
}


export function addLabel(n: number): string { return tn('trv.add_to_deck', n); }


export function isFilesLine(m: ThreadMessage | null | undefined): m is DeckLineMessage {
  return isDeckLine(m) && !!m.event_data.files;
}


export function isHandoffStageLine(m: ThreadMessage | null | undefined): boolean {
  if (!m || m.event !== 'invited') return false;
  const handoff = m.event_data && m.event_data.handoff;
  const stage = handoff && handoff.stage;
  return stage === 'note_deposited' || stage === 'launch_requested';
}

// Add 60s margin to server grouping window for clock drift.
export function pendingLineIds(messageList: ThreadMessage[] | null | undefined, now: number, windowSeconds: number = 300): number[] {
  const out: number[] = [];
  for (const m of messageList || []) {
    if (isHandoffStageLine(m)) {
      out.push(m.id);
      continue;
    }
    if (!isFilesLine(m)) continue;
    const t = Date.parse(m.event_data.last_at || m.created_at || '');
    if (Number.isFinite(t) && now - t <= (windowSeconds + 60) * 1000) out.push(m.id);
  }
  return out;
}


// Reuse rendered media nodes across redraws so reloading images/diagrams
// do not collapse to 0px and cause scroll jumps.
export function keptRenders(): KeptRenders {
  const m: Map<string, unknown> = new Map();
  let seenOnes: Set<string> | null = null;
  return {
    take(key, run) {
      let x = m.get(key);
      if (x === undefined) { x = run(); m.set(key, x); }
      if (seenOnes) seenOnes.add(key);
      return x;
    },
    render(drawing) {
      seenOnes = new Set();
      try { drawing(); } finally {
        for (const c of [...m.keys()]) if (!seenOnes.has(c)) m.delete(c);
        seenOnes = null;
      }
    },
    get size() { return m.size; },
  };
}


export const textKey = (id: number | string, cssClass: string, text: string | null | undefined): string => `t${id}|${cssClass}|${text == null ? '' : text}`;


export function attachmentKey(b: DeckBlock | null | undefined): string {
  const p: Partial<DeckAttachment> = (b && b.attachment) || {};
  const image = !!(p.type && String(p.type).startsWith('image/') && !p.deleted);
  const leg = attachmentKind(b) === 'fichier' ? `|${b && b.caption || ''}` : '';
  return `p${b && b.id}|${p.id}|${image ? 1 : 0}|${p.deleted ? 1 : 0}${leg}`;
}


// At scroll end, select the last block since short trailing blocks never reach the reading line.
export function readBlock(boxes: { id: number, top: number }[] | null | undefined, line: number, atEnd: boolean): number | null {
  if (!boxes || !boxes.length) return null;
  if (atEnd) return boxes[boxes.length - 1].id;
  let wasRead = boxes[0].id;
  for (const b of boxes) {
    if (b.top > line) break;
    wasRead = b.id;
  }
  return wasRead;
}


export function readingMarkers(items: ReadingItem[] | null | undefined, height: number, preferred: string | null = null): ReadingMarker[] {
  const all = (items || []).map((x, rank) => ({ key: x.key, top: x.top, rank }));
  const seenOnes = all.filter((x) => x.top >= 0 && x.top < height);
  const p = preferred ? seenOnes.find((x) => x.key === preferred) : null;
  const out = [...(p ? [p] : []), ...seenOnes.filter((x) => x !== p).slice(0, 12)];
  if (out.length) return out;
  const above = all.filter((x) => x.top < 0);
  return above.length ? [above[above.length - 1]] : [];
}


export function readOffset(markers: ReadingMarker[] | null | undefined, items: ReadingItem[] | null | undefined): number | null {
  const after = (items || []).map((x, rank) => ({ ...x, rank }));
  for (const r of markers || []) {
    let better: (typeof after)[number] | null = null;
    for (const x of after) {
      if (x.key !== r.key) continue;
      if (!better || Math.abs(x.rank - r.rank) < Math.abs(better.rank - r.rank)) better = x;
    }
    if (better) return better.top - r.top;
  }
  return null;
}


export function readingTitle(b: DeckBlock | null | undefined): string | null {
  if (b && isSection(b)) return headerTitle(b) || null;
  if (!b || b.type !== 'text' || !HEADING.test(lines(b)[0] || '')) return null;
  return headerTitle(b) || null;
}


// Ramp reading line down to the bottom near scroll end so trailing blocks still highlight.
export function readingLine(height: number, scroll: number = 0, max: number = 0): number {
  const h = Math.max(0, height);
  const base = Math.min(160, Math.round(h * 0.3));
  if (!(max > 0) || !(h > 0)) return base;
  const end = Math.min(h, max);
  const p = Math.min(1, Math.max(0, (scroll - (max - end)) / end));
  return Math.round(base + (h - base) * p * p);
}


export function readingMeta(name: unknown, whenAt: unknown, n: number): string {
  return [name, whenAt, n > 0 ? tn('docs.blocks', n) : null].filter(Boolean).join(' · ');
}
