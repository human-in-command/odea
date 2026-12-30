// Minimal fake DOM for the wiring tests (#2360); not a browser.

export function makeFakeDom() {
  const isEl = (n) => n && n.nodeType === 1;
  function matchesSimple(el, part) {
    let rest = part.replace(/^:scope\s*>\s*/, '');
    if (rest.includes(':not([hidden])')) {
      if (el.hidden === true || el.attrs.hidden != null) return false;
      rest = rest.replace(':not([hidden])', '');
    }
    const attrs = [...rest.matchAll(/\[([^=\]]+)="([^"]*)"\]/g)];
    for (const m of attrs) {
      const key = m[1];
      const actual = key.startsWith('data-')
        ? el.dataset[key.slice(5).replace(/-([a-z])/g, (_, c) => c.toUpperCase())]
        : el.attrs[key];
      if (actual !== m[2]) return false;
      rest = rest.replace(m[0], '');
    }
    const classes = [...rest.matchAll(/\.([a-zA-Z0-9_-]+)/g)].map((m) => m[1]);
    rest = rest.replace(/\.[a-zA-Z0-9_-]+/g, '');
    if (rest && el.tagName !== rest.toUpperCase()) return false;
    return classes.every((c) => el.classList.contains(c));
  }
  function matchesChain(el, chain) {
    const parts = chain.trim().split(/\s+/);
    if (!matchesSimple(el, parts[parts.length - 1])) return false;
    let cur = el.parentNode;
    for (let i = parts.length - 2; i >= 0; i--) {
      while (cur && (!isEl(cur) || !matchesSimple(cur, parts[i]))) cur = cur.parentNode;
      if (!cur) return false;
      cur = cur.parentNode;
    }
    return true;
  }
  function queryAll(root, selector) {
    const out = [];
    const chains = selector.split(',').map((c) => c.trim());
    const direct = chains.filter((c) => c.startsWith(':scope > '));
    const deep = chains.filter((c) => !c.startsWith(':scope > '));
    for (const c of root.children || []) {
      if (!isEl(c)) continue;
      if (direct.some((ch) => matchesSimple(c, ch))) out.push(c);
    }
    const walk = (node) => {
      for (const c of node.children || []) {
        if (!isEl(c)) continue;
        if (deep.some((ch) => matchesChain(c, ch))) out.push(c);
        walk(c);
      }
    };
    walk(root);
    return out;
  }
  class FakeNode {
    constructor() {
      this.children = [];
      this._text = '';
      this.parentNode = null;
    }
    get textContent() {
      if (this.nodeType === 3) return this._text;
      return this._text + this.children.map((c) => c.textContent).join('');
    }
    set textContent(v) {
      this._text = String(v ?? '');
      this.children = [];
    }
    appendChild(c) {
      if (c.parentNode) c.parentNode.removeChild(c);
      c.parentNode = this;
      this.children.push(c);
      return c;
    }
    removeChild(c) {
      const i = this.children.indexOf(c);
      if (i >= 0) this.children.splice(i, 1);
      c.parentNode = null;
      return c;
    }
    append(...ns) {
      for (const n of ns) {
        if (n == null || n === false) continue;
        this.appendChild(isEl(n) || n.nodeType === 3 ? n : createTextNode(String(n)));
      }
    }
    get childNodes() { return this.children; }
    prepend(...ns) {
      const nodes = ns.filter((n) => n != null && n !== false).map((n) => (n.nodeType ? n : createTextNode(String(n))));
      for (const n of nodes) { if (n.parentNode) n.parentNode.removeChild(n); n.parentNode = this; }
      this.children.unshift(...nodes);
    }
    get nextSibling() {
      const p = this.parentNode;
      return p ? p.children[p.children.indexOf(this) + 1] || null : null;
    }
    get parentElement() { return this.parentNode && isEl(this.parentNode) ? this.parentNode : null; }
    remove() { if (this.parentNode) this.parentNode.removeChild(this); }
    before(...ns) {
      const parent = this.parentNode;
      if (!parent) return;
      const idx = parent.children.indexOf(this);
      const nodes = ns.filter((n) => n != null && n !== false)
        .map((n) => (n.nodeType ? n : createTextNode(String(n))));
      for (const n of nodes) n.parentNode = parent;
      parent.children.splice(idx, 0, ...nodes);
    }
    replaceWith(node) {
      const parent = this.parentNode;
      if (!parent) return;
      const idx = parent.children.indexOf(this);
      parent.children[idx] = node;
      node.parentNode = parent;
      this.parentNode = null;
    }
  }
  const createTextNode = (t) => Object.assign(new FakeNode(), { nodeType: 3, _text: String(t) });
  function makeEl(tag) {
    const el = new FakeNode();
    el.nodeType = 1;
    el.tagName = tag.toUpperCase();
    el.attrs = {};
    el.dataset = {};
    el.style = { setProperty() {} };
    el._classes = new Set();
    el._listeners = new Map();
    el.classList = {
      add: (...cs) => cs.forEach((c) => el._classes.add(c)),
      remove: (...cs) => cs.forEach((c) => el._classes.delete(c)),
      toggle: (c, f) => {
        const on = f === undefined ? !el._classes.has(c) : !!f;
        if (on) el._classes.add(c); else el._classes.delete(c);
        return on;
      },
      contains: (c) => el._classes.has(c),
    };
    Object.defineProperty(el, 'className', {
      get: () => [...el._classes].join(' '),
      set: (v) => { el._classes = new Set(String(v || '').split(/\s+/).filter(Boolean)); },
    });
    el.setAttribute = (k, v) => { el.attrs[k] = String(v); };
    el.getAttribute = (k) => (k in el.attrs ? el.attrs[k] : null);
    el.addEventListener = (type, fn, opts) => {
      if (!el._listeners.has(type)) el._listeners.set(type, []);
      el._listeners.get(type).push({ fn, once: !!(opts && opts.once) });
    };
    el.removeEventListener = () => {};
    el.dispatchEvent = (ev) => {
      for (const l of el._listeners.get(ev.type) || []) {
        if (l.once) el._listeners.set(ev.type, el._listeners.get(ev.type).filter((x) => x !== l));
        l.fn(ev);
      }
      return true;
    };
    el.closest = (sel) => {
      for (let n = el; n && isEl(n); n = n.parentNode) if (n.matches(sel)) return n;
      return null;
    };
    el.querySelector = (s) => queryAll(el, s)[0] || null;
    el.querySelectorAll = (s) => queryAll(el, s);
    el.focus = () => {};
    el.replaceChildren = (...ns) => {
      for (const c of [...el.children]) el.removeChild(c);
      el.append(...ns);
    };
    el.matches = (sel) => sel.split(',').some((part) => matchesChain(el, part.trim()));
    return el;
  }
  return { makeEl, createTextNode, Node: FakeNode };
}

export function installDom() {
  const dom = makeFakeDom();
  const keys = ['document', 'window', 'Node', 'localStorage', 'Event', 'requestAnimationFrame'];
  const saved = Object.fromEntries(keys.map((k) => [k, Object.getOwnPropertyDescriptor(globalThis, k)]));
  const app = dom.makeEl('div');
  app.hidden = false;
  globalThis.Node = dom.Node;
  globalThis.document = {
    createElement: dom.makeEl,
    createElementNS: (_ns, tag) => dom.makeEl(tag),
    createTextNode: dom.createTextNode,
    documentElement: { clientWidth: 1440, classList: { add() {}, remove() {}, toggle() {} }, dataset: {}, lang: 'fr' },
    querySelector: (sel) => (sel === '#app' ? app : null),
    querySelectorAll: () => [],
    addEventListener() {},
    removeEventListener() {},
    fonts: { status: 'loaded', addEventListener() {} },
  };
  globalThis.window = { addEventListener() {}, removeEventListener() {}, matchMedia: () => ({ matches: false, addEventListener() {}, removeEventListener() {} }) };
  globalThis.localStorage = { getItem: () => null, setItem() {}, removeItem() {} };
  if (!globalThis.Event) globalThis.Event = class { constructor(type) { this.type = type; } };
  globalThis.requestAnimationFrame = () => 0;
  const restore = () => {
    for (const k of keys) {
      if (saved[k]) Object.defineProperty(globalThis, k, saved[k]);
      else delete globalThis[k];
    }
  };
  return { dom, restore };
}
