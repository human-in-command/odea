// @ts-check
/*
 * Odea v2 — for-you-frieze-pure.js: the frieze of "For You" on wide screens: the history of the
 * questions and what waits, as one list; which part of it is in the page; and when pointing at
 * a row may change the card.
 *
 * Pure logic: neither DOM nor network.
 */

import { freeColor, nearGold, slotBase } from '../core/tints-pure.js';
import { tp } from '../i18n/i18n-pure.js';
import { questionTitle, readableExcerpt } from './for-you-pure.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').UiForYouHistoryItemJSON} HistoryItem */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiForYouHistoryEntryJSON} HistoryEntry */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiForYouHistoryPayloadJSON} HistoryPage */
/** @typedef {import('./for-you-sections-pure.js').Question} Question */
/** @typedef {import('./for-you-deck-pure.js').DeckEntry} DeckEntry */

/** The layout needs this width for the list and the card to fit without cutting anything. */
export const FRIEZE_QUERY = '(min-width: 1280px)';

/**
 * The part of the history read so far. `next` asks for older questions, `previous` for newer
 * ones; null when that side holds nothing more.
 * @typedef {{ items: HistoryItem[], entries: HistoryEntry[], next: string | null, previous: string | null }} History
 */

/** The requests an agent waits on against a clock: ahead of the approvals. */
const clock = (/** @type {Row} */ r) => (r.kind === 'permission' ? 2 : r.key === 'sys-disconnections' ? 1 : 0);
export const URGENT = new Set(['pending_agent_invites', 'gateway_proposals', 'unapproved_repositories', 'disconnections']);
export const SYSTEM_SECTIONS = /** @type {[string, string, string][]} */ ([
  ['pending_agent_invites', 'frise.sys_invites', '.pt-pinv-card[data-inv-id]'],
  ['gateway_proposals', 'frise.sys_gateway', '.pt-gwp-card'],
  ['unapproved_repositories', 'frise.sys_repositories', '.pt-repo-card'],
  ['disconnections', 'frise.sys_disconnections', '.pt-deconnexions'],
  ['launch_consents', 'frise.sys_consents', '.pt-consents'],
  ['project_alerts', 'frise.sys_project_alerts', '[data-project-alert]'],
  ['compactions', 'frise.sys_compactions', '.pt-compactions [data-aid]'],
  ['join_requests', 'frise.sys_join', '[data-fid]'],
  ['abandoned_handoffs', 'frise.sys_handoffs', '[data-relais]'],
  ['enrollments', 'frise.sys_enrollments', '[data-enr]'],
  ['new_logins', 'frise.sys_logins', '[data-cid]'],
  ['factor_changes', 'frise.sys_factors', '[data-eid]'],
]);
/** More than a row can show: its end is cut by the screen. */
const ROW_CHARS = 300;

/** @type {History} */
export const NO_HISTORY = { items: [], entries: [], next: null, previous: null };

/** @param {HistoryEntry[]} list @returns {HistoryEntry[]} */
function mergeEntries(list) {
  /** @type {Map<string, HistoryEntry>} */
  const byKey = new Map();
  for (const e of list) byKey.set(`${e.kind}:${e.id}`, e);
  return [...byKey.values()].sort((a, b) =>
    ((Date.parse(b.decided_at) || 0) - (Date.parse(a.decided_at) || 0))
    || a.kind.localeCompare(b.kind)
    || (b.id - a.id));
}

/** @param {HistoryPage} page @returns {string[]} */
export function historyRefTexts(page) {
  return [
    ...(page.items || []).map((i) => i.content),
    ...(page.entries || []).flatMap((e) => [e.summary || '', e.detail || '']),
  ];
}

/** @param {Row | undefined} row @param {History} history @param {{ request_id: number }[]} waitingQuestions @returns {HistoryItem | HistoryEntry | null} */
export function selectedPastPayload(row, history, waitingQuestions) {
  if (!row) return null;
  if (row.kind === 'past' && row.entry) return row.entry;
  if (row.rid == null) return null;
  const item = history.items.find((i) => i.request_id === row.rid);
  if (!item) return null;
  const isSettled = row.kind === 'past' || (row.kind === 'later' && !row.deck
    && !waitingQuestions.some((q) => q.request_id === row.rid));
  return isSettled ? item : null;
}

/**
 * One page merged into what is already read, newest first; a question read again replaces what
 * was known of it. `side` says which cursor the page moves: 'first' (the newest page, or a
 * refresh of it), 'older' or 'newer'.
 * @param {History} history
 * @param {HistoryPage} page
 * @param {'first' | 'older' | 'newer'} side
 * @returns {History}
 */
export function mergePage(history, page, side) {
  const byId = new Map(history.items.map((item) => [item.request_id, item]));
  for (const item of page.items || []) byId.set(item.request_id, item);
  const items = [...byId.values()].sort((a, b) => b.request_id - a.request_id);
  const entries = side === 'first' && page.entries !== undefined
    ? mergeEntries(page.entries || [])
    : (history.entries || []);
  // a refresh of the newest page does not forget how far down the reading went
  const next = side === 'newer' || (side === 'first' && history.items.length) ? history.next : page.next_cursor;
  const previous = side === 'older' ? history.previous : page.previous_cursor;
  return { items, entries, next, previous };
}

/**
 * Who settled a question that waits no more: the person, the automatic answer, its author by
 * withdrawing it, the person by closing it unanswered, or nobody recorded (an older question).
 * @param {HistoryItem} item
 * @returns {'you' | 'other' | 'auto' | 'withdrawn' | 'closed_by_you' | 'closed'}
 */
export function settledBy(item) {
  // an automatic answer held by the person is their own answer
  if (item.auto && item.auto.status !== 'held' && !item.answered_by_name) return 'auto';
  if (item.answered_at) return item.answered_by_name ? 'you' : 'other';
  if (item.withdrawn_by === 'author') return 'withdrawn';
  if (item.withdrawn_by === 'reader') return 'closed_by_you';
  return 'closed';
}

/**
 * @param {HistoryItem} item
 * @returns {boolean}
 */
export function settledByThread(item) {
  return settledBy(item) === 'closed' && !item.withdrawn_at && !!item.thread_closed_at;
}

/**
 * @param {HistoryItem} item
 * @returns {{ key: 'frise.thread_closed' | 'frise.thread_closed_no_answer' } | null}
 */
export function threadNote(item) {
  if (!item.thread_closed_at || settledByThread(item)) return null;
  const withdrawnUnanswered = !item.answered_at && settledBy(item) === 'withdrawn';
  return { key: withdrawnUnanswered ? 'frise.thread_closed_no_answer' : 'frise.thread_closed' };
}

/**
 * The words of the answer given: the chosen options, then the text; empty when nothing was
 * answered.
 * @param {HistoryItem} item
 * @returns {string}
 */
export function answerWords(item) {
  const options = Array.isArray(item.options) ? /** @type {string[]} */ (item.options) : [];
  const chosen = chosenOptions(item).map((i) => options[i]).filter(Boolean);
  return [...chosen, item.answer_text || ''].filter(Boolean).join(' · ');
}

/**
 * @param {HistoryItem} item
 * @returns {number[]}
 */
export function chosenOptions(item) {
  if (item.answer_options && item.answer_options.length) return item.answer_options;
  return item.auto && item.auto.option != null ? [item.auto.option] : [];
}

/**
 * One row of the list. `key` is stable across reads; `rid` is the question or deck it shows
 * (negative for a deck), null for a heading, a permission or a request of the system.
 * @typedef {object} Row
 * @property {string} key
 * @property {'head' | 'past' | 'waiting' | 'later' | 'permission' | 'system'} kind
 * @property {number | null} rid
 * @property {string} title the question, or the heading
 * @property {string} author
 * @property {string} subject
 * @property {string} at when asked or settled, ISO
 * @property {string | null} [code] the author's session, which colors their badge
 * @property {string | null} [repo]
 * @property {string} [answer]
 * @property {ReturnType<typeof settledBy>} [by]
 * @property {boolean} [deck]
 * @property {boolean} [urgent] an agent is stopped until the human acts
 * @property {string} [target] where the card of a request of the system is, as a selector
 * @property {string} [project]
 * @property {string | null} [color] of the project
 * @property {HistoryEntry} [entry] non-question history entry when this past row represents one
 */

/** @param {string | null | undefined} content */
export function rowTitle(content) {
  const { title, body } = questionTitle(content || '');
  return title || readableExcerpt(body).slice(0, ROW_CHARS);
}

/**
 * @param {Question | HistoryItem} q
 * @param {Row['kind']} kind
 * @returns {Row}
 */
function questionRow(q, kind) {
  return { key: `q${q.request_id}`, kind, rid: q.request_id, title: rowTitle(q.content),
    author: q.author_session_role || q.author_repo || q.author_handle || '',
    subject: q.thread_subject || `#${q.thread_id}`, at: q.created_at,
    code: q.author_session_code, repo: q.author_repo,
    project: q.project_name || q.author_repo || '', color: projectColor(q.color_slot, q.color_hex) };
}

/** @param {HistoryItem} item @returns {Row} */
function pastRow(item) {
  const by = settledBy(item);
  return { ...questionRow(item, 'past'), by, answer: answerWords(item),
    at: item.answered_at || (item.auto && item.auto.sent_at) || item.withdrawn_at || item.created_at };
}

/** @param {HistoryEntry} entry @returns {string} */
export function entryRowKey(entry) { return `e-${entry.kind}-${entry.id}`; }

/** @param {HistoryEntry} entry @returns {string} */
export function entryActor(entry) {
  return entry.actor_session_role || entry.actor_repo || entry.actor_handle || '';
}

/** @param {HistoryEntry} entry @returns {'you' | 'other' | 'withdrawn' | 'closed'} */
export function entrySettledBy(entry) {
  if (entry.outcome === 'withdrawn') return 'withdrawn';
  if (entry.outcome === 'expired') return 'closed';
  if (entry.outcome === 'answered_elsewhere' || entry.outcome === 'failed' || entry.outcome === 'superseded') return 'other';
  if (entry.decided_by_me === true) return 'you';
  if (entry.decided_by_me === false) return 'other';
  return entry.decided_by ? 'you' : 'other';
}

/** @param {Question[]} questions @param {DeckEntry[]} decks @param {Row[]} system @param {{ has(rid: number): boolean, size: number }} done @returns {string} */
export function waitingSignatureOf(questions, decks, system, done) {
  const ids = [...questions, ...decks].map((q) => q.request_id).filter((id) => !done.has(id));
  const sys = system.map((r) => `${r.key}:${r.author}:${r.title}`);
  return `${ids.join(',')}|${done.size}|${sys.join(';')}`;
}

/** @param {HistoryEntry} entry @param {(key: string, values?: Record<string, unknown>) => string} [translate] @returns {string} */
export function entryTitle(entry, translate = tp) {
  switch (entry.kind) {
    case 'permission': return translate('frise.hist_perm_title', { tool: entry.tool || entry.title });
    case 'launch_consent': return translate('frise.hist_consent_title', { tool: entry.tool || entry.title });
    case 'join_request': return translate('frise.hist_join_title', { actor: entryActor(entry) || translate('frise.hist_kind_join_request') });
    case 'enrollment': return translate('frise.hist_enroll_title', { machine: entry.machine_name || entry.title });
    case 'agent_invite': return translate('frise.hist_invite_title', { agent: entry.title });
    case 'gateway_proposal': return translate('frise.hist_gateway_title', { name: entry.title });
    case 'project_alert': return translate('frise.hist_alert_title', { repo: entry.title || entry.repository_key });
    default: return entry.title;
  }
}

/** @param {HistoryEntry} entry @param {(key: string, values?: Record<string, unknown>) => string} [translate] @returns {string} */
export function entryOutcomeText(entry, translate = tp) {
  const base = translate(`frise.outcome_${entry.outcome}`);
  if (entry.kind === 'deck' && (entry.deck_blocks_total || 0) > 0) {
    return `${base} · ${translate('frise.hist_deck_blocks', { decided: entry.deck_blocks_decided || 0, total: entry.deck_blocks_total || 0 })}`;
  }
  if (entry.kind === 'agent_invite' && entry.outcome === 'approved') {
    const scope = entry.sub_state === 'approved_team' ? 'frise.hist_invite_team' : 'frise.hist_invite_thread';
    return `${base} · ${translate(scope)}`;
  }
  if (entry.kind === 'project_alert' && entry.base_version != null && entry.new_version != null) {
    return `${base} · ${translate('frise.hist_alert_versions', { base: entry.base_version, next: entry.new_version })}`;
  }
  return base;
}

/** @param {HistoryEntry} entry @param {(key: string, values?: Record<string, unknown>) => string} [translate] @returns {[string, string]} */
export function entryHeader(entry, translate = tp) {
  const kindLabel = translate(`frise.hist_kind_${entry.kind}`);
  const actor = entryActor(entry);
  const threadOrKind = entry.thread_subject || (entry.thread_id ? `#${entry.thread_id}` : '') || kindLabel;
  /** @type {Record<string, [string, string]>} */
  const header = {
    deck: [threadOrKind, actor || kindLabel],
    permission: [actor || kindLabel, entry.machine_name || entry.actor_repo || kindLabel],
    launch_consent: [entry.machine_name || kindLabel, kindLabel],
    join_request: [threadOrKind, actor || kindLabel],
    enrollment: [entry.machine_name || entry.title || kindLabel, kindLabel],
    agent_invite: [threadOrKind, entry.detail || kindLabel],
    gateway_proposal: [threadOrKind, entry.actor_handle || kindLabel],
    project_alert: [entry.title || entry.repository_key || kindLabel, entry.actor_handle || kindLabel],
  };
  return header[entry.kind] || [threadOrKind, actor || kindLabel];
}

/** @param {HistoryEntry} entry @param {(key: string, values?: Record<string, unknown>) => string} [translate] @returns {Row} */
export function entryPastRow(entry, translate = tp) {
  const [subject, author] = entryHeader(entry, translate);
  return {
    key: entryRowKey(entry),
    kind: 'past',
    rid: null,
    title: entryTitle(entry, translate),
    author,
    subject,
    at: entry.decided_at || entry.created_at,
    code: entry.actor_session_code ?? null,
    repo: entry.actor_repo ?? null,
    answer: entryOutcomeText(entry, translate),
    by: entrySettledBy(entry),
    deck: entry.kind === 'deck',
    project: entry.actor_repo || (entry.kind === 'project_alert' ? entry.title : ''),
    color: projectColor(entry.color_slot, entry.color_hex),
    entry,
  };
}

/** @param {DeckEntry} entry @param {Row['kind']} kind @returns {Row} */
function deckRow(entry, kind) {
  return { key: `d${entry.deck.id}`, kind, rid: entry.request_id, title: entry.deck.title,
    author: entry.deck.author || '', subject: entry.thread_subject, at: entry.created_at, deck: true };
}

/**
 * @param {{ id?: number | string, since?: string, repo?: string | null }[]} list
 * @param {(p: any) => string} name of the session
 * @param {(p: any) => string} title
 * @returns {Row[]}
 */
export function permissionRows(list, name, title) {
  return list.map((p) => ({ key: `perm-${p.id}`, kind: 'permission', rid: null, title: title(p), author: p.repo || '',
    subject: name(p), at: p.since || '', urgent: true }));
}

/**
 * What the screen knows of the present: the questions and decks that wait (the server's read),
 * those put later here, those answered here, and the requests of the system.
 * @typedef {object} Live
 * @property {(Question | DeckEntry)[]} waiting
 * @property {number[]} later
 * @property {{ has(rid: number): boolean }} done
 * @property {Row[]} system
 */

/** @param {Row} a @param {Row} b */
const newerFirst = (a, b) => (Date.parse(b.at) || 0) - (Date.parse(a.at) || 0);

/**
 * The whole list, the newest at the top: what waits (in the order of the pile), what was put
 * later, what is settled. A question changes group only when a read says so.
 * @param {History} history
 * @param {Live} live
 * @param {(group: 'past' | 'waiting' | 'later') => string} heading
 * @returns {Row[]}
 */
export function friezeRows(history, live, heading) {
  const liveIds = new Set(live.waiting.map((q) => q.request_id));
  const liveDeckIds = new Set(live.waiting.filter((q) => 'deck' in q).map((q) => q.deck.id));
  const liveSystemKeys = new Set(live.system.map((r) => r.key));
  const putLater = new Set(live.later);
  const pastItems = history.items.filter((i) => !i.waiting && !liveIds.has(i.request_id)).map(pastRow);
  const pastEntries = (history.entries || [])
    .filter((e) => !(e.kind === 'deck' && (liveDeckIds.has(e.id) || liveSystemKeys.has(`doc-${e.id}`)))
      && !(e.kind === 'permission' && liveSystemKeys.has(`perm-${e.id}`)))
    .map((e) => entryPastRow(e));
  const past = [...pastItems, ...pastEntries].sort(newerFirst);
  const rowOf = (/** @type {Question | DeckEntry} */ q) => {
    const kind = putLater.has(q.request_id) ? 'later' : 'waiting';
    return 'deck' in q ? deckRow(q, kind) : questionRow(q, kind);
  };
  const present = live.waiting.filter((q) => !live.done.has(q.request_id)).map(rowOf);
  // waiting on the server but not on this screen: set aside by a reminder
  const reminded = history.items.filter((i) => i.waiting && !liveIds.has(i.request_id) && !live.done.has(i.request_id))
    .map((i) => questionRow(i, 'later'));
  const groups = /** @type {const} */ ([
    // a permission or a lost machine stops an agent: it comes before the questions
    ['waiting', [...live.system.filter((r) => r.urgent).sort((a, b) => clock(b) - clock(a)), ...present.filter((r) => r.kind === 'waiting'),
      ...live.system.filter((r) => !r.urgent)]],
    ['later', [...present.filter((r) => r.kind === 'later'), ...reminded].sort(newerFirst)],
    ['past', past],
  ]);
  return groups.flatMap(([group, rows]) => (rows.length
    ? [/** @type {Row} */ ({ key: `h-${group}`, kind: 'head', rid: null, title: heading(group), author: '', subject: '', at: '' }), ...rows]
    : []));
}

/** @param {Date} d the local day, as a number that orders */
const dayOf = (d) => d.getFullYear() * 10000 + (d.getMonth() + 1) * 100 + d.getDate();

/**
 * What a row says of its day, above the hour: nothing for today, nothing while the day is the
 * one of the row above, else yesterday or the date.
 * @param {string} at
 * @param {string} above when the row above was, empty for the first of its group
 * @param {Date} now
 * @returns {'yesterday' | 'date' | null}
 */
export function dayMark(at, above, now) {
  const day = dayOf(new Date(at));
  if (day === dayOf(now) || (above && dayOf(new Date(above)) === day)) return null;
  const yesterday = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1);
  return day === dayOf(yesterday) ? 'yesterday' : 'date';
}

/**
 * @param {string} at
 * @param {Date} now
 */
export function isToday(at, now) { return dayOf(new Date(at)) === dayOf(now); }

/**
 * How far a row is from the selected one, as four steps of emphasis.
 * @param {number} index
 * @param {number} selected
 * @returns {0 | 1 | 2 | 3}
 */
export function emphasis(index, selected) {
  if (selected < 0) return 2;
  const d = Math.abs(index - selected);
  if (d === 0) return 0;
  if (d <= 1) return 1;
  return d <= 4 ? 2 : 3;
}

/** Past this distance from the selected row, the others are all as short. */
const FARTHEST = 6;

/**
 * How many rows away from the selected one, up to where the fading ends; 0 with none selected.
 * @param {number} index
 * @param {number} selected
 */
export function distance(index, selected) {
  return selected < 0 ? 0 : Math.min(FARTHEST, Math.abs(index - selected));
}

/**
 * The threads kept under the card: the pinned ones first, then the latest the user takes part
 * in; six, or three, or the few there are.
 * @template {{ last_activity_at?: string | null }} T
 * @param {T[]} threads
 * @param {(t: T) => boolean} pinned
 * @param {(t: T) => boolean} takesPart
 */
export function shownThreads(threads, pinned, takesPart) {
  const latest = (/** @type {T} */ t) => Date.parse(t.last_activity_at || '') || 0;
  const kept = threads.filter((t) => pinned(t) || takesPart(t))
    .sort((a, b) => Number(pinned(b)) - Number(pinned(a)) || latest(b) - latest(a));
  return kept.slice(0, kept.length >= 6 ? 6 : 3);
}

/**
 * The title and the rest of a question: its own title, else its first sentence, never said
 * twice. A question opening on a list or a block keeps its whole body.
 * @param {string} content
 * @returns {{ title: string | null, body: string }}
 */
export function splitQuestion(content) {
  const named = questionTitle(content);
  if (named.title) return named;
  const { body } = named;
  if (/^(```|\||[-*+]\s|\d+[.)]\s|>)/.test(body)) return { title: null, body };
  const line = body.split('\n')[0];
  const sentence = /^.*?[.?!…](?=\s|$)/.exec(line);
  const first = sentence ? sentence[0] : line;
  return { title: readableExcerpt(first) || null, body: body.slice(first.length).trim() };
}

/**
 * @param {number} decisions the questions still waiting here
 * @param {number | null | undefined} badge what the server counts for the tab
 * @param {number} read the decisions of that same read
 */
export function headlineCount(decisions, badge, read) {
  return decisions + Math.max(0, (Number(badge) || 0) - read);
}

/**
 * The row the arrows reach from `from`: headings are stepped over, the ends hold.
 * @param {Row[]} rows
 * @param {number} from
 * @param {1 | -1} step
 */
export function arrowTarget(rows, from, step) {
  for (let i = from + step; i >= 0 && i < rows.length; i += step) {
    if (rows[i].kind !== 'head') return i;
  }
  return from;
}

/**
 * The color of a project: its free color, else the one of its slot; never a gold one.
 * @param {number | null | undefined} slot
 * @param {string | null | undefined} hex
 * @returns {string | null}
 */
export function projectColor(slot, hex) {
  const free = freeColor(hex);
  if (free && !nearGold(free)) return free;
  return typeof slot === 'number' ? slotBase(slot) : null;
}

/** @param {Row} r */
const asks = (r) => (r.kind === 'waiting' && r.rid != null) || r.kind === 'permission';

/**
 * The row open on arrival: a waiting permission, else the oldest waiting question.
 * @param {Row[]} rows
 * @returns {string | null}
 */
export function openingKey(rows) {
  const row = rows.find((r) => r.kind === 'permission')
    || rows.filter(asks).at(-1)
    || rows.find((r) => r.kind !== 'head');
  return row ? row.key : null;
}

/**
 * Coming back to the screen forgets a settled question that was left open (#2358).
 * @param {Row[]} rows
 * @param {string | null} selected
 */
export function waitingKey(rows, selected) {
  const row = rows.find((r) => r.key === selected);
  return row && (asks(row) || row.kind === 'system') ? selected : null;
}

/**
 * Where "Next" leads: the waiting question above, towards the most recent, then the oldest
 * again; null when no other one waits.
 * @param {Row[]} rows
 * @param {string | null} selected
 * @returns {string | null}
 */
export function nextKey(rows, selected) {
  const at = rows.findIndex((r) => r.key === selected);
  const above = rows.slice(0, Math.max(0, at)).filter(asks).at(-1);
  const row = above || rows.filter((r) => asks(r) && r.key !== selected).at(-1);
  return row ? row.key : null;
}

/**
 * The projects with a waiting question, the busiest first.
 * @param {Row[]} rows
 * @returns {{ name: string, color: string | null, count: number }[]}
 */
export function waitingProjects(rows) {
  /** @type {Map<string, { name: string, color: string | null, count: number }>} */
  const found = new Map();
  for (const r of rows.filter(asks)) {
    if (!r.project) continue;
    const entry = found.get(r.project) || { name: r.project, color: r.color || null, count: 0 };
    entry.count++;
    found.set(r.project, entry);
  }
  return [...found.values()].sort((a, b) => b.count - a.count || a.name.localeCompare(b.name));
}

export const REQUESTS = '\u0000requests';

const isRequest = (/** @type {Row} */ r) => r.kind === 'permission' || (r.kind === 'system' && r.key.startsWith('sys-'));

/** @param {Row[]} rows */
export const requestCount = (rows) => rows.filter(isRequest)
  .reduce((sum, r) => sum + (r.kind === 'permission' ? 1 : Number(r.author)), 0);

/**
 * One project and the requests of the system, or those alone; a heading left alone goes.
 * @param {Row[]} rows
 * @param {string | null} project
 */
export function filterRows(rows, project) {
  if (!project) return rows;
  const kept = rows.filter((r) => r.kind === 'head' || (project === REQUESTS ? isRequest(r)
    : r.kind === 'system' || r.kind === 'permission' || r.deck || r.project === project));
  return kept.filter((r, i) => r.kind !== 'head' || (kept[i + 1] && kept[i + 1].kind !== 'head'));
}
