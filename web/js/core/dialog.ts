import { h } from './core-dom.ts';
import {
  dialogAttributes,
  dialogKeyDecision,
  FOCUSABLE_SELECTOR,
  isFormFieldTag,
  pushDialogEntry,
  removeDialogEntry,
  topDialogEntry,
} from './dialog-pure.ts';
import { hasOpenMenu } from './menu.ts';

interface DialogEntry {
  id: number;
  panel: HTMLElement;
  backdrop: HTMLElement | null;
  trigger: HTMLElement | null;
  returnFocus: HTMLElement | null;
  modal: boolean;
  closeOnEscape: boolean;
  closeOnBackdrop: boolean;
  closeOnOutsideClick: boolean;
  blurFieldOnEscape: boolean;
  outsideIgnore: string | ((target: Element) => boolean) | null;
  shouldIgnoreKey: ((ev: KeyboardEvent) => boolean) | null;
  onEscape: ((ev: KeyboardEvent) => boolean | void) | null;
  onKeyDown: ((ev: KeyboardEvent) => boolean | void) | null;
  close: (opts?: { restoreFocus?: boolean; reason?: string }) => void;
}

let nextDialogId = 1;
let dialogStack: DialogEntry[] = [];
let boundDoc: Document | null = null;

export function hasOpenDialog() {
  return dialogStack.length > 0;
}

export function closeTopDialog(opts?: { restoreFocus?: boolean; reason?: string }) {
  const top = topDialogEntry(dialogStack);
  if (top) top.close(opts);
}

function isVisibleFocusable(el: Element | null): boolean {
  if (!el) return false;
  const htmlEl = (el as HTMLElement);
  if (htmlEl.hidden) return false;
  if (typeof el.closest === 'function' && el.closest('[hidden]')) return false;
  if (htmlEl.offsetParent !== undefined) {
    return htmlEl.offsetParent !== null || (typeof getComputedStyle === 'function' && getComputedStyle(el).position === 'fixed');
  }
  return true;
}

function focusableElements(panel: HTMLElement): HTMLElement[] {
  if (typeof panel.querySelectorAll !== 'function') return [];
  return ([...panel.querySelectorAll(FOCUSABLE_SELECTOR)] as HTMLElement[])
    .filter((el) => isVisibleFocusable(el));
}

function isInsideOrIgnored(target: Element | null, entry: DialogEntry): boolean {
  if (!target) return false;
  if (typeof entry.panel.contains === 'function' && entry.panel.contains(target)) return true;
  if (entry.trigger && (entry.trigger === target || (typeof entry.trigger.contains === 'function' && entry.trigger.contains(target)))) {
    return true;
  }
  if (typeof entry.outsideIgnore === 'function') return entry.outsideIgnore(target);
  if (typeof entry.outsideIgnore === 'string' && typeof target.closest === 'function') {
    return Boolean(target.closest(entry.outsideIgnore));
  }
  return false;
}

function onDocKeyDown(ev: KeyboardEvent) {
  const top = topDialogEntry(dialogStack);
  if (!top) return;
  if (ev.key === 'Escape' && hasOpenMenu()) return;
  if (top.shouldIgnoreKey && top.shouldIgnoreKey(ev)) return;

  if (ev.key === 'Escape' && top.onEscape && top.onEscape(ev) === true) {
    ev.preventDefault();
    ev.stopPropagation();
    return;
  }

  const doc = typeof document !== 'undefined' ? document : null;
  const activeEl = doc ? (doc.activeElement as HTMLElement | null) : null;
  const insideDialog = Boolean(activeEl && typeof top.panel.contains === 'function' && top.panel.contains(activeEl));
  const targets = top.modal ? focusableElements(top.panel) : [];
  const currentIndex = activeEl ? targets.indexOf(activeEl) : -1;

  const decision = dialogKeyDecision(ev, {
    isTop: true,
    blocked: false,
    modal: top.modal,
    closeOnEscape: top.closeOnEscape,
    blurFieldOnEscape: top.blurFieldOnEscape,
    inField: Boolean(activeEl && insideDialog && isFormFieldTag(activeEl.tagName)),
    currentIndex,
    focusableCount: targets.length,
    insideDialog,
  });

  if (decision.action !== 'ignore') {
    if (decision.preventDefault) ev.preventDefault();
    if (decision.stopPropagation) ev.stopPropagation();
    if (decision.action === 'blur' && activeEl && typeof activeEl.blur === 'function') {
      activeEl.blur();
      return;
    }
    if (decision.action === 'close') {
      top.close({ restoreFocus: true, reason: 'escape' });
      return;
    }
    if (decision.action === 'trap') {
      const target = targets[decision.focusIndex];
      if (target && typeof target.focus === 'function') target.focus();
      return;
    }
  }

  if (top.onKeyDown) top.onKeyDown(ev);
}

function onDocClick(ev: MouseEvent) {
  const top = topDialogEntry(dialogStack);
  if (!top || top.modal || !top.closeOnOutsideClick) return;
  const target = (ev.target as Element | null);
  if (!isInsideOrIgnored(target, top)) top.close({ restoreFocus: false, reason: 'outside' });
}

function syncGlobalListeners() {
  const doc = typeof document !== 'undefined' ? document : null;
  if (dialogStack.length > 0) {
    if (doc && boundDoc !== doc) {
      if (boundDoc) {
        boundDoc.removeEventListener('keydown', onDocKeyDown, true);
        boundDoc.removeEventListener('click', onDocClick);
      }
      boundDoc = doc;
      doc.addEventListener('keydown', onDocKeyDown, true);
      doc.addEventListener('click', onDocClick);
    }
  } else if (boundDoc) {
    boundDoc.removeEventListener('keydown', onDocKeyDown, true);
    boundDoc.removeEventListener('click', onDocClick);
    boundDoc = null;
  }
}

function applyDialogAria(el: HTMLElement, opts: { role?: string | null; modal?: boolean; label?: string | null; labelledBy?: string | null; describedBy?: string | null }) {
  const attrs = dialogAttributes(opts);
  for (const [k, v] of Object.entries(attrs)) {
    el.setAttribute(k, v);
  }
  if (!opts.modal) el.removeAttribute('aria-modal');
}

function focusInitial(panel: HTMLElement, initialFocus: HTMLElement | string | (() => HTMLElement | null) | null | undefined) {
  if (initialFocus === null) return;
  let target: HTMLElement | null = null;
  if (typeof initialFocus === 'function') target = initialFocus();
  else if (typeof initialFocus === 'string' && typeof panel.querySelector === 'function') {
    target = (panel.querySelector(initialFocus) as HTMLElement | null);
  } else if (initialFocus && typeof initialFocus === 'object') {
    target = initialFocus;
  }
  if (!target) {
    const list = focusableElements(panel);
    target = list[0] || null;
  }
  if (target && typeof target.focus === 'function') target.focus({ preventScroll: true });
}

export interface OpenDialogOptions {
  role?: 'dialog' | 'alertdialog';
  modal?: boolean;
  label?: string | null;
  labelledBy?: string | null;
  describedBy?: string | null;
  panelEl?: HTMLElement | null;
  panelTag?: string;
  panelClass?: string;
  children?: unknown[];
  backdropEl?: HTMLElement | null;
  backdropClass?: string | null;
  mountTo?: HTMLElement | null;
  rootClass?: string | null;
  trigger?: HTMLElement | null;
  returnFocus?: HTMLElement | null;
  restoreFocusOnClose?: boolean;
  initialFocus?: HTMLElement | string | (() => HTMLElement | null) | null;
  closeOnBackdrop?: boolean;
  closeOnOutsideClick?: boolean;
  closeOnEscape?: boolean;
  blurFieldOnEscape?: boolean;
  outsideIgnore?: string | ((target: Element) => boolean) | null;
  shouldIgnoreKey?: ((ev: KeyboardEvent) => boolean) | null;
  onEscape?: ((ev: KeyboardEvent) => boolean | void) | null;
  onKeyDown?: ((ev: KeyboardEvent) => boolean | void) | null;
  onClose?: ((reason: string, ctx: { restoreFocus: boolean }) => void) | null;
  removeOnClose?: boolean;
  manageHidden?: boolean;
}

export function openDialog(opts: OpenDialogOptions = {}) {
  const id = nextDialogId++;
  const modal = opts.modal !== false;
  const doc = typeof document !== 'undefined' ? document : null;
  const savedFocus = opts.returnFocus !== undefined
    ? opts.returnFocus
    : (opts.trigger || (doc ? (doc.activeElement as HTMLElement | null) : null));

  const panel = opts.panelEl || h(opts.panelTag || 'div', { class: opts.panelClass || null }, ...(opts.children || []));
  applyDialogAria(panel, {
    role: opts.role || 'dialog',
    modal,
    label: opts.label,
    labelledBy: opts.labelledBy,
    describedBy: opts.describedBy,
  });

  const createdBackdrop = Boolean(!opts.backdropEl && opts.backdropClass);
  const backdrop = opts.backdropEl || (opts.backdropClass ? h('div', { class: opts.backdropClass }, panel) : null);
  if (backdrop && opts.backdropEl && panel !== opts.backdropEl && panel.parentNode !== opts.backdropEl) {
    opts.backdropEl.appendChild(panel);
  }
  const host = backdrop || panel;
  const manageHidden = opts.manageHidden !== undefined ? opts.manageHidden : Boolean(opts.backdropEl);
  const removeOnClose = opts.removeOnClose !== undefined ? opts.removeOnClose : !opts.backdropEl;

  if (opts.trigger) opts.trigger.setAttribute('aria-expanded', 'true');
  if (opts.rootClass && doc && doc.documentElement) doc.documentElement.classList.add(opts.rootClass);

  if (manageHidden) host.hidden = false;
  if (!opts.backdropEl && !host.isConnected) {
    const mountTarget = opts.mountTo || (doc ? doc.body : null);
    if (mountTarget) mountTarget.appendChild(host);
  }

  let closed = false;

  function onBackdropClick(ev: MouseEvent) {
    if (opts.closeOnBackdrop !== false && ev.target === backdrop) {
      close({ restoreFocus: true, reason: 'backdrop' });
    }
  }
  if (backdrop && backdrop !== panel && opts.closeOnBackdrop !== false) {
    backdrop.addEventListener('click', onBackdropClick);
  }

  function close(closeOpts: { restoreFocus?: boolean; reason?: string } = {}) {
    if (closed) return;
    closed = true;
    const reason = closeOpts.reason || 'api';
    const shouldRestore = closeOpts.restoreFocus !== undefined
      ? closeOpts.restoreFocus
      : (opts.restoreFocusOnClose !== false);

    dialogStack = removeDialogEntry(dialogStack, id);
    syncGlobalListeners();

    if (backdrop && backdrop !== panel && opts.closeOnBackdrop !== false) {
      backdrop.removeEventListener('click', onBackdropClick);
    }
    if (opts.trigger) opts.trigger.setAttribute('aria-expanded', 'false');
    if (opts.rootClass && doc && doc.documentElement) doc.documentElement.classList.remove(opts.rootClass);

    if (manageHidden) host.hidden = true;
    if (removeOnClose) {
      if (createdBackdrop && backdrop) backdrop.remove();
      else panel.remove();
    }
    if (shouldRestore && savedFocus && savedFocus.isConnected && typeof savedFocus.focus === 'function') {
      savedFocus.focus({ preventScroll: true });
    }
    if (opts.onClose) opts.onClose(reason, { restoreFocus: shouldRestore });
  }

  const entry: DialogEntry = {
    id,
    panel,
    backdrop,
    trigger: opts.trigger || null,
    returnFocus: savedFocus,
    modal,
    closeOnEscape: opts.closeOnEscape !== false,
    closeOnBackdrop: opts.closeOnBackdrop !== false,
    closeOnOutsideClick: Boolean(opts.closeOnOutsideClick),
    blurFieldOnEscape: Boolean(opts.blurFieldOnEscape),
    outsideIgnore: opts.outsideIgnore || null,
    shouldIgnoreKey: opts.shouldIgnoreKey || null,
    onEscape: opts.onEscape || null,
    onKeyDown: opts.onKeyDown || null,
    close,
  };
  dialogStack = pushDialogEntry(dialogStack, entry);
  syncGlobalListeners();
  focusInitial(panel, opts.initialFocus);

  return {
    el: panel,
    backdrop,
    close,
    isOpen: () => !closed,
    setPanel(nextPanel: HTMLElement) {
      panel.removeAttribute('aria-modal');
      applyDialogAria(nextPanel, {
        role: opts.role || 'dialog',
        modal,
        label: opts.label,
        labelledBy: opts.labelledBy,
        describedBy: opts.describedBy,
      });
      entry.panel = nextPanel;
    },
  };
}

function restoreFocusEl(target: HTMLElement | null) {
  if (target && target.isConnected && typeof target.focus === 'function') {
    target.focus({ preventScroll: true });
  }
}

export interface DialogController {
  open: (openOpts?: { panel?: HTMLElement | null; trigger?: HTMLElement | null; label?: string | null; focus?: boolean }) => void;
  close: (closeOpts?: { restoreFocus?: boolean; reason?: string }) => void;
  isOpen: () => boolean;
  setPanel: (nextPanel: HTMLElement, nextLabel?: string | null) => void;
  setTrigger: (nextTrigger: HTMLElement | null) => void;
  destroy: () => void;
}

export function bindDialog(opts: {
  trigger?: HTMLElement | null;
  panel?: HTMLElement | null;
  role?: 'dialog' | 'alertdialog';
  modal?: boolean;
  label?: string | null;
  labelledBy?: string | null;
  describedBy?: string | null;
  outsideIgnore?: string | ((target: Element) => boolean) | null;
  closeOnOutsideClick?: boolean;
  closeOnBackdrop?: boolean;
  closeOnEscape?: boolean;
  manageHidden?: boolean;
  bindTriggerClick?: boolean;
  initialFocus?: HTMLElement | string | (() => HTMLElement | null) | null;
  shouldIgnoreKey?: ((ev: KeyboardEvent) => boolean) | null;
  onEscape?: ((ev: KeyboardEvent) => boolean | void) | null;
  onKeyDown?: ((ev: KeyboardEvent) => boolean | void) | null;
  onOpen?: ((ctx: { panel: HTMLElement | null; trigger: HTMLElement | null }) => void) | null;
  onClose?: ((ctx: { reason: string; restoreFocus: boolean }) => void) | null;
} = {}): DialogController {
  const id = nextDialogId++;
  let panel = opts.panel || null;
  let trigger = opts.trigger || null;
  let opened = false;
  let savedFocus: HTMLElement | null = null;
  const modal = Boolean(opts.modal);
  const manageHidden = opts.manageHidden !== false;
  const ariaBase = { role: opts.role || 'dialog', modal, label: opts.label, labelledBy: opts.labelledBy, describedBy: opts.describedBy };

  if (trigger && !trigger.getAttribute('aria-haspopup')) trigger.setAttribute('aria-haspopup', 'dialog');
  if (panel) applyDialogAria(panel, ariaBase);

  function close(closeOpts: { restoreFocus?: boolean; reason?: string } = {}) {
    if (!opened) return;
    opened = false;
    const reason = closeOpts.reason || 'api';
    const shouldRestore = closeOpts.restoreFocus !== undefined ? closeOpts.restoreFocus : true;
    dialogStack = removeDialogEntry(dialogStack, id);
    syncGlobalListeners();
    if (panel && manageHidden) panel.hidden = true;
    if (trigger) trigger.setAttribute('aria-expanded', 'false');
    const target = trigger || savedFocus;
    savedFocus = null;
    if (shouldRestore) restoreFocusEl(target);
    if (opts.onClose) opts.onClose({ reason, restoreFocus: shouldRestore });
  }

  function open(openOpts: { panel?: HTMLElement | null; trigger?: HTMLElement | null; label?: string | null; focus?: boolean } = {}) {
    if (openOpts.panel !== undefined) panel = openOpts.panel;
    if (openOpts.trigger !== undefined) trigger = openOpts.trigger;
    if (!panel) return;
    const doc = typeof document !== 'undefined' ? document : null;
    savedFocus = trigger || (doc ? (doc.activeElement as HTMLElement | null) : null);
    applyDialogAria(panel, { ...ariaBase, label: openOpts.label !== undefined ? openOpts.label : opts.label });
    opened = true;
    if (manageHidden) panel.hidden = false;
    if (trigger) trigger.setAttribute('aria-expanded', 'true');
    dialogStack = pushDialogEntry(dialogStack, {
      id,
      panel,
      backdrop: modal ? panel : null,
      trigger,
      returnFocus: savedFocus,
      modal,
      closeOnEscape: opts.closeOnEscape !== false,
      closeOnBackdrop: opts.closeOnBackdrop !== false,
      closeOnOutsideClick: opts.closeOnOutsideClick !== undefined ? opts.closeOnOutsideClick : !modal,
      blurFieldOnEscape: false,
      outsideIgnore: opts.outsideIgnore || null,
      shouldIgnoreKey: opts.shouldIgnoreKey || null,
      onEscape: opts.onEscape || null,
      onKeyDown: opts.onKeyDown || null,
      close,
    });
    syncGlobalListeners();
    if (opts.onOpen) opts.onOpen({ panel, trigger });
    if (openOpts.focus !== false && opts.initialFocus !== null) focusInitial(panel, opts.initialFocus);
  }

  function onTriggerClick(ev: Event) {
    ev.stopPropagation();
    if (opened) close({ restoreFocus: false, reason: 'toggle' });
    else open();
  }
  if (trigger && opts.bindTriggerClick !== false) trigger.addEventListener('click', onTriggerClick);

  return {
    open,
    close,
    isOpen: () => opened,
    setPanel(nextPanel: HTMLElement, nextLabel?: string | null) {
      panel = nextPanel;
      applyDialogAria(panel, { ...ariaBase, label: nextLabel !== undefined ? nextLabel : opts.label });
      const existing = dialogStack.find((e) => e.id === id);
      if (existing) existing.panel = panel;
    },
    setTrigger(nextTrigger: HTMLElement | null) {
      if (trigger && opts.bindTriggerClick !== false) trigger.removeEventListener('click', onTriggerClick);
      trigger = nextTrigger;
      if (trigger) {
        if (!trigger.getAttribute('aria-haspopup')) trigger.setAttribute('aria-haspopup', 'dialog');
        trigger.setAttribute('aria-expanded', String(opened));
        if (opts.bindTriggerClick !== false) trigger.addEventListener('click', onTriggerClick);
      }
      const existing = dialogStack.find((e) => e.id === id);
      if (existing) existing.trigger = trigger;
    },
    destroy() {
      close({ restoreFocus: false, reason: 'destroy' });
      if (trigger && opts.bindTriggerClick !== false) trigger.removeEventListener('click', onTriggerClick);
    },
  };
}
