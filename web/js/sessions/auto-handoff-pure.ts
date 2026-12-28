import type { Reply } from '../../../tests/front/types/api.generated.js';
import type { SessionLine } from './session-row-pure.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';

export type AutoHandoffSettings = Reply<'GET /api/v3/ui/settings/auto-handoff'>;
export type { SessionLine };

export function k(n: number|null|undefined): string {
  if (n == null || !Number.isFinite(Number(n))) return '?';
  return `${Math.round(Number(n) / 1000)} k`;
}

export function button(r: AutoHandoffSettings|null|undefined): {texte: string, etat: string, titre: string}|null {
  if (!r) return null;
  const state = r.active ? 'marche' : 'arret';
  const text = r.active ? `${tp('ra.label')} · ${k(r.threshold)}` : tp('ra.label_off');
  const day = r.today ? ` · ${counter(r.today)}` : '';
  const title = r.active
    ? tp('ra.on_tip', { seuil: k(r.threshold), jour: day })
    : tp('ra.off_tip', { jour: day });
  return { texte: text, etat: state, titre: title };
}

export function counter(n: number|null|undefined): string {
  if (!n) return '';
  return tn('ra.today', n);
}

export function thresholds(r: AutoHandoffSettings|null|undefined): Array<{valeur: number, texte: string, choisi: boolean, defaut: boolean}> {
  if (!r) return [];
  const l = new Set((r.proposed || []).filter((v) => v >= (r.min || 0) && v <= (r.max || Infinity)));
  if (r.threshold != null) l.add(r.threshold);
  return [...l].sort((a, b) => a - b).map((v) => ({ valeur: v, texte: k(v),
    choisi: v === r.threshold, defaut: v === r.default }));
}

export function explanation(r: AutoHandoffSettings|null|undefined): string {
  if (!r) return '';
  return tp('ra.explain', { seuil: k(r.threshold) });
}

export function tags(s: SessionLine|null|undefined): Array<{texte: string, titre: string}> {
  const l: Array<{texte: string, titre: string}> = [];
  if (!s) return l;
  const r = s.handoff;
  if (r && r.trigger === 'auto' && (r.state === 'handoff_note' || r.state === 'launch')) {
    l.push({ texte: tp('ra.tag'), titre: tp('ra.requested_tip', { contexte: k(r.triggered_context), seuil: k(r.triggered_threshold) }) });
  } else if (s.takeover_of && s.takeover_of.trigger === 'auto') {
    l.push({ texte: tp('ra.tag'), titre: tp('ra.from_tip', { nom: s.takeover_of.name || `n° ${s.takeover_of.id}` }) });
  }
  return l;
}

export function mentionText(d: {trigger?: string, context?: number, threshold?: number}|null): string|null {
  if (!d || d.trigger !== 'auto') return null;
  if (d.context && d.threshold) return tp('ra.mention_measured', { contexte: k(d.context), seuil: k(d.threshold) });
  return tp('ra.mention');
}

export function wakeupsPauseIndicator(r: AutoHandoffSettings|null|undefined): {texte: string, titre: string}|null {
  if (!r || !r.wakeups_paused) return null;
  return {
    texte: tp('ra.wakeups_paused_badge'),
    titre: tp('ra.wakeups_paused_tip'),
  };
}

export function wakeupsPauseSwitch(r: AutoHandoffSettings|null|undefined): {actif: boolean, label: string, aide: string, prochain: {wakeups_paused: boolean}} {
  const on = !!(r && r.wakeups_paused);
  return {
    actif: on,
    label: tp('ra.wakeups_pause_title'),
    aide: tp('ra.wakeups_pause_explain'),
    prochain: { wakeups_paused: !on },
  };
}
