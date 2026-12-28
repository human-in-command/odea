import { tp } from '../i18n/i18n-pure.ts';

const EXPLICIT = /\[\[(thread|msg|doc|card):(\d{1,12})(?:\/(\d{1,12}))?(?:\|([^\][\n]{1,80}))?\]\]/gi;
const EXPLICIT_SOLE = /^\[\[(thread|msg|doc|card):(\d{1,12})(?:\/(\d{1,12}))?(?:\|([^\][\n]{1,80}))?\]\]$/i;

// Excludes prefixes like PR #77, URLs, and trailing units (msg 5 min); message/doc require #.
const PLAIN = /(?<![\w#/@.\-])(?:(msg|message|fil|thread)(?:\s+(#?)|(#))|(doc)\s?(#))(\d{1,12})(?![\w/%])(?!\s*(?:min|mins|minutes?|h|hr|hours?|s|sec|secs|seconds?|ms|of|on|out)\b)/gi;

const PLAIN_KIND = ({ msg: 'msg', message: 'msg', fil: 'thread', thread: 'thread', doc: 'doc' } as Record<string, string>);

export interface RefHit {
  at: number;
  end: number;
  kind: string;
  id: number;
  threadId: number | null;
  customLabel: string;
  fallbackLabel: string;
}

export interface RefEntry {
  title?: string;
  thread_id?: number;
  thread_title?: string;
  author?: string;
  created_at?: string;
}

export interface RefsStore {
  threads: Map<string, RefEntry>;
  messages: Map<string, RefEntry>;
  documents: Map<string, RefEntry>;
  decks: Map<string, RefEntry>;
  checked: { threads: Set<string>; messages: Set<string>; documents: Set<string> };
}

export interface RefsResponse {
  threads?: Map<string, RefEntry> | Record<string, RefEntry>;
  messages?: Map<string, RefEntry> | Record<string, RefEntry>;
  documents?: Map<string, RefEntry> | Record<string, RefEntry>;
  decks?: Map<string, RefEntry> | Record<string, RefEntry>;
}

export interface ResolvedRef {
  kind: string;
  id: number;
  threadId: number | null;
  path: string;
  label: string;
  title: string;
}

export interface RefSegment {
  text: string;
  ref?: { kind: string; id: number; threadId: number | null; path: string; title: string };
}

function bucketFor(kind: string): 'threads' | 'documents' | 'messages' {
  if (kind === 'thread') return 'threads';
  if (kind === 'doc') return 'documents';
  return 'messages';
}

function parseExplicitMatch(m: RegExpMatchArray): RefHit | null {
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

function parseRefHits(s: string): RefHit[] {
  const hits: RefHit[] = [];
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

/** Creates an empty in-memory store of server-resolved references and checked IDs. */
export function createRefsStore(): RefsStore {
  return {
    threads: new Map(),
    messages: new Map(),
    documents: new Map(),
    decks: new Map(),
    checked: { threads: new Set(), messages: new Set(), documents: new Set() },
  };
}

export function mergeRefs(store: RefsStore | null, incoming: RefsResponse | null | undefined, checkedTexts: string[] = []): RefsStore | null {
  if (!store) return store;
  if (incoming && typeof incoming === 'object') {
    for (const bucket of (['threads', 'messages', 'documents', 'decks'] as const)) {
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

function lookupEntry(bucket: Map<string, RefEntry> | Record<string, RefEntry> | null | undefined, id: number | string): RefEntry | null {
  if (!bucket) return null;
  const key = String(id);
  if (bucket instanceof Map) return bucket.get(key) || null;
  return Object.prototype.hasOwnProperty.call(bucket, key) ? bucket[key] : null;
}

function isCheckedMissing(store: RefsStore | null, kind: string, id: number | string): boolean {
  if (!store || !store.checked) return false;
  const set = store.checked[bucketFor(kind)];
  if (!set) return false;
  return set.has(String(id));
}

/** Collapses whitespace and truncates a title cleanly with an ellipsis. */
function truncateRef(str: unknown, max?: number): string {
  const s = String(str || '').replace(/\s+/g, ' ').trim();
  if (!max || s.length <= max) return s;
  return `${s.slice(0, Math.max(1, max - 1)).trimEnd()}…`;
}

function formatRefTime(iso: string | null | undefined, now: Date | string | number = new Date()): string {
  if (!iso) return '';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '';
  const pad = (n: number) => String(n).padStart(2, '0');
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

export function refPath(kind: string, id: number | string, threadId: number | string | null = null): string {
  const k = String(kind).toLowerCase();
  if (k === 'thread') return `/threads/${id}`;
  if (threadId && Number(threadId) > 0) return resolvedPath(k === 'card' ? 'msg' : k, id, Number(threadId));
  return `/go/${k === 'card' ? 'msg' : k}/${id}`;
}

export function parseGoPath(filePath: unknown): { kind: string; id: number } | null {
  const m = /^\/go\/(msg|doc)\/(\d{1,12})\/?$/.exec(String(filePath || ''));
  return m ? { kind: m[1], id: Number(m[2]) } : null;
}

export function resolvedPath(kind: string, id: number | string, threadId: number | string | null | undefined): string {
  if (kind === 'legacy_doc') return `/threads/${threadId}/doc/d${id}`;
  if (kind === 'deck' || kind === 'doc') return `/threads/${threadId}/doc/t${id}`;
  return `/threads/${threadId}#m${id}`;
}

export interface RefLabelParts {
  id?: number | string;
  title?: string | null;
  threadTitle?: string | null;
  author?: string | null;
  time?: string | null;
}
export function formatRefLabel(kind: string | null | undefined, { id = 0, title = '', threadTitle = '', author = '', time = '' }: RefLabelParts = {}): string {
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

export function resolvePath(kind: string, id: number | string): string {
  return kind === 'doc' ? `/api/v3/ui/decks/${id}/thread` : `/api/v3/ui/messages/${id}/thread`;
}

function resolveRef(ref: RefHit | null | undefined, store: RefsStore | null, now = new Date()): ResolvedRef | null {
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

export function splitRefs(input: unknown, store: RefsStore | null = null, now = new Date()): RefSegment[] {
  const s = String(input || '');
  const hits = parseRefHits(s);
  const out: RefSegment[] = [];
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

export function resolveInlineCodeRef(content: unknown, store: RefsStore | null = null, now = new Date()): RefSegment | null {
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

export function renderRefText(input: unknown, store: RefsStore | null = null, now = new Date()): string {
  return splitRefs(input, store, now).map((seg) => seg.text).join('');
}
