import { tp } from '../i18n/i18n-pure.ts';
import { formatInteger } from '../core/formats-pure.ts';
import { MESSAGE_MAX, messageLength } from './message-length-pure.ts';
import { all, api, clear, h, HUMAN_TYPE, humanAgent, doSessionName } from '../core/core.ts';
import { bindDialog } from '../core/dialog.ts';
import type { DialogController } from '../core/dialog.ts';
import { presetBus } from './shortcuts-pure.ts';
import { insertAtCursor } from '../messages/reactions-pure.ts';
import { emojisPickerEl } from '../messages/reactions.ts';
import { t as tr } from '../i18n/i18n.ts';
import type { MessagingThreadDetailParticipantResponse, Reply, Routes, UiPreset } from '../../../tests/front/types/api.generated.js';

export type Preset = UiPreset;
export type Participant = MessagingThreadDetailParticipantResponse;
export type Id = number | string;

export type LengthWarning = HTMLDivElement & { refresh: () => void };

export function lengthWarning(ta: HTMLTextAreaElement | HTMLInputElement): LengthWarning {
  const w = h('div', { class: 'cmp-too-many', role: 'status' }) as unknown as LengthWarning;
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
export const forAgents: Map<Id, Promise<Participant[]>> = new Map();

function forRead(tid: Id): string {
  try { return localStorage.getItem(FOR_STORE + tid) || ''; } catch (e) { return ''; }
}
function forSet(tid: Id, handle: string): void {
  try {
    if (handle) localStorage.setItem(FOR_STORE + tid, handle);
    else localStorage.removeItem(FOR_STORE + tid);
  } catch (e) { /* storage refused */ }
}

// Exclude human and ended sessions; keep legacy whole-agent rows.
export function forTargets<
  L extends (Partial<Pick<Participant, 'agent_type' | 'session_ended_at'>> | null | undefined)[] | null | undefined,
>(shares: L): NonNullable<L> {
  const list: (Partial<Pick<Participant, 'agent_type' | 'session_ended_at'>> | null | undefined)[] = shares || [];
  const kept = list.filter((x) => x && x.agent_type !== HUMAN_TYPE && !x.session_ended_at);
  return kept as NonNullable<L>;
}

// Evict failed fetches so the next open retries.
function forOptions(tid: Id) {
  let p = forAgents.get(tid);
  if (!p) {
    const threadRoute = `/api/v3/threads/${tid}`;
    const reply = api('GET', threadRoute) as Promise<Reply<'GET /api/v3/threads/{thread_id}' & keyof Routes>>;
    p = reply
      .then((t) => forTargets(t.participants))
      .catch(() => { forAgents.delete(tid); return []; });
    forAgents.set(tid, p);
  }
  return p;
}

// Prefer stable #code over mutable role for session targets.
export function forValue(p: Pick<Participant, 'handle' | 'session_id' | 'session_code'>) {
  return p.session_id != null && p.session_code ? `${p.handle}#${p.session_code}` : p.handle;
}
function forLabel(p: Participant) {
  // Strip presence so doSessionName formats identity only.
  const { presence, ...identity } = p;
  return p.session_id != null ? doSessionName(identity) : tp('saisie.whole_agent', { nom: humanAgent(p.handle) });
}

export type ForPicker = HTMLLabelElement & {
  sel: HTMLSelectElement;
  refill: (shares: Participant[]) => void;
  choose: (value: string) => string;
};

export function forPicker(tid: Id): ForPicker {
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
  const fillFor = (shares: Participant[]) => {
    const chosen = forSel.value;
    clear(forSel).appendChild(allOpt);
    for (const p of shares) {
      const v = forValue(p);
      forSel.appendChild(h('option', { value: v, title: v, text: forLabel(p) }));
    }
    // Reset to All if remembered target left the thread.
    if ([...forSel.options].some((o: HTMLOptionElement) => o.value === chosen)) forSel.value = chosen;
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
  const label = h('label', { class: 'pt-for' }, h('span', { text: tr('threads.for_label') }), forSel) as unknown as ForPicker;
  label.addEventListener('click', (ev: Event) => ev.stopPropagation());
  label.sel = forSel;
  label.refill = fillFor;
  label.choose = (value: string) => {
    const next = value && [...forSel.options].some((o: HTMLOptionElement) => o.value === value) ? value : '';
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
let promisePresets: Promise<Preset[]> | null = null;
export function loadPresets(force?: boolean) {
  if (!force && promisePresets) return promisePresets;
  const p = all('/api/v3/admin/presets').then((r) => (r.items || []) as Preset[]);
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
  for (const [tag, attrs] of ([
    ['circle', { cx: '12', cy: '12', r: '9', fill: 'none', stroke: 'currentColor', 'stroke-width': '1.7' }],
    ['path', { d: 'M8.5 14.5c1 1.5 2.2 2.2 3.5 2.2s2.5-.7 3.5-2.2', fill: 'none', stroke: 'currentColor', 'stroke-width': '1.7', 'stroke-linecap': 'round' }],
    ['circle', { cx: '9', cy: '10', r: '1.1', fill: 'currentColor' }],
    ['circle', { cx: '15', cy: '10', r: '1.1', fill: 'currentColor' }],
  ] as Array<[string, Record<string, string>]>)) {
    const el = document.createElementNS(NS, tag);
    for (const [k, v] of Object.entries(attrs)) el.setAttribute(k, v);
    svg.appendChild(el);
  }
  return svg;
}

let activeEmojiCtrl: DialogController | null = null;

export function zoneEmojis(ta: HTMLTextAreaElement | HTMLInputElement, afterInsertion?: () => void) {
  const button = h('button', {
    class: 'cmp-tool cmp-emoji-btn',
    type: 'button',
    title: tp('saisie.emoji_tip'),
    'aria-label': tp('saisie.emoji_aria'),
    'aria-haspopup': 'dialog',
    'aria-expanded': 'false',
  }, smileIcon(), h('span', { class: 'cmp-emoji-lbl', text: tr('threads.emojis') }));

  const pop = h('div', { class: 'cmp-emoji-pop', role: 'dialog', 'aria-label': tp('saisie.emoji_pick_aria'), hidden: true });
  let sel: ReturnType<typeof emojisPickerEl> | null = null;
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
          onChoice: (emoji: string) => {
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
