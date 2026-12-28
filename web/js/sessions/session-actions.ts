import type { ActionSession } from './session-actions-core.ts';
import type { SessionActionContext } from './session-actions-pure.ts';
import { h } from '../core/core.ts';
import { openDialog } from '../core/dialog.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { openFloatingMenu, positionFloatingMenu } from '../core/menu.ts';
import { sessionItems as pureSessionItems } from './session-actions-pure.ts';
import { forgetSessions } from './session-actions-core.ts';
import { effortStrip } from './session-actions-strips.ts';

export { canEndEffect, endEffect, openThreads, humanItems, threadSessionItems, endText } from './session-actions-pure.ts';
export { forgetSessions, orphelinesStrip, readScreenSessions, readSessions, strip,
  terminateSessions, terminateStrip } from './session-actions-core.ts';
export { batchHandoffStrip, effortStrip, handoffNoteStrip, handoffStrip, openThreadWith,
  renameStrip, threadAAddStrip } from './session-actions-strips.ts';
export { welcomeStrip } from './session-welcome.ts';

export type MenuFill = Parameters<typeof openFloatingMenu>[0]['fill'];

// Menu lives on document (fixed position) so heartbeat/reread DOM rebuilds do not destroy it.

let openMenuCtrl: Awaited<ReturnType<typeof openFloatingMenu>> | null = null;
let openMenuAnchor: HTMLElement | null = null;

export function menuIsOpen(): boolean { return Boolean(openMenuCtrl && openMenuCtrl.isOpen()); }

export function closeMenu() {
  if (openMenuCtrl) openMenuCtrl.close(false);
}

// Re-read "end" effect when opening the menu, not at card render.
export function menuButton(label: string, fill: MenuFill): HTMLButtonElement {
  const b: HTMLButtonElement = h('button', { class: 'gs-more', type: 'button', 'aria-haspopup': 'menu',
    'aria-expanded': 'false', title: tp('gs.actions_on', { nom: label }), 'aria-label': tp('gs.actions_on', { nom: label }) },
    h('span', { 'aria-hidden': 'true', text: '⋯' }));
  b.addEventListener('click', (ev) => {
    ev.stopPropagation();
    if (openMenuCtrl && openMenuCtrl.isOpen() && openMenuAnchor === b) { closeMenu(); return; }
    doOpenMenu(b, fill);
  });
  return b;
}

export async function doOpenMenu(anchor: HTMLElement, fill: MenuFill) {
  closeMenu();
  closeEffort();
  menuAnchor = anchor;
  openMenuAnchor = anchor;
  openMenuCtrl = await openFloatingMenu({
    anchor,
    fill,
    loadingText: tp('gs.loading_lower'),
    unavailableTitle: tp('gs.unavailable'),
    unavailableText: tp('gs.no_answer'),
    onClose: () => {
      openMenuCtrl = null;
      openMenuAnchor = null;
    },
  });
}

let effortDialog: ReturnType<typeof openDialog> | null = null;
let effortResize: (() => void) | null = null;
let menuAnchor: HTMLElement | null = null;

function closeEffort() {
  if (!effortDialog) return;
  const dlg = effortDialog;
  effortDialog = null;
  dlg.close({ restoreFocus: false });
}

function setEffort(s: ActionSession) {
  closeEffort();
  const b = effortStrip(s, { fermer: closeEffort, apres: forgetSessions });
  const el = h('div', { class: 'gs-menu' }, b);
  effortResize = () => closeEffort();
  window.addEventListener('resize', effortResize);
  effortDialog = openDialog({
    role: 'dialog',
    modal: false,
    label: tp('gs.actions_on', { nom: s.role || s.code || '' }),
    panelEl: el,
    returnFocus: menuAnchor,
    closeOnOutsideClick: true,
    initialFocus: null,
    onClose: () => {
      if (effortResize) window.removeEventListener('resize', effortResize);
      effortResize = null;
      effortDialog = null;
    },
  });
  if (menuAnchor && menuAnchor.isConnected) positionFloatingMenu(el, menuAnchor, { maxWidth: 300 });
  else {
    el.style.setProperty('width', '300px');
    el.style.setProperty('right', '16px');
    el.style.setProperty('bottom', '16px');
  }
  b.focusGeste();
}

export function sessionItems(s: ActionSession | null | undefined, ctx: SessionActionContext): ReturnType<typeof pureSessionItems> {
  const c = 'effort' in ctx ? ctx : { ...ctx, effort: s ? () => setEffort(s) : null };
  return pureSessionItems(s, c);
}
