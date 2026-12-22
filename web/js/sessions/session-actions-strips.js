/*
 * Odea v2 — session-actions-strips.js:
 * Session action strips (single & batch handoff, handoff note viewer, rename, change
 * reasoning effort, add to an open thread) and 1:1 thread opener (`openThreadWith`).
 *
 * Native ES module, no build tool; re-exported by `session-actions.js`.
 */

/** @template {keyof import('../../../tests/front/types/api.generated.js').Routes} R @typedef {import('../../../tests/front/types/api.generated.js').Reply<R>} Reply */
/** @typedef {import('./session-actions-core.js').ActionSession} ActionSession */
/** @typedef {import('./session-actions-core.js').Strip} Strip */
/** @typedef {import('./session-actions-core.js').StripResult} StripResult */
/** @typedef {import('./session-actions-core.js').CloseOptions} CloseOptions */
/** @typedef {import('./session-actions-pure.js').ThreadRow} ThreadRow */
/** @typedef {import('./handoff-pure.js').SpawnOffer} SpawnOffer */
/** @typedef {import('../participants/agent-address-pure.js').LaunchOffer} LaunchOffer */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiLaunchOfferJSON} ServerLaunchOffer */

import { $, all, api, clear, errorBox, h, navigate, doSessionName, toolName } from '../core/core.js';
import { formatLaunchAddress, offerModelSubscription } from '../participants/agent-address-pure.js';
import { unfilteredPath } from '../core/context-filter-pure.js';
import { openNewThread } from '../participants/participant-picker.js';
import { EFFORT_MAX, sortThreadsByRepo, modelCatalog, effortField } from '../machines/machines-pure.js';
import { tn, tp } from '../i18n/i18n-pure.js';
import { renderText } from '../messages/messages.js';
import { handoffBodyUI, handoffEffect, shortHandoffEffect, batchHandoffEffect, sessionHandoffOffers,
  handoffBatch, handoffResult, handoffNoteThreadsText } from './handoff-pure.js';
import { addableThreads, oneToOneThread, refSession } from './session-actions-pure.js';
import { forgetSessions, strip } from './session-actions-core.js';
import { exhaustedRefusal } from '../participants/participant-picker-models.js';

/** @typedef {{ id: number, subject: string }} ThreadChoice */

/**
 * The confirm button of a strip: the last `.btn` of its action row.
 * @param {Strip} b
 * @returns {HTMLButtonElement}
 */
function confirmButton(b) {
  return /** @type {HTMLButtonElement} */ ($('.gs-strip-act .btn:last-child', b)); // the row's last `.btn` is the confirm button
}

/**
 * After a refused hand-off of an exhausted account: a button under the refusal to hand off
 * anyway (`confirm_exhausted`). Its failure keeps the button; its success closes the strip.
 * @param {Strip} box the strip the button goes into
 * @param {ActionSession} s
 * @param {ReturnType<typeof handoffBodyUI>} body the body already refused
 * @param {CloseOptions} o
 * @param {string} why the server's reason, shown above the button
 */
function offerExhaustedLaunch(box, s, body, o, why) {
  const yes = h('button', { class: 'btn primary small', type: 'button', text: tp('cp.exhausted_launch') });
  box.appendChild(h('div', { class: 'gs-strip-act' },
    h('span', { class: 'gs-status err', role: 'status', text: why }),
    h('span', { class: 'pt-fill' }), yes));
  yes.addEventListener('click', async () => {
    yes.disabled = true;
    try {
      await api('POST', `/api/v3/ui/sessions/${s.id}/handoffs`, { ...body, confirm_exhausted: true });
    } catch (e2) {
      if (e2 && e2.status !== 401) yes.disabled = false;
      return;
    }
    forgetSessions();
    o.fermer();
    if (o.apres) o.apres();
  });
}

/**
 * The offer as the address readers type it: they read `machine`, `tool`, `provider` and
 * `accounts`, a subset of the server's offer (its `accounts` carry more fields).
 * @param {ServerLaunchOffer | null} of
 * @returns {LaunchOffer | null}
 */
function asAddressOffer(of) {
  return /** @type {LaunchOffer | null} */ (of);
}

/**
 * Fills the tool selector: the session's own tool first, then each offered tool once.
 * @param {HTMLSelectElement} toolSel
 * @param {string} initialTool
 * @param {ServerLaunchOffer[]} offers
 */
function fillToolOptions(toolSel, initialTool, offers) {
  clear(toolSel);
  /** @type {Set<string>} */
  const seenOnes = new Set();
  if (initialTool) {
    seenOnes.add(initialTool);
    toolSel.appendChild(h('option', { value: initialTool, text: tp('gs.tool_current', { outil: toolName(initialTool) }) }));
  }
  for (const of of offers) {
    if (seenOnes.has(of.tool)) continue;
    seenOnes.add(of.tool);
    toolSel.appendChild(h('option', { value: of.tool, text: toolName(of.tool) }));
  }
  toolSel.value = initialTool;
}

/**
 * The "hand off" strip (optional choice of tool, model and effort on the same machine): the
 * real effect, said before sending; the result is the server's sentence.
 * @param {ActionSession} s
 * @param {CloseOptions} o
 * @returns {Strip}
 */
export function handoffStrip(s, o) {
  const initialTool = s.tool || s.agent_type || '';
  /** @type {ServerLaunchOffer[]} */
  let offers = [];
  /** @type {HTMLSelectElement} */
  const toolSel = h('select', { class: 'gs-field gs-relais-sel', 'aria-label': tp('gs.relay_tool') },
    h('option', { value: initialTool, text: tp('gs.tool_current', { outil: toolName(initialTool) }) }));
  /** @type {HTMLSelectElement} */
  const modelSel = h('select', { class: 'gs-field gs-relais-sel', 'aria-label': tp('gs.relay_model') },
    h('option', { value: '', text: tp('gs.model_keep') }));
  /** @type {HTMLSelectElement} */
  const selEffort = h('select', { class: 'gs-field gs-relais-sel', 'aria-label': tp('gs.relay_effort'), hidden: true });
  /** @type {HTMLInputElement} */
  const inEffort = h('input', { type: 'text', class: 'gs-field gs-relais-effort', maxlength: 40,
    placeholder: tp('gs.effort_ph'), 'aria-label': tp('gs.relay_effort'), hidden: true });
  const choiceZone = h('div', { class: 'gs-cause gs-handoff-choice' },
    toolSel, modelSel, selEffort, inEffort);

  const readEffort = () => (!selEffort.hidden ? selEffort.value : (!inEffort.hidden ? inEffort.value.trim() : ''));
  const currentOffer = () => offers.find((x) => x.tool === toolSel.value) || null;
  const updateText = () => {
    const sp = /** @type {HTMLElement | null} */ ($('.gs-strip-title span', b)); // a title's span
    if (!sp) return;
    const targetTool = toolSel.value || initialTool;
    const of = currentOffer();
    const quad = of ? formatLaunchAddress(asAddressOffer(of), modelSel.value) : '';
    const effect = handoffEffect(
      { ...s, tool: toolName(initialTool) },
      { outilNom: toolName(targetTool), modele: modelSel.value, effort: readEffort() },
    );
    sp.textContent = ' ' + (quad ? `${effect} (${quad})` : effect);
  };
  const populateModelAndEffort = () => {
    const sameTool = (toolSel.value || initialTool) === initialTool;
    const of = currentOffer();
    clear(modelSel).appendChild(h('option', {
      value: '',
      text: sameTool ? tp('gs.model_keep') : tp('gs.model_default_tool'),
    }));
    const cat = modelCatalog((of && of.models) || []);
    const multiAcc = !!(of && (of.accounts || []).length > 1);
    for (const m of cat) {
      const sub = multiAcc ? offerModelSubscription(asAddressOffer(of), m.id) : '';
      modelSel.appendChild(h('option', { value: m.id, text: sub ? `${m.label || m.id} · ${sub}` : (m.label || m.id) }));
    }
    if (cat.length) {
      modelSel.appendChild(h('option', { value: '__outil__', text: tp('gs.model_tool_default') }));
    }
    const thisValue = of ? effortField(of) : null;
    if (thisValue && thisValue.genre === 'liste') {
      clear(selEffort).appendChild(h('option', {
        value: '',
        text: sameTool ? tp('gs.effort_keep') : tp('gs.effort_default'),
      }));
      for (const level of thisValue.options) selEffort.appendChild(h('option', { value: level, text: tp('gs.effort_x', { niv: level }) }));
      selEffort.hidden = false;
      inEffort.hidden = true;
      inEffort.value = '';
    } else if (thisValue && thisValue.genre === 'libre') {
      selEffort.hidden = true;
      selEffort.value = '';
      inEffort.hidden = false;
      inEffort.value = '';
    } else {
      selEffort.hidden = true;
      selEffort.value = '';
      inEffort.hidden = true;
      inEffort.value = '';
    }
    updateText();
  };
  toolSel.addEventListener('change', populateModelAndEffort);
  modelSel.addEventListener('change', updateText);
  selEffort.addEventListener('change', updateText);
  inEffort.addEventListener('input', updateText);

  /** @type {Strip} */
  const b = strip({
    titre: tp('gs.handoff_title', { nom: doSessionName(s) }),
    texte: handoffEffect({ ...s, tool: toolName(initialTool) }),
    champ: choiceZone,
    bouton: tp('gs.handoff_btn'),
    envoyer: async () => {
      const body = handoffBodyUI({
        outilInitial: initialTool,
        outil: toolSel.value,
        modele: modelSel.value,
        effort: readEffort(),
      });
      try {
        const r = /** @type {Reply<'POST /api/v3/ui/sessions/{session_id}/handoffs'>} */ (
          await api('POST', `/api/v3/ui/sessions/${s.id}/handoffs`, body));
        forgetSessions();
        return r.line || tp('gs.handoff_requested_dot');
      } catch (e) {
        // 409 account_exhausted: offer to hand off anyway (confirm_exhausted).
        const ex = exhaustedRefusal(e);
        if (ex && b) offerExhaustedLaunch(b, s, body, o, ex.why);
        throw e;
      }
    },
    fermer: o.fermer, apres: o.apres,
  });

  // A handoff is an action on this session: its offers are never filtered.
  api('GET', unfilteredPath('/api/v3/ui/launch')).then((/** @type {Reply<'GET /api/v3/ui/launch'>} */ d) => {
    // sessionHandoffOffers types its offers as SpawnOffer (the fields it reads) and returns a
    // subset of the objects it receives: the launch offers come back unchanged.
    offers = /** @type {ServerLaunchOffer[]} */ (sessionHandoffOffers(
      /** @type {SpawnOffer[] | null} */ (d && d.offers), s));
    if (offers.length) fillToolOptions(toolSel, initialTool, offers);
    populateModelAndEffort();
  }).catch(() => {});

  return b;
}

/**
 * The "hand off" strip of a selection: the effect said before sending, then the report per
 * session (`POST /v3/ui/sessions/handoffs`). `o`: `{fermer, apres}`.
 * @param {ActionSession[]} sessions
 * @param {CloseOptions} o
 * @returns {Strip}
 */
export function batchHandoffStrip(sessions, o) {
  const batch = handoffBatch(sessions);
  const lines = [
    ...batch.parties.map((s) => ({ name: doSessionName(s), effect: shortHandoffEffect(s), mode: 'process' })),
    ...batch.exclues.map((x) => ({ name: doSessionName(x.s), effect: tp('gs.excluded', { raison: x.raison }), mode: 'none' })),
  ];
  return strip({
    titre: tp('gs.handoff_n_title', { n: batch.parties.length, sessions: tn('rev.n_sessions', batch.parties.length) }),
    texte: batchHandoffEffect(batch.parties.length) + tp('gs.no_change_for_it'),
    lines, sober: true, disabled: batch.desactive,
    bouton: tp('gs.handoff_n_btn', { n: batch.parties.length }),
    envoyer: async () => {
      /** @type {Map<number, ActionSession>} */
      const byId = new Map(batch.parties.map((s) => [s.id, s]));
      const r = /** @type {Reply<'POST /api/v3/ui/sessions/handoffs'>} */ (
        await api('POST', '/api/v3/ui/sessions/handoffs', { sessions: batch.parties.map((s) => s.id) }));
      forgetSessions();
      return (r.results || []).map((x) => ({ ...x, name: doSessionName(byId.get(x.session_id) || {}),
        text: handoffResult(x) }));
    },
    fermer: o.fermer, apres: o.apres,
  });
}

/**
 * The handoff note of a relay, rendered as Markdown, read on demand. `o`: `{fermer}`.
 * @param {ActionSession} s
 * @param {{ fermer: () => void }} o
 * @returns {Strip}
 */
export function handoffNoteStrip(s, o) {
  /** @type {HTMLElement} */
  const body = h('div', { class: 'msg-body doc-body ss-handoff-note', text: tp('gs.loading_lower') });
  /** @type {HTMLButtonElement} */
  const close = h('button', { class: 'btn', type: 'button', text: tp('common.close'), onclick: o.fermer });
  /** @type {Strip} */
  const el = h('div', { class: 'gs-strip confirm', role: 'group', 'aria-label': tp('gs.handoff_note') },
    h('div', { class: 'gs-strip-title' }, h('b', { text: tp('gs.handoff_note_of', { nom: doSessionName(s) }) }),
      s.handoff && s.handoff.successor ? h('span', { text: ` ${tp('rl.taken_over_by', { nom: s.handoff.successor.name })}` }) : null),
    body, h('div', { class: 'gs-strip-act' }, h('span', { class: 'pt-fill' }), close));
  el.focusGeste = () => { el.scrollIntoView({ block: 'nearest' }); close.focus({ preventScroll: true }); };
  // The callers open the note for a session that has a handoff.
  const handoffId = /** @type {NonNullable<ActionSession['handoff']>} */ (s.handoff).id;
  api('GET', `/api/v3/ui/handoffs/${handoffId}/handoff-note`).then((/** @type {Reply<'GET /api/v3/ui/handoffs/{handoff_id}/handoff-note'> & { threads?: Array<{ id: number, subject?: string | null }> | null }} */ r) => {
    clear(body);
    const threadsSummary = handoffNoteThreadsText(r && r.threads);
    if (threadsSummary) body.appendChild(h('div', { class: 'faint ss-handoff-note-threads', text: threadsSummary }));
    body.append(...(r.body ? renderText(r.body) : [h('span', { class: 'faint', text: tp('gs.note_not_yet') })]));
  }).catch((e) => { if (e.status !== 401) clear(body).appendChild(errorBox(e)); });
  return el;
}

/**
 * The "rename the session" strip: a field, one line, 60 characters.
 * @param {ActionSession} s
 * @param {CloseOptions} o
 * @returns {Strip}
 */
export function renameStrip(s, o) {
  const ref = s.handle && s.code ? `${s.handle}#${s.code}` : doSessionName(s);
  /** @type {HTMLInputElement} */
  const field = h('input', { type: 'text', class: 'gs-field', maxlength: 60,
    value: s.role || s.session_role || '', placeholder: tp('gs.name_ph'),
    'aria-label': tp('gs.new_name_of', { ref }) });
  const b = strip({
    titre: tp('gs.rename_title', { nom: doSessionName(s) }), texte: tp('gs.rename_text'),
    champ: field, bouton: tp('gs.rename_btn'),
    envoyer: async () => {
      const roleName = field.value.trim();
      if (!roleName) throw new Error(tp('gs.err_name'));
      await api('POST', `/api/v3/ui/sessions/${s.id}/role`, { role: roleName });
      forgetSessions();
      return null;
    },
    fermer: o.fermer, apres: o.apres,
  });
  field.addEventListener('keydown', (ev) => { if (ev.key === 'Enter') confirmButton(b).click(); });
  return b;
}

/**
 * The "change effort" strip: prefilled with the current level, taken at the NEXT TURN.
 * `o`: `{fermer, apres}`.
 * @param {ActionSession} s
 * @param {CloseOptions} o
 * @returns {Strip}
 */
export function effortStrip(s, o) {
  const ref = s.handle && s.code ? `${s.handle}#${s.code}` : doSessionName(s);
  /** @type {HTMLInputElement} */
  const field = h('input', { type: 'text', class: 'gs-field', maxlength: EFFORT_MAX,
    value: (s.effort && s.effort.level) || '', placeholder: tp('gs.effort_level_ph'),
    'aria-label': tp('gs.new_effort_of', { ref }) });
  const b = strip({
    titre: tp('gs.change_effort_title', { nom: doSessionName(s) }),
    texte: tp('gs.change_effort_text'),
    champ: field, bouton: tp('gs.change_effort_btn'),
    envoyer: async () => {
      const tier = field.value.trim();
      if (!tier) throw new Error(tp('gs.err_effort'));
      await api('POST', `/api/v3/ui/sessions/${s.id}/effort`, { reasoning: tier });
      forgetSessions();
      return tp('gs.effort_requested', { niveau: tp('ev.quoted', { texte: tier }) });
    },
    fermer: o.fermer, apres: o.apres,
  });
  field.addEventListener('keydown', (ev) => { if (ev.key === 'Enter') confirmButton(b).click(); });
  return b;
}

// -- add to a thread, open a thread with it -----------------------------------------------

/**
 * The open threads of the server (`GET /api/v3/threads?state=open`).
 * @returns {Promise<ThreadRow[]>}
 */
async function serverOpenThreads() {
  /** @type {ThreadRow[]} */
  const items = (await all('/api/v3/threads?state=open')).items || [];
  return items;
}

/**
 * The "Add to a thread..." strip: open threads where the session is not yet a participant.
 * `o`: `{fermer, apres}`.
 * @param {ActionSession} s
 * @param {CloseOptions} o
 * @returns {Strip}
 */
export function threadAAddStrip(s, o) {
  const ref = refSession(s);
  /** @type {HTMLElement} */
  const list = h('div', { class: 'gs-choice', role: 'radiogroup', 'aria-label': tp('gs.thread_to_add_aria') },
    h('span', { class: 'faint', text: tp('gs.reading_threads') }));
  /** @type {ThreadChoice | null} */
  let chosen = null;
  const b = strip({
    titre: tp('gs.add_title', { nom: doSessionName(s) }),
    texte: tp('gs.add_text'),
    champ: list, bouton: tp('gs.add_to_thread_btn'), disabled: true,
    envoyer: async () => {
      if (!chosen) throw new Error(tp('gs.err_thread'));
      await api('POST', `/api/v3/ui/threads/${chosen.id}/participants`, { participant: ref, history: true });
      forgetSessions();
      return tp('gs.added_to', { sujet: tp('ev.quoted', { texte: chosen.subject }) });
    },
    fermer: o.fermer, apres: o.apres,
  });
  const go = confirmButton(b);
  serverOpenThreads().then((threadList) => {
    /** @type {ThreadChoice[]} */
    const threads = addableThreads(threadList, s);
    if (!threads.length) {
      clear(list).appendChild(h('span', { class: 'faint', text: tp('gs.no_other_thread') }));
      return;
    }
    /** @type {{ fil: ThreadChoice, memeDepot: boolean }[]} */
    const sortedOnes = sortThreadsByRepo(threads, s.repo);
    clear(list).append(...sortedOnes.map(({ fil: f, memeDepot: sameRepo }, i) => {
      const preselected = i === 0;
      /** @type {HTMLInputElement} */
      const radio = h('input', { type: 'radio', name: `gs-fil-${s.id}`, value: String(f.id), checked: preselected });
      if (preselected) { chosen = f; go.disabled = false; }
      radio.addEventListener('change', () => { chosen = f; go.disabled = false; });
      return h('label', { class: 'gs-choice-l' }, radio,
        h('span', { class: 'gs-choice-t', text: f.subject || tp('ev.thread_n', { n: f.id }) }),
        sameRepo ? h('span', { class: 'gs-choice-badge', text: s.repo }) : null,
        h('span', { class: 'faint', text: `#${f.id}` }));
    }));
  }).catch((e) => { if (e.status !== 401) clear(list).appendChild(errorBox(e)); });
  return b;
}

/**
 * "Open a thread with it..." outside the Network view: goes to the open 1:1 thread if one
 * exists, otherwise opens the unified "New thread" modal prefilled with the session.
 * @param {ActionSession} s
 * @returns {Promise<void>}
 */
export async function openThreadWith(s) {
  /** @type {ThreadRow | null} */
  let existing = null;
  try {
    // `oneToOneThread` types `handle` as a string; a row without one is passed as is (reported).
    existing = oneToOneThread(await serverOpenThreads(), /** @type {string} */ (s.handle), s.code);
  }
  catch (e) { if (e.status === 401) return; }
  if (existing) { navigate(`/threads/${existing.id}`); return; }
  const ref = refSession(s) || s.handle;
  openNewThread({
    sujetInitial: tp('gs.me_and', { nom: doSessionName(s) }),
    depotInitial: s.repo && s.repo !== 'aucun' ? s.repo : '',
    machineInitiale: s.machine || '',
    porteInitiale: 'sessions',
    lignes: ref ? [{ etat: 'existante', ref, c: s }] : null,
  });
}
