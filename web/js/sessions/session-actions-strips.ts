import type { Reply, UiLaunchOfferJSON as ServerLaunchOffer } from '../../../tests/front/types/api.generated.js';
import type { ActionSession, CloseOptions, Strip } from './session-actions-core.ts';
import type { ThreadRow } from './session-actions-pure.ts';
import type { SpawnOffer } from './handoff-pure.ts';
import type { LaunchOffer } from '../participants/agent-address-pure.ts';

import { $, all, api, clear, errorBox, h, navigate, doSessionName, toolName } from '../core/core.ts';
import { errorStatus } from '../core/core-pure.ts';
import { formatLaunchAddress, offerModelSubscription } from '../participants/agent-address-pure.ts';
import { unfilteredPath } from '../core/context-filter-pure.ts';
import { openNewThread } from '../participants/participant-picker.ts';
import { EFFORT_MAX, sortThreadsByRepo, modelCatalog, effortField } from '../machines/machines-pure.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import { renderText } from '../messages/messages.ts';
import { handoffBodyUI, handoffEffect, shortHandoffEffect, batchHandoffEffect, sessionHandoffOffers,
  handoffBatch, handoffResult, handoffNoteThreadsText, isCreditPausedSession } from './handoff-pure.ts';
import { addableThreads, oneToOneThread, refSession } from './session-actions-pure.ts';
import { forgetSessions, strip } from './session-actions-core.ts';
import { exhaustedRefusal } from '../participants/participant-picker-pure.ts';

export type ThreadChoice = { id: number, subject: string };

function confirmButton(b: Strip): HTMLButtonElement {
  return ($('.gs-strip-act .btn:last-child', b) as HTMLButtonElement);
}

function offerExhaustedLaunch(box: Strip, s: ActionSession, body: ReturnType<typeof handoffBodyUI>, o: CloseOptions, why: string) {
  const yes = h('button', { class: 'btn primary small', type: 'button', text: tp('cp.exhausted_launch') });
  box.appendChild(h('div', { class: 'gs-strip-act' },
    h('span', { class: 'gs-status err', role: 'status', text: why }),
    h('span', { class: 'pt-fill' }), yes));
  yes.addEventListener('click', async () => {
    yes.disabled = true;
    try {
      await api('POST', `/api/v3/ui/sessions/${s.id}/handoffs`, { ...body, confirm_exhausted: true });
    } catch (e2) {
      if (errorStatus(e2) !== 401) yes.disabled = false;
      return;
    }
    forgetSessions();
    o.fermer();
    if (o.apres) o.apres();
  });
}

function asAddressOffer(of: ServerLaunchOffer | null): LaunchOffer | null {
  return (of as LaunchOffer | null);
}

function fillToolOptions(toolSel: HTMLSelectElement, initialTool: string, offers: ServerLaunchOffer[]) {
  clear(toolSel);
  const seenOnes: Set<string> = new Set();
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

export function handoffStrip(s: ActionSession, o: CloseOptions): Strip {
  const initialTool = s.tool || s.agent_type || '';
  let offers: ServerLaunchOffer[] = [];
  const toolSel: HTMLSelectElement = h('select', { class: 'gs-field gs-relais-sel', 'aria-label': tp('gs.relay_tool') },
    h('option', { value: initialTool, text: tp('gs.tool_current', { outil: toolName(initialTool) }) }));
  const modelSel: HTMLSelectElement = h('select', { class: 'gs-field gs-relais-sel', 'aria-label': tp('gs.relay_model') },
    h('option', { value: '', text: tp('gs.model_keep') }));
  const selEffort: HTMLSelectElement = h('select', { class: 'gs-field gs-relais-sel', 'aria-label': tp('gs.relay_effort'), hidden: true });
  const inEffort: HTMLInputElement = h('input', { type: 'text', class: 'gs-field gs-relais-effort', maxlength: 40,
    placeholder: tp('gs.effort_ph'), 'aria-label': tp('gs.relay_effort'), hidden: true });
  const choiceZone = h('div', { class: 'gs-cause gs-handoff-choice' },
    toolSel, modelSel, selEffort, inEffort);

  const readEffort = () => (!selEffort.hidden ? selEffort.value : (!inEffort.hidden ? inEffort.value.trim() : ''));
  const currentOffer = () => offers.find((x) => x.tool === toolSel.value) || null;
  const updateText = () => {
    const sp: HTMLElement | null = ($('.gs-strip-title span', b) as HTMLElement | null);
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

  const b: Strip = strip({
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
        const r = (
          await api('POST', `/api/v3/ui/sessions/${s.id}/handoffs`, body)) as Reply<'POST /api/v3/ui/sessions/{session_id}/handoffs'>;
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

  // Handoff is scoped to this session: offers are never filtered by context.
  api('GET', unfilteredPath('/api/v3/ui/launch')).then((d: Reply<'GET /api/v3/ui/launch'>) => {
    // sessionHandoffOffers reads SpawnOffer fields and returns the original ServerLaunchOffer objects.
    offers = (sessionHandoffOffers(
      (d && d.offers) as SpawnOffer[] | null, s) as ServerLaunchOffer[]);
    if (offers.length) fillToolOptions(toolSel, initialTool, offers);
    populateModelAndEffort();
  }).catch(() => {});

  return b;
}

export function batchHandoffStrip(sessions: ActionSession[], o: CloseOptions): Strip {
  const batch = handoffBatch(sessions);
  const pausedCount = batch.parties.filter(isCreditPausedSession).length;
  const noteWait = pausedCount === batch.parties.length ? '' : tp('gs.no_change_for_it');
  const lines = [
    ...batch.parties.map((s) => ({ name: doSessionName(s), effect: shortHandoffEffect(s), mode: 'process' })),
    ...batch.exclues.map((x) => ({ name: doSessionName(x.s), effect: tp('gs.excluded', { raison: x.raison }), mode: 'none' })),
  ];
  return strip({
    titre: tp('gs.handoff_n_title', { n: batch.parties.length, sessions: tn('rev.n_sessions', batch.parties.length) }),
    texte: batchHandoffEffect(batch.parties.length, pausedCount) + noteWait,
    lines, sober: true, disabled: batch.desactive,
    bouton: tp('gs.handoff_n_btn', { n: batch.parties.length }),
    envoyer: async () => {
      const byId: Map<number, ActionSession> = new Map(batch.parties.map((s) => [s.id, s]));
      const r = (
        await api('POST', '/api/v3/ui/sessions/handoffs', { sessions: batch.parties.map((s) => s.id) })) as Reply<'POST /api/v3/ui/sessions/handoffs'>;
      forgetSessions();
      return (r.results || []).map((x) => ({ ...x, name: doSessionName(byId.get(x.session_id) || {}),
        text: handoffResult(x) }));
    },
    fermer: o.fermer, apres: o.apres,
  });
}

export function handoffNoteStrip(s: ActionSession, o: { fermer: () => void }): Strip {
  const body: HTMLElement = h('div', { class: 'msg-body doc-body ss-handoff-note', text: tp('gs.loading_lower') });
  const close: HTMLButtonElement = h('button', { class: 'btn', type: 'button', text: tp('common.close'), onclick: o.fermer });
  const el: Strip = h('div', { class: 'gs-strip confirm', role: 'group', 'aria-label': tp('gs.handoff_note') },
    h('div', { class: 'gs-strip-title' }, h('b', { text: tp('gs.handoff_note_of', { nom: doSessionName(s) }) }),
      s.handoff && s.handoff.successor ? h('span', { text: ` ${tp('rl.taken_over_by', { nom: s.handoff.successor.name })}` }) : null),
    body, h('div', { class: 'gs-strip-act' }, h('span', { class: 'pt-fill' }), close));
  el.focusGeste = () => { el.scrollIntoView({ block: 'nearest' }); close.focus({ preventScroll: true }); };
  // Callers only open the handoff note when s.handoff is present.
  const handoffId = (s.handoff as NonNullable<ActionSession['handoff']>).id;
  api('GET', `/api/v3/ui/handoffs/${handoffId}/handoff-note`).then((r: Reply<'GET /api/v3/ui/handoffs/{handoff_id}/handoff-note'> & { threads?: Array<{ id: number, subject?: string | null }> | null }) => {
    clear(body);
    const threadsSummary = handoffNoteThreadsText(r && r.threads);
    if (threadsSummary) body.appendChild(h('div', { class: 'faint ss-handoff-note-threads', text: threadsSummary }));
    body.append(...(r.body ? renderText(r.body) : [h('span', { class: 'faint', text: tp('gs.note_not_yet') })]));
  }).catch((e) => { if (e.status !== 401) clear(body).appendChild(errorBox(e)); });
  return el;
}

export function renameStrip(s: ActionSession, o: CloseOptions): Strip {
  const ref = s.handle && s.code ? `${s.handle}#${s.code}` : doSessionName(s);
  const field: HTMLInputElement = h('input', { type: 'text', class: 'gs-field', maxlength: 60,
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

export function effortStrip(s: ActionSession, o: CloseOptions): Strip {
  const ref = s.handle && s.code ? `${s.handle}#${s.code}` : doSessionName(s);
  const field: HTMLInputElement = h('input', { type: 'text', class: 'gs-field', maxlength: EFFORT_MAX,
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

async function serverOpenThreads(): Promise<ThreadRow[]> {
  const items: ThreadRow[] = (await all('/api/v3/threads?state=open')).items || [];
  return items;
}

export function threadAAddStrip(s: ActionSession, o: CloseOptions): Strip {
  const ref = refSession(s);
  const list: HTMLElement = h('div', { class: 'gs-choice', role: 'radiogroup', 'aria-label': tp('gs.thread_to_add_aria') },
    h('span', { class: 'faint', text: tp('gs.reading_threads') }));
  let chosen: ThreadChoice | null = null;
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
    const threads: ThreadChoice[] = addableThreads(threadList, s);
    if (!threads.length) {
      clear(list).appendChild(h('span', { class: 'faint', text: tp('gs.no_other_thread') }));
      return;
    }
    const sortedOnes: { thread: ThreadChoice, sameRepo: boolean }[] = sortThreadsByRepo(threads, s.repo);
    clear(list).append(...sortedOnes.map(({ thread: f, sameRepo }, i) => {
      const preselected = i === 0;
      const radio: HTMLInputElement = h('input', { type: 'radio', name: `gs-fil-${s.id}`, value: String(f.id), checked: preselected });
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

export async function openThreadWith(s: ActionSession): Promise<void> {
  let existing: ThreadRow | null = null;
  try {
    // oneToOneThread expects handle string; unaddressed rows pass null/undefined as-is.
    existing = oneToOneThread(await serverOpenThreads(), (s.handle as string), s.code);
  }
  catch (e) { if (errorStatus(e) === 401) return; }
  if (existing) { navigate(`/threads/${existing.id}`); return; }
  const ref = refSession(s) || s.handle;
  openNewThread({
    initialSubject: tp('gs.me_and', { nom: doSessionName(s) }),
    initialRepo: s.repo && s.repo !== 'aucun' ? s.repo : '',
    initialMachine: s.machine || '',
    initialDoor: 'sessions',
    lines: ref ? [{ state: 'existante', ref, c: s }] : null,
  });
}
