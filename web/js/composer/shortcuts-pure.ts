export type ShortcutPreset = {
  id?: string | number;
  title?: string;
  content?: string;
  place?: string;
};

export type ShortcutRow = {
  type: string;
  id?: string | number;
  label: string;
  content?: string;
};

export type PresetBus = {
  subscribe: (f: (items: ShortcutPreset[]) => void) => () => void;
  emit: (items: ShortcutPreset[]) => void;
};

export type ShortcutMessageAuthor = {
  agent_type?: string;
  name?: string;
  handle?: string;
};

export type LocalMessageInput = {
  localKey?: string | number;
  threadId?: string | number;
  content?: string;
  author?: ShortcutMessageAuthor;
  replyTo?: number | string | null;
  nowIso?: string;
};

export type LocalMessage = {
  id: string;
  _local: boolean;
  _localState: string;
  thread_id: string | number | undefined;
  kind: string;
  content: string;
  author: ShortcutMessageAuthor;
  created_at: string;
  reply_to: number | string | null;
};

export type PollPageMessage = { id: number };
export type PollClassification = {
  toAdd: PollPageMessage[];
  toUpdate: PollPageMessage[];
  after: number;
};

export const PROGRESS_CHECK = 'Où ça en est ?';

export const PLACES = ['thread', 'for_you', 'both'];
export function placeOf(p: ShortcutPreset | null | undefined): string { return p && p.place && PLACES.includes(p.place) ? p.place : 'thread'; }

export function placePresets(presets: unknown, ou: string): ShortcutRow[] {
  const buttons = [];
  for (const p of Array.isArray(presets) ? presets : []) {
    if (!p || typeof p !== 'object' || ![ou, 'both'].includes(placeOf(p))) continue;
    const label = String(p.title == null ? '' : p.title).trim();
    const content = String(p.content == null ? '' : p.content);
    if (!label || !content.trim()) continue;
    buttons.push({ type: 'preset', id: p.id, label, content });
  }
  return buttons;
}

export function shortcutRow(presets: unknown): ShortcutRow[] {
  const row = [...placePresets(presets, 'thread')];
  row.push({ type: 'plus', label: '+' });
  return row;
}

export function rowSignature(row: ShortcutRow[]): string {
  return JSON.stringify(row.map((r) => [r.type, r.id == null ? null : r.id, r.label, r.content || '']));
}

// Keep composer draft intact when sending a preset shortcut.
export function clearDraftAfter(): boolean { return false; }

export function shortcutFor(value: string | null | undefined): string { return value || ''; }

// Isolate subscriber errors so one failing listener does not block others.
export function presetBus(): PresetBus {
  const subscribers: Set<(items: ShortcutPreset[]) => void> = new Set();
  return {
    subscribe(f) { subscribers.add(f); return () => { subscribers.delete(f); }; },
    emit(items) {
      for (const f of [...subscribers]) { try { f(items); } catch (e) {} }
    },
  };
}

export function createLocalMessage({
  localKey: localKeyName,
  threadId,
  content,
  author,
  replyTo = null,
  nowIso = '',
}: LocalMessageInput = {}): LocalMessage {
  return {
    id: String(localKeyName || 'local-0'),
    _local: true,
    _localState: 'envoi',
    thread_id: threadId,
    kind: 'message',
    content: String(content || ''),
    author: author || { agent_type: 'human', name: 'Moi', handle: 'moi@odea' },
    created_at: nowIso || new Date().toISOString(),
    reply_to: replyTo != null ? replyTo : null,
  };
}

// Reconciled local-first messages route to toUpdate so polls never duplicate them.
export function classifyPollMessages({
  pageItems = [],
  after = 0,
  shownIds = new Set(),
}: { pageItems?: PollPageMessage[]; after?: number; shownIds?: Set<number> | number[] } = {}): PollClassification {
  const knownList = shownIds instanceof Set ? shownIds : new Set(shownIds || []);
  const toAdd = [];
  const toUpdate = [];
  let cursor = Number(after || 0);
  for (const m of pageItems || []) {
    if (!m || typeof m.id !== 'number') continue;
    if (m.id > cursor) cursor = m.id;
    if (knownList.has(m.id)) {
      toUpdate.push(m);
    } else if (m.id > (after || 0)) {
      toAdd.push(m);
      knownList.add(m.id);
    }
  }
  return { toAdd, toUpdate, after: cursor };
}
