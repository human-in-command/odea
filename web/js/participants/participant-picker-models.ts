
import type { Reply } from '../../../tests/front/types/api.generated.js';
export type Draft = import('./participant-picker-pure.ts').Draft;
export type Line = import('./participant-picker-pure.ts').Line;
export type LaunchOffer = import('./participant-picker-pure.ts').LaunchOffer;
export type Approval = import('./participant-picker-pure.ts').Approval;
export type LaunchBody = import('./participant-picker-pure.ts').LaunchBody;
export type PickerContext = import('./participant-picker.ts').PickerContext;
export type QuotaAccounts = NonNullable<Reply<'GET /api/v3/ui/quotas'>['tool_accounts']>;
export type Arbitration = Reply<'GET /api/v3/ui/model-selection'>;

export type LaunchSpec = Draft | Line;

export type ModelsApi = {
  offerOf: (l: { machine: string, tool: string }) => LaunchOffer | null;
  deprecatedTool: (tool: string) => boolean;
  toolLib: (tool: string) => string;
  knownRecentsRepos: () => string[];
  referenceRepo: () => string;
  draftAutoRole: (b?: LaunchSpec) => string;
  setLine: (l: Omit<Line, 'id'>) => void;
  withdraw: (id: number) => void;
  mark: (id: number, error: string, approval: Approval | null) => void;
  markExhausted: (id: number, why: string) => void;
  markChainRunning: (id: number) => void;
  setLines: (xs: Partial<Line>[]) => void;
  launchBody: (l: LaunchSpec) => LaunchBody;
  embeddedDraft: () => boolean;
  linesAll: () => Line[];
  why: (list?: Line[]) => string;
  value: () => import('./participant-picker-pure.ts').LaunchRequest;
  modelPicker: (l: import('./participant-picker-model-select.ts').ModelChoice, aria: string,
  onChoice?: () => void) => import('./participant-picker-model-select.ts').ModelSelector;
};

import { tp } from '../i18n/i18n-pure.ts';
import { api, toolName } from '../core/core.ts';
import { createModelSelector } from './participant-picker-model-select.ts';
import { launchRequest, withConfirms } from './participant-picker-pure.ts';
import {
  autoLaunchRole, chosenModelLabel, includeAutoDraft, launchSelectionFields, modelCatalog, toolLabel,
} from '../machines/machines-pure.ts';

let lineNumber = 0;
let cacheQuotas: { lu: number, comptes: QuotaAccounts, unread: readonly string[] } = { lu: 0, comptes: [], unread: [] };
let arbitrationCache: { lu: number, vue: Arbitration | null } = { lu: 0, vue: null };

export function cachedQuotas() {
  return cacheQuotas.comptes;
}

export function cachedQuotasUnread() {
  return cacheQuotas.unread;
}

export function cachedArbitration() {
  return arbitrationCache.vue;
}

export async function readQuotas() {
  if (cacheQuotas.comptes.length && Date.now() - cacheQuotas.lu < 45000) return cacheQuotas.comptes;
  try {
    const r = ((await api('GET', '/api/v3/ui/quotas')) as Reply<'GET /api/v3/ui/quotas'>);
    cacheQuotas = { lu: Date.now(), comptes: (r && r.tool_accounts) || [], unread: (r && r.unread) || [] };
  } catch (e) { /* optional: the tool cards live without a gauge */ }
  return cacheQuotas.comptes;
}

export async function readArbitration() {
  if (arbitrationCache.vue && Date.now() - arbitrationCache.lu < 45000) return arbitrationCache.vue;
  try {
    const r = ((await api('GET', '/api/v3/ui/model-selection')) as Arbitration);
    arbitrationCache = { lu: Date.now(), vue: r || null };
  } catch (e) { /* optional: spawn lives without arbitration */ }
  return arbitrationCache.vue;
}

function createOfferReads(ctx: PickerContext) {
  const { draft, opts, created, subject } = ctx;

  const offerOf: ModelsApi['offerOf'] = (l) => ctx.offers.find((o) => o.machine === l.machine && o.tool === l.tool) || null;
  const deprecatedTool: ModelsApi['deprecatedTool'] = (tool) => ctx.toolsRefs.some((o) => o.tool === tool && o.deprecated);
  const toolLib: ModelsApi['toolLib'] = (o) => toolLabel(toolName(o), deprecatedTool(o));

  function knownRecentsRepos() {
    const out: string[] = [];
    const push = (r: unknown) => {
      const n = typeof r === 'string' && r.trim() && r !== 'aucun' ? r.trim() : '';
      if (n && !out.includes(n)) out.push(n);
    };
    if (opts.initialRepo) push(opts.initialRepo);
    if (ctx.inheritedPlace && ctx.inheritedPlace.repo) push(ctx.inheritedPlace.repo);
    for (const p of opts.threadParticipants || []) push(p && p.repo);
    for (const s of (ctx.latest && ctx.latest.sessions) || []) push(s && s.repo);
    return out;
  }

  function referenceRepo() {
    return draft.repo || (ctx.inheritedPlace && ctx.inheritedPlace.repo) || opts.initialRepo || '';
  }

  function draftAutoRole(b: Parameters<ModelsApi['draftAutoRole']>[0] = draft): ReturnType<ModelsApi['draftAutoRole']> {
    const o: Partial<LaunchOffer> = offerOf(b) || {};
    const cat = modelCatalog(o.models || []);
    const modLib = chosenModelLabel(cat, b.model);
    return autoLaunchRole({
      role: b.role,
      toolLabel: toolName(b.tool),
      modelLabel: modLib,
      repo: b.repo,
      folder: b.folder && b.folder.path,
      subject: created && subject ? subject.value : opts.subject,
    });
  }

  return { offerOf, deprecatedTool, toolLib, knownRecentsRepos, referenceRepo, draftAutoRole };
}

function createLineEdits(ctx: PickerContext) {
  const { lines } = ctx;

  function setLine(line: Parameters<ModelsApi['setLine']>[0]): ReturnType<ModelsApi['setLine']> {
    const l = (line as Line);
    l.id = ++lineNumber;
    l.error = l.error || null;
    l.approval = l.approval || null;
    l.exhausted = l.exhausted || null;
    l.model = l.model || '';
    l.level = l.level || '';
    l.effort = l.effort || '';
    l.effortKey = l.effortKey || null;
    l.chainRunning = !!l.chainRunning;
    l.confirm = l.confirm || null;
    l.open = !!(l.error || l.approval || l.exhausted || l.chainRunning);
    lines.push(l);
  }

  function withdraw(id: Parameters<ModelsApi['withdraw']>[0]): ReturnType<ModelsApi['withdraw']> {
    const i = lines.findIndex((l) => l.id === id);
    if (i < 0) return;
    lines.splice(i, 1);
    ctx.paintAll();
  }

  function mark(id: Parameters<ModelsApi['mark']>[0], error: Parameters<ModelsApi['mark']>[1], approval: Parameters<ModelsApi['mark']>[2]): ReturnType<ModelsApi['mark']> {
    const l = lines.find((x) => x.id === id);
    if (!l) return;
    l.error = error;
    l.approval = (l.state === 'nouvelle' && approval) || null;
    l.chainRunning = false;
    l.open = !!(l.error || l.approval);
    ctx.paintAll();
  }

  function markExhausted(id: Parameters<ModelsApi['markExhausted']>[0], why: Parameters<ModelsApi['markExhausted']>[1]): ReturnType<ModelsApi['markExhausted']> {
    const l = lines.find((x) => x.id === id);
    if (!l) return;
    l.error = why;
    l.exhausted = why;
    l.approval = null;
    l.chainRunning = false;
    l.open = true;
    ctx.paintAll();
  }

  function markChainRunning(id: Parameters<ModelsApi['markChainRunning']>[0]): ReturnType<ModelsApi['markChainRunning']> {
    const l = lines.find((x) => x.id === id);
    if (!l) return;
    l.error = null;
    l.approval = null;
    l.exhausted = null;
    l.chainRunning = true;
    l.open = true;
    ctx.paintAll();
  }

  function setLines(xs: Parameters<ModelsApi['setLines']>[0]): ReturnType<ModelsApi['setLines']> {
    for (const x of xs) {
      setLine((({
        ...x, role: x.role || '', brief: x.brief || '',
        repo: x.repo || '', folder: x.folder || null, model: x.model || '',
        modelKey: x.modelKey || null, level: x.level || '', effort: x.effort || '', effortKey: x.effortKey || null,
      }) as Omit<Line, 'id'>));
    }
  }

  return { setLine, withdraw, mark, markExhausted, markChainRunning, setLines };
}

export function createModels(ctx: PickerContext): ModelsApi {
  const { lines, draft } = ctx;
  const reads = createOfferReads(ctx);
  const { offerOf, toolLib, draftAutoRole } = reads;

  const launchBody: ModelsApi['launchBody'] = (l) => {
    const o: Partial<LaunchOffer> = offerOf(l) || {};
    const roleFinal = draftAutoRole(l);
    const base: LaunchBody = {
      machine: l.machine,
      tool: l.tool,
      ...(l.folder ? { folder: l.folder.path } : { repository: l.repo }),
      role: roleFinal,
      brief: (l.brief || '').trim() || null,
      ...launchSelectionFields({
        level: l.level,
        model: l.model,
        catalogue: o.models || undefined,
        effort: l.effort,
      }),
    };
    return withConfirms(base, 'confirm' in l ? l.confirm || null : null);
  };

  function embeddedDraft() {
    if (ctx.teamZone()) return false;
    return includeAutoDraft({ door: ctx.door, linesCount: lines.length, draft, offers: ctx.offers });
  }

  function linesAll(): ReturnType<ModelsApi['linesAll']> {
    if (!embeddedDraft()) return lines.slice();
    return [...lines, {
      id: -1,
      state: 'nouvelle',
      machine: draft.machine,
      tool: draft.tool,
      repo: draft.repo,
      folder: draft.folder,
      role: draftAutoRole(draft),
      brief: draft.brief,
      model: draft.model,
      modelKey: draft.modelKey,
      level: draft.level,
      effort: draft.effort,
      effortKey: draft.effortKey,
    }];
  }

  function why(list: Parameters<ModelsApi['why']>[0] = linesAll()): ReturnType<ModelsApi['why']> {
    for (const l of list) {
      if (l.state !== 'nouvelle') continue;
      const who = tp('cp.new_session', { outil: toolLib(l.tool), machine: l.machine });
      if (!offerOf(l)) return tp('cp.who_no_launch', { qui: who });
      if (!l.folder && !l.repo) return tp('cp.who_pick', { qui: who });
    }
    return '';
  }

  const value = () => launchRequest(linesAll(), { launchBody, autoRole: draftAutoRole });

  const modelPicker: ModelsApi['modelPicker'] = (l, aria, onChoice) => createModelSelector(
    { offerOf, onChosen: () => ctx.updateFooter() }, l, aria, onChoice);

  return {
    ...reads, ...createLineEdits(ctx), launchBody, embeddedDraft, linesAll, why, value, modelPicker,
  };
}
