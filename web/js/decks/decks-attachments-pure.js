// @ts-check
/*
 * Odea v2 — decks-attachments-pure.js: the attachments of a deck: the viewer opened from a document, a file
 * deposited in it (route, refusals, progress), the reading cursor and its markers.
 *
 * Pure logic: neither DOM nor network.
 */

import { tn, tp } from '../i18n/i18n-pure.js';
import { GENERIC, SIZE_MAX, readableSize, refusalBeforeSend } from '../attachments/attachments-pure.js';
import { HEADING, headerTitle, isSection, isCard, isContent, cardTitle, lines } from './decks-blocks-pure.js';
import { isDeckLine } from './decks-merge-pure.js';

/** @typedef {import('./decks-blocks-pure.js').DeckBlock} DeckBlock */
/** @typedef {import('./decks-blocks-pure.js').DeckAttachment} DeckAttachment */
/** @typedef {import('./decks-merge-pure.js').ThreadMessage} ThreadMessage */
/** @typedef {import('./decks-merge-pure.js').DeckLineMessage} DeckLineMessage */

/**
 * The file of an attachment, as the shared renderers read it.
 * @typedef {{ id: number | string, name?: string, type?: string, size?: number }} DeckFile
 */

/**
 * An image of a document, in deck order: its file, its viewer title, its author, its dates and the
 * block that carries it.
 * @typedef {DeckFile & { titre: string | null, auteur: unknown, created_at?: string, bloc: number }} DeckImage
 */

/**
 * A group of a document to read: its kind (`image`, `fichier`, or null for a lone block) and its blocks.
 * @typedef {{ kind: string | null, blocks: DeckBlock[] }} ReadingGroup
 */

/**
 * A file being deposited: its name, its size and its state in the send (`before`: refused by the
 * interface before sending).
 * @typedef {{ name?: string, size?: number, before?: boolean, state?: string }} DepositItem
 */

/**
 * The state of a send: the text of the state line, the counts, and whether a send ended.
 * @typedef {{ text: string, waiting: number, sending: number, ok: number, refused: number, total: number, finished: boolean }} SendProgress
 */

/**
 * A rendered element of the reading zone, as the screen measures it: its key and its top.
 * @typedef {{ key: string, top: number }} ReadingItem
 */

/**
 * A measured element kept for the reading cursor: its key, its top and its rank in the page.
 * @typedef {{ key: string, top: number, rank: number }} ReadingMarker
 */

/**
 * The reader of a rendered body: `take` returns the element kept under `key` (or makes it with
 * `run`), `render` runs a full rendering that forgets what it did not show, `size` counts the kept
 * elements.
 * @typedef {{ take: (key: string, run: () => unknown) => unknown, render: (drawing: () => void) => void, readonly size: number }} KeptRenders
 */

/** Display duration of the send acknowledgement (remark or deposit). */
export const ACK_MS = 4000;


/**
 * The file of a block as the shared renderers (frames, cards, viewer) read it.
 * @param {DeckAttachment} a
 * @returns {DeckFile}
 */
// -- the viewer opened from a document ----------------------------

export function fileOf(a) {
  return { id: a.id, name: a.name, type: a.type, size: a.size };
}


/** What a deck can do with a file: the closed list the renderers are keyed by. */
/** @typedef {'deleted' | 'image' | 'video' | 'audio' | 'html' | 'markdown' | 'text' | 'file'} ContentKind */

/** The media a generically stored file is drawn as, by its extension. */
const BY_EXTENSION = /** @type {const} */ ([
  ['image', /\.(?:png|jpe?g|gif|webp)$/], ['video', /\.(?:mp4|m4v|mov|webm)$/], ['audio', /\.(?:mp3|wav|m4a|m4b|ogg|oga|opus|flac)$/],
]);

/**
 * The kind of the file of a block. A generic stored type says nothing: the extension decides.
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
 * The files a deck shows, in the order of the given blocks: one per live file block and one per
 * live section carrying one, at its place; a deleted file keeps its place. Every display reads
 * this list and `classifyDeckAttachment`.
 * @param {DeckBlock[] | null | undefined} blocks
 * @returns {{ block: DeckBlock, file: DeckAttachment, kind: ContentKind }[]}
 */
export function deckContents(blocks) {
  return (blocks || []).flatMap((block) => {
    const file = block && (block.type === 'attachment' || isSection(block)) && !block.archived ? block.attachment : null;
    return file ? [{ block, file, kind: classifyDeckAttachment(file) }] : [];
  });
}


/** The type a player needs for a video stored as a generic file. */
const VIDEO_TYPE = 'video/mp4';

/**
 * A slide of the full screen: a panel, a further content of a panel, or the file of a section.
 * `rank` and `total` count the panels as the page does (null for a section).
 * @typedef {DeckImage & { kind: ContentKind | 'written', block: DeckBlock, rank: number | null, total: number }} DeckSlide
 */

/**
 * The full-screen sequence, in the deck order (all the blocks of the deck, not those of the
 * active filter): every panel with each of its contents, and every file of a section.
 * @param {DeckBlock[] | null | undefined} blocks
 * @returns {DeckSlide[]}
 */
export function deckSlides(blocks) {
  const all = (blocks || []).filter((b) => b && !b.archived);
  const ranks = new Map(all.filter(isCard).map((b, i) => [b.id, i + 1]));
  const files = new Map(deckContents(all).map((c) => [c.block.id, c]));
  return all.filter((b) => isCard(b) || isContent(b) || files.has(b.id)).map((b) => {
    const c = files.get(b.id);
    const kind = c ? c.kind : 'written';
    const file = c ? fileOf(c.file) : { id: `b${b.id}`, name: `#${b.id}`, type: '', size: 0 };
    // the title shown is the caption, else the heading, never the file name
    const title = b.caption || (isSection(b) ? headerTitle(b) : c ? null : cardTitle(b)) || null;
    return { ...file, ...(kind === 'video' && !/^video\//.test(file.type || '') ? { type: VIDEO_TYPE } : null),
      titre: title, auteur: b.author, created_at: b.modified_at || b.created_at, bloc: b.id, kind, block: b,
      rank: ranks.get(/** @type {number} */ (isContent(b) ? b.panel : b.id)) ?? null, total: ranks.size };
  });
}


/**
 * The preview kind of a live attachment block: 'image', 'fichier' (PDF, archive, generic
 * file), null otherwise (text, section, archived, deleted).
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


/** The largest mosaic: one large image and two small ones. */
export const MOSAIC_MAX = 3;


/**
 * The page of a document to read as groups: neighboring images as a mosaic (3 at most),
 * neighboring PDFs or archives in pairs; `{ kind, blocks }`, null kind for a lone block.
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


/** The caption of a block, at most (domain/decks, after folding spaces). */
// -- a file deposited in the document ------------------------------------

export const CAPTION_MAX = 500;


/**
 * The interface route that deposits a file in document `docId`: the file as a raw body, its
 * name and caption (optional; empty, it is not sent: the file name stands in). The block is
 * filed at the end of the document.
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
 * The text of a deposit refusal, by code (the server's, or the one the interface sees before
 * sending); `size`: that of the file, when known.
 * @param {string | undefined} code
 * @param {string} name
 * @param {number | null} [size]
 * @returns {string | null}
 */
function refusalText(code, name, size) {
  switch (code) {
    case 'type_refuse':
      // A server that admitted only a list of types.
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
 * null if the file can leave, else the refusal in plain words (same rules as an attachment:
 * empty, size; any type leaves; the server remains the judge).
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


/**
 * The server refusal for file `nom`, in plain words (`e`: the API error, `{status, body:
 * {error, why, fields}}`). `size` is only said if it exceeds the known cap (otherwise "194
 * Ko: limited to 100 Mo" would contradict itself).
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
 * Where the send stands: `list`, the deposited files, each in a state ('waiting', 'sending',
 * 'ok', 'refused' — the server's 'attente', 'envoi', 'ok', 'refus'; `name`; `before`: refused by the
 * interface before sending, outside the "n / N sent" count). Returns the text of the state line
 * ("2 / 3 sent — sending c.png…", "3 files added to the document", "2 files added to the document,
 * 1 refused") and the counts; `finished`: a send took place and nothing is waiting.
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
    // the summary: what is in the document, then what is not
    const added = n.ok ? tn('trv.files_added', n.ok) : tp('trv.no_file_added');
    text = refusal ? `${added}, ${refused(refusal)}` : added;
  }
  return {
    text, waiting: n.attente, sending: n.envoi, ok: n.ok, refused: refusal, total,
    finished: !n.attente && !n.envoi && done > 0,
  };
}


/**
 * The label of the send button: "Add 3 files to the document".
 * @param {number} n
 * @returns {string}
 */
export function addLabel(n) { return tn('trv.add_to_deck', n); }


/**
 * The grouped thread line ("X added N files to « T »").
 * @param {ThreadMessage | null | undefined} m
 * @returns {m is DeckLineMessage}
 */
export function isFilesLine(m) {
  return isDeckLine(m) && !!m.event_data.files;
}


/**
 * A handoff lifecycle line the server still advances in place (one line per handoff, stage
 * after stage): while it carries a transitional stage, the open thread may reread it. A
 * completed takeover omits "stage", which stops the rereads.
 * @param {ThreadMessage | null | undefined} m a thread message
 * @returns {boolean}
 */
export function isHandoffStageLine(m) {
  if (!m || m.event !== 'invited') return false;
  const handoff = m.event_data && m.event_data.handoff;
  const stage = handoff && handoff.stage;
  return stage === 'note_deposited' || stage === 'launch_requested';
}

/** How long a screen rereads a handoff line that stays at one stage. */
const HANDOFF_REREAD_MS = 30 * 60 * 1000;

/**
 * Whether a handoff line still deserves a reread: for a bounded time since this screen first
 * saw it at its current stage, so that an abandoned handoff is not reread for ever. A
 * sleeping session is woken whenever a message comes: its line is always reread.
 * @param {ThreadMessage} m a handoff line in a transitional stage
 * @param {number} now
 * @param {Map<number, { stage: string, since: number }>} seenStages updated here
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

/**
 * The grouped lines an addition can still rewrite in place (the server extends them for
 * `windowSeconds` seconds after their last addition, `pieces.regroupement_s`): the open thread
 * rereads them. A one-minute margin covers clock drift. Handoff lines in a transitional stage
 * are reread too (awaitsHandoffStage). Returns their ids.
 * @param {ThreadMessage[] | null | undefined} messageList
 * @param {number} now
 * @param {number} [windowSeconds]
 * @param {Map<number, { stage: string, since: number }>} [seenStages] kept by the screen from
 *   one call to the next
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


/**
 * The rendered bodies of a document, kept from one rendering to the next: a recreated image
 * or diagram starts again at zero height while loading, and the scroll put back on the
 * shortened column jumps. `take(key, run)` returns the element kept under `key`, else
 * makes it; `render(drawing)`: a full rendering, which forgets what it did not show.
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
 * The key of a rendered text: the block, how it is rendered and the text itself (a changed
 * text renders anew).
 * @param {number | string} id
 * @param {string} cssClass
 * @param {string | null | undefined} text
 * @returns {string}
 */
export const textKey = (id, cssClass, text) => `t${id}|${cssClass}|${text == null ? '' : text}`;


/**
 * The key of an attachment frame: the block, the attachment, whether it shows as an image,
 * whether it is deleted.
 * @param {DeckBlock | null | undefined} b
 * @returns {string}
 */
export function attachmentKey(b) {
  /** @type {Partial<DeckAttachment>} */
  const p = (b && b.attachment) || {};
  const image = !!(p.type && String(p.type).startsWith('image/') && !p.deleted);
  // the card of a PDF or archive carries the caption
  const leg = attachmentKind(b) === 'fichier' ? `|${b && b.caption || ''}` : '';
  return `p${b && b.id}|${p.id}|${image ? 1 : 0}|${p.deleted ? 1 : 0}${leg}`;
}


/**
 * The block being read: the last whose top passed the reading line; before the first, the
 * first; at the end of scrolling, the last (a short block at the end of the page never
 * reaches the line). `boxes`: [{ id, top }] in page order, `top` measured from the top of
 * the visible zone.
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
 * The markers of what is being read before a rendering. `items`: [{ key, top }] in page
 * order, `top` measured from the top of the visible zone of `height` px; `preferred`: the
 * key of the passage being commented. Returns, in the order to try them: the commented
 * passage if on screen, then the elements starting on screen, from top to bottom (12 at
 * most); none starts on screen (a long paragraph): the last started above, the innermost.
 * Each keeps its rank.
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
 * How much what was being read moved on screen after the rendering: the first marker found
 * again (same key, nearest rank) tells the gap; none found again (the read text changed):
 * null, the scroll stays.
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
 * The name of a block to read in the summary: its Markdown title if it starts with one,
 * short or long; null otherwise.
 * @param {DeckBlock | null | undefined} b
 * @returns {string | null}
 */
export function readingTitle(b) {
  if (b && isSection(b)) return headerTitle(b) || null;
  if (!b || b.type !== 'text' || !HEADING.test(lines(b)[0] || '')) return null;
  return headerTitle(b) || null;
}


/**
 * The reading line of a zone of `height` px: a third, 160 px at most. On the last screen of
 * scrolling (`scroll` over `max`), it moves down to the bottom of the zone: the blocks at the
 * end of the page, which never go up to it, each light in turn.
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
 * The header of a document to read, said once: "author · date · N blocks".
 * @param {unknown} name
 * @param {unknown} whenAt
 * @param {number} n
 * @returns {string}
 */
export function readingMeta(name, whenAt, n) {
  return [name, whenAt, n > 0 ? tn('docs.blocks', n) : null].filter(Boolean).join(' · ');
}
