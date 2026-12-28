import { tn, tp } from '../i18n/i18n-pure.ts';
import { initials } from '../core/formats-pure.ts';
export { initials };

export type ThreadSummary = {
  id?: string|number;
  kind?: string;
  scope?: string;
  team_visibility?: string|null;
  refers_to?: string|number|null;
  visible_to?: string[]|null;
  nested?: boolean;
  team?: {name?: string|null}|null;
};
export type ThreadGuest = {
  state?: string;
  name?: string;
  history?: string;
};
export type GuestsHeader = {
  text: string;
  title: string;
  entered: number;
};

export function isHidden(t: ThreadSummary|null|undefined): boolean {
  return !!t && t.scope === 'team' && t.team_visibility === 'participants';
}

export function fileUnderAnnouncement(items: ThreadSummary[]): ThreadSummary[] {
  const ids = new Set(items.map((t) => t.id));
  const children: Map<string|number, ThreadSummary[]> = new Map();
  for (const t of items) {
    if (isHidden(t) && t.refers_to != null && t.refers_to !== t.id && ids.has(t.refers_to)) {
      const kids = children.get(t.refers_to) || [];
      kids.push({ ...t, nested: true });
      children.set(t.refers_to, kids);
    }
  }
  const filedOnes = new Set([...children.values()].flat().map((t) => t.id));
  const out = [];
  for (const t of items) {
    if (filedOnes.has(t.id)) continue;
    out.push(t);
    out.push(...((t.id != null && children.get(t.id)) || []));
  }
  return out;
}

export function visibilityLine(t: ThreadSummary|null|undefined): string|null {
  if (!isHidden(t)) return null;
  const who = t?.visible_to || [];
  return tp('f1a1.visible_to', { qui: who.length ? who.join(', ') : tp('f1a1.nobody') });
}

export function openLabel(t: ThreadSummary|null|undefined): string {
  const name = t?.team && t.team.name;
  return name ? tp('f1a1.open_to_named', { nom: name }) : tp('f1a1.open_to_team');
}

export function chronological(pages: Array<{items?: Array<object> | null}|null>): object[] {
  return pages.slice().reverse().flatMap((p) => (p && p.items) || []);
}

export function atBottom(top: number, visible: number, total: number, margin: number = 80): boolean {
  return total - (top + visible) <= margin;
}

export function topAfterAppend(top: number, totalBefore: number, totalAfter: number): number {
  return top + Math.max(0, totalAfter - totalBefore);
}

export function newOnesLabel(n: number|string): string {
  const k = Number(n) || 0;
  return tn('f1a1.new_msgs', k);
}

export function guestsLabel(guests: Array<ThreadGuest|null>|null|undefined): GuestsHeader|null {
  const l = Array.isArray(guests) ? guests : [];
  const entered = l.filter((i) => i && i.state === 'active');
  const pending = l.filter((i) => i && i.state === 'to_activate');
  if (!entered.length && !pending.length) return null;
  const shares = [];
  if (entered.length) shares.push(tn('ppl.guests', entered.length));
  if (pending.length) shares.push(tn('ppl.codes', pending.length));
  const visible = [...entered, ...pending];
  const titleText = visible.map((i) => `${i?.name} — ${tp(i?.state === 'active' ? 'ppl.guest_in' : 'presence.code_unused')}, `
    + tp(i?.history === 'all' || i?.history === 'tout' ? 'ppl.guest_all' : 'ppl.guest_since')).join('\n');
  return { text: shares.join(' · '), title: titleText, entered: entered.length };
}

export function whoLabel(n: number|string): string {
  const k = Number(n) || 0;
  return tn('f1a1.participants', k);
}

export function splitThreadDecisions<D extends {kind?: string}>(items: Array<D|null>|null|undefined): {decisions: D[], historique: D[]} {
  const decisions: D[] = [];
  const historyList: D[] = [];
  for (const d of items || []) {
    if (!d) continue;
    if (d.kind === 'decision') decisions.push(d);
    else historyList.push(d);
  }
  return { decisions, historique: historyList };
}
