/*
 * Odea v2 — participant-picker-models.js: the launch lines of the participant picker
 * modal (see participant-picker.js).
 *
 * Owns the quota and arbitration reads (cached at module level), the chosen
 * lines of the modal ("Selected" chips data), the embedded spawn draft and the
 * request value built from the lines.
 *
 * Native ES module, no build tool; wired by participant-picker.js through a
 * shared context object.
 */

/** @template {keyof import('../../../tests/front/types/api.generated.js').Routes} R @typedef {import('../../../tests/front/types/api.generated.js').Reply<R>} Reply */
/** @typedef {import('./participant-picker-pure.js').Draft} Draft */
/** @typedef {import('./participant-picker-pure.js').Line} Line */
/** @typedef {import('./participant-picker-pure.js').LaunchOffer} LaunchOffer */
/** @typedef {import('./participant-picker-pure.js').Approval} Approval */
/** @typedef {import('./participant-picker-pure.js').LaunchBody} LaunchBody */
/** @typedef {import('./participant-picker.js').PickerContext} PickerContext */
/** @typedef {NonNullable<Reply<'GET /api/v3/ui/quotas'>['tool_accounts']>} QuotaAccounts */
/** @typedef {Reply<'GET /api/v3/ui/model-selection'>} Arbitration */

/**
 * The draft of the "Spawn" door or a line of a new session: what a launch is made from.
 * @typedef {Draft | Line} LaunchSpec
 */

/**
 * What `createModels` adds to the context.
 * @typedef {object} ModelsApi
 * @property {(l: { machine: string, tool: string }) => LaunchOffer | null} offerOf
 * @property {(tool: string) => boolean} deprecatedTool
 * @property {(tool: string) => string} toolLib
 * @property {() => string[]} knownRecentsRepos
 * @property {() => string} referenceRepo
 * @property {(b?: LaunchSpec) => string} draftAutoRole
 * @property {(l: Omit<Line, 'id'>) => void} setLine
 * @property {(id: number) => void} withdraw
 * @property {(id: number, error: string, approval: Approval | null) => void} mark
 * @property {(id: number, why: string) => void} markExhausted
 * @property {(xs: Partial<Line>[]) => void} setLines
 * @property {(l: LaunchSpec) => LaunchBody} launchBody
 * @property {() => boolean} embeddedDraft
 * @property {() => Line[]} linesAll
 * @property {(list?: Line[]) => string} why
 * @property {() => import('./participant-picker-pure.js').LaunchRequest} value
 * @property {(l: import('./participant-picker-model-select.js').ModelChoice, aria: string,
 *   onChoice?: () => void) => import('./participant-picker-model-select.js').ModelSelector} modelPicker
 */

import { tp } from '../i18n/i18n-pure.js';
import { api, toolName } from '../core/core.js';
import { createModelSelector } from './participant-picker-model-select.js';
import { launchRequest } from './participant-picker-pure.js';
import {
  autoLaunchRole, chosenModelLabel, includeAutoDraft, launchSelectionFields, modelCatalog, toolLabel,
} from '../machines/machines-pure.js';

let lineNumber = 0;
/** @type {{ lu: number, comptes: QuotaAccounts, unread: readonly string[] }} */
let cacheQuotas = { lu: 0, comptes: [], unread: [] };
/** @type {{ lu: number, vue: Arbitration | null }} */
let arbitrationCache = { lu: 0, vue: null };

/** The last quotas read, reused as the first paint of a new window. */
export function cachedQuotas() {
  return cacheQuotas.comptes;
}

export function cachedQuotasUnread() {
  return cacheQuotas.unread;
}

/** The last arbitration view read, reused as the first paint of a new window. */
export function cachedArbitration() {
  return arbitrationCache.vue;
}

export async function readQuotas() {
  if (cacheQuotas.comptes.length && Date.now() - cacheQuotas.lu < 45000) return cacheQuotas.comptes;
  try {
    const r = /** @type {Reply<'GET /api/v3/ui/quotas'>} */ (await api('GET', '/api/v3/ui/quotas'));
    cacheQuotas = { lu: Date.now(), comptes: (r && r.tool_accounts) || [], unread: (r && r.unread) || [] };
  } catch (e) { /* optional: the tool cards live without a gauge */ }
  return cacheQuotas.comptes;
}

export async function readArbitration() {
  if (arbitrationCache.vue && Date.now() - arbitrationCache.lu < 45000) return arbitrationCache.vue;
  try {
    const r = /** @type {Arbitration} */ (await api('GET', '/api/v3/ui/model-selection'));
    arbitrationCache = { lu: Date.now(), vue: r || null };
  } catch (e) { /* optional: spawn lives without arbitration */ }
  return arbitrationCache.vue;
}

/** @param {PickerContext} ctx */
function createOfferReads(ctx) {
  const { draft, opts, created, subject } = ctx;

  /** @type {ModelsApi['offerOf']} */
  const offerOf = (l) => ctx.offers.find((o) => o.machine === l.machine && o.tool === l.tool) || null;
  /** @type {ModelsApi['deprecatedTool']} */
  const deprecatedTool = (tool) => ctx.toolsRefs.some((o) => o.tool === tool && o.deprecated);
  /** @type {ModelsApi['toolLib']} */
  const toolLib = (o) => toolLabel(toolName(o), deprecatedTool(o));

  function knownRecentsRepos() {
    /** @type {string[]} */
    const out = [];
    /** @param {unknown} r */
    const push = (r) => {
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

  /** @type {ModelsApi['draftAutoRole']} */
  function draftAutoRole(b = draft) {
    /** @type {Partial<LaunchOffer>} */
    const o = offerOf(b) || {};
    const cat = modelCatalog(o.models || []);
    const modLib = chosenModelLabel(cat, b.model);
    return autoLaunchRole({
      role: b.role,
      outilLibelle: toolName(b.tool),
      modeleLibelle: modLib,
      repo: b.repo,
      folder: b.folder && b.folder.path,
      subject: created && subject ? subject.value : opts.subject,
    });
  }

  return { offerOf, deprecatedTool, toolLib, knownRecentsRepos, referenceRepo, draftAutoRole };
}

/** @param {PickerContext} ctx */
function createLineEdits(ctx) {
  const { lines } = ctx;

  /** @type {ModelsApi['setLine']} */
  function setLine(line) {
    const l = /** @type {Line} */ (line); // numbered just below
    l.id = ++lineNumber;
    l.error = l.error || null;
    l.approval = l.approval || null;
    l.exhausted = l.exhausted || null;
    l.model = l.model || '';
    l.level = l.level || '';
    l.effort = l.effort || '';
    l.effortKey = l.effortKey || null;
    l.open = !!(l.error || l.approval || l.exhausted);
    lines.push(l);
  }

  /** @type {ModelsApi['withdraw']} */
  function withdraw(id) {
    const i = lines.findIndex((l) => l.id === id);
    if (i < 0) return;
    lines.splice(i, 1);
    ctx.paintAll();
  }

  /** @type {ModelsApi['mark']} */
  function mark(id, error, approval) {
    const l = lines.find((x) => x.id === id);
    if (!l) return;
    l.error = error;
    l.approval = (l.state === 'nouvelle' && approval) || null;
    l.open = !!(l.error || l.approval);
    ctx.paintAll();
  }

  // A launch refused with 409 account_exhausted: the line keeps the server's
  // `why` and offers to launch anyway with confirm_exhausted: true.
  /** @type {ModelsApi['markExhausted']} */
  function markExhausted(id, why) {
    const l = lines.find((x) => x.id === id);
    if (!l) return;
    l.error = why;
    l.exhausted = why;
    l.approval = null;
    l.open = true;
    ctx.paintAll();
  }

  /** @type {ModelsApi['setLines']} */
  function setLines(xs) {
    for (const x of xs) {
      setLine(/** @type {Omit<Line, 'id'>} a line handed back whole by `openNewThread` */ ({
        ...x, role: x.role || '', brief: x.brief || '',
        repo: x.repo || '', folder: x.folder || null, model: x.model || '',
        modelKey: x.modelKey || null, level: x.level || '', effort: x.effort || '', effortKey: x.effortKey || null,
      }));
    }
  }

  return { setLine, withdraw, mark, markExhausted, setLines };
}

/**
 * @param {PickerContext} ctx
 * @returns {ModelsApi}
 */
export function createModels(ctx) {
  const { lines, draft } = ctx;
  const reads = createOfferReads(ctx);
  const { offerOf, toolLib, draftAutoRole } = reads;

  /** @type {ModelsApi['launchBody']} */
  const launchBody = (l) => {
    /** @type {Partial<LaunchOffer>} */
    const o = offerOf(l) || {};
    const roleFinal = draftAutoRole(l);
    return {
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
  };

  function embeddedDraft() {
    if (ctx.teamZone()) return false;
    return includeAutoDraft({ porte: ctx.door, lignesCount: lines.length, brouillon: draft, offres: ctx.offers });
  }

  /** @type {ModelsApi['linesAll']} */
  function linesAll() {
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

  /** @type {ModelsApi['why']} */
  function why(list = linesAll()) {
    for (const l of list) {
      if (l.state !== 'nouvelle') continue;
      const who = tp('cp.new_session', { outil: toolLib(l.tool), machine: l.machine });
      if (!offerOf(l)) return tp('cp.who_no_launch', { qui: who });
      if (!l.folder && !l.repo) return tp('cp.who_pick', { qui: who });
    }
    return '';
  }

  const value = () => launchRequest(linesAll(), { launchBody, autoRole: draftAutoRole });

  /** @type {ModelsApi['modelPicker']} */
  const modelPicker = (l, aria, onChoice) => createModelSelector(
    { offerOf, onChosen: () => ctx.updateFooter() }, l, aria, onChoice);

  return {
    ...reads, ...createLineEdits(ctx), launchBody, embeddedDraft, linesAll, why, value, modelPicker,
  };
}
