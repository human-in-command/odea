import { payload } from '../events/events-shared-pure.ts';

import type { EventPayload, ThreadLine } from '../events/events-shared-pure.ts';

export type IndexedMessage = {
  id?: number | null;
  thread_id?: number | null;
  event?: string | null;
  event_data?: EventPayload | null;
  reply_to?: number | null;
  deleted_at?: string | null;
  hidden_at?: string | null;
  content?: string | null;
};

export type MessageStreamIndex<T extends IndexedMessage = IndexedMessage> = {
  docFilesByThreadAndDocId: Map<string, Set<number | null | undefined>>;
  docFilesByThreadAndTitle: Map<string, Set<number | null | undefined>>;
  repliesByParent: Map<number, Map<number, T>>;
};

export function createEmptyMessageIndex<T extends IndexedMessage = IndexedMessage>(): MessageStreamIndex<T> {
  return {
    docFilesByThreadAndDocId: new Map(),
    docFilesByThreadAndTitle: new Map(),
    repliesByParent: new Map(),
  };
}

function addIdToSet(map: Map<string, Set<number | null | undefined>>, key: string, id: number | null | undefined) {
  let set = map.get(key);
  if (!set) {
    set = new Set();
    map.set(key, set);
  }
  set.add(id);
}

function removeIdFromSet(map: Map<string, Set<number | null | undefined>>, key: string, id: number | null | undefined) {
  const set = map.get(key);
  if (!set) return;
  set.delete(id);
  if (set.size === 0) map.delete(key);
}

function hasOtherId(set: Set<number | null | undefined> | undefined, excludedId: number | null | undefined): boolean {
  if (!set || set.size === 0) return false;
  return set.size > 1 || !set.has(excludedId);
}

export function indexAddEntry<T extends IndexedMessage>(idx: MessageStreamIndex<T>, key: number, m: T | null | undefined) {
  if (!m) return;
  if (m.event === 'document') {
    const xd = payload((m as unknown) as ThreadLine);
    if (xd && xd.files) {
      if (xd.document_id != null) {
        const docNum = Number(xd.document_id);
        if (!Number.isNaN(docNum)) {
          addIdToSet(idx.docFilesByThreadAndDocId, `${m.thread_id}:${docNum}`, m.id);
        }
      }
      if (xd.title) {
        addIdToSet(idx.docFilesByThreadAndTitle, `${m.thread_id}\0${xd.title}`, m.id);
      }
    }
  }
  if (m.reply_to != null && !m.deleted_at && !m.hidden_at) {
    let bucket = idx.repliesByParent.get(m.reply_to);
    if (!bucket) {
      bucket = new Map();
      idx.repliesByParent.set(m.reply_to, bucket);
    }
    bucket.set(key, m);
  }
}

export function indexRemoveEntry<T extends IndexedMessage>(idx: MessageStreamIndex<T>, key: number, m: T | null | undefined) {
  if (!m) return;
  if (m.event === 'document') {
    const xd = payload((m as unknown) as ThreadLine);
    if (xd && xd.files) {
      if (xd.document_id != null) {
        const docNum = Number(xd.document_id);
        if (!Number.isNaN(docNum)) {
          removeIdFromSet(idx.docFilesByThreadAndDocId, `${m.thread_id}:${docNum}`, m.id);
        }
      }
      if (xd.title) {
        removeIdFromSet(idx.docFilesByThreadAndTitle, `${m.thread_id}\0${xd.title}`, m.id);
      }
    }
  }
  if (m.reply_to != null) {
    const bucket = idx.repliesByParent.get(m.reply_to);
    if (bucket) {
      bucket.delete(key);
      if (bucket.size === 0) idx.repliesByParent.delete(m.reply_to);
    }
  }
}

function isMessageMap<T extends IndexedMessage>(source: ReadonlyMap<number, T> | Iterable<T>): source is ReadonlyMap<number, T> {
  return source instanceof Map;
}

export function buildMessageIndex<T extends IndexedMessage>(source: ReadonlyMap<number, T> | Iterable<T>): MessageStreamIndex<T> {
  const idx = createEmptyMessageIndex<T>();
  if (isMessageMap(source)) {
    for (const [k, m] of source.entries()) indexAddEntry(idx, k, m);
    return idx;
  }
  let seq = 0;
  for (const m of source) {
    seq += 1;
    indexAddEntry(idx, typeof m?.id === 'number' ? m.id : -seq, m);
  }
  return idx;
}

export function hasDocumentFilesFor(idx: MessageStreamIndex, m: IndexedMessage | null | undefined): boolean {
  if (!m) return false;
  const d = payload((m as unknown) as ThreadLine);
  if (!d || !d.deck || d.files) return false;
  if (d.document_id != null) {
    const docNum = Number(d.document_id);
    if (!Number.isNaN(docNum) && hasOtherId(idx.docFilesByThreadAndDocId.get(`${m.thread_id}:${docNum}`), m.id)) {
      return true;
    }
  }
  if (d.title && hasOtherId(idx.docFilesByThreadAndTitle.get(`${m.thread_id}\0${d.title}`), m.id)) {
    return true;
  }
  return false;
}

export function repliesForParent<T extends IndexedMessage>(idx: MessageStreamIndex<T>, parentId: number | null | undefined): Iterable<T> {
  if (parentId == null) return [];
  const bucket = idx.repliesByParent.get(parentId);
  return bucket ? bucket.values() : [];
}

export class IndexedMessageMap<T extends IndexedMessage = IndexedMessage> extends Map<number, T> {
  #index: MessageStreamIndex<T> | null = null;

  getIndex(): MessageStreamIndex<T> {
    if (!this.#index) this.#index = buildMessageIndex(this);
    return this.#index;
  }

  override set(key: number, value: T): this {
    if (this.#index) {
      if (super.has(key)) indexRemoveEntry(this.#index, key, super.get(key));
      indexAddEntry(this.#index, key, value);
    }
    return super.set(key, value);
  }

  override delete(key: number): boolean {
    if (this.#index && super.has(key)) {
      indexRemoveEntry(this.#index, key, super.get(key));
    }
    return super.delete(key);
  }

  override clear(): void {
    this.#index = null;
    super.clear();
  }
}

export function createIndexedMessageMap<T extends IndexedMessage = IndexedMessage>(): IndexedMessageMap<T> {
  return new IndexedMessageMap<T>();
}

export function getMessageIndex<T extends IndexedMessage>(byId: ReadonlyMap<number, T> | null | undefined): MessageStreamIndex<T> | null {
  return byId instanceof IndexedMessageMap ? byId.getIndex() : null;
}
