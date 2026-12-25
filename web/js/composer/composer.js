
import { tp } from '../i18n/i18n-pure.js';
import { formatInteger } from '../core/formats-pure.js';
import { MESSAGE_MAX, messageLength } from './message-length-pure.js';
import { all, api, clear, h, HUMAN_TYPE, humanAgent, doSessionName } from '../core/core.js';
import { bindDialog } from '../core/dialog.js';
import { presetBus } from './shortcuts-pure.js';
import { insertAtCursor } from '../messages/reactions-pure.js';
import { emojisPickerEl } from '../messages/reactions.js';
import { t as tr } from '../i18n/i18n.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').UiPreset} Preset */
/** @typedef {import('../../../tests/front/types/api.generated.js').MessagingThreadDetailParticipantResponse} Participant */
/** @typedef {number | string} Id a thread number, as a route takes it */
/** @template {keyof import('../../../tests/front/types/api.generated.js').Routes} R @typedef {import('../../../tests/front/types/api.generated.js').Reply<R>} Reply */

/**
 * @typedef {HTMLDivElement & {refresh: () => void}} LengthWarning
 */
/**
 * @param {HTMLTextAreaElement | HTMLInputElement} ta
 * @returns {LengthWarning}
 */
export function lengthWarning(ta) {
  const w = /** @type {LengthWarning} */ (/** @type {unknown} */ (
    h('div', { class: 'cmp-too-many', role: 'status' })));
  const update = () => {
    const n = messageLength(ta.value);
    w.textContent = n > MESSAGE_MAX
      ? tp('saisie.too_long', { n: formatInteger(n), max: formatInteger(MESSAGE_MAX) })
      : '';
  };
  ta.addEventListener('input', update);
  w.refresh = update;
  update();
  return w;
}

// Lazy-load agent targets on first click; For You cards omit participants.
const FOR_STORE = 'odea.pour.';
/** @type {Map<Id, Promise<Participant[]>>} thread_id -> promise of the agent participants */
export const forAgents = new Map();

/** @param {Id} tid */
function forRead(tid) {
  try { return localStorage.getItem(FOR_STORE + tid) || ''; } catch (e) { return ''; }
}
/** @param {Id} tid @param {string} handle */
function forSet(tid, handle) {
  try {
    if (handle) localStorage.setItem(FOR_STORE + tid, handle);
    else localStorage.removeItem(FOR_STORE + tid);
  } catch (e) { /* storage refused */ }
}

// Exclude human and ended sessions; keep legacy whole-agent rows.
/**
 * @template {(Partial<Pick<Participant, 'agent_type' | 'session_ended_at'>> | null | undefined)[]
 *   | null | undefined} L
 * @param {L} shares
 * @returns {NonNullable<L>} the same kind of list: a screen keeps its own participant type
 */
export function forTargets(shares) {
  /** @type {(Partial<Pick<Participant, 'agent_type' | 'session_ended_at'>> | null | undefined)[]} */
  const list = shares || [];
  const kept = list.filter((x) => x && x.agent_type !== HUMAN_TYPE && !x.session_ended_at);
  return /** @type {NonNullable<L>} `filter` keeps the elements of `shares` */ (kept);
}

// Evict failed fetches so the next open retries.
/**
 * @param {Id} tid
 */
function forOptions(tid) {
  let p = forAgents.get(tid);
  if (!p) {
    const threadRoute = `/api/v3/threads/${tid}`;
    const reply = /** @type {Promise<Reply<'GET /api/v3/threads/{thread_id}'>>} */ (api('GET', threadRoute));
    p = reply
      .then((t) => forTargets(t.participants))
      .catch(() => { forAgents.delete(tid); return []; });
    forAgents.set(tid, p);
  }
  return p;
}

// Prefer stable #code over mutable role for session targets.
/**
 * @param {Pick<Participant, 'handle' | 'session_id' | 'session_code'>} p
 */
export function forValue(p) {
  return p.session_id != null && p.session_code ? `${p.handle}#${p.session_code}` : p.handle;
}
/**
 * @param {Participant} p
 */
function forLabel(p) {
  // Strip presence so doSessionName formats identity only.
  const { presence, ...identity } = p;
  return p.session_id != null ? doSessionName(identity) : tp('saisie.whole_agent', { nom: humanAgent(p.handle) });
}

/**
 * @typedef {HTMLLabelElement & {
 *   sel: HTMLSelectElement,
 *   refill: (shares: Participant[]) => void,
 *   choose: (value: string) => string }} ForPicker
 */

/**
 * @param {Id} tid
 * @returns {ForPicker}
 */
export function forPicker(tid) {
  const forSel = h('select', { class: 'pt-for-sel',
    'aria-label': tp('saisie.for_aria'),
    title: tp('saisie.for_tip') });
  const allOpt = h('option', { value: '', text: tr('threads.for_all') });
  forSel.appendChild(allOpt);
  const remembered = forRead(tid);
  if (remembered) {
    // Short placeholder label until targets load.
    const [base, code] = remembered.split('#');
    forSel.appendChild(h('option', { value: remembered, title: remembered,
      text: code || base.split('@')[0] }));
    forSel.value = remembered;
  }
  /** @param {Participant[]} shares */
  const fillFor = (shares) => {
    const chosen = forSel.value;
    clear(forSel).appendChild(allOpt);
    for (const p of shares) {
      const v = forValue(p);
      forSel.appendChild(h('option', { value: v, title: v, text: forLabel(p) }));
    }
    // Reset to All if remembered target left the thread.
    if ([...forSel.options].some((/** @type {HTMLOptionElement} */ o) => o.value === chosen)) forSel.value = chosen;
    else { forSel.value = ''; forSet(tid, ''); }
  };
  let forLoad = false;
  const loadFor = () => {
    if (forLoad) return;
    forLoad = true;
    forOptions(tid).then(fillFor);
  };
  forSel.addEventListener('mousedown', loadFor); // load before native select opens
  forSel.addEventListener('focus', loadFor);
  forSel.addEventListener('change', () => forSet(tid, forSel.value));
  const label = h('label', { class: 'pt-for' }, h('span', { text: tr('threads.for_label') }), forSel);
  label.addEventListener('click', (/** @type {Event} */ ev) => ev.stopPropagation());
  label.sel = forSel;
  label.refill = fillFor;
  label.choose = (/** @type {string} */ value) => {
    const next = value && [...forSel.options].some((/** @type {HTMLOptionElement} */ o) => o.value === value) ? value : '';
    forSel.value = next;
    forSet(tid, next);
    return next;
  };
  // Refill immediately when targets are already cached (e.g. poll re-render).
  if (forAgents.has(tid)) { forLoad = true; forOptions(tid).then(fillFor); }
  return label;
}

// Shared session cache; failures clear cache so next call retries.
export const presetsBus = presetBus();
/** @type {Promise<Preset[]> | null} */
let promisePresets = null;
/** @param {boolean} [force] read again instead of answering from the page's cache */
export function loadPresets(force) {
  if (!force && promisePresets) return promisePresets;
  const p = all('/api/v3/admin/presets').then((r) => /** @type {Preset[]} the items of this route */ (r.items || []));
  p.then((items) => presetsBus.emit(items), () => {});
  promisePresets = p;
  p.catch(() => { if (promisePresets === p) promisePresets = null; });
  return p;
}

function smileIcon() {
  const NS = 'http://www.w3.org/2000/svg';
  const svg = document.createElementNS(NS, 'svg');
  svg.setAttribute('viewBox', '0 0 24 24');
  svg.setAttribute('width', '16');
  svg.setAttribute('height', '16');
  svg.setAttribute('aria-hidden', 'true');
  for (const [tag, attrs] of /** @type {Array<[string, Record<string, string>]>} */ ([
    ['circle', { cx: '12', cy: '12', r: '9', fill: 'none', stroke: 'currentColor', 'stroke-width': '1.7' }],
    ['path', { d: 'M8.5 14.5c1 1.5 2.2 2.2 3.5 2.2s2.5-.7 3.5-2.2', fill: 'none', stroke: 'currentColor', 'stroke-width': '1.7', 'stroke-linecap': 'round' }],
    ['circle', { cx: '9', cy: '10', r: '1.1', fill: 'currentColor' }],
    ['circle', { cx: '15', cy: '10', r: '1.1', fill: 'currentColor' }],
  ])) {
    const el = document.createElementNS(NS, tag);
    for (const [k, v] of Object.entries(attrs)) el.setAttribute(k, v);
    svg.appendChild(el);
  }
  return svg;
}

/** @type {import('../core/dialog.js').DialogController | null} */
let activeEmojiCtrl = null;

/**
 * @param {HTMLTextAreaElement | HTMLInputElement} ta
 * @param {(() => void)} [afterInsertion]
 */
export function zoneEmojis(ta, afterInsertion) {
  const button = h('button', {
    class: 'cmp-tool cmp-emoji-btn',
    type: 'button',
    title: tp('saisie.emoji_tip'),
    'aria-label': tp('saisie.emoji_aria'),
    'aria-haspopup': 'dialog',
    'aria-expanded': 'false',
  }, smileIcon(), h('span', { class: 'cmp-emoji-lbl', text: tr('threads.emojis') }));

  const pop = h('div', { class: 'cmp-emoji-pop', role: 'dialog', 'aria-label': tp('saisie.emoji_pick_aria'), hidden: true });
  /** @type {ReturnType<typeof emojisPickerEl> | null} */
  let sel = null;
  const ctrl = bindDialog({
    trigger: button,
    panel: pop,
    label: tp('saisie.emoji_pick_aria'),
    outsideIgnore: '.cmp-emoji-wrap',
    initialFocus: () => (sel ? sel.__input : null),
    onOpen: () => {
      if (activeEmojiCtrl && activeEmojiCtrl !== ctrl) activeEmojiCtrl.close({ restoreFocus: false });
      activeEmojiCtrl = ctrl;
      if (!sel) {
        sel = emojisPickerEl({
          onChoice: (/** @type {string} */ emoji) => {
            const { valeur: value, curseur: cursor } = insertAtCursor(
              ta.value, ta.selectionStart ?? ta.value.length, ta.selectionEnd ?? ta.value.length, emoji,
            );
            ta.value = value;
            ctrl.close({ restoreFocus: false });
            ta.focus({ preventScroll: true });
            try { ta.setSelectionRange(cursor, cursor); } catch (e) { /* ignore */ }
            if (afterInsertion) afterInsertion();
          },
        });
        pop.appendChild(sel);
      }
    },
    onClose: () => {
      if (activeEmojiCtrl === ctrl) activeEmojiCtrl = null;
    },
  });

  const wrap = h('span', { class: 'cmp-emoji-wrap' }, button, pop);
  return { wrap, button, close: () => ctrl.close({ restoreFocus: false }) };
}
