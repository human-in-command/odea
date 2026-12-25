// @ts-check

import { tp } from '../i18n/i18n-pure.js';

const EXPLICIT = /\[\[(thread|msg|doc|card):(\d{1,12})(?:\/(\d{1,12}))?(?:\|([^\][\n]{1,80}))?\]\]/gi;
const EXPLICIT_SOLE = /^\[\[(thread|msg|doc|card):(\d{1,12})(?:\/(\d{1,12}))?(?:\|([^\][\n]{1,80}))?\]\]$/i;

// Excludes prefixes like PR #77, URLs, and trailing units (msg 5 min); message/doc require #.
const PLAIN = /(?<![\w#/@.\-])(?:(msg|message|fil|thread)(?:\s+(#?)|(#))|(doc)\s?(#))(\d{1,12})(?![\w/%])(?!\s*(?:min|mins|minutes?|h|hr|hours?|s|sec|secs|seconds?|ms|of|on|out)\b)/gi;

const PLAIN_KIND = /** @type {Record<string, string>} */ ({ msg: 'msg', message: 'msg', fil: 'thread', thread: 'thread', doc: 'doc' });

/**
 * @typedef {object} RefHit
 * @property {number} at
 * @property {number} end
 * @property {string} kind
 * @property {number} id
 * @property {number|null} threadId
 * @property {string} customLabel
 * @property {string} fallbackLabel
 */

/**
 * @typedef {object} RefEntry
 * @property {string} [title]
 * @property {number} [thread_id]
 * @property {string} [thread_title]
 * @property {string} [author]
 * @property {string} [created_at]
 */

/**
 * @typedef {object} RefsStore
 * @property {Map<string, RefEntry>} threads
 * @property {Map<string, RefEntry>} messages
 * @property {Map<string, RefEntry>} documents
 * @property {Map<string, RefEntry>} decks
 * @property {{threads: Set<string>, messages: Set<string>, documents: Set<string>}} checked
 */

/**
 * @typedef {object} RefsResponse
 * @property {Map<string, RefEntry>|Record<string, RefEntry>} [threads]
 * @property {Map<string, RefEntry>|Record<string, RefEntry>} [messages]
 * @property {Map<string, RefEntry>|Record<string, RefEntry>} [documents]
 * @property {Map<string, RefEntry>|Record<string, RefEntry>} [decks]
 */

/**
 * @typedef {object} ResolvedRef
 * @property {string} kind
 * @property {number} id
 * @property {number|null} threadId
 * @property {string} path
 * @property {string} label
 * @property {string} title
 */

/**
 * @typedef {object} RefSegment
 * @property {string} text
 * @property {{kind: string, id: number, threadId: number|null, path: string, title: string}} [ref]
 */

/** @param {string} kind @returns {'threads'|'documents'|'messages'} */
function bucketFor(kind) {
  if (kind === 'thread') return 'threads';
  if (kind === 'doc') return 'documents';
  return 'messages';
}

/** @param {RegExpMatchArray} m @returns {RefHit|null} */
function parseExplicitMatch(m) {
  const kind = m[1].toLowerCase();
  const first = Number(m[2]);
  const hasSecond = m[3] != null;
  if (kind === 'thread' && hasSecond) return null;
  const threadId = hasSecond ? first : null;
  const id = hasSecond ? Number(m[3]) : first;
  if (id < 1 || (threadId != null && threadId < 1)) return null;
  const customLabel = m[4] ? m[4].trim() : '';
  const fallbackLabel = customLabel || (threadId != null ? `${kind} ${threadId}/${id}` : `${kind} ${id}`);
  const at = m.index ?? 0;
  return { at, end: at + m[0].length, kind, id, threadId, customLabel, fallbackLabel };
}

/** @param {string} s @returns {RefHit[]} */
function parseRefHits(s) {
  /** @type {RefHit[]} */
  const hits = [];
  for (const m of s.matchAll(EXPLICIT)) {
    const hit = parseExplicitMatch(m);
    if (hit) hits.push(hit);
  }

  for (const m of s.matchAll(PLAIN)) {
    const at = m.index ?? 0, end = at + m[0].length;
    if (hits.some((x) => at < x.end && end > x.at)) continue;
    const word = (m[1] || m[4]).toLowerCase();
    const hash = Boolean(m[2] || m[3] || m[5]);
    if (!hash && (word === 'message' || (word === 'thread' && m[6].length < 3))) continue;
    const id = Number(m[6]);
    if (id < 1) continue;
    hits.push({ at, end, kind: PLAIN_KIND[word], id, threadId: null, customLabel: '', fallbackLabel: m[0] });
  }

  hits.sort((a, b) => a.at - b.at);
  return hits;
}

/** Creates an empty in-memory store of server-resolved references and checked IDs. @returns {RefsStore} */
export function createRefsStore() {
  return {
    threads: new Map(),
    messages: new Map(),
    documents: new Map(),
    decks: new Map(),
    checked: { threads: new Set(), messages: new Set(), documents: new Set() },
  };
}

/** @param {RefsStore|null} store @param {RefsResponse|null|undefined} incoming @param {string[]} [checkedTexts] @returns {RefsStore|null} */
export function mergeRefs(store, incoming, checkedTexts = []) {
  if (!store) return store;
  if (incoming && typeof incoming === 'object') {
    for (const bucket of /** @type {const} */ (['threads', 'messages', 'documents', 'decks'])) {
      const src = incoming[bucket];
      const dst = store[bucket];
      if (!src || !dst) continue;
      const entries = src instanceof Map ? src.entries() : Object.entries(src);
      for (const [k, v] of entries) {
        if (v && typeof v === 'object') dst.set(String(k), v);
      }
    }
  }
  if (store.checked && Array.isArray(checkedTexts)) {
    for (const raw of checkedTexts) {
      if (typeof raw !== 'string' || !raw) continue;
      for (const hit of parseRefHits(raw)) {
        const set = store.checked[bucketFor(hit.kind)];
        if (set) set.add(String(hit.id));
      }
    }
  }
  return store;
}

/** @param {Map<string, RefEntry>|Record<string, RefEntry>|null|undefined} bucket @param {number|string} id @returns {RefEntry|null} */
function lookupEntry(bucket, id) {
  if (!bucket) return null;
  const key = String(id);
  if (bucket instanceof Map) return bucket.get(key) || null;
  return Object.prototype.hasOwnProperty.call(bucket, key) ? bucket[key] : null;
}

/** @param {RefsStore|null} store @param {string} kind @param {number|string} id @returns {boolean} */
function isCheckedMissing(store, kind, id) {
  if (!store || !store.checked) return false;
  const set = store.checked[bucketFor(kind)];
  if (!set) return false;
  return set.has(String(id));
}

/** Collapses whitespace and truncates a title cleanly with an ellipsis. @param {unknown} str @param {number} [max] @returns {string} */
function truncateRef(str, max) {
  const s = String(str || '').replace(/\s+/g, ' ').trim();
  if (!max || s.length <= max) return s;
  return `${s.slice(0, Math.max(1, max - 1)).trimEnd()}…`;
}

/** @param {string|null|undefined} iso @param {Date|string|number} [now] @returns {string} */
function formatRefTime(iso, now = new Date()) {
  if (!iso) return '';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '';
  const pad = (/** @type {number} */ n) => String(n).padStart(2, '0');
  const hhmm = `${pad(d.getHours())}:${pad(d.getMinutes())}`;
  const refNow = now instanceof Date ? now : new Date(now);
  if (!Number.isNaN(refNow.getTime())
    && d.getFullYear() === refNow.getFullYear()
    && d.getMonth() === refNow.getMonth()
    && d.getDate() === refNow.getDate()) {
    return hhmm;
  }
  return `${pad(d.getDate())}/${pad(d.getMonth() + 1)} ${hhmm}`;
}

/** @param {string} kind @param {number|string} id @param {number|string|null} [threadId] @returns {string} */
export function refPath(kind, id, threadId = null) {
  const k = String(kind).toLowerCase();
  if (k === 'thread') return `/threads/${id}`;
  if (threadId && Number(threadId) > 0) return resolvedPath(k === 'card' ? 'msg' : k, id, Number(threadId));
  return `/go/${k === 'card' ? 'msg' : k}/${id}`;
}

/** @param {unknown} filePath @returns {{kind: string, id: number}|null} */
export function parseGoPath(filePath) {
  const m = /^\/go\/(msg|doc)\/(\d{1,12})\/?$/.exec(String(filePath || ''));
  return m ? { kind: m[1], id: Number(m[2]) } : null;
}

/** @param {string} kind @param {number|string} id @param {number|string|null|undefined} threadId @returns {string} */
export function resolvedPath(kind, id, threadId) {
  if (kind === 'legacy_doc') return `/threads/${threadId}/doc/d${id}`;
  if (kind === 'deck' || kind === 'doc') return `/threads/${threadId}/doc/t${id}`;
  return `/threads/${threadId}#m${id}`;
}

/**
 * @typedef {object} RefLabelParts
 * @property {number|string} [id]
 * @property {string|null} [title]
 * @property {string|null} [threadTitle]
 * @property {string|null} [author]
 * @property {string|null} [time]
 */
/** @param {string|null|undefined} kind @param {RefLabelParts} [parts] @returns {string} */
export function formatRefLabel(kind, { id = 0, title = '', threadTitle = '', author = '', time = '' } = {}) {
  const k = String(kind || '').toLowerCase();
  const cleanTitle = String(title || '').trim();
  const cleanThread = String(threadTitle || '').trim();
  const cleanAuthor = String(author || '').trim();
  const cleanTime = String(time || '').trim();

  if (k === 'thread') {
    return cleanTitle ? tp('ref.thread', { title: cleanTitle }) : '';
  }
  if (k === 'doc') {
    if (!cleanTitle) return '';
    return cleanThread
      ? tp('ref.doc_in_thread', { title: cleanTitle, thread: cleanThread })
      : tp('ref.doc', { title: cleanTitle });
  }
  if (k === 'card') {
    if (cleanThread) {
      return cleanAuthor
        ? tp('ref.card_author_in_thread', { author: cleanAuthor, thread: cleanThread })
        : tp('ref.card_in_thread', { id, thread: cleanThread });
    }
    return cleanAuthor
      ? tp('ref.card_author', { author: cleanAuthor })
      : tp('ref.card_id', { id });
  }
  if (cleanThread) {
    if (cleanAuthor && cleanTime) return tp('ref.msg_author_time_in_thread', { author: cleanAuthor, time: cleanTime, thread: cleanThread });
    if (cleanAuthor) return tp('ref.msg_author_in_thread', { author: cleanAuthor, thread: cleanThread });
    if (cleanTime) return tp('ref.msg_time_in_thread', { time: cleanTime, thread: cleanThread });
    return tp('ref.msg_in_thread', { id, thread: cleanThread });
  }
  if (cleanAuthor && cleanTime) return tp('ref.msg_author_time', { author: cleanAuthor, time: cleanTime });
  if (cleanAuthor) return tp('ref.msg_author', { author: cleanAuthor });
  if (cleanTime) return tp('ref.msg_time', { time: cleanTime });
  return tp('ref.msg_id', { id });
}

/** @param {string} kind @param {number|string} id @returns {string} */
export function resolvePath(kind, id) {
  return kind === 'doc' ? `/api/v3/ui/decks/${id}/thread` : `/api/v3/ui/messages/${id}/thread`;
}

/** @param {RefHit|null|undefined} ref @param {RefsStore|null} store @param {Date} [now] @returns {ResolvedRef|null} */
function resolveRef(ref, store, now = new Date()) {
  if (!ref) return null;
  const customLabel = ref.customLabel ? String(ref.customLabel).trim() : '';

  if (store && ref.kind === 'thread') {
    const entry = lookupEntry(store.threads, ref.id);
    if (entry && entry.title) {
      const title = String(entry.title).trim();
      if (title) {
        const fullTitle = formatRefLabel('thread', { id: ref.id, title });
        const defaultLabel = formatRefLabel('thread', { id: ref.id, title: truncateRef(title, 60) });
        return {
          kind: 'thread',
          id: ref.id,
          threadId: ref.id,
          path: `/threads/${ref.id}`,
          label: customLabel || defaultLabel,
          title: fullTitle,
        };
      }
    }
  } else if (store && ref.kind === 'doc') {
    // Unified docs live in decks (keyed T/D for multi-thread attachments); legacy Markdown in documents.
    let entry = null;
    let targetKind = 'doc';
    if (store.decks) {
      const scoped = ref.threadId != null ? lookupEntry(store.decks, `${ref.threadId}/${ref.id}`) : null;
      const bare = lookupEntry(store.decks, ref.id);
      if (scoped && Number(scoped.thread_id) === ref.threadId) {
        entry = scoped;
        targetKind = 'deck';
      } else if (bare && (ref.threadId == null || Number(bare.thread_id) === ref.threadId)) {
        entry = bare;
        targetKind = 'deck';
      }
    }
    if (!entry && store.documents) {
      const docEntry = lookupEntry(store.documents, ref.id);
      if (docEntry && (ref.threadId == null || Number(docEntry.thread_id) === ref.threadId)) {
        entry = docEntry;
        targetKind = 'legacy_doc';
      } else if (docEntry && ref.threadId != null) {
        return null;
      }
    }
    const tid = entry ? Number(entry.thread_id) : 0;
    if (entry && entry.title && tid > 0) {
      if (ref.threadId != null && tid !== ref.threadId) return null;
      const docTitle = String(entry.title).trim();
      if (docTitle) {
        const threadTitle = String(entry.thread_title || '').trim();
        const fullTitle = formatRefLabel('doc', { id: ref.id, title: docTitle, threadTitle });
        const defaultLabel = formatRefLabel('doc', {
          id: ref.id,
          title: truncateRef(docTitle, threadTitle ? 44 : 60),
          threadTitle: threadTitle ? truncateRef(threadTitle, 36) : '',
        });
        return {
          kind: 'doc',
          id: ref.id,
          threadId: tid,
          path: resolvedPath(targetKind, ref.id, tid),
          label: customLabel || defaultLabel,
          title: fullTitle,
        };
      }
    }
    // Avoid falling back to a titleless link if the deck belongs to another thread.
    if (ref.threadId != null && store.decks && lookupEntry(store.decks, ref.id)) return null;
  } else if (store && (ref.kind === 'msg' || ref.kind === 'card')) {
    const entry = lookupEntry(store.messages, ref.id);
    const tid = entry ? Number(entry.thread_id) : 0;
    if (entry && tid > 0) {
      if (ref.threadId != null && tid !== ref.threadId) return null;
      const threadTitle = String(entry.thread_title || '').trim();
      const author = String(entry.author || '').trim();
      const time = formatRefTime(entry.created_at, now);
      const fullTitle = formatRefLabel(ref.kind, { id: ref.id, threadTitle, author, time });
      const defaultLabel = formatRefLabel(ref.kind, {
        id: ref.id,
        threadTitle: threadTitle ? truncateRef(threadTitle, 40) : '',
        author,
        time,
      });
      return {
        kind: ref.kind,
        id: ref.id,
        threadId: tid,
        path: resolvedPath('msg', ref.id, tid),
        label: customLabel || defaultLabel,
        title: fullTitle,
      };
    }
  }

  // Checked-missing stays plain text (no existence leak); unchecked keeps a titleless link.
  if (isCheckedMissing(store, ref.kind, ref.id)) return null;

  const fallbackLabel = ref.fallbackLabel || customLabel || (ref.threadId != null ? `${ref.kind} ${ref.threadId}/${ref.id}` : `${ref.kind} ${ref.id}`);
  return {
    kind: ref.kind,
    id: ref.id,
    threadId: null,
    path: refPath(ref.kind, ref.id),
    label: fallbackLabel,
    title: '',
  };
}

/** @param {unknown} input @param {RefsStore|null} [store] @param {Date} [now] @returns {RefSegment[]} */
export function splitRefs(input, store = null, now = new Date()) {
  const s = String(input || '');
  const hits = parseRefHits(s);
  /** @type {RefSegment[]} */
  const out = [];
  let last = 0;
  for (const x of hits) {
    const resolved = resolveRef(x, store, now);
    if (!resolved) continue;
    if (x.at > last) out.push({ text: s.slice(last, x.at) });
    out.push({
      text: resolved.label,
      ref: {
        kind: resolved.kind,
        id: resolved.id,
        threadId: resolved.threadId,
        path: resolved.path,
        title: resolved.title,
      },
    });
    last = x.end;
  }
  if (last < s.length) out.push({ text: s.slice(last) });
  return out.length ? out : [{ text: s }];
}

/** @param {unknown} content @param {RefsStore|null} [store] @param {Date} [now] @returns {RefSegment|null} */
export function resolveInlineCodeRef(content, store = null, now = new Date()) {
  const s = String(content || '');
  const m = EXPLICIT_SOLE.exec(s);
  if (!m) return null;
  const hit = parseExplicitMatch(m);
  if (!hit) return null;
  const resolved = resolveRef(hit, store, now);
  if (!resolved) return null;
  return {
    text: resolved.label,
    ref: {
      kind: resolved.kind,
      id: resolved.id,
      threadId: resolved.threadId,
      path: resolved.path,
      title: resolved.title,
    },
  };
}

/** @param {unknown} input @param {RefsStore|null} [store] @param {Date} [now] @returns {string} */
export function renderRefText(input, store = null, now = new Date()) {
  return splitRefs(input, store, now).map((seg) => seg.text).join('');
}
