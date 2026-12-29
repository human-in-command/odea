import { tp } from '../i18n/i18n-pure.ts';

export type SectionThread = {
  state?: string;
  scope?: string;
  last_activity_at?: string|null;
  last_message_id?: number|null;
  last_visible_message_id?: (number|null);
  last_message_silent?: boolean;
  last_message_author?: string|null;
  pinned?: boolean;
  mark?: ({kind?: string}|null);
};
export type ThreadSection = {
  key: string;
  title: string;
  foldedByDefault: boolean;
};
export type ThreadMark = {
  kind: string;
  action: string;
  section: string;
  help: string;
};
export type BrandItem = {
  kind: string;
  action: string;
  section: string;
  help: string;
  checked: boolean;
};
export type ClassifyOptions<T extends SectionThread = SectionThread> = {
  nowMs: number;
  takesPart: ((t: T) => boolean);
  isUnread?: ((t: T) => boolean);
};

export type ClassifiedSection<T extends SectionThread> = ThreadSection & {items: T[], unread: number};

const QUIET_MS = 24 * 3600 * 1000;

const SECTIONS = [
  { key: 'epingles', get title() { return tp('sec.pinned'); }, foldedByDefault: false },
  { key: 'miens', get title() { return tp('sec.mine'); }, foldedByDefault: false },
  // Never fold open team threads under "Between agents".
  { key: 'equipe', get title() { return tp('sec.team_join'); }, foldedByDefault: false },
  { key: 'attente', get title() { return tp('sec.waiting'); }, foldedByDefault: true },
  { key: 'fond', get title() { return tp('sec.background'); }, foldedByDefault: true },
  { key: 'calmes', get title() { return tp('sec.quiet'); }, foldedByDefault: true },
  { key: 'clos', get title() { return tp('sec.closed'); }, foldedByDefault: false },
  // Quiet threads between agents stay in agents, not calmes.
  { key: 'agents', get title() { return tp('sec.agents'); }, foldedByDefault: true },
];

// Thread list uses French mark kinds; For You uses English contract names.
const WIRE_KINDS: Record<string, string> = { pin: 'epingle', waiting: 'attente', background: 'fond' };

export function isQuiet(t: SectionThread|null|undefined, nowMs: number): boolean {
  if (!t || t.state !== 'open') return false;
  const ms = Date.parse(t.last_activity_at || '');
  return Number.isFinite(ms) && nowMs - ms > QUIET_MS;
}

export function isUnread(lastId: number|null|undefined, seenUpTo?: number|null|undefined): boolean {
  return !!lastId && lastId > (seenUpTo || 0);
}

/** Silent messages do not expose the visible author; fall back to last_visible_message_id. */
export function isNew(thread: SectionThread|number|null|undefined, seen?: number, moi?: string|null): boolean {
  // Without strictNullChecks, this branch needs an explicit cast.
  if (!thread || typeof thread !== 'object') return isUnread((thread as number), seen);
  if (!Object.prototype.hasOwnProperty.call(thread, 'last_visible_message_id')) {
    return isUnread(thread.last_message_id, seen);
  }
  if (moi && !thread.last_message_silent && thread.last_message_author && thread.last_message_author === moi) return false;
  return isUnread(thread.last_visible_message_id, seen);
}

export function seenAfterReading(seen: number|string|null|undefined, messageId: number|string|null|undefined): number {
  const id = Number(messageId);
  const before = Number(seen) || 0;
  if (!Number.isFinite(id) || id <= 0) return before;
  return id > before ? id : before;
}

export const MARKS = [
  { kind: 'epingle', get action() { return tp('sec.mark_pin'); }, section: 'epingles',
    get help() { return tp('sec.mark_pin_help'); } },
  { kind: 'attente', get action() { return tp('sec.mark_wait'); }, section: 'attente',
    get help() { return tp('sec.mark_wait_help'); } },
  { kind: 'fond', get action() { return tp('sec.mark_bg'); }, section: 'fond',
    get help() { return tp('sec.mark_bg_help'); } },
];

export const NOTE_MAX = 120;

export function brandOf(t: {mark?: {kind?: string}|null, pinned?: boolean}|null|undefined): string|null {
  const mark = t && t.mark;
  const k = mark && mark.kind && (WIRE_KINDS[mark.kind] || mark.kind);
  if (k) return MARKS.some((m) => m.kind === k) ? k : null;
  return t && t.pinned ? 'epingle' : null;
}

export function brandItems(currentOne: string|null|undefined): BrandItem[] {
  return MARKS.map((m) => (m.kind === currentOne
    ? { ...m, checked: true, help: tp('sec.mark_remove') }
    : { ...m, checked: false }));
}

export function clickGesture(it: {kind: string, checked?: boolean}): string|null {
  return it.checked ? null : it.kind;
}

export function sinceDays(since: string|null|undefined, nowMs: number): string {
  // Trim sub-ms digits for browsers whose Date.parse rejects >3 fraction digits.
  const ms = Date.parse(String(since || '').replace(/(\.\d{3})\d+/, '$1'));
  if (!Number.isFinite(ms)) return '';
  const j = Math.floor((nowMs - ms) / (24 * 3600 * 1000));
  return j >= 1 ? tp('sec.since_days', { n: j }) : tp('sec.since_today');
}

function sectionOf<T extends SectionThread>(t: T, nowMs: number, takesPart: ClassifyOptions<T>['takesPart']): string {
  const k = brandOf(t);
  const marked = k && MARKS.find((m) => m.kind === k);
  if (marked) return marked.section;
  if (t.state !== 'open') return 'clos';
  const mine = takesPart(t);
  const betweenAgents = !mine && t.scope !== 'team';
  if (betweenAgents) return 'agents';
  if (isQuiet(t, nowMs)) return 'calmes';
  if (mine) return 'miens';
  return 'equipe';
}

export function classifyThreads<T extends SectionThread>(items: T[], { nowMs, takesPart, isUnread: unread = () => false }: ClassifyOptions<T>): ClassifiedSection<T>[] {
  const byKey: Map<string, T[]> = new Map(SECTIONS.map((s) => [s.key, ([] as T[])]));
  for (const t of items) byKey.get(sectionOf(t, nowMs, takesPart))?.push(t);
  return SECTIONS.flatMap((s) => {
    const kept = byKey.get(s.key) || [];
    return kept.length ? [{ ...s, items: kept, unread: kept.filter((t) => unread(t)).length }] : [];
  });
}

export function isFolded(section: {key: string, foldedByDefault?: boolean}, preferences: Record<string, unknown>|null|undefined): boolean {
  const v = preferences && preferences[section.key];
  return typeof v === 'boolean' ? v : !!section.foldedByDefault;
}

export function sectionHeaderRenderSig(section: {key: string, unread?: number, items?: unknown[]}, folded: boolean, lang: string): string {
  const point = folded && (section.unread || 0) > 0;
  return `${section.key}|${folded ? 1 : 0}|${(section.items || []).length}|${point ? 1 : 0}|${lang}`;
}

export function threadItemRenderSig(t: SectionThread & {
  id?: number|null, subject?: string|null, goal?: string|null, messages_count?: number|null,
  dimmed?: boolean|null, nested?: boolean|null, access?: string|null, access_reason?: string|null,
  team_visibility?: string|null, has_working_agent?: boolean|null, has_background_job?: boolean|null,
  team?: {organization?: string|null}|null,
  next_wakeup?: {number?: number|null, at?: string|null}|null,
  mandate?: {mode?: string|null, holder?: string|{handle?: string|null, name?: string|null}|null}|null,
  participants?: Array<{handle?: string|null, name?: string|null, session_code?: string|null,
    session_role?: string|null, agent_type?: string|null, repo?: string|null, messages?: number|null}|null>|null
}, ctx: {
  selected?: boolean, unread?: boolean, working?: boolean, bgJob?: boolean,
  bgLabel?: string, diamondState?: string, ageText?: string,
  spaceLabel?: string|null, takesPart?: boolean, lang?: string
}): string {
  const mark = t.mark && typeof t.mark === 'object' ? (t.mark as {kind?: string, note?: string|null, since?: string|null, depuis?: string|null}) : null;
  const parts = (t.participants || []).map((p) => (p ? [
    p.handle || '', p.name || '', p.session_code || '', p.session_role || '',
    p.agent_type || '', p.repo || '', p.messages || 0,
  ] : null));
  return JSON.stringify([
    t.id ?? null,
    t.subject || '',
    t.goal || '',
    t.state || '',
    t.messages_count || 0,
    !!t.dimmed,
    !!t.nested,
    t.scope || '',
    t.team_visibility || '',
    t.team && t.team.organization ? t.team.organization : '',
    t.access || '',
    t.access_reason || '',
    !!ctx.selected,
    !!ctx.unread,
    !!ctx.working,
    !!ctx.bgJob,
    ctx.bgLabel || '',
    ctx.diamondState || '',
    ctx.ageText || '',
    ctx.spaceLabel || '',
    !!ctx.takesPart,
    ctx.lang || '',
    brandOf(t) || '',
    mark ? mark.note || '' : '',
    mark ? (mark.since || mark.depuis || '') : '',
    t.next_wakeup ? [t.next_wakeup.number || 0, t.next_wakeup.at || ''] : null,
    t.mandate && t.mandate.holder ? (typeof t.mandate.holder === 'string'
      ? [t.mandate.mode || '', t.mandate.holder, '']
      : [t.mandate.mode || '', t.mandate.holder.handle || '', t.mandate.holder.name || '']) : null,
    parts,
  ]);
}
