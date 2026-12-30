import type { Reply } from '../../../tests/front/types/api.generated.js';
import type { ReadOptions } from '../core/core-pure.ts';

export type Setting = NonNullable<Reply<'GET /api/v3/ui/settings/auto-handoff'>>;
export type ArmableButton = HTMLElement & { __arme?: boolean };

import { $, api, appendAll, clear, h } from '../core/core.ts';
import { errorInfo } from '../core/core-pure.ts';
import { bindDialog } from '../core/dialog.ts';
import { unreadSentence } from '../core/unread-pure.ts';
import { registerPoll } from '../core/poll.ts';
import { bindPopoverClamp, clampPopover } from '../shell/popover-clamp.ts';
import { t as tr } from '../i18n/i18n.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { button, counter, explanation, k, thresholds, wakeupsPauseIndicator, wakeupsPauseSwitch } from './auto-handoff-pure.ts';

const POLL_MS = 60000;
const PATH = '/api/v3/ui/settings/auto-handoff';

let setting: Setting | null = null;
let error: string | null = null;
let timer: (() => void) | null = null;
let popCtrl: ReturnType<typeof bindDialog> | null = null;

function pageEl(sel: string, root?: ParentNode): HTMLElement | null {
  return ($(sel, root) as HTMLElement | null);
}

function closePop() {
  if (popCtrl) popCtrl.close({ restoreFocus: false });
}

async function putDown(body: object) {
  try {
    setting = (await api('PUT', PATH, body)) as Reply<'PUT /api/v3/ui/settings/auto-handoff'>;
    error = null;
  } catch (e) {
    const info = errorInfo(e);
    error = info.why || info.message || tp('ra.err_not_set');
  }
  render();
}

function toggle(on: boolean, label: string, body: object, cls: string = ''): HTMLButtonElement {
  return h('button', { class: 'ra-inter' + (cls ? ' ' + cls : '') + (on ? ' on' : ''), type: 'button', role: 'switch',
    'aria-checked': on ? 'true' : 'false', 'aria-label': label,
    onclick: () => putDown(body) },
  h('span', { class: 'ra-swipe', 'aria-hidden': 'true' }),
  h('span', { text: on ? tr('ra.running') : tr('ra.stopped') }));
}

function fillPop(pop: HTMLElement, r: Setting) {
  const masterSwitch = toggle(r.active, tr('ra.title'), { active: !r.active });
  const wp = wakeupsPauseSwitch(r);
  const choice = h('div', { class: 'ra-seuils', role: 'radiogroup', 'aria-label': tr('ra.threshold') },
    thresholds(r).map((s) => h('button', { class: 'chip' + (s.choisi ? ' on' : ''), type: 'button', role: 'radio',
      'aria-checked': s.choisi ? 'true' : 'false', title: s.defaut ? tp('ra.default_threshold') : null, 'data-defaut': s.defaut ? '1' : null,
      text: s.texte,
      onclick: () => { if (!s.choisi) putDown({ threshold: s.valeur }); } })));
  const unreadNote = unreadSentence(r.unread);
  appendAll(clear(pop), [
    h('div', { class: 'ra-pop-h' }, h('b', { text: tr('ra.title') }), masterSwitch),
    unreadNote ? h('div', { class: 'error-line', role: 'status', text: unreadNote }) : null,
    h('div', { class: 'ra-lbl', text: tr('ra.threshold') }),
    choice,
    h('p', { class: 'ra-expl', text: explanation(r) }),
    r.today ? h('p', { class: 'ra-day', text: counter(r.today) }) : null,
    h('div', { class: 'ra-pop-h ra-quota' }, h('b', { text: wp.label }),
      toggle(wp.actif, wp.label, wp.prochain, 'ra-inter-warn')),
    h('p', { class: 'ra-expl', text: wp.aide }),
    error ? h('p', { class: 'ra-err', role: 'alert', text: tp('ra.refused', { erreur: error }) }) : null]);
}

function renderPauseIndicator() {
  const ind = pageEl('#wakeups-paused-ind');
  if (!ind) return;
  const p = wakeupsPauseIndicator(setting);
  ind.hidden = !p;
  if (!p) return;
  ind.title = p.titre;
  ind.setAttribute('aria-label', p.titre);
  appendAll(clear(ind), [
    h('i', { class: 'wk-pause-dot', 'aria-hidden': 'true' }),
    h('span', { class: 'wk-pause-txt', text: p.texte }),
  ]);
}

function render() {
  const wrap = pageEl('#releve-auto');
  if (!wrap) return;
  const b = button(setting);
  wrap.hidden = !b;
  if (!b || !setting) { closePop(); renderPauseIndicator(); renderEntryMenu(); return; }
  const btn = pageEl('#releve-auto-btn');
  const pop = pageEl('#releve-auto-pop');
  if (!btn || !pop) return;
  btn.dataset.etat = b.etat;
  btn.title = b.titre;
  btn.setAttribute('aria-label', b.titre);
  appendAll(clear(btn), [
    h('i', { class: `ra-p ${b.etat}`, 'aria-hidden': 'true' }),
    h('span', { class: 'ra-t' }, h('span', { class: 'ra-long', text: tr('ra.label') }),
      h('b', { text: setting.active ? ` ${k(setting.threshold)}` : ` ${tr('ra.off')}` }))]);
  renderPauseIndicator();
  if (!pop.hidden) { fillPop(pop, setting); clampPopover(pop); }
  renderEntryMenu();
}

function menuEntry(): HTMLElement | null {
  const menu = pageEl('#menu-pop');
  if (!menu) return null;
  const existing = pageEl('.menu-successor', menu);
  if (existing) return existing;
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  svg.setAttribute('viewBox', '0 0 24 24');
  for (const d of ['M4 12a8 8 0 0 1 13.7-5.6L20 8.5', 'M20 4v4.5h-4.5', 'M20 12a8 8 0 0 1-13.7 5.6L4 15.5', 'M4 20v-4.5h4.5']) {
    const p = document.createElementNS('http://www.w3.org/2000/svg', 'path');
    p.setAttribute('d', d);
    svg.appendChild(p);
  }
  const e: HTMLButtonElement = h('button', { class: 'menu-item menu-successor', type: 'button', role: 'menuitem', hidden: true,
    onclick: () => {
      // Defer openPop after click propagation so the ⋯ menu close does not immediately close the popover.
      setTimeout(openPop, 0);
    } },
  h('span', { class: 'menu-ic', 'aria-hidden': 'true' }, svg),
  h('span', { class: 'menu-txt' }, h('span', { class: 'menu-name' }),
    h('span', { class: 'menu-help', text: tp('ra.menu_help') })));
  const anchor = pageEl('.menu-item[data-view="personnes"]', menu) || pageEl('.menu-item', menu);
  if (anchor) anchor.before(e); else menu.appendChild(e);
  return e;
}

// Desktop keeps the entry hidden (not just CSS-hidden) so menu arrow navigation skips it.
const PHONE = typeof matchMedia === 'function' ? matchMedia('(max-width: 640px)') : null;

function renderEntryMenu() {
  const e = menuEntry();
  if (!e) return;
  const b = button(setting);
  e.hidden = !b || !(PHONE && PHONE.matches);
  if (!b || !setting) return;
  const name = pageEl('.menu-name', e);
  if (name) name.textContent = `${tr('ra.label')} · ${setting.active ? k(setting.threshold) : tr('ra.off')}`;
  e.title = b.titre;
}

function openPop() {
  const pop = pageEl('#releve-auto-pop');
  if (!pop || !setting || !popCtrl) return;
  error = null;
  fillPop(pop, setting);
  popCtrl.open({ focus: false });
}

function arm() {
  const btn: ArmableButton | null = pageEl('#releve-auto-btn');
  const pop = pageEl('#releve-auto-pop');
  if (!btn || !pop || btn.__arme) return;
  btn.__arme = true;
  if (PHONE && PHONE.addEventListener) PHONE.addEventListener('change', renderEntryMenu);
  window.addEventListener('odea:lang', () => { if (setting) render(); });
  const popClamp = bindPopoverClamp(pop);
  popCtrl = bindDialog({
    trigger: btn,
    panel: pop,
    outsideIgnore: '#releve-auto, #wakeups-paused-ind',
    bindTriggerClick: false,
    initialFocus: null,
    onOpen: () => { popClamp.clamp(); },
    onClose: () => { popClamp.reset(); },
  });
  btn.addEventListener('click', (ev) => {
    ev.stopPropagation();
    if (!pop.hidden) { closePop(); return; }
    openPop();
  });
  const pauseInd = pageEl('#wakeups-paused-ind');
  if (pauseInd) {
    pauseInd.addEventListener('click', (ev) => {
      ev.stopPropagation();
      if (!pop.hidden) { closePop(); return; }
      openPop();
    });
  }
}

async function readSuccessorAuto(opts?: ReadOptions): Promise<Setting | null> {
  try {
    setting = (await api('GET', PATH, undefined, opts)) as Reply<'GET /api/v3/ui/settings/auto-handoff'>;
  } catch (e) { /* Keep last display on failure. */ }
  render();
  return setting;
}

export function startSuccessorAuto() {
  arm();
  readSuccessorAuto();
  if (timer) return;
  timer = registerPoll('auto-handoff', () => {
    readSuccessorAuto({ delayMs: 15000 });
  }, {
    intervalMs: POLL_MS,
    sse: 'keep',
    respectHidden: true,
    when: () => document.visibilityState === 'visible',
  });
}
