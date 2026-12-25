// Shared DOM, ResizeObserver, canvas, and Three.js stubs for behavioral tests of the
// Network screen modules. Zero filesystem reads.

function matchSimple(el, part) {
  if (!el || el.nodeType !== 1) return false;
  let rest = part.trim();
  if (!rest) return false;
  const tagMatch = rest.match(/^[a-zA-Z0-9_-]+/);
  if (tagMatch) {
    if (el.tagName.toLowerCase() !== tagMatch[0].toLowerCase()) return false;
    rest = rest.slice(tagMatch[0].length);
  }
  while (rest.length) {
    if (rest[0] === '#') {
      const m = rest.slice(1).match(/^[\w-]+/);
      if (!m || el.id !== m[0]) return false;
      rest = rest.slice(1 + m[0].length);
    } else if (rest[0] === '.') {
      const m = rest.slice(1).match(/^[\w-]+/);
      if (!m || !el.classList.contains(m[0])) return false;
      rest = rest.slice(1 + m[0].length);
    } else if (rest[0] === '[') {
      const end = rest.indexOf(']');
      if (end < 0) return false;
      const expr = rest.slice(1, end).trim();
      const eq = expr.indexOf('=');
      if (eq < 0) {
        if (el.getAttribute(expr) === null) return false;
      } else {
        const attr = expr.slice(0, eq).trim();
        const want = expr.slice(eq + 1).trim().replace(/^['"]|['"]$/g, '');
        if (el.getAttribute(attr) !== want) return false;
      }
      rest = rest.slice(end + 1);
    } else {
      return false;
    }
  }
  return true;
}

function matchChain(el, chain) {
  const parts = chain.trim().split(/\s+/).filter(Boolean);
  if (!parts.length) return false;
  if (!matchSimple(el, parts[parts.length - 1])) return false;
  let cur = el.parentNode;
  for (let i = parts.length - 2; i >= 0; i -= 1) {
    let found = false;
    while (cur && cur.nodeType === 1) {
      if (matchSimple(cur, parts[i])) {
        found = true;
        cur = cur.parentNode;
        break;
      }
      cur = cur.parentNode;
    }
    if (!found) return false;
  }
  return true;
}

function matchSelector(el, selector) {
  return String(selector).split(',').some((s) => matchChain(el, s));
}

function makeCanvas2DContext() {
  const grad = { addColorStop() {} };
  return {
    font: '',
    fillStyle: '',
    strokeStyle: '',
    lineWidth: 1,
    globalAlpha: 1,
    textAlign: 'left',
    textBaseline: 'alphabetic',
    measureText(text) { return { width: String(text || '').length * 10 }; },
    createLinearGradient() { return grad; },
    createRadialGradient() { return grad; },
    fillRect() {},
    clearRect() {},
    strokeRect() {},
    save() {},
    restore() {},
    translate() {},
    scale() {},
    rotate() {},
    beginPath() {},
    closePath() {},
    moveTo() {},
    lineTo() {},
    arc() {},
    ellipse() {},
    rect() {},
    roundRect() {},
    clip() {},
    quadraticCurveTo() {},
    bezierCurveTo() {},
    fill() {},
    stroke() {},
    fillText() {},
    strokeText() {},
    setLineDash() {},
    drawImage() {},
    getImageData() { return { data: new Uint8ClampedArray(4) }; },
    putImageData() {},
  };
}

export function installFakeDom({ fetchHandler, computedStyle, mediaMatches } = {}) {
  const saved = {
    window: globalThis.window,
    document: globalThis.document,
    Node: globalThis.Node,
    HTMLElement: globalThis.HTMLElement,
    Element: globalThis.Element,
    fetch: globalThis.fetch,
    location: globalThis.location,
    localStorage: globalThis.localStorage,
    navigator: globalThis.navigator,
    history: globalThis.history,
    matchMedia: globalThis.matchMedia,
    getComputedStyle: globalThis.getComputedStyle,
    ResizeObserver: globalThis.ResizeObserver,
    addEventListener: globalThis.addEventListener,
    removeEventListener: globalThis.removeEventListener,
    dispatchEvent: globalThis.dispatchEvent,
    requestAnimationFrame: globalThis.requestAnimationFrame,
    cancelAnimationFrame: globalThis.cancelAnimationFrame,
  };

  class FakeNode {
    constructor(nodeType) {
      this.nodeType = nodeType;
      this.parentNode = null;
      this.childNodes = [];
    }
    get firstChild() { return this.childNodes[0] || null; }
    get lastChild() { return this.childNodes[this.childNodes.length - 1] || null; }
    get nextSibling() {
      if (!this.parentNode) return null;
      const i = this.parentNode.childNodes.indexOf(this);
      return i >= 0 && i + 1 < this.parentNode.childNodes.length ? this.parentNode.childNodes[i + 1] : null;
    }
    remove() {
      if (this.parentNode) this.parentNode.removeChild(this);
    }
  }

  class FakeTextNode extends FakeNode {
    constructor(text) {
      super(3);
      this.nodeValue = String(text);
    }
    get textContent() { return this.nodeValue; }
    set textContent(v) { this.nodeValue = String(v ?? ''); }
  }

  class FakeElement extends FakeNode {
    constructor(tag) {
      super(1);
      this.tagName = String(tag).toUpperCase();
      this.attributes = {};
      this.dataset = {};
      this.style = {
        _props: {},
        setProperty(k, v) { this._props[k] = String(v); this[k] = String(v); },
        getPropertyValue(k) { return this._props[k] || this[k] || ''; },
        removeProperty(k) { delete this._props[k]; delete this[k]; },
      };
      this.hidden = false;
      this.disabled = false;
      this.id = '';
      this.className = '';
      this.value = '';
      this.type = '';
      this.title = '';
      this.clientWidth = 800;
      this.clientHeight = 500;
      this.offsetWidth = 80;
      this.offsetHeight = 20;
      this.width = 0;
      this.height = 0;
      this.listeners = {};
      this.classList = {
        add: (...cls) => {
          const set = new Set(this.className.split(/\s+/).filter(Boolean));
          for (const c of cls) if (c) set.add(c);
          this.className = [...set].join(' ');
        },
        remove: (...cls) => {
          const drop = new Set(cls);
          this.className = this.className.split(/\s+/).filter((c) => c && !drop.has(c)).join(' ');
        },
        contains: (c) => this.className.split(/\s+/).includes(c),
        toggle: (c, force) => {
          const has = this.classList.contains(c);
          const next = force === undefined ? !has : Boolean(force);
          if (next) this.classList.add(c);
          else this.classList.remove(c);
          return next;
        },
      };
    }
    get children() { return this.childNodes.filter((n) => n.nodeType === 1); }
    get textContent() {
      return this.childNodes.map((c) => c.textContent).join('');
    }
    set textContent(v) {
      for (const c of this.childNodes) c.parentNode = null;
      this.childNodes = [];
      const s = v == null ? '' : String(v);
      if (s.length) this.appendChild(new FakeTextNode(s));
    }
    appendChild(child) {
      if (!child) return child;
      if (child.nodeType === 11) {
        for (const grand of [...child.childNodes]) this.appendChild(grand);
        return child;
      }
      if (child.parentNode) child.parentNode.removeChild(child);
      child.parentNode = this;
      this.childNodes.push(child);
      return child;
    }
    insertBefore(child, ref) {
      if (!ref) return this.appendChild(child);
      if (child.nodeType === 11) {
        for (const grand of [...child.childNodes]) this.insertBefore(grand, ref);
        return child;
      }
      if (child.parentNode) child.parentNode.removeChild(child);
      const idx = this.childNodes.indexOf(ref);
      if (idx < 0) return this.appendChild(child);
      child.parentNode = this;
      this.childNodes.splice(idx, 0, child);
      return child;
    }
    removeChild(child) {
      const idx = this.childNodes.indexOf(child);
      if (idx >= 0) {
        this.childNodes.splice(idx, 1);
        child.parentNode = null;
      }
      return child;
    }
    append(...items) {
      for (const item of items) {
        if (item == null || item === false) continue;
        this.appendChild(item instanceof FakeNode ? item : new FakeTextNode(String(item)));
      }
    }
    prepend(...items) {
      const ref = this.firstChild;
      for (const item of items) {
        if (item == null || item === false) continue;
        this.insertBefore(item instanceof FakeNode ? item : new FakeTextNode(String(item)), ref);
      }
    }
    before(...items) {
      if (!this.parentNode) return;
      for (const item of items) {
        if (item == null || item === false) continue;
        this.parentNode.insertBefore(item instanceof FakeNode ? item : new FakeTextNode(String(item)), this);
      }
    }
    after(...items) {
      if (!this.parentNode) return;
      const next = this.parentNode.childNodes[this.parentNode.childNodes.indexOf(this) + 1];
      for (const item of items) this.parentNode.insertBefore(item, next || null);
    }
    replaceChildren(...items) {
      for (const c of this.childNodes) c.parentNode = null;
      this.childNodes = [];
      this.append(...items);
    }
    replaceWith(...items) {
      if (!this.parentNode) return;
      this.before(...items);
      this.remove();
    }
    setAttribute(k, v) {
      const str = String(v);
      this.attributes[k] = str;
      if (k === 'id') this.id = str;
      else if (k === 'class') this.className = str;
      else if (k === 'title') this.title = str;
      else if (k === 'type') this.type = str;
      else if (k === 'value') this.value = str;
      else if (k === 'hidden') this.hidden = true;
      else if (k === 'disabled') this.disabled = true;
      else if (k.startsWith('data-')) {
        const camel = k.slice(5).replace(/-([a-z])/g, (_, ch) => ch.toUpperCase());
        this.dataset[camel] = str;
      }
    }
    getAttribute(k) {
      if (k === 'id') return this.id || null;
      if (k === 'class') return this.className || null;
      if (k in this.attributes) return this.attributes[k];
      if (k.startsWith('data-')) {
        const camel = k.slice(5).replace(/-([a-z])/g, (_, ch) => ch.toUpperCase());
        if (camel in this.dataset) return String(this.dataset[camel]);
      }
      return null;
    }
    removeAttribute(k) {
      delete this.attributes[k];
      if (k === 'hidden') this.hidden = false;
      if (k === 'disabled') this.disabled = false;
    }
    addEventListener(type, fn) {
      (this.listeners[type] ||= []).push(fn);
    }
    removeEventListener(type, fn) {
      if (this.listeners[type]) this.listeners[type] = this.listeners[type].filter((f) => f !== fn);
    }
    dispatchEvent(ev) {
      for (const fn of [...(this.listeners[ev.type] || [])]) fn(ev);
      return true;
    }
    click() {
      this.dispatchEvent({ type: 'click', target: this, stopPropagation() {}, preventDefault() {} });
    }
    focus() { doc.activeElement = this; }
    select() {}
    scrollIntoView() {}
    getBoundingClientRect() {
      return { left: 0, top: 0, right: this.clientWidth, bottom: this.clientHeight, width: this.clientWidth, height: this.clientHeight };
    }
    getContext(kind) {
      if (kind === '2d') return makeCanvas2DContext();
      return null;
    }
    contains(other) {
      let cur = other;
      while (cur) {
        if (cur === this) return true;
        cur = cur.parentNode;
      }
      return false;
    }
    matches(sel) { return matchSelector(this, sel); }
    closest(sel) {
      let cur = this;
      while (cur && cur.nodeType === 1) {
        if (matchSelector(cur, sel)) return cur;
        cur = cur.parentNode;
      }
      return null;
    }
    querySelectorAll(sel) {
      const out = [];
      const walk = (node) => {
        for (const c of node.childNodes) {
          if (c.nodeType !== 1) continue;
          if (matchSelector(c, sel)) out.push(c);
          walk(c);
        }
      };
      walk(this);
      return out;
    }
    querySelector(sel) { return this.querySelectorAll(sel)[0] || null; }
  }

  class FakeFragment extends FakeNode {
    constructor() { super(11); }
    appendChild(c) {
      if (c.parentNode) c.parentNode.removeChild(c);
      c.parentNode = this;
      this.childNodes.push(c);
      return c;
    }
  }

  const winListeners = {};
  const addWinListener = (t, fn) => { (winListeners[t] ||= []).push(fn); };
  const removeWinListener = (t, fn) => {
    if (winListeners[t]) winListeners[t] = winListeners[t].filter((f) => f !== fn);
  };
  const dispatchWinEvent = (ev) => {
    for (const fn of [...(winListeners[ev.type] || [])]) fn(ev);
    return true;
  };

  let styleSource = computedStyle || {};
  let mediaFn = mediaMatches || (() => false);
  const store = new Map();
  const resizeObservers = [];

  class FakeResizeObserver {
    constructor(cb) {
      this.cb = cb;
      this.targets = [];
      resizeObservers.push(this);
    }
    observe(el) { this.targets.push(el); }
    unobserve(el) { this.targets = this.targets.filter((t) => t !== el); }
    disconnect() { this.targets = []; }
    trigger() { this.cb(this.targets.map((target) => ({ target })), this); }
  }

  const doc = {
    documentElement: new FakeElement('html'),
    head: new FakeElement('head'),
    body: new FakeElement('body'),
    activeElement: null,
    hidden: false,
    visibilityState: 'visible',
    listeners: {},
    createElement: (tag) => new FakeElement(tag),
    createElementNS: (_ns, tag) => new FakeElement(tag),
    createTextNode: (text) => new FakeTextNode(text),
    createDocumentFragment: () => new FakeFragment(),
    getElementById: (id) => doc.body.querySelector(`#${id}`),
    querySelector: (sel) => doc.body.querySelector(sel),
    querySelectorAll: (sel) => doc.body.querySelectorAll(sel),
    addEventListener(t, fn) { (this.listeners[t] ||= []).push(fn); },
    removeEventListener(t, fn) {
      if (this.listeners[t]) this.listeners[t] = this.listeners[t].filter((f) => f !== fn);
    },
    dispatchEvent(ev) {
      for (const fn of [...(this.listeners[ev.type] || [])]) fn(ev);
      return true;
    },
  };
  doc.documentElement.appendChild(doc.head);
  doc.documentElement.appendChild(doc.body);

  const storage = {
    getItem: (k) => (store.has(k) ? store.get(k) : null),
    setItem: (k, v) => store.set(k, String(v)),
    removeItem: (k) => store.delete(k),
    clear: () => store.clear(),
  };

  const win = {
    document: doc,
    localStorage: storage,
    location: { pathname: '/network', search: '', hash: '', href: 'http://localhost/network', origin: 'http://localhost' },
    history: { pushState() {}, replaceState() {} },
    navigator: { language: 'en-US', languages: ['en-US'] },
    innerWidth: 1280,
    innerHeight: 800,
    isSecureContext: true,
    matchMedia: (q) => ({
      media: q,
      get matches() { return Boolean(mediaFn(q)); },
      addEventListener() {},
      removeEventListener() {},
    }),
    getComputedStyle: () => ({
      getPropertyValue(name) {
        if (typeof styleSource === 'function') return String(styleSource(name) || '');
        return String(styleSource[name] || '');
      },
    }),
    addEventListener: addWinListener,
    removeEventListener: removeWinListener,
    dispatchEvent: dispatchWinEvent,
    requestAnimationFrame: () => 1,
    cancelAnimationFrame() {},
    ResizeObserver: FakeResizeObserver,
  };

  globalThis.window = win;
  globalThis.document = doc;
  globalThis.Node = FakeNode;
  globalThis.HTMLElement = FakeElement;
  globalThis.Element = FakeElement;
  globalThis.localStorage = storage;
  globalThis.location = win.location;
  globalThis.history = win.history;
  Object.defineProperty(globalThis, 'navigator', { value: win.navigator, configurable: true, writable: true });
  globalThis.matchMedia = win.matchMedia;
  globalThis.getComputedStyle = win.getComputedStyle;
  globalThis.ResizeObserver = FakeResizeObserver;
  globalThis.addEventListener = addWinListener;
  globalThis.removeEventListener = removeWinListener;
  globalThis.dispatchEvent = dispatchWinEvent;
  globalThis.requestAnimationFrame = win.requestAnimationFrame;
  globalThis.cancelAnimationFrame = win.cancelAnimationFrame;
  globalThis.fetch = fetchHandler || (async () => ({ ok: true, status: 200, headers: new Headers(), json: async () => ({}) }));

  function mountNetworkDom() {
    doc.body.replaceChildren();
    const mk = (tag, id, cls) => {
      const el = doc.createElement(tag);
      if (id) el.id = id;
      if (cls) el.className = cls;
      return el;
    };
    const app = mk('div', 'app');
    const view = mk('section', 'view-reseau');
    const periods = mk('div', 'ov-periods');
    const updated = mk('span', 'ov-updated');
    const unread = mk('div', 'ov-unread', 'error-line network-unread');
    unread.hidden = true;
    const netStats = mk('div', 'net-stats');
    const grid = mk('div', 'ov-grid');
    const wrap = mk('div', 'graph-wrap');
    const scene = mk('div', 'scene');
    scene.clientWidth = 800;
    scene.clientHeight = 500;
    const tip = mk('div', 'gtip', 'gtip');
    tip.hidden = true;
    wrap.append(scene, tip);
    const side = mk('div', '', 'ov-side');
    const sessSub = mk('div', 'ov-sess-sub');
    const sessList = mk('div', 'ov-sess-list');
    const threadsPanel = mk('div', 'ov-threads-panel');
    side.append(sessSub, sessList, threadsPanel);
    grid.append(wrap, side);
    const drawer = mk('div', 'ov-drawer');
    drawer.hidden = true;
    const drawerClose = mk('button', 'ov-drawer-close');
    const sessionsBody = mk('tbody', 'net-sessions-body');
    drawer.append(drawerClose, sessionsBody);
    view.append(periods, updated, unread, netStats, grid, drawer);
    app.append(view);
    doc.body.append(app);
    return { app, view, periods, updated, unread, netStats, grid, wrap, scene, tip, side, sessSub, sessList, threadsPanel, drawer, drawerClose, sessionsBody };
  }

  return {
    doc,
    win,
    store,
    winListeners,
    resizeObservers,
    FakeElement,
    setStyle(next) { styleSource = next || {}; },
    setMedia(fn) { mediaFn = fn || (() => false); },
    setFetch(fn) { globalThis.fetch = fn; },
    mountNetworkDom,
    restore() {
      for (const [k, v] of Object.entries(saved)) {
        if (v === undefined) delete globalThis[k];
        else Object.defineProperty(globalThis, k, { value: v, configurable: true, writable: true });
      }
    },
  };
}

export function createFakeVendor3D() {
  class Vector2 {
    constructor(x = 0, y = 0) { this.x = x; this.y = y; }
    set(x, y) { this.x = x; this.y = y; return this; }
  }
  class Vector3 {
    constructor(x = 0, y = 0, z = 0) { this.x = x; this.y = y; this.z = z; }
    set(x, y, z) { this.x = x; this.y = y; this.z = z; return this; }
    setScalar(s) { this.x = s; this.y = s; this.z = s; return this; }
    clone() { return new Vector3(this.x, this.y, this.z); }
    copy(v) { this.x = v.x; this.y = v.y; this.z = v.z; return this; }
    sub(v) { this.x -= v.x; this.y -= v.y; this.z -= v.z; return this; }
    subVectors(a, b) { this.x = a.x - b.x; this.y = a.y - b.y; this.z = a.z - b.z; return this; }
    add(v) { this.x += v.x; this.y += v.y; this.z += v.z; return this; }
    addScaledVector(v, s) { this.x += v.x * s; this.y += v.y * s; this.z += v.z * s; return this; }
    setFromMatrixColumn(_m, col) {
      if (col === 0) return this.set(1, 0, 0);
      if (col === 1) return this.set(0, 1, 0);
      return this.set(0, 0, 1);
    }
    multiplyScalar(s) { this.x *= s; this.y *= s; this.z *= s; return this; }
    divideScalar(s) { this.x /= s; this.y /= s; this.z /= s; return this; }
    dot(v) { return this.x * v.x + this.y * v.y + this.z * v.z; }
    crossVectors(a, b) {
      this.x = a.y * b.z - a.z * b.y;
      this.y = a.z * b.x - a.x * b.z;
      this.z = a.x * b.y - a.y * b.x;
      return this;
    }
    lengthSq() { return this.x * this.x + this.y * this.y + this.z * this.z; }
    length() { return Math.hypot(this.x, this.y, this.z); }
    distanceTo(v) { return Math.hypot(this.x - v.x, this.y - v.y, this.z - v.z); }
    normalize() { const l = this.length() || 1; return this.divideScalar(l); }
    fromBufferAttribute(attr, i) {
      const a = attr && attr.array ? attr.array : [];
      this.x = a[i * 3] || 0; this.y = a[i * 3 + 1] || 0; this.z = a[i * 3 + 2] || 0;
      return this;
    }
    project() { return this; }
    unproject() { return this; }
  }
  class Color {
    constructor(v = 0xffffff) { this.value = v; this.r = 1; this.g = 1; this.b = 1; }
    set(v) { this.value = v; return this; }
    copy(c) { this.value = c.value; return this; }
    clone() { return new Color(this.value); }
    lerp() { return this; }
    getHSL(target) { return target; }
    multiplyScalar(s) { this.scalar = s; return this; }
    getHexString() { return 'ffffff'; }
  }
  class BufferAttribute {
    constructor(array, itemSize) {
      this.array = array;
      this.itemSize = itemSize;
      this.count = itemSize ? Math.floor(array.length / itemSize) : 0;
      this.needsUpdate = false;
    }
    setXYZ(i, x, y, z) { this.array[i * 3] = x; this.array[i * 3 + 1] = y; this.array[i * 3 + 2] = z; }
  }
  class BufferGeometry {
    constructor() {
      this.attributes = { position: new BufferAttribute(new Float32Array(0), 3) };
      this.userData = {};
      this.index = { array: Array.from({ length: 18 * 5 * 6 }, (_, i) => i) };
      this.disposed = false;
      this.lastSetIndex = null;
    }
    setAttribute(name, attr) { this.attributes[name] = attr; return this; }
    setIndex(idx) { this.lastSetIndex = idx; this.index = { array: idx }; return this; }
    setFromPoints() { return this; }
    rotateX() { return this; }
    rotateY() { return this; }
    translate() { return this; }
    scale() { return this; }
    setDrawRange() { return this; }
    computeLineDistances() { return this; }
    dispose() { this.disposed = true; }
  }
  class TubeGeometry extends BufferGeometry {
    constructor(curve, tubularSegments = 18, radius = 1, radialSegments = 5, closed = false) {
      super();
      this.curve = curve;
      this.tubularSegments = tubularSegments;
      this.radius = radius;
      this.radialSegments = radialSegments;
      this.closed = closed;
      this.index = { array: Array.from({ length: tubularSegments * radialSegments * 6 }, (_, i) => i) };
    }
  }
  class Material {
    constructor(opts = {}) {
      Object.assign(this, opts);
      this.color = opts.color instanceof Color ? opts.color : new Color(opts.color);
      this.opacity = opts.opacity !== undefined ? opts.opacity : 1;
      this.userData = {};
      this.disposed = false;
    }
    dispose() { this.disposed = true; }
  }
  class MeshBasicMaterial extends Material {}
  class MeshStandardMaterial extends Material {}
  class LineBasicMaterial extends Material {}
  class LineDashedMaterial extends Material {}
  class SpriteMaterial extends Material {}
  class ShaderMaterial extends Material {}
  class CanvasTexture {
    constructor(canvas) { this.canvas = canvas; this.disposed = false; }
    dispose() { this.disposed = true; }
  }
  class Object3D {
    constructor() {
      this.children = [];
      this.position = new Vector3();
      this.rotation = new Vector3();
      this.scale = new Vector3(1, 1, 1);
      this.center = new Vector2(0.5, 0.5);
      this.userData = {};
      this.visible = true;
      this.renderOrder = 0;
    }
    add(...items) { this.children.push(...items); return this; }
    remove(item) { this.children = this.children.filter((c) => c !== item); return this; }
    traverse(fn) { fn(this); for (const c of this.children) if (c && c.traverse) c.traverse(fn); }
  }
  class Group extends Object3D {}
  class Mesh extends Object3D {
    constructor(geometry, material) { super(); this.geometry = geometry; this.material = material; this.isMesh = true; }
  }
  class Line extends Object3D {
    constructor(geometry, material) { super(); this.geometry = geometry; this.material = material; }
  }
  class LineSegments extends Object3D {
    constructor(geometry, material) { super(); this.geometry = geometry; this.material = material; this.isLineSegments = true; }
  }
  class Sprite extends Object3D {
    constructor(material) { super(); this.material = material; this.isSprite = true; }
  }
  class DirectionalLight extends Object3D {
    constructor(color, intensity) { super(); this.color = color; this.intensity = intensity; }
  }
  class HemisphereLight extends Object3D {
    constructor(sky, ground, intensity) { super(); this.sky = sky; this.ground = ground; this.intensity = intensity; }
  }
  class FogExp2 {
    constructor(color, density) { this.color = color; this.density = density; }
  }
  class Curve {
    constructor(a, b, c) { this.a = a; this.b = b; this.c = c; }
    getLength() { return 60; }
  }

  const pmremCalls = [];
  class PMREMGenerator {
    constructor(renderer) { this.renderer = renderer; this.compiled = false; this.disposed = false; pmremCalls.push(this); }
    compileEquirectangularShader() { this.compiled = true; }
    fromEquirectangular(tex) {
      this.sourceTex = tex;
      const rt = { texture: { id: 'pmrem-env', mapping: tex.mapping }, disposed: false, dispose() { this.disposed = true; } };
      this.lastRT = rt;
      return rt;
    }
    dispose() { this.disposed = true; }
  }

  const THREE = {
    Vector2,
    Vector3,
    Color,
    BufferAttribute,
    Float32BufferAttribute: BufferAttribute,
    BufferGeometry,
    SphereGeometry: BufferGeometry,
    TorusGeometry: BufferGeometry,
    PlaneGeometry: BufferGeometry,
    CylinderGeometry: BufferGeometry,
    CircleGeometry: BufferGeometry,
    RingGeometry: BufferGeometry,
    BoxGeometry: BufferGeometry,
    OctahedronGeometry: BufferGeometry,
    IcosahedronGeometry: BufferGeometry,
    EdgesGeometry: BufferGeometry,
    TubeGeometry,
    QuadraticBezierCurve3: Curve,
    LineCurve3: Curve,
    MeshBasicMaterial,
    ShaderMaterial,
    MeshStandardMaterial,
    LineBasicMaterial,
    LineDashedMaterial,
    SpriteMaterial,
    CanvasTexture,
    Object3D,
    Group,
    Mesh,
    Line,
    LineSegments,
    Sprite,
    DirectionalLight,
    HemisphereLight,
    FogExp2,
    PMREMGenerator,
    AdditiveBlending: 2,
    NormalBlending: 1,
    DoubleSide: 2,
    EquirectangularReflectionMapping: 303,
    SRGBColorSpace: 'srgb',
    ACESFilmicToneMapping: 4,
    NoToneMapping: 0,
  };

  const state = {
    widths: [],
    heights: [],
    cameraCalls: [],
    composer: {
      renderTarget1: { samples: 0 },
      renderTarget2: { samples: 0 },
      passes: [],
      addPass(p) { this.passes.push(p); },
    },
    scene: Object.assign(new Group(), { environment: null, background: null, fog: null }),
    renderer: { toneMapping: 0, toneMappingExposure: 1, pixelRatio: 1, setPixelRatio(r) { this.pixelRatio = r; } },
    camera: {
      fov: 45,
      aspect: 16 / 10,
      position: new Vector3(0, 140, 480),
      matrixWorld: {},
      lookAt() {},
      updateMatrixWorld() {},
      updateProjectionMatrix() {},
      getWorldDirection(v) { return v.set(0, 0, -1); },
    },
    controls: {
      target: new Vector3(0, 0, 0),
      autoRotate: false,
      addEventListener() {},
      update() {},
    },
  };

  const graphApi = {
    showNavInfo() { return graphApi; },
    nodeLabel() { return graphApi; },
    linkLabel() { return graphApi; },
    backgroundColor() { return graphApi; },
    width(w) { state.widths.push(w); return graphApi; },
    height(h) { state.heights.push(h); return graphApi; },
    postProcessingComposer() { return state.composer; },
    scene() { return state.scene; },
    renderer() { return state.renderer; },
    camera() { return state.camera; },
    controls() { return state.controls; },
    cameraPosition(pos, look, ms) { state.cameraCalls.push({ pos, look, ms }); return graphApi; },
    nodeThreeObject() { return graphApi; },
    nodeThreeObjectExtend() { return graphApi; },
    linkVisibility() { return graphApi; },
    linkCurvature() { return graphApi; },
    onNodeHover() { return graphApi; },
    onLinkHover() { return graphApi; },
    onEngineStop() { return graphApi; },
    onNodeDrag() { return graphApi; },
    onNodeDragEnd() { return graphApi; },
    d3Force() { return { distance() { return this; }, strength() { return this; }, distanceMax() { return this; } }; },
    cooldownTicks() { return graphApi; },
    cooldownTime() { return graphApi; },
    d3AlphaDecay() { return graphApi; },
    d3VelocityDecay() { return graphApi; },
    d3ReheatSimulation() { return graphApi; },
    enableNodeDrag() { return graphApi; },
    enablePointerInteraction() { return graphApi; },
    graphData(data) {
      if (data !== undefined) { state.data = data; return graphApi; }
      return state.data || { nodes: [], links: [] };
    },
    pauseAnimation() { return graphApi; },
    resumeAnimation() { return graphApi; },
    refresh() { return graphApi; },
  };

  const vendor = {
    THREE,
    ForceGraph3D: () => () => graphApi,
    UnrealBloomPass: class UnrealBloomPass {
      constructor(res, strength, radius, threshold) {
        this.res = res; this.strength = strength; this.radius = radius; this.threshold = threshold;
      }
    },
    OutputPass: class OutputPass {},
  };

  return { vendor, THREE, graphApi, state, pmremCalls };
}
