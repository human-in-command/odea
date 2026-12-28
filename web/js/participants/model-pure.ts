export type CatalogModel = {
  id: string;
  libelle?: string;
};

export type LevelInfo = {
  rank: number;
  key: string;
  label: string;
};

export type ModelPill = {
  modele: string;
  effort: string|null;
  niveau: LevelInfo|null;
  texte: string;
  titre: string;
};

import { tp } from '../i18n/i18n-pure.js';

/** Strips effort suffix: the connector may return `claude-sonnet-5-5-medium` for `claude-sonnet-5-5`. */
export function baseModel(model: string | null | undefined): string {
  return String(model || '').replace(/-(low|medium|high|xhigh|max)$/i, '');
}

const LEVEL_RANK_TO_KEY: Record<number, string> = {
  10: 'basic',
  20: 'standard',
  30: 'advanced',
  40: 'expert',
  50: 'max',
};

const LEVEL_KEY_TO_RANK: Record<string, number> = {
  basic: 10, standard: 20, advanced: 30, expert: 40, max: 50,
  'small-hands': 10, small_hands: 10, 'small hands': 10, helper: 10,
  'petite-main': 10, 'petite main': 10, petite_main: 10,
  agent: 20,
  coordinator: 30, coordinateur: 30,
  'no-one-else': 50, no_one_else: 50, 'no one else': 50,
};

export type LevelRef = number|string|{rank?: number, key?: string, role?: string|null, level?: unknown,
  requested_level?: unknown}|null|undefined;
export function sessionLevelInfo(level: LevelRef): LevelInfo|null {
  if (level == null) return null;
  if (typeof level === 'object') {
    const requested = sessionLevelInfo((level.requested_level as LevelRef));
    if (requested) return requested;
    if (level.rank == null && level.key == null && Object.hasOwn(level, 'level')) {
      const derived = sessionLevelInfo((level.level as LevelRef));
      if (derived) return derived;
    }
    const ref = level.rank != null ? level.rank : (level.key != null ? level.key : level.role);
    return sessionLevelInfo(ref);
  }
  let rank = null;
  if (typeof level === 'number') {
    if (LEVEL_RANK_TO_KEY[level]) rank = level;
  } else {
    const s = String(level).trim().toLowerCase();
    if (/^\d+$/.test(s)) {
      const n = Number(s);
      if (LEVEL_RANK_TO_KEY[n]) rank = n;
    } else if (LEVEL_KEY_TO_RANK[s]) {
      rank = LEVEL_KEY_TO_RANK[s];
    }
  }
  if (!rank) return null;
  return { rank, key: LEVEL_RANK_TO_KEY[rank], label: tp(`tier.${rank}.label`) };
}

export function briefLabel(m: string|CatalogModel|null|undefined): string {
  const id = typeof m === 'string' ? m : String((m && m.id) || '');
  const lib = m && typeof m === 'object' ? String(m.libelle || '').trim() : '';
  if (lib) return lib;
  const c = /^claude-([a-z]+)-(\d+)(?:-(\d{1,2}))?(?:-([a-z]\w*))?(?:-\d{8})?$/i.exec(id);
  if (c) {
    const fam = c[1][0].toUpperCase() + c[1].slice(1).toLowerCase();
    return `${fam} ${c[2]}${c[3] ? '.' + c[3] : ''}${c[4] ? ' ' + c[4][0].toUpperCase() + c[4].slice(1) : ''}`;
  }
  const g = /^gemini-(\d+(?:\.\d+)?)-([a-z]+)(?:-(lite|pro|low|medium|high|xhigh|max|thinking))?$/i.exec(id);
  if (g) {
    const fam = g[2][0].toUpperCase() + g[2].slice(1).toLowerCase();
    const suf = g[3] && /^(lite|pro)$/i.test(g[3]) ? ` ${g[3][0].toUpperCase()}${g[3].slice(1).toLowerCase()}` : '';
    return `${fam} ${g[1]}${suf}`;
  }
  const seg = id.split('/').pop() || '';
  const word = (w: string) => (/^deepseek$/i.test(w) ? 'DeepSeek'
    : /^v\d/i.test(w) ? `V${w.slice(1)}`
    : /^[a-z]+\d+$/i.test(w) ? w.toUpperCase()
      : `${w[0].toUpperCase()}${w.slice(1).toLowerCase()}`);
  const joinParts = (rest: string) => {
    const out = [];
    for (const p of rest.split('-').filter(Boolean)) {
      if (/^\d/.test(p)) {
        if (out.length && /^\d/.test(out[out.length - 1])) out[out.length - 1] += `.${p}`;
        else out.push(p);
      } else out.push(word(p));
    }
    return out.join(' ');
  };
  let b;
  if ((b = /^gpt-(.+)$/i.exec(seg))) return `GPT-${joinParts(b[1])}`;
  if ((b = /^grok-(.+)$/i.exec(seg))) return `Grok ${joinParts(b[1])}`;
  if ((b = /^composer-(.+)$/i.exec(seg))) return `Composer ${joinParts(b[1])}`;
  if ((b = /^mistral-(.+)$/i.exec(seg))) return `Mistral ${joinParts(b[1])}`;
  if ((b = /^glm-(.+)$/i.exec(seg))) return `GLM-${joinParts(b[1])}`;
  if (/^free$/i.test(seg)) return 'Free';
  if (/-free$/i.test(seg)) return joinParts(seg.replace(/-free$/i, ''));
  return seg;
}

export function effortLevel(e: string|{level?: string, niveau?: string, source?: string}|null|undefined): string|null {
  if (typeof e === 'string') {
    const s = e.trim();
    return s || null;
  }
  const n = e && (e.level != null ? e.level : e.niveau);
  const s = n != null ? String(n).trim() : '';
  return s || null;
}

/** Tier label when known (raw model + effort in tooltip), else short model + effort; never "tool default". */
export function modelPill(model: string|CatalogModel|null|undefined, effort?: string|{level?: string, niveau?: string, source?: string}|null|undefined, level: Parameters<typeof sessionLevelInfo>[0] = null): ModelPill|null {
  const id = typeof model === 'string' ? model : String((model && model.id) || '');
  const brief = model ? briefLabel(model) : '';
  const lvl = sessionLevelInfo(level);
  if (!brief && !lvl) return null;
  const eff = effortLevel(effort);
  const title = [];
  if (brief) {
    title.push(tp('modele.tip_model', { id: id || brief }));
  }
  if (eff) {
    const src = effort && typeof effort === 'object' ? effort.source : 'metric';
    title.push(tp('modele.tip_effort', { niveau: eff, source: src === 'metric'
      ? tp('modele.src_measured') : tp('modele.src_requested') }));
  }
  if (!title.length && lvl) {
    title.push(tp('modele.tip_level', { niveau: lvl.label }));
  }
  const text = lvl ? lvl.label : (eff ? `${brief} · ${eff}` : brief);
  return { modele: brief, effort: eff, niveau: lvl, texte: text, titre: title.join('\n') };
}
