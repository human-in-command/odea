/*
 * Odea v2 — participant-picker-launch.js: the configurator of one launch in the
 * participant picker modal (see participant-picker.js). Owns the "Spawn an agent" tab:
 * project then machine choice, arbitration levels (the source of truth of a spawn), the
 * manual tool/model override, role and brief fields.
 * Native ES module, no build tool; wired through the shared context object.
 */

/** @typedef {ReturnType<typeof modelSelectionRoleCards>[number] & { effort?: string, explication?: string }} LevelCard */
/** @typedef {import('./participant-picker.js').PickerContext} PickerContext */

/**
 * The controls of the "Spawn" door, built by `createLaunch` and put on the context.
 * @typedef {object} LaunchControls
 * @property {HTMLElement} toolsGrid
 * @property {HTMLElement} zoneEffortPills
 * @property {HTMLInputElement} roleIn
 * @property {HTMLElement} quickRoles
 * @property {HTMLTextAreaElement} brief
 * @property {HTMLElement & { refresh?: () => void }} briefWarning
 * @property {import('./participant-picker-model-select.js').ModelSelector} bModelSel
 * @property {HTMLInputElement} qEffort
 * @property {HTMLElement} note
 * @property {HTMLButtonElement} addOther
 * @property {HTMLElement} modelDescEl
 * @property {HTMLElement} arbitrationBlock
 */

/**
 * What `createLaunch` adds to the context.
 * @typedef {object} LaunchApi
 * @property {(name: string) => void} chooseProject
 * @property {(m: string) => void} chooseMachine
 * @property {() => void} ensureToolValid
 * @property {(o: string) => void} chooseTool
 * @property {() => void} updatePlaceUi
 * @property {() => void} updateToolsGrid
 * @property {() => void} updateEffortUi
 * @property {() => void} updateDescriptionModel
 * @property {() => void} updatePlaceholderRole
 * @property {() => void} updateNote
 * @property {() => void} updateArbitrationUi
 * @property {() => void} updateSteps
 */
import { tp } from '../i18n/i18n-pure.js';
import { h } from '../core/core.js';
import { lengthWarning } from '../composer/composer.js';
import {
  completeDraft, connectedMachines, defaultToolChoice, folderApproval, machineForRepo, machineForTool,
  machineRepos, offeredTools, toolOrder,
} from '../machines/machines-pure.js';
import { modelSelectionRoleCards } from './model-selection-pure.js';
import {
  detailOf, renderArbitrationUi, renderDescriptionModel, renderEffortUi, renderNote, renderPlaceUi, renderToolsGrid,
} from './participant-picker-launch-ui.js';

const quickRolesNames = () => [tp('cp.role_reviewer'), tp('cp.role_coder'), 'Architecture', 'UX / UI'];

/** @param {PickerContext} ctx @param {() => void} onModelPick */
function buildLaunchControls(ctx, onModelPick) {
  const { draft, created } = ctx;
  const toolsGrid = h('div', { class: 'fp-tools-grid', role: 'listbox', 'aria-label': tp('cp.tools') });
  const zoneEffortPills = h('div', { class: 'fp-effort-col' });
  const roleIn = h('input', {
    type: 'text', class: 'ppl-add-sel fp-role', maxlength: 60,
    placeholder: tp('cp.auto_opt'), 'aria-label': tp('cp.role_aria'),
  });
  const quickRoles = h('div', { class: 'fp-roles-quick' },
    quickRolesNames().map((r) => h('button', {
      type: 'button', class: 'fp-role-chip', text: `+ ${r}`,
      onclick: () => {
        draft.role = r; draft.touched = true; roleIn.value = r;
        ctx.updateSentenceAndFooter(); roleIn.focus();
      },
    })));
  const brief = h('textarea', {
    class: 'ppl-add-sel lc-brief', rows: 2,
    placeholder: created ? tp('cp.brief_aria') : tp('cp.brief_ph'),
    'aria-label': tp('cp.brief'),
  });
  const briefWarning = lengthWarning(brief);
  const bModelSel = ctx.modelPicker(draft, tp('cp.session_model'), onModelPick);
  const qEffort = h('input', {
    type: 'text', class: 'ppl-add-sel cp-effort', maxlength: 40, placeholder: tp('cp.effort_ph'),
    hidden: true, autocomplete: 'off', spellcheck: 'false', 'aria-label': tp('cp.effort_session'),
  });
  const note = h('div', { class: 'fp-note', role: 'note' });
  const addOther = h('button', {
    type: 'button', class: 'fp-batch-btn', text: tp('cp.batch'), title: tp('cp.batch_tip'),
  });
  const modelDescEl = h('div', { class: 'fp-model-desc', hidden: true });
  const arbitrationBlock = h('div', { class: 'fp-arb-block', hidden: true });
  Object.assign(ctx, {
    toolsGrid, zoneEffortPills, roleIn, quickRoles, brief, briefWarning, bModelSel, qEffort,
    note, addOther, modelDescEl, arbitrationBlock,
  });
}

/** @param {PickerContext} ctx */
function createLaunchSelection(ctx) {
  const { draft, opts, created } = ctx;

  /** @returns {boolean | null} */
  const draftNeedsApproval = () => {
    const o = ctx.offerOf(draft);
    if (!o) return false;
    // A repository of the launch offer carries no approval flag: only a folder browsed on the machine can need one.
    return draft.folder ? folderApproval(draft.folder.path, detailOf(o), draft.folder) : false;
  };

  /** @param {string} name */
  function chooseProject(name) {
    draft.repo = name;
    draft.folder = null;
    draft.touched = true;
    const prefMach = (ctx.inheritedPlace && ctx.inheritedPlace.machine) || opts.initialMachine || '';
    const m = machineForRepo(ctx.offers, name, draft.machine, prefMach);
    if (m && m !== draft.machine) draft.machine = m;
    ensureToolValid();
    if (!created && name) ctx.choosePlaceOpen = false;
    ctx.paintAll();
  }

  /** @param {string} m */
  function chooseMachine(m) {
    if (m === draft.machine) return;
    draft.machine = m;
    draft.touched = true;
    const repos = /** @type {{ nom: string }[]} */ (machineRepos(ctx.offers, m));
    if (draft.repo && !repos.some((d) => d.nom === draft.repo)) draft.repo = '';
    ensureToolValid();
    ctx.paintAll();
  }

  function ensureToolValid() {
    // A chosen arbitration level is the source of truth: it carries its own tool + model,
    // so a project or machine change re-resolves it instead of wiping the selection — but
    // its tool must exist on the fixed machine, else completeDraft would never hold.
    if (draft.level) {
      const c = levelCardOf(draft.level);
      const onMachine = !!(c && c.disponible && (!draft.machine
        || ctx.offers.some((o) => o.machine === draft.machine && o.tool === c.outil)));
      if (onMachine) {
        if (c.outil !== draft.tool || c.modeleId !== draft.model
          || (c.effort || '') !== (draft.effort || '')) applyLevelCard(c);
        return;
      }
      draft.level = ''; // the level no longer resolves on this machine: default tool back
    }
    const prop = offeredTools({
      outils: ctx.byName.outils, indispos: ctx.unavailableOnes,
      machine: draft.machine, sansLieu: !draft.machine,
    });
    const ord = toolOrder(prop.lancables,
      draft.machine ? ctx.toolsRefs.filter((o) => o.machine === draft.machine) : ctx.toolsRefs);
    const chosen = defaultToolChoice(ord, {
      deprecies: new Set(ord.filter((/** @type {string} */ o) => ctx.deprecatedTool(o))),
      garder: draft.tool,
    }) || '';
    if (chosen !== draft.tool) {
      draft.tool = chosen;
      draft.model = '';
      draft.modelKey = null;
      draft.level = '';
      draft.effort = '';
      draft.effortKey = null;
    }
  }

  /** @param {string} slug @returns {LevelCard | null} */
  function levelCardOf(slug) {
    if (!slug || !ctx.arbitrationView) return null;
    return modelSelectionRoleCards(ctx.arbitrationView, ctx.offers, draft.machine)
      .find((c) => c.slug === slug) || null;
  }

  /** @param {LevelCard} c */
  function applyLevelCard(c) {
    const repoMachines = draft.repo
      ? ((ctx.byName.depots.find((d) => d.nom === draft.repo) || { machines: [] }).machines || [])
      : connectedMachines(ctx.offers);
    const m = machineForTool(repoMachines, ctx.byName.outils, c.outil, draft.machine);
    if (m && m !== draft.machine) draft.machine = m;
    draft.tool = c.outil || draft.tool;
    draft.model = c.modeleId || '';
    draft.modelKey = null;
    draft.level = c.slug || '';
    draft.effort = c.effort || '';
    draft.effortKey = null;
    draft.touched = true;
  }

  /** @param {string} o */
  function chooseTool(o) {
    if (o === draft.tool) return;
    const repoMachines = draft.repo
      ? ((ctx.byName.depots.find((d) => d.nom === draft.repo) || { machines: [] }).machines || [])
      : connectedMachines(ctx.offers);
    const m = machineForTool(repoMachines, ctx.byName.outils, o, draft.machine);
    if (m && m !== draft.machine) draft.machine = m;
    draft.tool = o;
    draft.touched = true;
    draft.model = ''; draft.modelKey = null; draft.level = ''; draft.effort = ''; draft.effortKey = null;
    ctx.paintAll();
  }

  return { draftNeedsApproval, chooseProject, chooseMachine, ensureToolValid, applyLevelCard, chooseTool };
}

/** @param {PickerContext} ctx */
function appendDraftLine(ctx) {
  const { draft, roleIn, brief, briefWarning } = ctx;
  if (!completeDraft(draft, ctx.offers)) return;
  ctx.setLine({
    state: 'nouvelle',
    machine: draft.machine,
    tool: draft.tool,
    repo: draft.repo,
    folder: draft.folder,
    role: ctx.draftAutoRole(draft),
    brief: draft.brief,
    model: draft.model,
    modelKey: draft.modelKey,
    level: draft.level,
    effort: draft.effort,
    effortKey: draft.effortKey,
  });
  draft.role = ''; draft.brief = ''; draft.touched = false;
  roleIn.value = '';
  brief.value = '';
  if (briefWarning.refresh) briefWarning.refresh();
  ctx.paintAll();
}

/**
 * @param {PickerContext} ctx
 * @returns {LaunchApi}
 */
export function createLaunch(ctx) {
  const { draft } = ctx;
  /** @type {ReturnType<typeof createLaunchSelection>} set below, before any use */
  let selection;
  const updatePlaceUi = () => renderPlaceUi(ctx, selection.chooseProject);
  const updateToolsGrid = () => renderToolsGrid(ctx);
  const updateDescriptionModel = () => renderDescriptionModel(ctx);
  const updatePlaceholderRole = () => {
    ctx.roleIn.placeholder = tp('cp.auto_role', { auto: ctx.draftAutoRole(draft) });
  };
  const updateNote = () => renderNote(ctx, selection.draftNeedsApproval);
  const updateArbitrationUi = () => renderArbitrationUi(ctx, selection.applyLevelCard);
  const onModelEffortChange = () => {
    updateEffortUi(); updatePlaceholderRole(); updateToolsGrid(); updateArbitrationUi();
  };
  const updateEffortUi = () => renderEffortUi(ctx, onModelEffortChange);

  buildLaunchControls(ctx, () => {
    draft.level = ''; draft.touched = true;
    onModelEffortChange();
  });
  selection = createLaunchSelection(ctx);

  function updateSteps() {
    if (ctx.updateFirstFold) ctx.updateFirstFold();
    selection.ensureToolValid();
    updatePlaceUi();
    updateArbitrationUi();
    updateToolsGrid();
    ctx.bModelSel.maj();
    updateEffortUi();
    updateDescriptionModel();
    updatePlaceholderRole();
    updateNote();
    ctx.addOther.disabled = !completeDraft(draft, ctx.offers);
  }

  ctx.addOther.addEventListener('click', () => appendDraftLine(ctx));

  return {
    chooseProject: selection.chooseProject,
    chooseMachine: selection.chooseMachine,
    ensureToolValid: selection.ensureToolValid,
    chooseTool: selection.chooseTool,
    updatePlaceUi,
    updateToolsGrid,
    updateEffortUi,
    updateDescriptionModel,
    updatePlaceholderRole,
    updateNote,
    updateArbitrationUi,
    updateSteps,
  };
}
