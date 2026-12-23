/*
 * Odea v2 — the user's interface, messages.js:
 * Orchestrator for message rendering, KaTeX and Mermaid lazy loaders (with CSP-safe
 * CSSOM replay), wide-block scaling (`adjustScale`), and shared thread message store.
 * Markdown/refs, event pills, menus/hiding/erasure, cards, and stream pagination live in
 * sibling `messages-*.js` leaf modules.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { $$, clear, h } from '../core/core.js';
import { wireMarkdown } from '../attachments/attachments.js';
import { tp } from '../i18n/i18n-pure.js';
import { createRefsStore, mergeRefs } from '../core/refs-pure.js';
import { createSummaryFlipStore } from './summary-flip-pure.js';
import { MERMAID_TOKENS, mermaidVariables } from '../shell/theme-pure.js';
import { openImage } from '../viewer/viewer.js';
import { createMessageActions, eraseWindow, menuPoints } from './messages-actions.js';
import { createMessageCardRenderer, deliveryEl,
  withdrawnOf } from './messages-card.js';
import { authorName, createEventPills } from './messages-events.js';
import { createMarkdownEngine } from './messages-markdown.js';
import { createMessageStream } from './messages-stream.js';

/** @typedef {import('../events/events-shared-pure.js').ThreadLine} ThreadLine */
/** @typedef {import('../core/refs-pure.js').RefsResponse} RefsResponse */
/** @typedef {import('./messages-card.js').CardMessage} CardMessage */
/**
 * A page of a thread's messages as the stream reads it: its items and its references.
 * @typedef {{ items?: ThreadLine[] | null, refs?: RefsResponse | null }} MessagePage
 */

// -- message store & resolved references --------------------------------------------------

/**
 * The loaded messages of the open thread: id -> message. Used to enrich a reply (`reply_to`)
 * with the name of the targeted session when its message is there.
 */
export let msgsById = new Map();
const resolvedRefs = createRefsStore();

/**
 * Merges server-resolved reference titles from an API response into the in-memory cache.
 * @param {RefsResponse | null | undefined} refs
 * @param {string[]} [checkedTexts]
 */
export function rememberRefs(refs, checkedTexts = []) {
  mergeRefs(resolvedRefs, refs, checkedTexts);
}

/**
 * Merges `refs` and marks all message texts of a page as server-checked.
 * @param {MessagePage | null | undefined} page
 */
export function rememberMessagePageRefs(page) {
  if (!page) return;
  /** @type {string[]} */
  const texts = [];
  for (const m of page.items || []) {
    if (m && m.content) texts.push(m.content);
    if (m && m.summary) texts.push(m.summary);
    const opts = (m && m.request && Array.isArray(m.request.options) && m.request.options)
      || (m && Array.isArray(m.options) && m.options) || null;
    if (opts) {
      for (const o of opts) {
        const optText = typeof o === 'string' ? o : (o && (o.label || o.text || o.title));
        if (optText) texts.push(String(optText));
      }
    }
  }
  rememberRefs(page.refs, texts);
}

// -- KaTeX lazy loader & CSP-safe formula renderer ----------------------------------------

/**
 * @typedef {{ renderToString: (src: string, opts?: Record<string, unknown>) => string }} KatexApi
 * @typedef {{ initialize: (cfg: unknown) => void, render: (id: string, code: string) => Promise<{ svg: string }> }} MermaidApi
 * @typedef {Window & { katex?: KatexApi, mermaid?: MermaidApi }} VendorWindow
 */

const KATEX_JS = '/static/vendor/katex/katex.min.js';
const KATEX_CSS = '/static/vendor/katex/katex.min.css';
/** @type {Promise<void> | null} */
let katexBundle = null;
/** @type {WeakMap<Element, string>} */
const katexPending = new WeakMap();

/** @returns {Promise<void>} */
function katexWhen() {
  if (katexBundle) return katexBundle;
  katexBundle = new Promise((/** @type {() => void} */ res, /** @type {(e: Error) => void} */ replay) => {
    let expected = 2;
    const received = () => { if (--expected === 0) res(); };
    const link = document.createElement('link');
    link.rel = 'stylesheet';
    link.href = KATEX_CSS;
    link.onload = received;
    link.onerror = () => replay(new Error(tp('msg.err_katex_css')));
    document.head.appendChild(link);
    const s = document.createElement('script');
    s.src = KATEX_JS;
    s.onload = () => {
      // katex is attached to window by the vendor script at runtime; Window does not declare it.
      const k = /** @type {VendorWindow} */ (window).katex;
      if (k && typeof k.renderToString === 'function') { received(); return; }
      replay(new Error(tp('msg.err_katex_no_api')));
    };
    s.onerror = () => replay(new Error(tp('msg.err_katex_missing')));
    document.head.appendChild(s);
  });
  katexBundle.catch(() => { katexBundle = null; });
  return katexBundle;
}

/**
 * A formula waiting for the KaTeX bundle: its carrier, rendered by `renderMaths`.
 * @param {string} content
 * @param {boolean} display
 */
function waitingInMaths(content, display) {
  renderMaths();
  const carrier = h(display ? 'div' : 'span', { dataset: { kmath: content } },
    display ? h('pre', null, h('code', { text: content })) : '$' + content + '$');
  katexPending.set(carrier, content);
  return carrier;
}

/** @type {Promise<unknown>} */
let katexPass = Promise.resolve();
/** Asynchronous serialized pass: renders all pending `[data-kmath]` carriers. */
export function renderMaths() {
  katexPass = katexPass.then(passMaths).catch(() => {});
  return katexPass;
}

async function passMaths() {
  try { await katexWhen(); }
  catch (e) { return; }
  for (const carrier of $$('[data-kmath]')) {
    if (!carrier.isConnected) continue;
    const src = katexPending.get(carrier);
    if (!src) continue;
    const display = carrier.tagName === 'DIV';
    const rendered = contentMath(src, display);
    if (!rendered) continue;
    katexPending.delete(carrier);
    delete carrier.dataset.kmath;
    carrier.classList.add(display ? 'math-block' : 'math-inline');
    clear(carrier).appendChild(rendered);
    if (display && carrier.closest('.doc-body')) adjustScale(carrier);
    if (carrier.__defMaj) carrier.__defMaj();
  }
}

/**
 * A formula drawn now, when the bundle is already loaded; else null.
 * @param {string} content
 * @param {boolean} display
 * @returns {Node | null}
 */
function mathEl(content, display) {
  // katex is attached to window by the vendor script at runtime; Window does not declare it.
  const k = /** @type {VendorWindow} */ (window).katex;
  if (!k || typeof k.renderToString !== 'function') return null;
  const rendered = contentMath(content, display);
  return rendered && h(display ? 'div' : 'span',
    { class: display ? 'math-block' : 'math-inline' }, rendered);
}

/**
 * The formula as a fragment: KaTeX markup with its inline styles moved to the CSSOM (CSP).
 * @param {string} content
 * @param {boolean} [display]
 * @returns {DocumentFragment | null}
 */
function contentMath(content, display) {
  // katex is attached to window by the vendor script at runtime; Window does not declare it.
  const k = /** @type {VendorWindow} */ (window).katex;
  if (!k) return null;
  let html;
  try {
    html = k.renderToString(content,
      { displayMode: !!display, throwOnError: false, trust: false, strict: true });
  } catch (e) {
    return null;
  }
  if (/<\s*\/?\s*script|javascript:|\son[a-z]+\s*=/i.test(html)) return null;
  html = html.replace(/\sstyle="([^"]*)"/g, ' data-kstyle="$1"');
  const tpl = document.createElement('template');
  tpl.innerHTML = html;
  for (const n of tpl.content.querySelectorAll('[data-kstyle]')) {
    // getAttribute is string | null; the selector matched only nodes that carry data-kstyle.
    const decls = /** @type {string} */ (n.getAttribute('data-kstyle'));
    n.removeAttribute('data-kstyle');
    for (const decl of decls.split(';')) {
      const i = decl.indexOf(':');
      // querySelectorAll gives Element; style is an HTMLElement property.
      if (i > 0) /** @type {HTMLElement} */ (n).style.setProperty(decl.slice(0, i).trim(), decl.slice(i + 1).trim());
    }
  }
  return tpl.content;
}

// -- Mermaid lazy loader & CSP-safe SVG renderer ------------------------------------------

/** @returns {string} */
const themeMermaid = () => (document.documentElement.dataset.theme === 'clair' ? 'clair' : 'sombre');
/** @type {string | null} */
let mermaidTheme = null;
/** @type {Promise<MermaidApi> | null} */
let mermaidScript = null;
/** @type {Map<string, CSSStyleSheet>} */
const sheetsMermaid = new Map();
/** @type {Map<string, Set<string>>} */
const classCssMermaid = new Map();

function configMermaid() {
  const cs = getComputedStyle(document.documentElement);
  /** @type {Record<string, string>} */
  const j = {};
  for (const k of MERMAID_TOKENS) j[k] = cs.getPropertyValue('--' + k).trim();
  mermaidTheme = themeMermaid();
  return mermaidVariables(j, mermaidTheme === 'clair');
}

/** @returns {Promise<MermaidApi>} */
function mermaidWhen() {
  if (mermaidScript) return mermaidScript;
  mermaidScript = new Promise((/** @type {(m: MermaidApi) => void} */ res, /** @type {(e: Error) => void} */ replay) => {
    const s = document.createElement('script');
    s.src = '/static/vendor/mermaid/mermaid.min.js';
    s.onload = () => {
      // mermaid is attached to window by the vendor script at runtime; Window does not declare it.
      const m = /** @type {VendorWindow} */ (window).mermaid;
      if (m && typeof m.initialize === 'function' && typeof m.render === 'function') {
        // A caught value is untyped (unknown under strict typing); replay takes an Error.
        try { m.initialize(configMermaid()); res(m); return; } catch (e) { replay(/** @type {Error} */ (e)); }
      }
      replay(new Error(tp('msg.err_mermaid_no_api')));
    };
    s.onerror = () => replay(new Error(tp('msg.err_mermaid_missing')));
    document.head.appendChild(s);
  });
  mermaidScript.catch(() => { mermaidScript = null; });
  return mermaidScript;
}

/** @param {string} code */
function fingerprintMermaid(code) {
  let h1 = 5381, h2 = 52711;
  for (let i = 0; i < code.length; i++) {
    const c = code.charCodeAt(i);
    h1 = (Math.imul(h1, 33) ^ c) >>> 0;
    h2 = (h2 * 31 + c) >>> 0;
  }
  return h1.toString(36) + '-' + h2.toString(36);
}

/**
 * Temporarily redirects Mermaid's inline style writes and embedded `<style>` tags through
 * CSP-compliant CSSOM paths during a single render call, restoring prototypes right after.
 * @param {string} id
 */
function setGuardMermaid(id) {
  /** @type {string[]} */
  const css = [];
  /** @param {Element | null} el */
  const inSvgOfRendered = (el) => {
    const rac = el && el.closest ? el.closest('svg') : null;
    return !!(rac && rac.id === id);
  };
  /** @param {HTMLStyleElement} st */
  const clearStyle = (st) => {
    if (st.textContent) css.push(st.textContent);
    st.textContent = '';
  };
  const nativeSet = Element.prototype.setAttribute;
  const nsSetNative = Element.prototype.setAttributeNS;
  const insNative = Node.prototype.insertBefore;
  const appNative = Node.prototype.appendChild;
  const parseNative = DOMParser.prototype.parseFromString;
  Element.prototype.setAttribute = function (/** @type {string} */ name, /** @type {string} */ val) {
    // this is an Element in the prototype patch; style exists on HTMLElement only.
    if (name === 'style') { /** @type {HTMLElement} */ (this).style.cssText = val == null ? '' : String(val); return; }
    return nativeSet.call(this, name, val);
  };
  Element.prototype.setAttributeNS = function (/** @type {string | null} */ ns, /** @type {string} */ name, /** @type {string} */ val) {
    // this is an Element in the prototype patch; style exists on HTMLElement only.
    if (name === 'style') { /** @type {HTMLElement} */ (this).style.cssText = val == null ? '' : String(val); return; }
    return nsSetNative.call(this, ns, name, val);
  };
  Node.prototype.insertBefore = function (/** @type {Node} */ n, /** @type {Node | null} */ ref) {
    // n and this are Nodes here; the tag test needs Element and the style clear needs HTMLStyleElement.
    if (n && n.nodeType === 1 && /** @type {Element} */ (n).tagName === 'STYLE' && inSvgOfRendered(/** @type {Element} */ (/** @type {unknown} */ (this)))) clearStyle(/** @type {HTMLStyleElement} */ (n));
    return insNative.call(this, n, ref);
  };
  Node.prototype.appendChild = function (/** @type {Node} */ n) {
    // n and this are Nodes here; the tag test needs Element and the style clear needs HTMLStyleElement.
    if (n && n.nodeType === 1 && /** @type {Element} */ (n).tagName === 'STYLE' && inSvgOfRendered(/** @type {Element} */ (/** @type {unknown} */ (this)))) clearStyle(/** @type {HTMLStyleElement} */ (n));
    return appNative.call(this, n);
  };
  DOMParser.prototype.parseFromString = function (/** @type {string} */ txt, /** @type {DOMParserSupportedType} */ type) {
    const s = String(txt);
    if (!s.includes('style="')) return parseNative.call(this, s, type);
    const doc = parseNative.call(this, s.replace(/\sstyle="([^"]*)"/g, ' data-mstyle="$1"'), type);
    for (const n of doc.querySelectorAll('[data-mstyle]')) {
      // querySelectorAll gives Element (style needs HTMLElement); the attribute is present on every match.
      /** @type {HTMLElement} */ (n).style.cssText = /** @type {string} */ (n.getAttribute('data-mstyle'));
      n.removeAttribute('data-mstyle');
    }
    return doc;
  };
  return {
    css,
    restaurer() {
      Element.prototype.setAttribute = nativeSet;
      Element.prototype.setAttributeNS = nsSetNative;
      Node.prototype.insertBefore = insNative;
      Node.prototype.appendChild = appNative;
      DOMParser.prototype.parseFromString = parseNative;
    },
  };
}

/**
 * Adopts the Mermaid CSS of a diagram under a class of its own, once per distinct sheet.
 * @param {string} css
 * @param {string} renderedId
 * @param {string} cssClass
 */
function adoptSheetMermaid(css, renderedId, cssClass) {
  if (!css.trim()) return;
  const reason = new RegExp('#' + renderedId + '(?![\\w-])', 'g');
  const rewritten = css.replace(reason, '.' + cssClass);
  if (!classCssMermaid.has(cssClass)) classCssMermaid.set(cssClass, new Set());
  // The set is created just above when missing; Map.get is typed as possibly undefined.
  /** @type {Set<string>} */ (classCssMermaid.get(cssClass)).add(rewritten);
  if (!sheetsMermaid.has(rewritten)) {
    const sheet = new CSSStyleSheet();
    sheet.replaceSync(rewritten);
    sheetsMermaid.set(rewritten, sheet);
    document.adoptedStyleSheets = [...document.adoptedStyleSheets, sheet];
  }
}

/**
 * The SVG of a rendered diagram, checked and moved to the CSSOM, ready to be attached.
 * @param {unknown} svg
 * @param {string[]} guardCss
 * @param {string} renderedId
 * @param {string} cssClass
 * @returns {SVGElement}
 */
function mermaidSvgEl(svg, guardCss, renderedId, cssClass) {
  if (!svg || typeof svg !== 'string' || !svg.trim()) throw new Error(tp('msg.err_mermaid_empty'));
  if (/<\s*\/?\s*script|javascript:|\son[a-z]+\s*=/i.test(svg))
    throw new Error(tp('msg.err_mermaid_guard'));
  const tpl = document.createElement('template');
  tpl.innerHTML = svg.replace(/\sstyle="([^"]*)"/g, ' data-mstyle="$1"');
  adoptSheetMermaid(guardCss.join('\n'), renderedId, cssClass);
  const style = tpl.content.querySelector('style');
  if (style) {
    adoptSheetMermaid(style.textContent || '', renderedId, cssClass);
    style.remove();
  }
  // firstElementChild is typed Element; the root is used as an SVG element (viewBox, style).
  const root = /** @type {SVGElement | null} */ (tpl.content.firstElementChild);
  if (!root || root.tagName.toLowerCase() !== 'svg') throw new Error(tp('msg.err_mermaid_unexpected'));
  root.classList.add(cssClass);
  root.removeAttribute('id');
  const vb = root.getAttribute('viewBox');
  const m = vb && /^(\S+)\s+(\S+)\s+(\S+)\s+(\S+)$/.exec(vb);
  if (m) root.style.setProperty('width', Number(m[3]) + 'px');
  for (const n of tpl.content.querySelectorAll('[data-mstyle]')) {
    // getAttribute is string | null; the selector matched only nodes that carry data-mstyle.
    const decls = /** @type {string} */ (n.getAttribute('data-mstyle'));
    n.removeAttribute('data-mstyle');
    for (const decl of decls.split(';')) {
      const i = decl.indexOf(':');
      // querySelectorAll gives Element; style is set on SVG and HTML elements only.
      if (i > 0) /** @type {SVGElement | HTMLElement} */ (n).style.setProperty(decl.slice(0, i).trim(), decl.slice(i + 1).trim());
    }
  }
  return root;
}

/** @type {Promise<unknown>} */
let mermaidPass = Promise.resolve();
/** Asynchronous serialized pass: renders all pending `.mermaid-block` containers. */
export function renderMermaid() {
  mermaidPass = mermaidPass.then(passMermaid).catch(() => {});
  return mermaidPass;
}
addEventListener('odea:theme', () => { renderMermaid(); });

/** @param {HTMLElement} b */
const aRender = (b) => !b.dataset.metat || (b.dataset.metat === 'rendu' && b.dataset.mtheme !== themeMermaid());

async function passMermaid() {
  // $$ returns Element[]; these blocks are HTML elements that aRender reads through dataset.
  const blocks = /** @type {HTMLElement[]} */ ($$('.mermaid-block')).filter(aRender);
  if (!blocks.length) return;
  /** @type {MermaidApi} */
  let mermaid;
  try { mermaid = await mermaidWhen(); }
  catch (e) { return; }
  if (mermaidTheme !== themeMermaid()) {
    try { mermaid.initialize(configMermaid()); } catch (e) { return; }
  }
  for (const block of blocks) {
    if (!aRender(block) || !block.isConnected) continue;
    block.dataset.metat = 'encours';
    // mermaidTheme starts as null at module level and is set later; TypeScript does not see a string here.
    const theme = /** @type {string} */ (mermaidTheme);
    const code = block.dataset.mcode || '';
    const name = fingerprintMermaid(code);
    const cssClass = 'mmd-' + name + '-' + theme, renderedId = 'mmd-' + name;
    const guard = setGuardMermaid(renderedId);
    try {
      const rendered = await mermaid.render(renderedId, code);
      guard.restaurer();
      const svg = mermaidSvgEl(rendered && rendered.svg, guard.css, renderedId, cssClass);
      const pre = block.querySelector('pre');
      if (pre) pre.remove();
      for (const previousOne of block.querySelectorAll(':scope > svg')) {
        // querySelectorAll gives Element; style is set on SVG elements here.
        const prevSvg = /** @type {SVGElement} */ (previousOne);
        if (prevSvg.style.zoom) svg.style.zoom = prevSvg.style.zoom;
        previousOne.remove();
      }
      block.appendChild(svg);
      block.dataset.metat = 'rendu';
      block.dataset.mtheme = theme;
      wireLargeDiagram(block);
      if (!block.closest('.doc-body') && !block.closest('#view-pourtoi')) {
        if (wideBlocksObs) wideBlocksObs.observe(block);
        if (!PHONE.matches && block.clientWidth > 0) adjustScale(block);
      }
    } catch (e) {
      guard.restaurer();
      block.dataset.metat = 'echec';
      const remainder = document.getElementById('d' + renderedId);
      if (remainder) remainder.remove();
      block.appendChild(h('div', { class: 'mermaid-err',
        text: tp('msg.diagram_not_rendered') + (e && e.message ? String(e.message).slice(0, 200) : tp('msg.mermaid_error')) }));
    }
  }
}

/** @param {HTMLElement} block */
function wireLargeDiagram(block) {
  if (block.dataset.mgrand || !block.closest('.msg-body')) return;
  block.dataset.mgrand = '1';
  block.setAttribute('title', tp('msg.diagram_zoom_tip'));
  block.addEventListener('click', (ev) => {
    if (typeof window !== 'undefined' && typeof window.getSelection === 'function'
      && window.getSelection()?.toString().trim()) return;
    // querySelector gives Element; viewBox exists on SVGSVGElement only.
    const svg = /** @type {SVGSVGElement | null} */ (block.querySelector(':scope > svg'));
    if (!svg) return;
    ev.stopPropagation();
    const vb = svg.viewBox && svg.viewBox.baseVal;
    // cloneNode is typed Node; the copy is used as an SVG root (setAttribute, style).
    const copy = /** @type {SVGSVGElement} */ (svg.cloneNode(true));
    copy.setAttribute('xmlns', 'http://www.w3.org/2000/svg');
    copy.style.removeProperty('width');
    copy.style.removeProperty('max-width');
    if (vb && vb.width) { copy.setAttribute('width', String(vb.width)); copy.setAttribute('height', String(vb.height)); }
    copy.style.setProperty('background', getComputedStyle(block).backgroundColor);
    const cssClass = [...svg.classList].find((c) => classCssMermaid.has(c));
    const style = document.createElementNS('http://www.w3.org/2000/svg', 'style');
    style.textContent = (cssClass ? [...(classCssMermaid.get(cssClass) || [])].join('\n') : '')
      + '\nforeignObject { overflow: visible; } foreignObject div, foreignObject span { white-space: nowrap; }';
    copy.insertBefore(style, copy.firstChild);
    const url = 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(new XMLSerializer().serializeToString(copy));
    const attachment = { id: 'diagramme', name: tp('msg.diagram') };
    openImage('diagramme', attachment, () => Promise.resolve(url), { liste: [attachment], repondre: false });
  });
}

// -- scale reduction of wide blocks -------------------------------------------------------

const SCALE_MIN = { tableau: 0.55, figure: 0.45 };

/**
 * Shrinks the content of the wide block `el` (table, Mermaid SVG, formula) so it fits its
 * width, without going below its floor.
 * @param {HTMLElement} el
 */
export function adjustScale(el) {
  const table = el.classList.contains('table-wrap');
  /** @type {HTMLElement | SVGElement | null} */
  const target = table ? el.querySelector('table')
    : el.classList.contains('mermaid-block') ? el.querySelector('svg')
      // firstElementChild is typed Element; the target is used as an HTML or SVG element (style.zoom).
      : el.classList.contains('math-block') ? /** @type {HTMLElement | null} */ (el.firstElementChild) : null;
  if (!target) return;
  const min = table ? SCALE_MIN.tableau : SCALE_MIN.figure;
  target.style.zoom = '';
  let z = 1;
  for (let i = 0; i < 6 && el.scrollWidth > el.clientWidth + 1 && z > min; i++) {
    z = Math.max(min, z * (el.clientWidth / el.scrollWidth) - 0.005);
    target.style.zoom = String(z);
  }
}

const PHONE = window.matchMedia('(max-width: 640px)');
/** @type {ResizeObserver | null} */
const wideBlocksObs = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver((entryList) => {
  for (const e of entryList) {
    // e.target is an EventTarget; the scaled block is an HTMLElement, which adjustScale takes.
    const el = /** @type {HTMLElement} */ (e.target);
    if (!el.isConnected) { wideBlocksObs?.unobserve(el); continue; }
    if (el.clientWidth <= 0 || el.closest('.doc-body') || el.closest('#view-pourtoi')) continue;
    if (PHONE.matches) {
      /** @type {HTMLElement | SVGElement | null} */
      const target = el.classList.contains('table-wrap') ? el.querySelector('table')
        : el.classList.contains('mermaid-block') ? el.querySelector('svg') : null;
      if (target) target.style.zoom = '';
    } else {
      adjustScale(el);
    }
  }
});

// -- module wiring & preserved public exports ---------------------------------------------

/** @param {Element} root */
function renderLazyBlocks(root) {
  if (root.querySelector('.mermaid-block[data-mcode]')) renderMermaid();
  if (root.querySelector('[data-kmath]')) renderMaths();
}

const summaryFlipStore = createSummaryFlipStore(
  typeof sessionStorage !== 'undefined' ? sessionStorage : null,
);

const markdown = createMarkdownEngine({
  resolvedRefs,
  mathEl,
  waitingInMaths,
  observeWideBlock: wideBlocksObs ? (el) => wideBlocksObs.observe(el) : null,
});

export const { renderText, renderInline, refNodes, refPlainText } = markdown;

/** @type {ReturnType<typeof createMessageCardRenderer>} */
let cardApi;
/** @type {ReturnType<typeof createMessageStream>} */
let streamApi;

const actions = createMessageActions({
  getMsgsById: () => msgsById,
  authorName,
  msgHead: (/** @type {CardMessage} */ m, /** @type {HTMLElement=} */ deleteBtn) => cardApi.msgHead(m, deleteBtn),
  replyLine: (/** @type {CardMessage} */ m, /** @type {Map<number, CardMessage>} */ byId) => cardApi.replyLine(m, byId),
  refNodes,
  renderMessageEl: (m, byId, group, withdrawal) => cardApi.messageEl(m, byId, group, withdrawal),
  renderElementsOf: (items, byId) => streamApi.elementsOf(items, byId),
  renderLazyBlocks,
});

const eventPills = createEventPills({
  getMsgsById: () => msgsById,
  renderText,
  renderMessageEl: (m, byId, group, withdrawal) => cardApi.messageEl(m, byId, group, withdrawal),
});

cardApi = createMessageCardRenderer({
  getMsgsById: () => msgsById,
  summaryFlipStore,
  renderText,
  refNodes,
  renderLazyBlocks,
  pillEl: eventPills.pillEl,
  actions,
});

streamApi = createMessageStream({
  getMsgsById: () => msgsById,
  rememberMessagePageRefs,
  hiddenParam: actions.hiddenParam,
  pillDocumentState: eventPills.pillDocumentState,
  pillEl: eventPills.pillEl,
  addEvent: eventPills.addEvent,
  messageEl: cardApi.messageEl,
  renderMermaid,
});

/** Emptied when a thread loads (`loadThread`). */
export function clearMsgsById() {
  msgsById = new Map();
  eventPills.resetThreadDocs();
}

export const { refreshPillsDocuments } = eventPills;
export const { viewHidden, hiddenParam, recordParticipation } = actions;
export const { messageEl } = cardApi;
export const { loadMessages, elementsOf, addMessage } = streamApi;
export {
  authorName,
  deliveryEl,
  eraseWindow,
  menuPoints,
  withdrawnOf,
};

// `.md` text attachments are rendered by this engine (attachments.js textReader): wired here,
// the import stays one-way (messages -> attachments), and without wiring the reader falls back
// to escaped `pre`.
wireMarkdown(renderText);
