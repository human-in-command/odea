// @ts-check

import { tn, tp } from '../i18n/i18n-pure.js';
import { GENERIC, SIZE_MAX, readableSize, refusalBeforeSend } from '../attachments/attachments-pure.js';
import { HEADING, headerTitle, isHeader, isSection, isCard, isContent, cardTitle, lines } from './decks-blocks-pure.js';
import { isDeckLine } from './decks-merge-pure.js';

/** @typedef {import('./decks-blocks-pure.js').DeckBlock} DeckBlock */
/** @typedef {import('./decks-blocks-pure.js').DeckAttachment} DeckAttachment */
/** @typedef {import('./decks-merge-pure.js').ThreadMessage} ThreadMessage */
/** @typedef {import('./decks-merge-pure.js').DeckLineMessage} DeckLineMessage */

/** @typedef {{ id: number | string, name?: string, type?: string, size?: number }} DeckFile */

/** @typedef {DeckFile & { titre: string | null, auteur: unknown, created_at?: string, bloc: number }} DeckImage */

/** @typedef {{ kind: string | null, blocks: DeckBlock[] }} ReadingGroup */

/** @typedef {{ name?: string, size?: number, before?: boolean, state?: string }} DepositItem */

/** @typedef {{ text: string, waiting: number, sending: number, ok: number, refused: number, total: number, finished: boolean }} SendProgress */

/** @typedef {{ key: string, top: number }} ReadingItem */

/** @typedef {{ key: string, top: number, rank: number }} ReadingMarker */

/** @typedef {{ take: (key: string, run: () => unknown) => unknown, render: (drawing: () => void) => void, readonly size: number }} KeptRenders */

export const ACK_MS = 4000;


/**
 * @param {DeckAttachment} a
 * @returns {DeckFile}
 */
export function fileOf(a) {
  return { id: a.id, name: a.name, type: a.type, size: a.size };
}


/** @typedef {'deleted' | 'image' | 'video' | 'audio' | 'html' | 'markdown' | 'text' | 'file'} ContentKind */

const BY_EXTENSION = /** @type {const} */ ([
  ['image', /\.(?:png|jpe?g|gif|webp)$/], ['video', /\.(?:mp4|m4v|mov|webm)$/], ['audio', /\.(?:mp3|wav|m4a|m4b|ogg|oga|opus|flac)$/],
]);

/**
 * @param {DeckAttachment | null | undefined} a
 * @returns {ContentKind}
 */
export function classifyDeckAttachment(a) {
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


/**
 * @param {DeckBlock[] | null | undefined} blocks
 * @returns {{ block: DeckBlock, file: DeckAttachment, kind: ContentKind }[]}
 */
export function deckContents(blocks) {
  return (blocks || []).flatMap((block) => {
    const file = block && (block.type === 'attachment' || isSection(block)) && !block.archived ? block.attachment : null;
    return file ? [{ block, file, kind: classifyDeckAttachment(file) }] : [];
  });
}


// Browser player needs explicit video/mp4 when upload MIME is generic.
const VIDEO_TYPE = 'video/mp4';

/** @typedef {DeckImage & { kind: ContentKind | 'written', block: DeckBlock, panelId: number | null, rank: number | null, total: number }} DeckSlide */

/**
 * @param {DeckBlock[] | null | undefined} blocks
 * @returns {DeckSlide[]}
 */
export function deckSlides(blocks) {
  const all = (blocks || []).filter((b) => b && !b.archived);
  const byId = new Map(all.map((b) => [b.id, b]));
  const ranks = new Map(all.filter(isCard).map((b, i) => [b.id, i + 1]));
  const files = new Map(deckContents(all).map((c) => [c.block.id, c]));
  const childMediaPanels = new Set(all.filter((b) => isContent(b) && files.has(b.id)).map((b) => b.panel));
  return all.filter((b) => (isCard(b) && !childMediaPanels.has(b.id)) || isContent(b) || files.has(b.id)).map((b) => {
    const c = files.get(b.id);
    const kind = c ? c.kind : 'written';
    const file = c ? fileOf(c.file) : { id: `b${b.id}`, name: `#${b.id}`, type: '', size: 0 };
    const parent = isContent(b) ? byId.get(/** @type {number} */ (b.panel)) || null : null;
    const panelId = isHeader(b) ? null : isContent(b) ? /** @type {number} */ (b.panel) : b.id;
    // Never fall back to the raw filename for slide titles.
    const title = b.caption || (isSection(b) ? headerTitle(b) : isContent(b) ? cardTitle(parent) : c ? null : cardTitle(b)) || null;
    return { ...file, ...(kind === 'video' && !/^video\//.test(file.type || '') ? { type: VIDEO_TYPE } : null),
      titre: title, auteur: b.author, created_at: b.modified_at || b.created_at, bloc: b.id, kind, block: b,
      panelId, rank: panelId != null ? (ranks.get(panelId) ?? null) : null, total: ranks.size };
  });
}


/**
 * @param {readonly DeckSlide[] | null | undefined} slides
 * @param {number | null | undefined} blockId
 * @param {number | null | undefined} [panelId]
 * @returns {number}
 */
export function slideIndexForBlock(slides, blockId, panelId = blockId) {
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


/**
 * @param {DeckBlock | null | undefined} block
 * @param {DeckBlock | null | undefined} [panel]
 * @returns {number}
 */
export function slideRemarksCount(block, panel) {
  const own = block ? (block.remarks || []).length : 0;
  const parent = panel && panel !== block ? (panel.remarks || []).length : 0;
  return own + parent;
}


/**
 * @param {DeckBlock | null | undefined} b
 * @returns {string | null}
 */
export function attachmentKind(b) {
  const p = b && b.type === 'attachment' && !b.archived ? b.attachment : null;
  if (!p || p.deleted) return null;
  if (/^image\//.test(p.type || '')) return 'image';
  return p.type === 'application/pdf' || p.type === 'application/zip' || p.type === GENERIC
    ? 'fichier' : null;
}


export const MOSAIC_MAX = 3;


/**
 * @param {DeckBlock[] | null | undefined} blocks
 * @returns {ReadingGroup[]}
 */
export function readingGroups(blocks) {
  /** @type {ReadingGroup[]} */
  const out = [];
  for (const b of blocks || []) {
    const g = attachmentKind(b);
    const der = out[out.length - 1];
    if (g && der && der.kind === g && der.blocks.length < (g === 'image' ? MOSAIC_MAX : 2)) der.blocks.push(b);
    else out.push({ kind: g, blocks: [b] });
  }
  return out.map((x) => (x.blocks.length > 1 ? x : { kind: null, blocks: x.blocks }));
}


export const CAPTION_MAX = 500;


/**
 * @param {string | number} tid
 * @param {string | number} docId
 * @param {string | null | undefined} name
 * @param {unknown} caption
 * @returns {string}
 */
export function fileDepositPath(tid, docId, name, caption) {
  const leg = String(caption || '').replace(/\s+/g, ' ').trim();
  return `/api/v3/ui/threads/${tid}/decks/${docId}/files?name=${encodeURIComponent(name || '')}`
    + (leg ? `&caption=${encodeURIComponent(leg)}` : '');
}


/**
 * @param {string | undefined} code
 * @param {string} name
 * @param {number | null} [size]
 * @returns {string | null}
 */
function refusalText(code, name, size) {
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


/**
 * @param {{ name?: string, type?: string, size?: number } | null | undefined} f
 * @returns {string | null}
 */
export function refusalBeforeDeposit(f) {
  const r = refusalBeforeSend(f);
  if (!r) return null;
  const name = (f && f.name) || tp('trv.this_file');
  if (!f || !f.size) return refusalText('empty_attachment', name);
  if (f.size > SIZE_MAX) return refusalText('attachment_too_large', name, f.size);
  return r;
}


// Omit size when <= SIZE_MAX to avoid contradictory "194 KB: max 100 MB" messages.
/**
 * @param {{ status?: number, message?: string, body?: { error?: string, why?: string, fields?: unknown } | null } | null | undefined} e
 * @param {string} name
 * @param {number | null} [size]
 * @returns {string}
 */
export function depositRefusal(e, name, size) {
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


/**
 * @param {number} n
 * @returns {string}
 */
export function files(n) { return tn('trv.files_n', n); }


/**
 * @param {DepositItem[] | null | undefined} list
 * @returns {SendProgress}
 */
export function progression(list) {
  /** @type {Record<string, number>} */
  const n = { attente: 0, envoi: 0, ok: 0, refus: 0 };
  let before = 0;
  for (const x of list || []) {
    if (x.before) before++;
    else if (x.state) n[x.state] = (n[x.state] || 0) + 1;
  }
  const total = n.attente + n.envoi + n.ok + n.refus;
  const refusal = n.refus + before;
  const sentOnes = tn('trv.sent_of', n.ok, { total });
  const refused = (/** @type {number} */ k) => tn('trv.refused_n', k);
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


/**
 * @param {number} n
 * @returns {string}
 */
export function addLabel(n) { return tn('trv.add_to_deck', n); }


/**
 * @param {ThreadMessage | null | undefined} m
 * @returns {m is DeckLineMessage}
 */
export function isFilesLine(m) {
  return isDeckLine(m) && !!m.event_data.files;
}


/**
 * @param {ThreadMessage | null | undefined} m
 * @returns {boolean}
 */
export function isHandoffStageLine(m) {
  if (!m || m.event !== 'invited') return false;
  const handoff = m.event_data && m.event_data.handoff;
  const stage = handoff && handoff.stage;
  return stage === 'note_deposited' || stage === 'launch_requested';
}

const HANDOFF_REREAD_MS = 30 * 60 * 1000;

// Stop rereading abandoned handoffs after 30 min; hibernated sessions always reread.
/**
 * @param {ThreadMessage} m
 * @param {number} now
 * @param {Map<number, { stage: string, since: number }>} seenStages
 * @returns {boolean}
 */
function awaitsHandoffStage(m, now, seenStages) {
  const handoff = m.event_data?.handoff;
  if (handoff?.hibernated) return true;
  const stage = handoff?.stage || '';
  let seen = seenStages.get(m.id);
  if (!seen || seen.stage !== stage) {
    seen = { stage, since: now };
    seenStages.set(m.id, seen);
  }
  return now - seen.since <= HANDOFF_REREAD_MS;
}

// Add 60s margin to server grouping window for clock drift.
/**
 * @param {ThreadMessage[] | null | undefined} messageList
 * @param {number} now
 * @param {number} [windowSeconds]
 * @param {Map<number, { stage: string, since: number }>} [seenStages]
 * @returns {number[]}
 */
export function linesToReread(messageList, now, windowSeconds = 300, seenStages = new Map()) {
  /** @type {number[]} */
  const out = [];
  for (const m of messageList || []) {
    if (isHandoffStageLine(m)) {
      if (awaitsHandoffStage(m, now, seenStages)) out.push(m.id);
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
/**
 * @returns {KeptRenders}
 */
export function keptRenders() {
  /** @type {Map<string, unknown>} */
  const m = new Map();
  /** @type {Set<string> | null} */
  let seenOnes = null;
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


/**
 * @param {number | string} id
 * @param {string} cssClass
 * @param {string | null | undefined} text
 * @returns {string}
 */
export const textKey = (id, cssClass, text) => `t${id}|${cssClass}|${text == null ? '' : text}`;


/**
 * @param {DeckBlock | null | undefined} b
 * @returns {string}
 */
export function attachmentKey(b) {
  /** @type {Partial<DeckAttachment>} */
  const p = (b && b.attachment) || {};
  const image = !!(p.type && String(p.type).startsWith('image/') && !p.deleted);
  const leg = attachmentKind(b) === 'fichier' ? `|${b && b.caption || ''}` : '';
  return `p${b && b.id}|${p.id}|${image ? 1 : 0}|${p.deleted ? 1 : 0}${leg}`;
}


// At scroll end, select the last block since short trailing blocks never reach the reading line.
/**
 * @param {{ id: number, top: number }[] | null | undefined} boxes
 * @param {number} line
 * @param {boolean} atEnd
 * @returns {number | null}
 */
export function readBlock(boxes, line, atEnd) {
  if (!boxes || !boxes.length) return null;
  if (atEnd) return boxes[boxes.length - 1].id;
  let wasRead = boxes[0].id;
  for (const b of boxes) {
    if (b.top > line) break;
    wasRead = b.id;
  }
  return wasRead;
}


/**
 * @param {ReadingItem[] | null | undefined} items
 * @param {number} height
 * @param {string | null} [preferred]
 * @returns {ReadingMarker[]}
 */
export function readingMarkers(items, height, preferred = null) {
  const all = (items || []).map((x, rank) => ({ key: x.key, top: x.top, rank }));
  const seenOnes = all.filter((x) => x.top >= 0 && x.top < height);
  const p = preferred ? seenOnes.find((x) => x.key === preferred) : null;
  const out = [...(p ? [p] : []), ...seenOnes.filter((x) => x !== p).slice(0, 12)];
  if (out.length) return out;
  const above = all.filter((x) => x.top < 0);
  return above.length ? [above[above.length - 1]] : [];
}


/**
 * @param {ReadingMarker[] | null | undefined} markers
 * @param {ReadingItem[] | null | undefined} items
 * @returns {number | null}
 */
export function readOffset(markers, items) {
  const after = (items || []).map((x, rank) => ({ ...x, rank }));
  for (const r of markers || []) {
    /** @type {(typeof after)[number] | null} */
    let better = null;
    for (const x of after) {
      if (x.key !== r.key) continue;
      if (!better || Math.abs(x.rank - r.rank) < Math.abs(better.rank - r.rank)) better = x;
    }
    if (better) return better.top - r.top;
  }
  return null;
}


/**
 * @param {DeckBlock | null | undefined} b
 * @returns {string | null}
 */
export function readingTitle(b) {
  if (b && isSection(b)) return headerTitle(b) || null;
  if (!b || b.type !== 'text' || !HEADING.test(lines(b)[0] || '')) return null;
  return headerTitle(b) || null;
}


// Ramp reading line down to the bottom near scroll end so trailing blocks still highlight.
/**
 * @param {number} height
 * @param {number} [scroll]
 * @param {number} [max]
 * @returns {number}
 */
export function readingLine(height, scroll = 0, max = 0) {
  const h = Math.max(0, height);
  const base = Math.min(160, Math.round(h * 0.3));
  if (!(max > 0) || !(h > 0)) return base;
  const end = Math.min(h, max);
  const p = Math.min(1, Math.max(0, (scroll - (max - end)) / end));
  return Math.round(base + (h - base) * p * p);
}


/**
 * @param {unknown} name
 * @param {unknown} whenAt
 * @param {number} n
 * @returns {string}
 */
export function readingMeta(name, whenAt, n) {
  return [name, whenAt, n > 0 ? tn('docs.blocks', n) : null].filter(Boolean).join(' · ');
}
