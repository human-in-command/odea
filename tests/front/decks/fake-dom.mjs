export function installFakeDom(fetchHandler) {
  const realSetTimeout = globalThis.setTimeout;
  const realClearTimeout = globalThis.clearTimeout;
  const timers = new Set();
  const saved = {
    window: globalThis.window,
    document: globalThis.document,
    Node: globalThis.Node,
    fetch: globalThis.fetch,
    location: globalThis.location,
    localStorage: globalThis.localStorage,
    CustomEvent: globalThis.CustomEvent,
    innerWidth: globalThis.innerWidth,
    history: globalThis.history,
    matchMedia: globalThis.matchMedia,
    requestAnimationFrame: globalThis.requestAnimationFrame,
    cancelAnimationFrame: globalThis.cancelAnimationFrame,
    getComputedStyle: globalThis.getComputedStyle,
    getSelection: globalThis.getSelection,
    setTimeout: globalThis.setTimeout,
    clearTimeout: globalThis.clearTimeout,
    addEventListener: globalThis.addEventListener,
    removeEventListener: globalThis.removeEventListener,
    dispatchEvent: globalThis.dispatchEvent,
  };

  class FakeNode {
    constructor(nodeType) {
      this.nodeType = nodeType;
      this.children = [];
      this.parentNode = null;
      this._textContent = '';
    }
    get childNodes() { return this.children; }
    get parentElement() {
      return this.parentNode && this.parentNode.nodeType === 1 ? this.parentNode : null;
    }
    get textContent() {
      if (this.nodeType === 3) return this._textContent;
      return this._textContent + this.children.map((c) => c.textContent).join('');
    }
    set textContent(v) {
      this._textContent = String(v ?? '');
      this.children = [];
    }
    get firstChild() { return this.children[0] || null; }
    get childElementCount() { return this.children.filter((c) => c.nodeType === 1).length; }
    appendChild(child) {
      if (child && child.nodeType === 11) {
        for (const grand of [...child.children]) this.appendChild(grand);
        return child;
      }
      if (child) {
        if (child.parentNode) child.parentNode.removeChild(child);
        child.parentNode = this;
        this.children.push(child);
      }
      return child;
    }
    removeChild(child) {
      const idx = this.children.indexOf(child);
      if (idx >= 0) {
        this.children.splice(idx, 1);
        child.parentNode = null;
      }
      return child;
    }
    remove() {
      if (this.parentNode) this.parentNode.removeChild(this);
    }
    append(...items) {
      for (const item of items) {
        if (item == null || item === false) continue;
        this.appendChild(item instanceof FakeNode ? item : createTextNode(String(item)));
      }
    }
    replaceChildren(...items) {
      for (const c of [...this.children]) c.parentNode = null;
      this.children = [];
      this._textContent = '';
      this.append(...items);
    }
    contains(other) {
      if (!other) return false;
      if (other === this) return true;
      return this.children.some((c) => c === other || (c.contains && c.contains(other)));
    }
  }

  function createTextNode(t) {
    const n = new FakeNode(3);
    n.nodeName = '#text';
    n._textContent = String(t ?? '');
    return n;
  }

  function matchSimple(el, sel) {
    if (!el || el.nodeType !== 1) return false;
    let rest = sel.trim();
    if (!rest) return false;
    const tagMatch = rest.match(/^([a-zA-Z][\w-]*)/);
    if (tagMatch) {
      if (el.tagName !== tagMatch[1].toUpperCase()) return false;
      rest = rest.slice(tagMatch[1].length);
    }
    while (rest) {
      if (rest[0] === '.') {
        const m = rest.match(/^\.([\w-]+)/);
        if (!m || !el.classList.contains(m[1])) return false;
        rest = rest.slice(m[0].length);
      } else if (rest[0] === '#') {
        const m = rest.match(/^#([\w-]+)/);
        if (!m || el.id !== m[1]) return false;
        rest = rest.slice(m[0].length);
      } else if (rest.startsWith(':not(')) {
        const end = rest.indexOf(')');
        const inner = rest.slice(5, end);
        if (matchSimple(el, inner)) return false;
        rest = rest.slice(end + 1);
      } else if (rest[0] === '[') {
        const m = rest.match(/^\[([\w-]+)(?:="([^"]*)")?\]/);
        if (!m) return false;
        const val = m[1] === 'hidden' ? (el.hidden ? '' : null)
          : m[1] === 'disabled' ? (el.disabled ? '' : null)
          : el.getAttribute(m[1]);
        if (m[2] !== undefined ? val !== m[2] : val === null) return false;
        rest = rest.slice(m[0].length);
      } else {
        return false;
      }
    }
    return true;
  }

  function matchSelector(el, sel) {
    return sel.split(',').map((s) => s.trim()).filter(Boolean).some((alt) => {
      const tokens = alt.replace(/\s*>\s*/g, ' > ').trim().split(/\s+/);
      let cur = el;
      let i = tokens.length - 1;
      if (!matchSimple(cur, tokens[i])) return false;
      i -= 1;
      while (i >= 0) {
        if (tokens[i] === '>') {
          i -= 1;
          cur = cur.parentElement;
          if (!cur || !matchSimple(cur, tokens[i])) return false;
          i -= 1;
        } else {
          cur = cur.parentElement;
          while (cur && !matchSimple(cur, tokens[i])) cur = cur.parentElement;
          if (!cur) return false;
          i -= 1;
        }
      }
      return true;
    });
  }

  function createElement(tag) {
    const el = new FakeNode(1);
    el.tagName = String(tag).toUpperCase();
    el.nodeName = el.tagName;
    el.attributes = {};
    el.dataset = {};
    el.style = { setProperty(k, v) { this[k] = v; } };
    el.hidden = false;
    el.disabled = false;
    el.inert = false;
    el.id = '';
    el.title = '';
    el.value = '';
    el.scrollTop = 0;
    el.scrollHeight = 100;
    el.clientHeight = 100;
    el.listeners = {};
    el._classes = new Set();
    Object.defineProperty(el, 'isConnected', {
      get: () => fakeDoc.documentElement.contains(el),
    });
    Object.defineProperty(el, 'offsetParent', {
      get: () => (el.hidden ? null : {}),
    });
    el.classList = {
      add: (...cs) => cs.forEach((c) => { if (c) el._classes.add(c); }),
      remove: (...cs) => cs.forEach((c) => el._classes.delete(c)),
      contains: (c) => el._classes.has(c),
      toggle: (c, f) => {
        const on = f === undefined ? !el._classes.has(c) : !!f;
        if (on) el._classes.add(c); else el._classes.delete(c);
        return on;
      },
    };
    Object.defineProperty(el, 'className', {
      get: () => [...el._classes].join(' '),
      set: (v) => { el._classes = new Set(String(v || '').split(/\s+/).filter(Boolean)); },
    });
    el.setAttribute = (k, v) => {
      el.attributes[k] = String(v);
      if (k === 'id') el.id = String(v);
      if (k === 'title') el.title = String(v);
      if (k === 'hidden') el.hidden = true;
      if (k === 'disabled') el.disabled = true;
      if (k.startsWith('data-')) {
        const camel = k.slice(5).replace(/-([a-z])/g, (_, ch) => ch.toUpperCase());
        el.dataset[camel] = String(v);
      }
    };
    el.getAttribute = (k) => {
      if (k in el.attributes) return el.attributes[k];
      if (k.startsWith('data-')) {
        const camel = k.slice(5).replace(/-([a-z])/g, (_, ch) => ch.toUpperCase());
        if (camel in el.dataset) return String(el.dataset[camel]);
      }
      return null;
    };
    el.removeAttribute = (k) => {
      delete el.attributes[k];
      if (k === 'hidden') el.hidden = false;
      if (k === 'disabled') el.disabled = false;
    };
    el.addEventListener = (type, fn) => {
      if (!el.listeners[type]) el.listeners[type] = [];
      el.listeners[type].push(fn);
    };
    el.removeEventListener = (type, fn) => {
      if (!el.listeners[type]) return;
      el.listeners[type] = el.listeners[type].filter((f) => f !== fn);
    };
    el.dispatchEvent = (ev) => {
      ev.target = ev.target || el;
      ev.currentTarget = el;
      for (const fn of [...(el.listeners[ev.type] || [])]) fn(ev);
      return true;
    };
    el.click = () => { if (!el.disabled && el.getAttribute?.('disabled') == null) el.dispatchEvent({ type: 'click', preventDefault() {}, stopPropagation() {} }); };
    el.focus = () => { fakeDoc.activeElement = el; };
    el.scrollIntoView = () => {};
    el.matches = (sel) => matchSelector(el, sel);
    el.closest = (sel) => {
      let cur = el;
      while (cur) {
        if (matchSelector(cur, sel)) return cur;
        cur = cur.parentElement;
      }
      return null;
    };
    el.querySelectorAll = (sel) => {
      const out = [];
      const walk = (node) => {
        for (const c of node.children) {
          if (c.nodeType === 1) {
            if (matchSelector(c, sel)) out.push(c);
            walk(c);
          }
        }
      };
      walk(el);
      return out;
    };
    el.querySelector = (sel) => el.querySelectorAll(sel)[0] || null;
    return el;
  }

  const fakeDoc = {
    activeElement: null,
    listeners: {},
    createElement,
    createElementNS: (_ns, tag) => createElement(tag),
    createTextNode,
    createDocumentFragment: () => new FakeNode(11),
    addEventListener: (type, fn) => {
      if (!fakeDoc.listeners[type]) fakeDoc.listeners[type] = [];
      fakeDoc.listeners[type].push(fn);
    },
    removeEventListener: (type, fn) => {
      if (!fakeDoc.listeners[type]) return;
      fakeDoc.listeners[type] = fakeDoc.listeners[type].filter((f) => f !== fn);
    },
    dispatchEvent: (ev) => {
      for (const fn of [...(fakeDoc.listeners[ev.type] || [])]) fn(ev);
      return true;
    },
    querySelector: (sel) => fakeDoc.documentElement.querySelector(sel),
    querySelectorAll: (sel) => fakeDoc.documentElement.querySelectorAll(sel),
  };
  fakeDoc.body = createElement('body');
  const appRoot = createElement('div');
  appRoot.id = 'app';
  appRoot.hidden = true;
  fakeDoc.body.appendChild(appRoot);
  fakeDoc.documentElement = createElement('html');
  fakeDoc.documentElement.appendChild(fakeDoc.body);

  globalThis.Node = FakeNode;
  globalThis.document = fakeDoc;
  globalThis.window = globalThis;
  globalThis.innerWidth = 1280;
  globalThis.location = { pathname: '/', search: '', hash: '', href: 'http://localhost/' };
  globalThis.localStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
  globalThis.history = { pushState: () => {}, replaceState: () => {} };
  globalThis.CustomEvent = class CustomEvent {
    constructor(type, init = {}) { this.type = type; this.detail = init.detail; }
  };
  globalThis.matchMedia = () => ({ matches: false, addEventListener() {}, removeEventListener() {} });
  globalThis.requestAnimationFrame = (cb) => realSetTimeout(cb, 0);
  globalThis.cancelAnimationFrame = (id) => realClearTimeout(id);
  globalThis.getComputedStyle = () => ({ position: 'static' });
  globalThis.getSelection = () => null;
  globalThis.setTimeout = (fn, ms, ...args) => {
    const t = realSetTimeout(fn, ms, ...args);
    timers.add(t);
    if (ms >= 100 && t && typeof t.unref === 'function') t.unref();
    return t;
  };
  globalThis.clearTimeout = (t) => {
    timers.delete(t);
    return realClearTimeout(t);
  };
  globalThis.fetch = async (url, opts) => {
    const res = await fetchHandler(String(url), opts || {});
    return {
      ok: (res.status || 200) < 400,
      status: res.status || 200,
      headers: { get: () => 'application/json' },
      json: async () => res.body,
      text: async () => JSON.stringify(res.body),
    };
  };
  globalThis.addEventListener = fakeDoc.addEventListener;
  globalThis.removeEventListener = fakeDoc.removeEventListener;
  globalThis.dispatchEvent = fakeDoc.dispatchEvent;

  return () => {
    for (const t of timers) realClearTimeout(t);
    for (const [k, v] of Object.entries(saved)) {
      if (v === undefined) delete globalThis[k];
      else globalThis[k] = v;
    }
  };
}
