
import { tn, tp } from '../i18n/i18n-pure.ts';
import { now } from '../core/core-pure.ts';
import { formatHourMinute } from '../core/formats-pure.ts';
import { isInPreparationReader } from '../documents/documents-names-pure.ts';

export type Preparation = {
  version: number;
  written_panels: number;
  total_panels: number;
  agents: number;
};

export type PanelProgressState = 'to_write' | 'writing' | 'written';

export type ProgressActor = {
  display_name?: string | null;
  name?: string | null;
  display?: string | null;
  role?: string | null;
};

export type ProgressBlock = {
  id: number;
  type?: string | null;
  panel?: number | null;
  archived?: boolean;
  heading_only?: boolean;
  progress?: string | null;
  writer?: unknown;
  writing_since?: string | null;
  changed_at?: string | null;
  author?: unknown;
  title?: string | null;
  content?: string | null;
  caption?: string | null;
};

export type ProgressDoc = {
  reader?: unknown;
  preparation?: unknown;
  owner?: unknown;
};

export type PanelProgressView = {
  state: PanelProgressState;
  label: string;
  writer: string;
  elapsed: string;
  author: string;
};

export type DraftPanelEntry<T extends ProgressBlock = ProgressBlock> = {
  block: T;
  state: PanelProgressState;
};

function recordOf(v: unknown): Record<string, unknown> | null {
  return v && typeof v === 'object' ? (v as Record<string, unknown>) : null;
}

function nonNegInt(v: unknown): number | null {
  return typeof v === 'number' && Number.isInteger(v) && v >= 0 ? v : null;
}

export function preparationOf(doc: ProgressDoc | null | undefined): Preparation | null {
  const raw = recordOf(doc && doc.preparation);
  if (!raw) return null;
  const version = nonNegInt(raw.version);
  const written = nonNegInt(raw.written_panels);
  const total = nonNegInt(raw.total_panels);
  const agents = nonNegInt(raw.agents);
  if (version === null || version < 1 || written === null || total === null || agents === null) return null;
  return {
    version,
    written_panels: written,
    total_panels: total,
    agents,
  };
}

export function isInPreparation(doc: ProgressDoc | null | undefined): boolean {
  return isInPreparationReader(doc);
}

export function nextVersionPreparation(doc: ProgressDoc | null | undefined): Preparation | null {
  if (isInPreparation(doc)) return null;
  const prep = preparationOf(doc);
  return prep && prep.version > 1 ? prep : null;
}

export function nextVersionLabel(doc: ProgressDoc | null | undefined): string {
  const prep = nextVersionPreparation(doc);
  return prep ? tp('docs.next_version_prep', { n: prep.version }) : '';
}

export function preparationPanelsLabel(prep: Preparation | null | undefined): string {
  if (!prep) return '';
  return tp('docs.prep_panels_written', { written: prep.written_panels, total: prep.total_panels });
}

export function preparationAgentsLabel(prep: Preparation | null | undefined): string {
  if (!prep || prep.agents <= 0) return '';
  return tn('docs.prep_agents', prep.agents);
}

export function preparationProgressPct(prep: Preparation | null | undefined): number {
  if (!prep || prep.total_panels <= 0) return 0;
  return Math.min(100, Math.max(0, Math.round((prep.written_panels / prep.total_panels) * 100)));
}

export function actorDisplayName(actor: unknown): string {
  const rec = recordOf(actor) as ProgressActor | null;
  if (!rec) return '';
  for (const field of [rec.display_name, rec.display, rec.name]) {
    if (typeof field === 'string' && field.trim()) return field.trim();
  }
  return '';
}

export function docOwnerName(doc: ProgressDoc | null | undefined): string {
  return actorDisplayName(doc && doc.owner);
}

export function panelProgressState(block: ProgressBlock | null | undefined): PanelProgressState {
  if (block?.progress === 'to_write') return 'to_write';
  if (block?.progress === 'writing') return 'writing';
  return 'written';
}

export function panelElapsedLabel(sinceIso: string | null | undefined, nowMs: number = now()): string {
  if (!sinceIso || typeof sinceIso !== 'string') return '';
  const started = Date.parse(sinceIso);
  if (!Number.isFinite(started)) return '';
  const mins = Math.max(0, Math.floor((nowMs - started) / 60000));
  if (mins < 1) return tp('te.writing_elapsed_now');
  if (mins < 60) return tp('te.writing_elapsed_min', { n: mins });
  const hours = Math.floor(mins / 60);
  const rem = mins % 60;
  return rem > 0 ? tp('te.writing_elapsed_hm', { h: hours, m: rem }) : tp('te.writing_elapsed_h', { h: hours });
}

export function panelProgressView(block: ProgressBlock | null | undefined, nowMs: number = now()): PanelProgressView {
  const state = panelProgressState(block);
  const author = actorDisplayName(block && block.author);
  if (state === 'to_write') {
    return { state, label: tp('te.panel_to_write'), writer: '', elapsed: '', author };
  }
  if (state === 'writing') {
    const writer = actorDisplayName(block && block.writer) || tp('docs.someone');
    const elapsed = panelElapsedLabel(block?.writing_since, nowMs);
    const label = elapsed
      ? tp('te.panel_writing_by_for', { who: writer, duration: elapsed })
      : tp('te.panel_writing_by', { who: writer });
    return { state, label, writer, elapsed, author };
  }
  return { state, label: author || tp('te.panel_written'), writer: '', elapsed: '', author };
}

export function draftPanels<T extends ProgressBlock>(blocks: readonly T[] | null | undefined): DraftPanelEntry<T>[] {
  const out: DraftPanelEntry<T>[] = [];
  for (const b of blocks || []) {
    if (!b || b.archived || b.panel != null || b.type === 'section' || b.heading_only) continue;
    out.push({ block: b, state: panelProgressState(b) });
  }
  return out;
}

export function panelChangedLabel(block: ProgressBlock | null | undefined, languageCode?: string | null): string {
  const changed = Date.parse(block?.changed_at || '');
  if (!Number.isFinite(changed)) return '';
  return tp('te.panel_changed_at', { time: formatHourMinute(new Date(changed), languageCode) });
}

export function panelProgressSignature(block: ProgressBlock, nowMs: number = now()): string {
  return [block.progress, block.writing_since, panelElapsedLabel(block.writing_since, nowMs), actorDisplayName(block.writer), block.changed_at].join(':');
}

/** Without the server's preparation the screens show neither a count nor a progress bar. */
export function preparationHead<T extends ProgressBlock>(doc: ProgressDoc | null | undefined, blocks: readonly T[] | null | undefined): { label: string, bar: DraftPanelEntry<T>[] } {
  const prep = preparationOf(doc);
  return prep ? { label: preparationPanelsLabel(prep), bar: draftPanels(blocks) } : { label: '', bar: [] };
}
