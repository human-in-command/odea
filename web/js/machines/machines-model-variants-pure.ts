import { agoraModel, modelCatalog } from './machines-models-pure.ts';
import type { CatalogueModel } from './machines-models-pure.ts';

export type RawModel = { id?: string; label?: string; default?: boolean; window?: number };
export type ModelSheet = { rank?: number; description?: string; cost?: string; benchmark?: string; media?: string };
export type ModelGroup = {
  base: string; libelle: string; defaultId: string; defaut: boolean; estAgora: boolean; fenetre: number | null; fiche: ModelSheet | null; rang: number; ordreOrig: number; efforts: { niveau: string; id: string }[];
};

const SUFFIX_EFFORTS = ['low', 'medium', 'high', 'xhigh', 'max'];
const RE_EFFORT_END = /^(.*?)-(low|medium|high|xhigh|max)$/i;
export const RE_EFFORT_LABEL = /\s*\((?:low|medium|high|xhigh|extra high|max)\)\s*$/i;

const isRawModel = (m: string | RawModel | undefined): m is RawModel => !!m && typeof m === 'object';

export function extractModelEffort(id: unknown): { base: string; effort: string } | null {
  const m = RE_EFFORT_END.exec(String(id || '').trim());
  if (!m || !m[1]) return null;
  return { base: m[1].toLowerCase(), effort: m[2].toLowerCase() };
}

export function regroupModelsByBase(catalogue: Array<string | RawModel>, agora: unknown = null, descriptions: Record<string, ModelSheet> | null = null): ModelGroup[] {
  const cat = modelCatalog(catalogue);
  const windowById: Map<string, number> = new Map();
  for (const m of catalogue || []) {
    if (m && typeof m === 'object' && typeof m.id === 'string' && Number.isFinite(Number(m.window)) && Number(m.window) > 0) {
      windowById.set(m.id.trim(), Number(m.window));
    }
  }
  const ag = agoraModel(cat, agora);
  const descriptionMap: Record<string, ModelSheet> = descriptions && typeof descriptions === 'object' ? descriptions : {};
  const sheetOf = (id: string): ModelSheet | null => descriptionMap[id] || null;
  const byBase: Map<string, { m: CatalogueModel; effort: string }[]> = new Map();
  for (const m of cat) {
    const dec = extractModelEffort(m.id);
    if (!dec) continue;
    const bucket = byBase.get(dec.base);
    if (bucket) bucket.push({ m, effort: dec.effort });
    else byBase.set(dec.base, [{ m, effort: dec.effort }]);
  }
  const groups: ModelGroup[] = [];
  const seenOnes: Set<string> = new Set();
  for (const m of cat) {
    const dec = extractModelEffort(m.id);
    const siblings = dec && byBase.get(dec.base);
    if (!siblings || siblings.length < 2) {
      const f = sheetOf(m.id);
      groups.push({
        base: m.id,
        libelle: m.label,
        defaultId: m.id,
        defaut: m.default,
        estAgora: ag === m.id,
        fenetre: windowById.get(m.id) || null,
        fiche: f,
        rang: f && Number.isFinite(f.rank) ? Number(f.rank) : 90,
        ordreOrig: groups.length,
        efforts: [],
      });
      continue;
    }
    if (seenOnes.has(dec!.base)) continue;
    seenOnes.add(dec!.base);
    const sortedOnes = siblings.slice().sort((a, b) => SUFFIX_EFFORTS.indexOf(a.effort) - SUFFIX_EFFORTS.indexOf(b.effort));
    const preference = sortedOnes.find((x) => x.m.id === ag)
      || sortedOnes.find((x) => x.m.default)
      || sortedOnes.find((x) => x.effort === 'medium')
      || sortedOnes.find((x) => x.effort === 'high')
      || sortedOnes[0];
    const shortLabel = preference.m.label.replace(RE_EFFORT_LABEL, '').trim() || dec!.base;
    const f = sheetOf(preference.m.id);
    groups.push({
      base: dec!.base,
      libelle: shortLabel,
      defaultId: preference.m.id,
      defaut: sortedOnes.some((x) => x.m.default),
      estAgora: sortedOnes.some((x) => x.m.id === ag),
      fenetre: windowById.get(preference.m.id) || null,
      fiche: f,
      rang: f && Number.isFinite(f.rank) ? Number(f.rank) : 90,
      ordreOrig: groups.length,
      efforts: sortedOnes.map((x) => ({ niveau: x.effort, id: x.m.id })),
    });
  }
  if (Object.keys(descriptionMap).length) {
    groups.sort((a, b) => (a.rang - b.rang) || (a.ordreOrig - b.ordreOrig));
  }
  return groups;
}

export function modelDescriptionSummary(chosenModel: string | null | undefined, catalogue: Array<string | RawModel> | null | undefined, agora: unknown = null, descriptions: Record<string, ModelSheet> | null = null) {
  const cat = modelCatalog(catalogue);
  if (!cat.length) return null;
  const ag = agoraModel(cat, agora);
  const preferred = cat.find((m) => m.default) || cat[0];
  const idEff = chosenModel || ag || (preferred ? preferred.id : '') || '';
  const descriptionMap: Record<string, ModelSheet> = descriptions && typeof descriptions === 'object' ? descriptions : {};
  const f = descriptionMap[idEff];
  if (!f || !f.description) return null;
  const raw = (catalogue || []).filter(isRawModel).find((m) => typeof m.id === 'string' && m.id.trim() === idEff);
  const rawWindow = raw && Number.isFinite(Number(raw.window)) && Number(raw.window) > 0 ? Number(raw.window) : null;
  const win = rawWindow
    ? (rawWindow >= 1000000 ? '1 M' : `${Math.round(rawWindow / 1024)} k`)
    : null;
  const badgeList = [f.cost, f.benchmark, win, f.media].filter(Boolean);
  return { badges: badgeList, description: f.description };
}
