import { freeColor, nearGold, slotBase } from '../core/tints-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { toolDisplayName } from '../core/tools.ts';
import { settingValueKey } from './for-you-subscription-request-pure.ts';
import { levelOf, type Level } from './for-you-cadence-pure.ts';
import { deckExcerpt } from './for-you-deck-pure.ts';
import { questionTitle, readableExcerpt, splitOption } from './for-you-pure.ts';

export type HistoryItem = import('../../../tests/front/types/api.generated.js').UiForYouHistoryItemJSON;
export type HistoryEntry = import('../../../tests/front/types/api.generated.js').UiForYouHistoryEntryJSON;
export type HistoryPage = import('../../../tests/front/types/api.generated.js').UiForYouHistoryPayloadJSON;
export type Question = import('./for-you-sections-pure.ts').Question;
export type DeckEntry = import('./for-you-deck-pure.ts').DeckEntry;

export const FRIEZE_QUERY = '(min-width: 1024px)';

export type History = { items: HistoryItem[], entries: HistoryEntry[], next: string | null, previous: string | null };

const clock = (r: Row) => (r.kind === 'permission' ? 2 : r.key.startsWith('sys-disconnection-') ? 1 : 0);
const ROW_CHARS = 300;

export const NO_HISTORY: History = { items: [], entries: [], next: null, previous: null };

function mergeEntries(list: HistoryEntry[]): HistoryEntry[] {
  const byKey: Map<string, HistoryEntry> = new Map();
  for (const e of list) byKey.set(`${e.kind}:${e.id}`, e);
  return [...byKey.values()].sort((a, b) =>
    ((Date.parse(b.decided_at) || 0) - (Date.parse(a.decided_at) || 0))
    || a.kind.localeCompare(b.kind)
    || (b.id - a.id));
}

export function historyRefTexts(page: HistoryPage): string[] {
  return [
    ...(page.items || []).map((i) => i.content),
    ...(page.entries || []).flatMap((e) => [e.summary || '', e.detail || '']),
  ];
}

export function selectedPastPayload(row: Row | undefined, history: History, waitingQuestions: { request_id: number }[]): HistoryItem | HistoryEntry | null {
  if (!row) return null;
  if (row.kind === 'past' && row.entry) return row.entry;
  if (row.rid == null) return null;
  const item = history.items.find((i) => i.request_id === row.rid);
  if (!item) return null;
  const isSettled = row.kind === 'past' || (row.kind === 'reminded' && !row.deck
    && !waitingQuestions.some((q) => q.request_id === row.rid));
  return isSettled ? item : null;
}

export function mergePage(history: History, page: HistoryPage, side: 'first' | 'older' | 'newer'): History {
  const byId = new Map(history.items.map((item) => [item.request_id, item]));
  for (const item of page.items || []) byId.set(item.request_id, item);
  const items = [...byId.values()].sort((a, b) => b.request_id - a.request_id);
  const entries = side === 'first' && page.entries !== undefined
    ? mergeEntries(page.entries || [])
    : (history.entries || []);
  // Keep next cursor on first-page refresh so scroll depth is preserved.
  const next = side === 'newer' || (side === 'first' && history.items.length) ? history.next : page.next_cursor;
  const previous = side === 'older' ? history.previous : page.previous_cursor;
  return { items, entries, next, previous };
}

export function recordSettledQuestion(history: History, q: Question | null | undefined, settlement: { request_id?: number, answer_options?: number[], answer_text?: string, answered_at?: string,
  answered_by_name?: string, withdrawn_at?: string, withdrawn_by?: 'author' | 'reader' | 'expired',
  answer_mode?: import('../../../tests/front/types/api.generated.js').Apiv3QuestionAnswerMode,
  answer_state?: import('../../../tests/front/types/api.generated.js').Apiv3QuestionAnswerState } | null | undefined): History {
  const rid = q?.request_id ?? settlement?.request_id;
  if (rid == null) return history;
  const existing = history.items.find((i) => i.request_id === rid);
  const base = existing || q;
  if (!base) return history;
  const settled: HistoryItem = {
    ...base,
    ...(settlement || {}),
    waiting: false,
  };
  const items = [settled, ...history.items.filter((i) => i.request_id !== rid)]
    .sort((a, b) => b.request_id - a.request_id);
  return { ...history, items };
}

export function settledBy(item: HistoryItem): 'you' | 'other' | 'auto' | 'withdrawn' | 'closed_by_you' | 'closed' | 'expired' {
  // An automatic answer held by the user counts as their own answer.
  if (item.auto && item.auto.status !== 'held' && !item.answered_by_name) return 'auto';
  if (item.answered_at) return item.answered_by_name ? 'you' : 'other';
  if (item.expired_at || item.withdrawn_by === 'expired') return 'expired';
  if (item.withdrawn_by === 'author') return 'withdrawn';
  if (item.withdrawn_by === 'reader') return 'closed_by_you';
  return 'closed';
}

export function settledByThread(item: HistoryItem): boolean {
  return settledBy(item) === 'closed' && !item.withdrawn_at && !!item.thread_closed_at;
}

export function threadNote(item: HistoryItem): { key: 'frise.thread_closed' | 'frise.thread_closed_no_answer' } | null {
  if (!item.thread_closed_at || settledByThread(item)) return null;
  const withdrawnUnanswered = !item.answered_at && settledBy(item) === 'withdrawn';
  return { key: withdrawnUnanswered ? 'frise.thread_closed_no_answer' : 'frise.thread_closed' };
}

export function answerWords(item: HistoryItem): string {
  const options = Array.isArray(item.options) ? (item.options as string[]) : [];
  const chosen = chosenOptions(item).map((i) => options[i]).filter(Boolean);
  return [...chosen, item.answer_text || ''].filter(Boolean).join(' · ');
}

export function chosenOptions(item: HistoryItem): number[] {
  if (item.answer_options && item.answer_options.length) return item.answer_options;
  return item.auto && item.auto.option != null ? [item.auto.option] : [];
}

export type Row = {
  key: string;
  kind: 'head' | 'past' | 'waiting' | 'reminded' | 'permission' | 'system' | 'end';
  rid: number | null;
  title: string;
  author: string;
  subject: string;
  at: string;
  code?: string | null;
  repo?: string | null;
  excerpt?: string;
  optionsPreview?: string[];
  optionCount?: number;
  deckBlocks?: number;
  answer?: string;
  by?: ReturnType<typeof settledBy>;
  deck?: boolean;
  urgent?: boolean;
  yields?: boolean;
  back?: boolean;
  level?: Level;
  askedAt?: string;
  expiresAt?: string;
  card?: boolean;
  asks?: boolean;
  target?: string;
  project?: string;
  projects?: string[];
  color?: string | null;
  entry?: HistoryEntry;
};

export function rowTitle(content: string | null | undefined) {
  const { title, body } = questionTitle(content || '');
  return title || readableExcerpt(body).slice(0, ROW_CHARS);
}

function questionRow(q: Question | HistoryItem, kind: Row['kind']): Row {
  const named = questionTitle(q.content || '');
  const title = rowTitle(q.content);
  const excerpt = named.title ? readableExcerpt(named.body).slice(0, ROW_CHARS) : '';
  const opts = Array.isArray(q.options) ? q.options : [];
  const optionsPreview = opts.slice(0, 2).map((o, i) => `${String.fromCharCode(65 + i)} · ${splitOption(o).title}`).filter(Boolean);
  return { key: `q${q.request_id}`, kind, rid: q.request_id, title, excerpt,
    optionsPreview: optionsPreview.length ? optionsPreview : undefined,
    optionCount: opts.length || undefined,
    author: q.author_session_role || q.author_repo || q.author_handle || '',
    subject: q.thread_subject || `#${q.thread_id}`, at: q.created_at,
    code: q.author_session_code, repo: q.author_repo,
    project: q.project_name || q.author_repo || '', color: projectColor(q.color_slot, q.color_hex),
    ...(q.remind_back ? { back: true } : {}),
    level: levelOf(q), ...(q.expires_at ? { askedAt: q.created_at, expiresAt: q.expires_at } : {}) };
}

function pastRow(item: HistoryItem): Row {
  const by = settledBy(item);
  return { ...questionRow(item, 'past'), by, answer: answerWords(item),
    at: item.answered_at || (item.auto && item.auto.sent_at) || item.withdrawn_at || item.expired_at || item.created_at };
}

export function entryRowKey(entry: HistoryEntry): string { return `e-${entry.kind}-${entry.id}`; }

export function entryActor(entry: HistoryEntry): string {
  return entry.actor_session_role || entry.actor_repo || entry.actor_handle || '';
}

export function entrySettledBy(entry: HistoryEntry): 'you' | 'other' | 'withdrawn' | 'closed' {
  if (entry.outcome === 'withdrawn') return 'withdrawn';
  if (entry.outcome === 'expired') return 'closed';
  if (entry.outcome === 'answered_elsewhere' || entry.outcome === 'failed' || entry.outcome === 'superseded') return 'other';
  if (entry.decided_by_me === true) return 'you';
  if (entry.decided_by_me === false) return 'other';
  return entry.decided_by ? 'you' : 'other';
}

export function waitingSignatureOf(questions: Question[], decks: DeckEntry[], system: Row[], done: { has(rid: number): boolean, size: number }): string {
  const ids = [...questions, ...decks].map((q) => q.request_id).filter((id) => !done.has(id));
  const sys = system.map((r) => `${r.key}:${r.author}:${r.title}`);
  return `${ids.join(',')}|${done.size}|${sys.join(';')}`;
}

export function entryTitle(entry: HistoryEntry, translate: (key: string, values?: Record<string, unknown>) => string = tp): string {
  switch (entry.kind) {
    case 'permission': return translate('frise.hist_perm_title', { tool: entry.tool || entry.title });
    case 'launch_consent': return translate('frise.hist_consent_title', { tool: entry.tool || entry.title });
    case 'join_request': return translate('frise.hist_join_title', { actor: entryActor(entry) || translate('frise.hist_kind_join_request') });
    case 'enrollment': return translate('frise.hist_enroll_title', { machine: entry.machine_name || entry.title });
    case 'agent_invite': return translate('frise.hist_invite_title', { agent: entry.title });
    case 'gateway_proposal': return translate('frise.hist_gateway_title', { name: entry.title });
    case 'project_alert': return translate('frise.hist_alert_title', { repo: entry.title || entry.repository_key });
    case 'subscription_request': return translate(asksKeyEntry(entry) ? 'frise.hist_key_title' : 'frise.hist_setting_title', { label: entry.title });
    case 'secret_approval': return translate('frise.hist_secret_title', { thread: entry.thread_subject || (entry.thread_id ? `#${entry.thread_id}` : '') });
    case 'session_end': return translate('frise.hist_session_title', { code: entry.title });
    case 'structure_request': return translate('frise.hist_structure_title', { name: entry.title });
    default: return entry.title;
  }
}

export function entryOutcomeText(entry: HistoryEntry, translate: (key: string, values?: Record<string, unknown>) => string = tp): string {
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

export function entryHeader(entry: HistoryEntry, translate: (key: string, values?: Record<string, unknown>) => string = tp): [string, string] {
  const kindLabel = translate(`frise.hist_kind_${entry.kind}`);
  const actor = entryActor(entry);
  const threadOrKind = entry.thread_subject || (entry.thread_id ? `#${entry.thread_id}` : '') || kindLabel;
  const header: Record<string, [string, string]> = {
    deck: [threadOrKind, actor || kindLabel],
    permission: [actor || kindLabel, entry.machine_name || entry.actor_repo || kindLabel],
    launch_consent: [entry.machine_name || kindLabel, kindLabel],
    join_request: [threadOrKind, actor || kindLabel],
    enrollment: [entry.machine_name || entry.title || kindLabel, kindLabel],
    agent_invite: [threadOrKind, entry.detail || kindLabel],
    gateway_proposal: [threadOrKind, entry.actor_handle || kindLabel],
    project_alert: [entry.title || entry.repository_key || kindLabel, entry.actor_handle || kindLabel],
    subscription_request: [entry.machine_name || kindLabel, actor || kindLabel],
    secret_approval: [threadOrKind, actor || kindLabel],
    session_end: [entry.title || kindLabel, entry.machine_name || kindLabel],
    structure_request: [entry.title || kindLabel, actor || kindLabel],
  };
  return header[entry.kind] || [threadOrKind, actor || kindLabel];
}

const asksKeyEntry = (entry: HistoryEntry) => !entry.setting || entry.setting === 'entrust_key';

function subscriptionRequestText(entry: HistoryEntry, translate: (key: string, values?: Record<string, unknown>) => string): string {
  if (!asksKeyEntry(entry)) {
    const named = (value: string): string => {
      const key = settingValueKey(entry.setting || '', value);
      if (key) return translate(key);
      return entry.setting === 'preferred_tool' ? toolDisplayName(value) : value;
    };
    const change = translate(`sr.change_${entry.setting}`, { before: named(entry.value_before || ''), value: named(entry.value || '') });
    return entry.sub_state === 'failed' ? `${change}. ${translate('sr.outdated')}` : change;
  }
  const values = { machine: entry.machine_name };
  if (entry.sub_state === 'failed') return translate(`abonnements.key_found_${entry.summary || 'connector_failed'}`);
  if (entry.sub_state === 'approved') return translate('ke.on_its_way', values);
  return entry.sub_state === 'done' ? translate('ke.delivered', values) : '';
}

export function entryText(entry: HistoryEntry, translate: (key: string, values?: Record<string, unknown>) => string = tp): string {
  if (entry.kind === 'subscription_request') return subscriptionRequestText(entry, translate);
  if (entry.kind === 'structure_request' && entry.sub_state === 'outdated') return translate('frise.hist_structure_outdated');
  const text = entry.summary || entry.detail || '';
  return entry.kind === 'permission' && /^(allow|deny)$/.test(text) ? '' : text;
}

export function entryPastRow(entry: HistoryEntry, translate: (key: string, values?: Record<string, unknown>) => string = tp): Row {
  const [subject, author] = entryHeader(entry, translate);
  return {
    key: entryRowKey(entry),
    kind: 'past',
    rid: null,
    title: entryTitle(entry, translate),
    excerpt: readableExcerpt(entryText(entry, translate)).slice(0, ROW_CHARS),
    deckBlocks: entry.deck_blocks_total || 0,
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

function deckRow(entry: DeckEntry, kind: Row['kind']): Row {
  const d = entry.deck;
  const projects = Array.isArray(d.context_projects) ? d.context_projects.filter(Boolean) : [];
  const project = d.project_name || projects[0] || '';
  return {
    key: `d${d.id}`, kind, rid: entry.request_id, title: d.title,
    excerpt: readableExcerpt(deckExcerpt(d)).slice(0, ROW_CHARS),
    deckBlocks: Number(d.decisions) || 0,
    author: d.author || '', subject: entry.thread_subject, at: entry.created_at, deck: true,
    project, projects: projects.length ? projects : (project ? [project] : []),
    color: projectColor(d.color_slot, d.color_hex), level: 'normal',
  };
}

function previews(v: import('./for-you-system-pure.ts').SystemView) {
  const labels = v.kind === 'permission' && v.asks ? [tp('perm.allow'), tp('perm.deny')] : v.choices.map((c) => c.label);
  return labels.slice(0, 2).map((label, i) => `${String.fromCharCode(65 + i)} · ${label}`);
}

export function systemCardRows(views: import('./for-you-system-pure.ts').SystemView[]): Row[] {
  return views.map((v) => ({ key: v.key, kind: v.kind === 'permission' ? 'permission' : 'system', card: true,
    rid: null, title: v.title, author: v.project, subject: v.who, at: v.at, urgent: v.urgent, yields: v.yields, asks: v.asks,
    optionsPreview: previews(v), project: v.kind === 'structure' ? v.who : v.project, color: projectColor(v.colorSlot, v.colorHex) }));
}

export type Live = {
  waiting: (Question | DeckEntry)[];
  done: { has(rid: number): boolean };
  system: Row[];
};

const newerFirst = (a: Row, b: Row) => (Date.parse(b.at) || 0) - (Date.parse(a.at) || 0);

export function friezeRows(history: History, live: Live, heading: (group: 'past' | 'waiting' | 'requests' | 'read' | 'aside') => string): Row[] {
  const liveIds = new Set(live.waiting.map((q) => q.request_id));
  const liveDeckIds = new Set(live.waiting.filter((q) => 'deck' in q).map((q) => q.deck.id));
  const liveSystemKeys = new Set(live.system.map((r) => r.key));
  const pastItems = history.items.filter((i) => !i.waiting && (!liveIds.has(i.request_id) || live.done.has(i.request_id))).map(pastRow);
  const pastEntries = (history.entries || [])
    .filter((e) => !(e.kind === 'deck' && (liveDeckIds.has(e.id) || liveSystemKeys.has(`doc-${e.id}`)))
      && !(e.kind === 'permission' && liveSystemKeys.has(`sys-permission-${e.id}`)))
    .map((e) => entryPastRow(e));
  const past = [...pastItems, ...pastEntries].sort(newerFirst);
  const present = live.waiting.filter((q) => !live.done.has(q.request_id))
    .map((q) => ('deck' in q ? deckRow(q, 'waiting') : questionRow(q, 'waiting')));
  // Waiting on the server but absent here: set aside by a reminder.
  const reminded = history.items.filter((i) => i.waiting && !liveIds.has(i.request_id) && !live.done.has(i.request_id))
    .map((i) => questionRow(i, 'reminded'));
  const groups = ([
    // Urgent system items (permissions, disconnections) block agents: place before questions.
    ['waiting', [...live.system.filter((r) => r.urgent)
      .sort((a, b) => Number(!!a.yields) - Number(!!b.yields) || clock(b) - clock(a)), ...present]],
    ['requests', live.system.filter((r) => !r.urgent && !r.deck)],
    ['read', live.system.filter((r) => !r.urgent && !!r.deck)],
    ['aside', reminded.sort(newerFirst)],
    ['past', past],
  ] as const);
  return groups.flatMap(([group, rows]) => (rows.length
    ? [({ key: `h-${group}`, kind: 'head', rid: null, title: heading(group), author: '', subject: '', at: '' } as Row), ...rows]
    : []));
}

const dayOf = (d: Date) => d.getFullYear() * 10000 + (d.getMonth() + 1) * 100 + d.getDate();

export function dayMark(at: string, above: string, now: Date): 'yesterday' | 'date' | null {
  const day = dayOf(new Date(at));
  if (day === dayOf(now) || (above && dayOf(new Date(above)) === day)) return null;
  const yesterday = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1);
  return day === dayOf(yesterday) ? 'yesterday' : 'date';
}

export function isToday(at: string, now: Date) { return dayOf(new Date(at)) === dayOf(now); }

export function emphasis(index: number, selected: number): 0 | 1 | 2 | 3 {
  if (selected < 0) return 2;
  const d = Math.abs(index - selected);
  if (d === 0) return 0;
  if (d <= 1) return 1;
  return d <= 4 ? 2 : 3;
}

const FARTHEST = 6;

export function distance(index: number, selected: number) {
  return selected < 0 ? 0 : Math.min(FARTHEST, Math.abs(index - selected));
}

export function splitQuestion(content: string): { title: string | null, body: string } {
  const named = questionTitle(content);
  if (named.title) return named;
  const { body } = named;
  if (/^(```|\||[-*+]\s|\d+[.)]\s|>)/.test(body)) return { title: null, body };
  const line = body.split('\n')[0];
  const sentence = /^.*?[.?!…](?=\s|$)/.exec(line);
  const first = sentence ? sentence[0] : line;
  return { title: readableExcerpt(first) || null, body: body.slice(first.length).trim() };
}

export function arrowTarget(rows: Row[], from: number, step: 1 | -1) {
  for (let i = from + step; i >= 0 && i < rows.length; i += step) {
    if (rows[i].kind !== 'head') return i;
  }
  return from;
}

export function projectColor(slot: number | null | undefined, hex: string | null | undefined): string | null {
  const free = freeColor(hex);
  if (free && !nearGold(free)) return free;
  return typeof slot === 'number' ? slotBase(slot) : null;
}

const asks = (r: Row) => (r.kind === 'waiting' && r.rid != null) || r.kind === 'permission';

export function openingKey(rows: Row[]): string | null {
  const row = rows.find((r) => r.kind === 'permission')
    || rows.find((r) => r.kind === 'system' && r.card && r.asks)
    || rows.filter(asks).at(-1)
    || rows.find((r) => r.kind === 'system');
  return row ? row.key : null;
}

/** Coming back to the screen forgets a settled question that was left open (#2358). */
export function waitingKey(rows: Row[], selected: string | null) {
  const row = rows.find((r) => r.key === selected);
  return row && (asks(row) || row.kind === 'system') ? selected : null;
}

export function nextKey(rows: Row[], selected: string | null): string | null {
  const at = rows.findIndex((r) => r.key === selected);
  const above = rows.slice(0, Math.max(0, at)).filter(asks).at(-1);
  const row = above || rows.filter((r) => asks(r) && r.key !== selected).at(-1);
  return row ? row.key : null;
}

export function waitingProjects(rows: Row[]): { name: string, color: string | null, count: number }[] {
  const found: Map<string, { name: string, color: string | null, count: number }> = new Map();
  for (const r of rows.filter((x) => asks(x) || x.card)) {
    const names = Array.isArray(r.projects) && r.projects.length ? r.projects : (r.project ? [r.project] : []);
    for (const name of names) {
      const entry = found.get(name) || { name, color: r.color || null, count: 0 };
      entry.count++;
      found.set(name, entry);
    }
  }
  return [...found.values()].sort((a, b) => b.count - a.count || a.name.localeCompare(b.name));
}

export const REQUESTS = '\u0000requests';

const isRequest = (r: Row) => r.kind === 'permission' || (r.kind === 'system' && r.key.startsWith('sys-'));

export const requestCount = (rows: Row[]) => rows.filter(isRequest)
  .reduce((sum, r) => sum + (r.kind === 'permission' || r.card ? 1 : Number(r.author)), 0);

const matchesProject = (r: Row, project: string) => r.project === project
  || (Array.isArray(r.projects) && r.projects.includes(project));

export function filterRows(rows: Row[], project: string | null) {
  if (!project) return rows;
  const kept = rows.filter((r) => r.kind === 'head' || (project === REQUESTS ? isRequest(r)
    : (r.kind === 'system' && !r.deck && !(r.card && r.project)) || r.kind === 'permission' || matchesProject(r, project)));
  return kept.filter((r, i) => r.kind !== 'head' || (kept[i + 1] && kept[i + 1].kind !== 'head'));
}
