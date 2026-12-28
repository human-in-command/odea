import { tn, tp } from '../i18n/i18n-pure.ts';
import { bodyEffort } from './machines-effort-pure.ts';

export type CatalogueModel = { id: string; label: string; default: boolean };

export const MODEL_LABEL_MAX = 60;

/** A catalogue entry as the offer carries it: a model ID string, or an object. */
export type RawModelEntry = string | { id?: unknown; label?: unknown; default?: unknown };

export function modelCatalog(raw: RawModelEntry[] | null | undefined): CatalogueModel[] {
  const out: CatalogueModel[] = [];
  const seenOnes = new Set();
  let defaultTaken = false;
  for (const m of raw || []) {
    if (typeof m === 'string') {
      const id = m.trim().slice(0, 100);
      if (!id || seenOnes.has(id)) continue;
      seenOnes.add(id);
      out.push({ id, label: (id.split('/').pop() || '').slice(0, MODEL_LABEL_MAX), default: false });
      continue;
    }
    if (!m || typeof m !== 'object') continue;
    const id = typeof m.id === 'string' ? m.id.trim().slice(0, 100) : '';
    if (!id || seenOnes.has(id)) continue;
    seenOnes.add(id);
    const lib = (typeof m.label === 'string' ? m.label.trim() : '').slice(0, MODEL_LABEL_MAX);
    const fallback = !!m.default && !defaultTaken;
    defaultTaken = defaultTaken || !!m.default;
    out.push({ id, label: lib || id.split('/').pop() || '', default: fallback });
  }
  return out;
}

export function agoraModel(catalogue: RawModelEntry[] | null | undefined, agora: unknown): string | null {
  const a = typeof agora === 'string' ? agora.trim() : '';
  if (!a) return null;
  return modelCatalog(catalogue).some((m) => m.id === a) ? a : null;
}

export function initialModel(offer: { models?: RawModelEntry[] | null; agora_model?: unknown } | null | undefined): string {
  const o = offer || {};
  return agoraModel(o.models, o.agora_model) || '';
}

function lineLabel(m: CatalogueModel, agora: string | null): string {
  if (agora && m.id === agora) return tp('machines.model_agora_default', { nom: m.label });
  return m.default ? tp('machines.model_default', { nom: m.label }) : m.label;
}

export function chosenModelLabel(catalogue: RawModelEntry[] | null | undefined, chosen: string | null | undefined, agora?: unknown): string {
  const cat = modelCatalog(catalogue);
  const d = cat.find((m) => m.default) || null;
  const m = chosen ? cat.find((x) => x.id === chosen) : null;
  if (!m) return d ? tp('machines.tool_default_named', { nom: d.label }) : tp('machines.tool_default');
  return lineLabel(m, agoraModel(cat, agora));
}

export function listText(result: { lines: unknown[]; reste?: number } | null | undefined): string {
  const r = result || { lines: [], reste: 0 };
  if (!r.lines.length) return tp('machines.no_model');
  if (!r.reste) return '';
  return tn('machines.model_others', r.reste);
}

export function currentIndex(lines: { id: string }[] | null | undefined, id: string | null | undefined): number {
  const i = (lines || []).findIndex((l) => l.id === (id || ''));
  if (i >= 0) return i;
  return lines && lines.length ? 0 : -1;
}

export function pickerKey(state: { index: number; n?: number; requete?: string }, key: string): { index: number; action: string } {
  const n = state.n || 0;
  const index = state.index;
  if (key === 'ArrowDown') {
    if (!n) return { index: -1, action: 'rien' };
    return { index: index < 0 ? 0 : Math.min(n - 1, index + 1), action: 'rien' };
  }
  if (key === 'ArrowUp') {
    if (!n) return { index: -1, action: 'rien' };
    return { index: index <= 0 ? 0 : index - 1, action: 'rien' };
  }
  if (key === 'Home') return { index: n ? 0 : -1, action: 'rien' };
  if (key === 'End') return { index: n ? n - 1 : -1, action: 'rien' };
  if (key === 'Enter') {
    if (index >= 0 && index < n) return { index, action: 'choisir' };
    return { index, action: 'rien' };
  }
  if (key === 'Escape') {
    if (state.requete) return { index: n ? 0 : -1, action: 'effacer' };
    return { index, action: 'fermer' };
  }
  return { index, action: 'rien' };
}

export function sentModel(model: unknown, catalogue: RawModelEntry[] | null | undefined): string | null {
  const m = typeof model === 'string' ? model.trim() : '';
  if (!m) return null;
  return modelCatalog(catalogue).some((x) => x.id === m) ? m : null;
}

// Send catalogue default when none is chosen so the server never picks a different level (#1039).
export function creationModel(model: unknown, catalogue: RawModelEntry[] | null | undefined, agora: unknown): string | null {
  const mid = sentModel(model, catalogue);
  if (mid) return mid;
  const d = modelCatalog(catalogue).find((m) => m.default);
  if (d) return d.id;
  return agoraModel(catalogue, agora) ? '' : null;
}

export function launchFields(model: unknown, catalogue: RawModelEntry[] | null | undefined, agora: unknown = null): { model?: string } {
  const mid = creationModel(model, catalogue, agora);
  return mid !== null ? { model: mid } : {};
}

// Send only level when chosen and not overridden so the server persists requested_level.
export function launchSelectionFields({ level = '', model = '', catalogue = [], agora = null, effort = '' }: { level?: string; model?: unknown; catalogue?: RawModelEntry[]; agora?: unknown; effort?: unknown } = {}): { level?: string; model?: string; reasoning?: string } {
  const lv = typeof level === 'string' ? level.trim().toLowerCase() : '';
  if (lv) return { level: lv };
  return {
    ...launchFields(model, catalogue, agora),
    ...bodyEffort(effort),
  };
}
