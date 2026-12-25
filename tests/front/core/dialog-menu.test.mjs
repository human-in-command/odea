// Unit and mock-DOM tests for shared dialog and menu modules (#1209):
// - Pure logic in web/js/core/dialog-pure.js and web/js/core/menu-pure.js
// - DOM controllers in web/js/core/dialog.js and web/js/core/menu.js (LIFO stack, Escape yielding,
//   Tab focus trap, focus return, arrow/Home/End navigation, outside click, listener cleanup)

import assert from 'node:assert/strict';
import test from 'node:test';

import {
  DIALOG_ROLES,
  FOCUSABLE_SELECTOR,
  dialogAttributes,
  dialogKeyDecision,
  isFormFieldTag,
  nextTabIndex,
  normalizeDialogRole,
  pushDialogEntry,
  removeDialogEntry,
  topDialogEntry,
} from '../../../web/js/core/dialog-pure.js';
import {
  MENU_ITEM_SELECTOR,
  computeMenuPosition,
  menuKeyDecision,
  nextMenuIndex,
  normalizeMenuItems,
} from '../../../web/js/core/menu-pure.js';
import {
  bindDialog,
  closeTopDialog,
  hasOpenDialog,
  openDialog,
} from '../../../web/js/core/dialog.js';
import {
  bindMenu,
  closeActiveMenu,
  fillMenuItems,
  hasOpenMenu,
  openFloatingMenu,
} from '../../../web/js/core/menu.js';

// ---- Pure tests: dialog-pure.js ----

test('dialog-pure: normalizeDialogRole and dialogAttributes produce closed-set ARIA attributes', () => {
  assert.deepEqual([...DIALOG_ROLES], ['dialog', 'alertdialog']);
  assert.equal(normalizeDialogRole('alertdialog'), 'alertdialog');
  assert.equal(normalizeDialogRole('dialog'), 'dialog');
  assert.equal(normalizeDialogRole('other'), 'dialog');
  assert.equal(normalizeDialogRole(null), 'dialog');

  assert.deepEqual(dialogAttributes({ role: 'alertdialog', modal: true, labelledBy: 't1', describedBy: 'd1' }), {
    role: 'alertdialog',
    'aria-modal': 'true',
    'aria-labelledby': 't1',
    'aria-describedby': 'd1',
  });
  assert.deepEqual(dialogAttributes({ modal: false, label: 'Filters' }), {
    role: 'dialog',
    'aria-label': 'Filters',
  });
  assert.ok(FOCUSABLE_SELECTOR.includes('button:not([disabled])'));
});

test('dialog-pure: LIFO stack helpers and nextTabIndex wrap correctly', () => {
  let stack = [];
  assert.equal(topDialogEntry(stack), null);
  stack = pushDialogEntry(stack, { id: 1 });
  stack = pushDialogEntry(stack, { id: 2 });
  assert.equal(topDialogEntry(stack)?.id, 2);

  // Promoting existing entry moves it to top without duplicating.
  stack = pushDialogEntry(stack, { id: 1 });
  assert.deepEqual(stack.map((x) => x.id), [2, 1]);
  stack = removeDialogEntry(stack, 1);
  assert.deepEqual(stack.map((x) => x.id), [2]);

  assert.equal(nextTabIndex(0, 3, false), 1);
  assert.equal(nextTabIndex(2, 3, false), 0);
  assert.equal(nextTabIndex(0, 3, true), 2);
  assert.equal(nextTabIndex(2, 3, true), 1);
  assert.equal(nextTabIndex(-1, 3, false), 0);
  assert.equal(nextTabIndex(-1, 3, true), 2);
  assert.equal(nextTabIndex(0, 0, false), -1);
});

test('dialog-pure: isFormFieldTag and dialogKeyDecision handle Escape, blur-first, and Tab trap', () => {
  assert.equal(isFormFieldTag('input'), true);
  assert.equal(isFormFieldTag('TEXTAREA'), true);
  assert.equal(isFormFieldTag('select'), true);
  assert.equal(isFormFieldTag('button'), false);

  assert.equal(dialogKeyDecision({ key: 'Escape' }, { isTop: false }).action, 'ignore');
  assert.equal(dialogKeyDecision({ key: 'Escape' }, { isTop: true, blocked: true }).action, 'ignore');
  assert.equal(dialogKeyDecision({ key: 'Escape' }, { isTop: true, closeOnEscape: false }).action, 'ignore');
  assert.deepEqual(
    dialogKeyDecision({ key: 'Escape' }, { isTop: true, blurFieldOnEscape: true, inField: true }),
    { action: 'blur', preventDefault: true, stopPropagation: true, focusIndex: -1 },
  );
  assert.deepEqual(
    dialogKeyDecision({ key: 'Escape' }, { isTop: true, blurFieldOnEscape: true, inField: false }),
    { action: 'close', preventDefault: true, stopPropagation: true, focusIndex: -1 },
  );

  assert.deepEqual(
    dialogKeyDecision({ key: 'Tab', shiftKey: false }, { isTop: true, modal: true, focusableCount: 3, insideDialog: true, currentIndex: 2 }),
    { action: 'trap', preventDefault: true, stopPropagation: false, focusIndex: 0 },
  );
  assert.deepEqual(
    dialogKeyDecision({ key: 'Tab', shiftKey: true }, { isTop: true, modal: true, focusableCount: 3, insideDialog: false }),
    { action: 'trap', preventDefault: true, stopPropagation: false, focusIndex: 2 },
  );
  assert.equal(dialogKeyDecision({ key: 'Tab' }, { isTop: true, modal: false, focusableCount: 3 }).action, 'ignore');
});

// ---- Pure tests: menu-pure.js ----

test('menu-pure: normalizeMenuItems and nextMenuIndex normalize specs and wrap around', () => {
  const fn = () => {};
  const items = normalizeMenuItems([
    null,
    false,
    { label: 'Edit', action: fn },
    '-',
    { label: 'French', role: 'menuitemradio', checked: true },
    { label: 'Delete', danger: true, disabled: true, onSelect: fn },
  ]);
  assert.equal(items.length, 4);
  assert.equal(items[0].role, 'menuitem');
  assert.equal(items[0].onSelect, fn);
  assert.equal(items[1].separator, true);
  assert.equal(items[2].role, 'menuitemradio');
  assert.equal(items[3].danger, true);
  assert.equal(items[3].disabled, true);

  assert.equal(nextMenuIndex(-1, 3, 1), 0);
  assert.equal(nextMenuIndex(-1, 3, -1), 2);
  assert.equal(nextMenuIndex(2, 3, 1), 0);
  assert.equal(nextMenuIndex(0, 3, -1), 2);
  assert.equal(nextMenuIndex(0, 0, 1), -1);
  assert.ok(MENU_ITEM_SELECTOR.includes('[role="menuitem"]'));
});

test('menu-pure: menuKeyDecision enforces Escape, Tab, orientation, Home/End, and text-input guard', () => {
  assert.deepEqual(menuKeyDecision({ key: 'Escape' }), {
    action: 'close', nextIndex: -1, restoreFocus: true, preventDefault: true, stopPropagation: true,
  });
  assert.deepEqual(menuKeyDecision({ key: 'Tab' }, { closeOnTab: true }), {
    action: 'close', nextIndex: -1, restoreFocus: false, preventDefault: false, stopPropagation: false,
  });
  assert.equal(menuKeyDecision({ key: 'Tab' }, { closeOnTab: false }).action, 'ignore');
  assert.equal(menuKeyDecision({ key: 'ArrowDown' }, { count: 3, inTextInput: true }).action, 'ignore');
  assert.equal(menuKeyDecision({ key: 'ArrowDown', ctrlKey: true }, { count: 3 }).action, 'ignore');
  assert.equal(menuKeyDecision({ key: 'ArrowRight' }, { orientation: 'vertical', count: 3 }).action, 'ignore');

  assert.equal(menuKeyDecision({ key: 'ArrowDown' }, { orientation: 'vertical', activeIndex: 0, count: 3 }).nextIndex, 1);
  assert.equal(menuKeyDecision({ key: 'ArrowRight' }, { orientation: 'horizontal', activeIndex: 2, count: 3 }).nextIndex, 0);
  assert.equal(menuKeyDecision({ key: 'Home' }, { activeIndex: 2, count: 3 }).nextIndex, 0);
  assert.equal(menuKeyDecision({ key: 'End' }, { activeIndex: 0, count: 3 }).nextIndex, 2);
});

test('menu-pure: computeMenuPosition clamps horizontally and flips upward when bottom overflows', () => {
  const bottomPos = computeMenuPosition(
    { left: 200, right: 240, top: 40, bottom: 72 },
    { width: 220, height: 120 },
    { width: 1024, height: 768 },
  );
  assert.equal(bottomPos.placement, 'bottom');
  assert.equal(bottomPos.top, 76);
  assert.equal(bottomPos.width, 300);

  const flippedPos = computeMenuPosition(
    { left: 10, right: 50, top: 700, bottom: 730 },
    { width: 200, height: 160 },
    { width: 320, height: 768 },
    { align: 'left' },
  );
  assert.equal(flippedPos.placement, 'top');
  assert.equal(flippedPos.top, 536);
  assert.equal(flippedPos.left, 10);
});

// ---- Mock DOM harness for dialog.js and menu.js ----

function createMockDomEnv() {
  const docListeners = { capture: new Map(), bubble: new Map() };
  const winListeners = new Map();
  let activeElement = null;

  class MockNode {}

  class MockElement extends MockNode {
    constructor(tagName) {
      super();
      this.tagName = String(tagName).toUpperCase();
      this.nodeType = 1;
      this.children = [];
      this.parentNode = null;
      this.className = '';
      this.textContent = '';
      this.hidden = false;
      this.disabled = false;
      this.tabIndex = 0;
      this.dataset = {};
      this.attrs = new Map();
      this.listeners = new Map();
      this.style = { props: {}, setProperty: (k, v) => { this.style.props[k] = v; } };
      this.classList = {
        add: (...cls) => {
          const set = new Set(this.className.split(/\s+/).filter(Boolean));
          for (const c of cls) set.add(c);
          this.className = [...set].join(' ');
        },
        remove: (...cls) => {
          const set = new Set(this.className.split(/\s+/).filter(Boolean));
          for (const c of cls) set.delete(c);
          this.className = [...set].join(' ');
        },
        contains: (c) => this.className.split(/\s+/).includes(c),
      };
    }

    get isConnected() {
      let cur = this;
      while (cur) {
        if (cur === doc.body || cur === doc.documentElement) return true;
        cur = cur.parentNode;
      }
      return false;
    }

    get offsetParent() {
      return this.hidden ? null : this;
    }

    setAttribute(k, v) {
      this.attrs.set(k, String(v));
      if (k === 'disabled') this.disabled = true;
      if (k === 'tabindex') this.tabIndex = Number(v);
    }

    getAttribute(k) {
      return this.attrs.has(k) ? this.attrs.get(k) : null;
    }

    removeAttribute(k) {
      this.attrs.delete(k);
    }

    append(...nodes) {
      for (const n of nodes) {
        if (n == null) continue;
        if (typeof n === 'string') {
          this.textContent += n;
        } else {
          if (n.parentNode) n.parentNode.removeChild(n);
          n.parentNode = this;
          this.children.push(n);
        }
      }
    }

    appendChild(n) {
      this.append(n);
      return n;
    }

    removeChild(n) {
      this.children = this.children.filter((c) => c !== n);
      if (n.parentNode === this) n.parentNode = null;
      return n;
    }

    remove() {
      if (this.parentNode) this.parentNode.removeChild(this);
    }

    replaceChildren(...nodes) {
      for (const c of this.children) c.parentNode = null;
      this.children = [];
      this.append(...nodes);
    }

    contains(node) {
      let cur = node;
      while (cur) {
        if (cur === this) return true;
        cur = cur.parentNode;
      }
      return false;
    }

    closest(selector) {
      const parts = selector.split(',').map((s) => s.trim()).filter(Boolean);
      let cur = this;
      while (cur) {
        if (parts.some((sel) => matchesSimpleSelector(cur, sel))) return cur;
        cur = cur.parentNode;
      }
      return null;
    }

    querySelectorAll(selector) {
      const parts = selector.split(',').map((s) => s.trim()).filter(Boolean);
      const out = [];
      const walk = (node) => {
        for (const ch of node.children) {
          if (parts.some((sel) => matchesSimpleSelector(ch, sel))) out.push(ch);
          walk(ch);
        }
      };
      walk(this);
      return out;
    }

    querySelector(selector) {
      return this.querySelectorAll(selector)[0] || null;
    }

    addEventListener(type, fn) {
      if (!this.listeners.has(type)) this.listeners.set(type, []);
      this.listeners.get(type).push(fn);
    }

    removeEventListener(type, fn) {
      const arr = this.listeners.get(type);
      if (arr) this.listeners.set(type, arr.filter((f) => f !== fn));
    }

    focus() {
      activeElement = this;
    }

    blur() {
      if (activeElement === this) activeElement = doc.body;
    }

    getBoundingClientRect() {
      return { left: 100, right: 160, top: 20, bottom: 52, width: 60, height: 32 };
    }
  }

  function matchesSimpleSelector(el, sel) {
    if (!el || el.nodeType !== 1) return false;
    // Handle compound selectors like button:not([disabled]) or [role="menuitem"]:not([disabled]):not([hidden])
    let rest = sel;
    const notMatches = [...rest.matchAll(/:not\(([^)]+)\)/g)];
    for (const m of notMatches) {
      if (matchesSimpleSelector(el, m[1])) return false;
      rest = rest.replace(m[0], '');
    }
    const attrMatches = [...rest.matchAll(/\[([^\]=]+)(?:="([^"]*)")?\]/g)];
    for (const m of attrMatches) {
      const [, attrName, attrVal] = m;
      const actual = attrName === 'disabled' ? (el.disabled ? '' : null)
        : attrName === 'hidden' ? (el.hidden ? '' : null)
          : el.getAttribute(attrName);
      if (actual === null) return false;
      if (attrVal !== undefined && actual !== attrVal) return false;
      rest = rest.replace(m[0], '');
    }
    const classMatches = [...rest.matchAll(/\.([\w-]+)/g)];
    for (const m of classMatches) {
      if (!el.classList.contains(m[1])) return false;
      rest = rest.replace(m[0], '');
    }
    const tag = rest.trim();
    if (tag && el.tagName !== tag.toUpperCase()) return false;
    return true;
  }

  const html = new MockElement('html');
  const body = new MockElement('body');
  html.append(body);
  activeElement = body;

  const doc = {
    documentElement: html,
    body,
    get activeElement() { return activeElement; },
    createElement: (tag) => new MockElement(tag),
    createTextNode: (text) => Object.assign(new MockNode(), { nodeType: 3, textContent: String(text), children: [] }),
    addEventListener(type, fn, capture = false) {
      const bucket = capture ? docListeners.capture : docListeners.bubble;
      if (!bucket.has(type)) bucket.set(type, []);
      bucket.get(type).push(fn);
    },
    removeEventListener(type, fn, capture = false) {
      const bucket = capture ? docListeners.capture : docListeners.bubble;
      const arr = bucket.get(type);
      if (arr) bucket.set(type, arr.filter((f) => f !== fn));
    },
    querySelector: (s) => body.querySelector(s),
    querySelectorAll: (s) => body.querySelectorAll(s),
  };

  function makeEvent(type, extra = {}) {
    const ev = {
      type,
      defaultPrevented: false,
      propagationStopped: false,
      preventDefault() { ev.defaultPrevented = true; },
      stopPropagation() { ev.propagationStopped = true; },
      ...extra,
    };
    return ev;
  }

  function dispatchDocEvent(type, extra = {}) {
    const ev = makeEvent(type, extra);
    for (const fn of [...(docListeners.capture.get(type) || [])]) {
      fn(ev);
      if (ev.propagationStopped) return ev;
    }
    if (extra.target && extra.target.listeners) {
      for (const fn of [...(extra.target.listeners.get(type) || [])]) {
        fn(ev);
        if (ev.propagationStopped) return ev;
      }
      let cur = extra.target.parentNode;
      while (cur && !ev.propagationStopped) {
        for (const fn of [...(cur.listeners.get(type) || [])]) {
          fn(ev);
          if (ev.propagationStopped) return ev;
        }
        cur = cur.parentNode;
      }
    }
    for (const fn of [...(docListeners.bubble.get(type) || [])]) {
      fn(ev);
      if (ev.propagationStopped) return ev;
    }
    return ev;
  }

  function dispatchElEvent(el, type, extra = {}) {
    return dispatchDocEvent(type, { target: el, ...extra });
  }

  const win = {
    innerWidth: 1024,
    innerHeight: 768,
    addEventListener(type, fn) {
      if (!winListeners.has(type)) winListeners.set(type, []);
      winListeners.get(type).push(fn);
    },
    removeEventListener(type, fn) {
      const arr = winListeners.get(type);
      if (arr) winListeners.set(type, arr.filter((f) => f !== fn));
    },
  };

  return { doc, win, docListeners, winListeners, dispatchDocEvent, dispatchElEvent, MockNode, MockElement };
}

function withDom(fn) {
  const env = createMockDomEnv();
  const prevDoc = globalThis.document;
  const prevWin = globalThis.window;
  const prevNode = globalThis.Node;
  globalThis.document = env.doc;
  globalThis.window = env.win;
  globalThis.Node = env.MockNode;
  return Promise.resolve()
    .then(() => fn(env))
    .finally(() => {
      closeActiveMenu(false);
      while (hasOpenDialog()) closeTopDialog({ restoreFocus: false });
      if (prevDoc === undefined) delete globalThis.document;
      else globalThis.document = prevDoc;
      if (prevWin === undefined) delete globalThis.window;
      else globalThis.window = prevWin;
      if (prevNode === undefined) delete globalThis.Node;
      else globalThis.Node = prevNode;
    });
}

// ---- DOM tests: dialog.js & menu.js ----

test('dialog.js: LIFO stack, Tab focus trap, blurFieldOnEscape, and focus return', async () => {
  await withDom((env) => {
    const trigger1 = env.doc.createElement('button');
    const trigger2 = env.doc.createElement('button');
    env.doc.body.append(trigger1, trigger2);
    trigger1.focus();

    const inp1 = env.doc.createElement('input');
    const ok1 = env.doc.createElement('button');
    const dlg1 = openDialog({
      role: 'dialog',
      modal: true,
      label: 'First',
      trigger: trigger1,
      blurFieldOnEscape: true,
      children: [inp1, ok1],
    });
    assert.equal(hasOpenDialog(), true);
    assert.equal(dlg1.el.getAttribute('role'), 'dialog');
    assert.equal(dlg1.el.getAttribute('aria-modal'), 'true');
    assert.equal(trigger1.getAttribute('aria-expanded'), 'true');
    assert.equal(env.doc.activeElement, inp1);

    // Tab wraps forward through focusable children and Shift+Tab wraps back.
    env.dispatchDocEvent('keydown', { key: 'Tab', shiftKey: false });
    assert.equal(env.doc.activeElement, ok1);
    env.dispatchDocEvent('keydown', { key: 'Tab', shiftKey: false });
    assert.equal(env.doc.activeElement, inp1);
    env.dispatchDocEvent('keydown', { key: 'Tab', shiftKey: true });
    assert.equal(env.doc.activeElement, ok1);

    // Push a second alertdialog on top (LIFO).
    trigger2.focus();
    const cancel2 = env.doc.createElement('button');
    const dlg2 = openDialog({
      role: 'alertdialog',
      modal: true,
      label: 'Confirm',
      trigger: trigger2,
      children: [cancel2],
    });
    assert.equal(dlg2.el.getAttribute('role'), 'alertdialog');
    assert.equal(env.doc.activeElement, cancel2);

    // Escape closes top dialog first and restores focus to trigger2.
    env.dispatchDocEvent('keydown', { key: 'Escape' });
    assert.equal(dlg2.isOpen(), false);
    assert.equal(dlg1.isOpen(), true);
    assert.equal(env.doc.activeElement, trigger2);

    // First Escape inside input with blurFieldOnEscape blurs field instead of closing dlg1.
    inp1.focus();
    env.dispatchDocEvent('keydown', { key: 'Escape' });
    assert.equal(dlg1.isOpen(), true);
    assert.notEqual(env.doc.activeElement, inp1);

    // Second Escape closes dlg1 and restores focus to trigger1; listeners detach cleanly.
    env.dispatchDocEvent('keydown', { key: 'Escape' });
    assert.equal(dlg1.isOpen(), false);
    assert.equal(hasOpenDialog(), false);
    assert.equal(env.doc.activeElement, trigger1);
    assert.equal(trigger1.getAttribute('aria-expanded'), 'false');
    assert.equal((env.docListeners.capture.get('keydown') || []).length, 0);
  });
});

test('dialog.js + menu.js: Escape closes an open menu before the underlying dialog', async () => {
  await withDom((env) => {
    const dlgTrigger = env.doc.createElement('button');
    const menuTrigger = env.doc.createElement('button');
    const menuPanel = env.doc.createElement('div');
    menuPanel.hidden = true;
    const m1 = env.doc.createElement('button');
    m1.setAttribute('role', 'menuitem');
    const m2 = env.doc.createElement('button');
    m2.setAttribute('role', 'menuitem');
    menuPanel.append(m1, m2);
    env.doc.body.append(dlgTrigger);

    const dlg = openDialog({
      label: 'Sheet',
      trigger: dlgTrigger,
      children: [menuTrigger, menuPanel],
    });
    const menuCtrl = bindMenu({
      trigger: menuTrigger,
      panel: menuPanel,
      label: 'Actions',
    });

    env.dispatchElEvent(menuTrigger, 'click');
    assert.equal(menuCtrl.isOpen(), true);
    assert.equal(hasOpenMenu(), true);
    assert.equal(env.doc.activeElement, m1);

    // ArrowDown and Home/End navigate menu items.
    env.dispatchDocEvent('keydown', { key: 'ArrowDown' });
    assert.equal(env.doc.activeElement, m2);
    env.dispatchDocEvent('keydown', { key: 'Home' });
    assert.equal(env.doc.activeElement, m1);
    env.dispatchDocEvent('keydown', { key: 'End' });
    assert.equal(env.doc.activeElement, m2);

    // Escape closes the menu ONLY, restoring focus to menuTrigger while dlg stays open.
    env.dispatchDocEvent('keydown', { key: 'Escape' });
    assert.equal(hasOpenMenu(), false);
    assert.equal(dlg.isOpen(), true);
    assert.equal(env.doc.activeElement, menuTrigger);

    // Next Escape closes the dialog and restores focus to dlgTrigger.
    env.dispatchDocEvent('keydown', { key: 'Escape' });
    assert.equal(hasOpenDialog(), false);
    assert.equal(env.doc.activeElement, dlgTrigger);
    menuCtrl.destroy();
  });
});

test('menu.js: fillMenuItems, outside click, ArrowDown on trigger, and listener cleanup', async () => {
  await withDom((env) => {
    const trig = env.doc.createElement('button');
    const panel = env.doc.createElement('div');
    panel.hidden = true;
    const outside = env.doc.createElement('div');
    env.doc.body.append(trig, panel, outside);

    let selected = 0;
    fillMenuItems(panel, [
      { label: 'One', onSelect: () => { selected += 1; } },
      '-',
      { label: 'Disabled', disabled: true, onSelect: () => { selected += 99; } },
      { label: 'Two', onSelect: () => { selected += 2; } },
    ]);

    const ctrl = bindMenu({ trigger: trig, panel, label: 'Test menu' });
    assert.equal(trig.getAttribute('aria-haspopup'), 'menu');
    assert.equal(trig.getAttribute('aria-expanded'), 'false');

    // ArrowDown on trigger opens and focuses first enabled item.
    env.dispatchElEvent(trig, 'keydown', { key: 'ArrowDown' });
    assert.equal(ctrl.isOpen(), true);
    assert.equal(trig.getAttribute('aria-expanded'), 'true');
    const items = panel.querySelectorAll('[role="menuitem"]:not([disabled])');
    assert.equal(items.length, 2);
    assert.equal(env.doc.activeElement, items[0]);

    // Clicking outside closes without restoring focus to trigger.
    env.dispatchElEvent(outside, 'click');
    assert.equal(ctrl.isOpen(), false);
    assert.equal(hasOpenMenu(), false);
    assert.equal((env.docListeners.capture.get('keydown') || []).length, 0);
    assert.equal((env.winListeners.get('resize') || []).length, 0);

    // Reopen and click second item.
    ctrl.open();
    env.dispatchElEvent(items[1], 'click');
    assert.equal(selected, 2);
    assert.equal(ctrl.isOpen(), false);
    ctrl.destroy();
  });
});

test('menu.js: openFloatingMenu mounts portal, populates async items, and closes cleanly', async () => {
  await withDom(async (env) => {
    const anchor = env.doc.createElement('button');
    env.doc.body.append(anchor);
    let ran = false;

    const ctrl = await openFloatingMenu({
      anchor,
      loadingText: 'Loading…',
      fill: async () => ({
        title: 'Actions',
        items: [{ label: 'Run', onSelect: () => { ran = true; } }],
      }),
    });

    assert.equal(ctrl.isOpen(), true);
    assert.equal(hasOpenMenu(), true);
    const btn = env.doc.body.querySelector('.gs-item');
    assert.ok(btn);
    env.dispatchElEvent(btn, 'click');
    assert.equal(ran, true);
    assert.equal(ctrl.isOpen(), false);
    assert.equal(env.doc.body.querySelector('.gs-menu'), null);
  });
});

test('dialog.js: bindDialog handles toggle, outside click, and destroy cleanup', async () => {
  await withDom((env) => {
    const trig = env.doc.createElement('button');
    const pop = env.doc.createElement('div');
    pop.hidden = true;
    const insideBtn = env.doc.createElement('button');
    pop.append(insideBtn);
    const outside = env.doc.createElement('div');
    env.doc.body.append(trig, pop, outside);

    const ctrl = bindDialog({ trigger: trig, panel: pop, label: 'Popover' });
    assert.equal(trig.getAttribute('aria-haspopup'), 'dialog');

    env.dispatchElEvent(trig, 'click');
    assert.equal(ctrl.isOpen(), true);
    assert.equal(pop.hidden, false);
    assert.equal(env.doc.activeElement, insideBtn);

    env.dispatchElEvent(outside, 'click');
    assert.equal(ctrl.isOpen(), false);
    assert.equal(pop.hidden, true);
    assert.equal(hasOpenDialog(), false);

    ctrl.destroy();
  });
});
