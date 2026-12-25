// @ts-check

/**
 * @typedef {object} ShortcutPreset
 * @property {string|number} [id]
 * @property {string} [title]
 * @property {string} [content]
 * @property {string} [place]
 *
 * @typedef {object} ShortcutRow
 * @property {string} type
 * @property {string|number} [id]
 * @property {string} label
 * @property {string} [content]
 *
 * @typedef {object} PresetBus
 * @property {(f: (items: ShortcutPreset[]) => void) => (() => void)} subscribe
 * @property {(items: ShortcutPreset[]) => void} emit
 *
 * @typedef {object} ShortcutMessageAuthor
 * @property {string} [agent_type]
 * @property {string} [name]
 * @property {string} [handle]
 *
 * @typedef {object} LocalMessageInput
 * @property {string|number} [localKey]
 * @property {string|number} [threadId]
 * @property {string} [content]
 * @property {ShortcutMessageAuthor} [author]
 * @property {number|string|null} [replyTo]
 * @property {string} [nowIso]
 *
 * @typedef {object} LocalMessage
 * @property {string} id
 * @property {boolean} _local
 * @property {string} _localState
 * @property {string|number|undefined} thread_id
 * @property {string} kind
 * @property {string} content
 * @property {ShortcutMessageAuthor} author
 * @property {string} created_at
 * @property {number|string|null} reply_to
 *
 * @typedef {object} PollPageMessage
 * @property {number} id
 *
 * @typedef {object} PollClassification
 * @property {PollPageMessage[]} toAdd
 * @property {PollPageMessage[]} toUpdate
 * @property {number} after
 */

export const PROGRESS_CHECK = 'Où ça en est ?';

export const PLACES = ['thread', 'for_you', 'both'];
/** @param {ShortcutPreset|null|undefined} p @returns {string} */
export function placeOf(p) { return p && p.place && PLACES.includes(p.place) ? p.place : 'thread'; }

/**
 * @param {unknown} presets
 * @param {string} ou
 * @returns {ShortcutRow[]}
 */
export function placePresets(presets, ou) {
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

/**
 * @param {unknown} presets
 * @returns {ShortcutRow[]}
 */
export function shortcutRow(presets) {
  const row = [...placePresets(presets, 'thread')];
  row.push({ type: 'plus', label: '+' });
  return row;
}

/**
 * @param {ShortcutRow[]} row
 * @returns {string}
 */
export function rowSignature(row) {
  return JSON.stringify(row.map((r) => [r.type, r.id == null ? null : r.id, r.label, r.content || '']));
}

// Keep composer draft intact when sending a preset shortcut.
/**
 * @returns {boolean}
 */
export function clearDraftAfter() { return false; }

/**
 * @param {string|null|undefined} value
 * @returns {string}
 */
export function shortcutFor(value) { return value || ''; }

// Isolate subscriber errors so one failing listener does not block others.
/**
 * @returns {PresetBus}
 */
export function presetBus() {
  /** @type {Set<(items: ShortcutPreset[]) => void>} */
  const subscribers = new Set();
  return {
    subscribe(f) { subscribers.add(f); return () => { subscribers.delete(f); }; },
    emit(items) {
      for (const f of [...subscribers]) { try { f(items); } catch (e) {} }
    },
  };
}

/**
 * @param {LocalMessageInput} [input]
 * @returns {LocalMessage}
 */
export function createLocalMessage({
  localKey: localKeyName,
  threadId,
  content,
  author,
  replyTo = null,
  nowIso = '',
} = {}) {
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
/**
 * @param {{pageItems?: PollPageMessage[], after?: number, shownIds?: Set<number>|number[]}} [input]
 * @returns {PollClassification}
 */
export function classifyPollMessages({
  pageItems = [],
  after = 0,
  shownIds = new Set(),
} = {}) {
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
