
import { $$, clear, h } from '../core/core.ts';
import { errorInfo } from '../core/core-pure.ts';
import { wireMarkdown } from '../attachments/attachments.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { createRefsStore, mergeRefs } from '../core/refs-pure.ts';
import { createSummaryFlipStore } from './summary-flip-pure.ts';
import { MERMAID_TOKENS, mermaidVariables } from '../shell/theme-pure.ts';
import { mermaidKey, mermaidStale } from './mermaid-theme-pure.ts';
import { openImage } from '../viewer/viewer.ts';
import { createIndexedMessageMap } from './message-index-pure.ts';
import { createMessageActions, eraseWindow, menuPoints } from './messages-actions.ts';
import { createMessageCardRenderer, deliveryEl,
  withdrawnOf } from './messages-card.ts';
import { authorName, createEventPills } from './messages-events.ts';
import { createMarkdownEngine } from './messages-markdown.ts';
import { createMessageStream } from './messages-stream.ts';
import { adjustScale } from './messages-scale.ts';

export { adjustScale };

export type ThreadLine = import('../events/events-shared-pure.ts').ThreadLine;
export type RefsResponse = import('../core/refs-pure.ts').RefsResponse;
export type CardMessage = import('./messages-card.ts').CardMessage;
export type MessagePage = { items?: ThreadLine[] | null, refs?: RefsResponse | null };

export let msgsById = createIndexedMessageMap<CardMessage>();
const resolvedRefs = createRefsStore();

export function rememberRefs(refs: RefsResponse | null | undefined, checkedTexts: string[] = []) {
  mergeRefs(resolvedRefs, refs, checkedTexts);
}

export function rememberMessagePageRefs(page: MessagePage | null | undefined) {
  if (!page) return;
  const texts: string[] = [];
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

export type KatexApi = { renderToString: (src: string, opts?: Record<string, unknown>) => string };
export type MermaidApi = { initialize: (cfg: unknown) => void, render: (id: string, code: string) => Promise<{ svg: string }> };
export type VendorWindow = Window & { katex?: KatexApi, mermaid?: MermaidApi };

const KATEX_JS = '/static/vendor/katex/katex.min.js';
const KATEX_CSS = '/static/vendor/katex/katex.min.css';
let katexBundle: Promise<void> | null = null;
const katexPending: WeakMap<Element, string> = new WeakMap();

function katexWhen(): Promise<void> {
  if (katexBundle) return katexBundle;
  katexBundle = new Promise((res: () => void, replay: (e: Error) => void) => {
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
      const k = (window as VendorWindow).katex;
      if (k && typeof k.renderToString === 'function') { received(); return; }
      replay(new Error(tp('msg.err_katex_no_api')));
    };
    s.onerror = () => replay(new Error(tp('msg.err_katex_missing')));
    document.head.appendChild(s);
  });
  katexBundle.catch(() => { katexBundle = null; });
  return katexBundle;
}

function waitingInMaths(content: string, display: boolean) {
  renderMaths();
  const carrier = h(display ? 'div' : 'span', { dataset: { kmath: content } },
    display ? h('pre', null, h('code', { text: content })) : '$' + content + '$');
  katexPending.set(carrier, content);
  return carrier;
}

let katexPass: Promise<unknown> = Promise.resolve();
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

function mathEl(content: string, display: boolean): Node | null {
  const k = (window as VendorWindow).katex;
  if (!k || typeof k.renderToString !== 'function') return null;
  const rendered = contentMath(content, display);
  return rendered && h(display ? 'div' : 'span',
    { class: display ? 'math-block' : 'math-inline' }, rendered);
}

// CSP forbids inline style attributes; rewrite KaTeX inline styles into CSSOM properties.
function contentMath(content: string, display?: boolean): DocumentFragment | null {
  const k = (window as VendorWindow).katex;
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
    const decls = (n.getAttribute('data-kstyle') as string);
    n.removeAttribute('data-kstyle');
    for (const decl of decls.split(';')) {
      const i = decl.indexOf(':');
      if (i > 0) (n as HTMLElement).style.setProperty(decl.slice(0, i).trim(), decl.slice(i + 1).trim());
    }
  }
  return tpl.content;
}

const themeMermaid = (): string => (document.documentElement.dataset.theme === 'clair' ? 'clair' : 'sombre');
const keyMermaid = () => mermaidKey(themeMermaid(), document.documentElement.dataset.palette);
let mermaidKeyUsed: string | null = null;
let mermaidScript: Promise<MermaidApi> | null = null;
const sheetsMermaid: Map<string, CSSStyleSheet> = new Map();
const classCssMermaid: Map<string, Set<string>> = new Map();

function configMermaid() {
  const cs = getComputedStyle(document.documentElement);
  const j: Record<string, string> = {};
  for (const k of MERMAID_TOKENS) j[k] = cs.getPropertyValue('--' + k).trim();
  mermaidKeyUsed = keyMermaid();
  return mermaidVariables(j, themeMermaid() === 'clair');
}

function mermaidWhen(): Promise<MermaidApi> {
  if (mermaidScript) return mermaidScript;
  mermaidScript = new Promise((res: (m: MermaidApi) => void, replay: (e: Error) => void) => {
    const s = document.createElement('script');
    s.src = '/static/vendor/mermaid/mermaid.min.js';
    s.onload = () => {
      const m = (window as VendorWindow).mermaid;
      if (m && typeof m.initialize === 'function' && typeof m.render === 'function') {
        try { m.initialize(configMermaid()); res(m); return; } catch (e) { replay((e as Error)); }
      }
      replay(new Error(tp('msg.err_mermaid_no_api')));
    };
    s.onerror = () => replay(new Error(tp('msg.err_mermaid_missing')));
    document.head.appendChild(s);
  });
  mermaidScript.catch(() => { mermaidScript = null; });
  return mermaidScript;
}

function fingerprintMermaid(code: string) {
  let h1 = 5381, h2 = 52711;
  for (let i = 0; i < code.length; i++) {
    const c = code.charCodeAt(i);
    h1 = (Math.imul(h1, 33) ^ c) >>> 0;
    h2 = (h2 * 31 + c) >>> 0;
  }
  return h1.toString(36) + '-' + h2.toString(36);
}

// Redirect Mermaid inline style writes and <style> tags to CSSOM under CSP during render.
function setGuardMermaid(id: string) {
  const css: string[] = [];
  const inSvgOfRendered = (el: Element | null) => {
    const rac = el && el.closest ? el.closest('svg') : null;
    return !!(rac && rac.id === id);
  };
  const clearStyle = (st: HTMLStyleElement) => {
    if (st.textContent) css.push(st.textContent);
    st.textContent = '';
  };
  const nativeSet = Element.prototype.setAttribute;
  const nsSetNative = Element.prototype.setAttributeNS;
  const insNative = Node.prototype.insertBefore;
  const appNative = Node.prototype.appendChild;
  const parseNative = DOMParser.prototype.parseFromString;
  Element.prototype.setAttribute = function (name: string, val: string) {
    if (name === 'style') { (this as HTMLElement).style.cssText = val == null ? '' : String(val); return; }
    return nativeSet.call(this, name, val);
  };
  Element.prototype.setAttributeNS = function (ns: string | null, name: string, val: string) {
    if (name === 'style') { (this as HTMLElement).style.cssText = val == null ? '' : String(val); return; }
    return nsSetNative.call(this, ns, name, val);
  };
  Node.prototype.insertBefore = function <T extends Node>(n: T, ref: Node | null): T {
    if (n && n.nodeType === 1 && (n as unknown as Element).tagName === 'STYLE' && inSvgOfRendered(((this as unknown) as Element))) clearStyle((n as unknown as HTMLStyleElement));
    return insNative.call(this, n, ref) as T;
  };
  Node.prototype.appendChild = function <T extends Node>(n: T): T {
    if (n && n.nodeType === 1 && (n as unknown as Element).tagName === 'STYLE' && inSvgOfRendered(((this as unknown) as Element))) clearStyle((n as unknown as HTMLStyleElement));
    return appNative.call(this, n) as T;
  };
  DOMParser.prototype.parseFromString = function (txt: string, type: DOMParserSupportedType) {
    const s = String(txt);
    if (!s.includes('style="')) return parseNative.call(this, s, type);
    const doc = parseNative.call(this, s.replace(/\sstyle="([^"]*)"/g, ' data-mstyle="$1"'), type);
    for (const n of doc.querySelectorAll('[data-mstyle]')) {
      (n as HTMLElement).style.cssText = (n.getAttribute('data-mstyle') as string);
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

function adoptSheetMermaid(css: string, renderedId: string, cssClass: string) {
  if (!css.trim()) return;
  const reason = new RegExp('#' + renderedId + '(?![\\w-])', 'g');
  const rewritten = css.replace(reason, '.' + cssClass);
  if (!classCssMermaid.has(cssClass)) classCssMermaid.set(cssClass, new Set());
  (classCssMermaid.get(cssClass) as Set<string>).add(rewritten);
  if (!sheetsMermaid.has(rewritten)) {
    const sheet = new CSSStyleSheet();
    sheet.replaceSync(rewritten);
    sheetsMermaid.set(rewritten, sheet);
    document.adoptedStyleSheets = [...document.adoptedStyleSheets, sheet];
  }
}

function mermaidSvgEl(svg: unknown, guardCss: string[], renderedId: string, cssClass: string): SVGElement {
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
  const root = (tpl.content.firstElementChild as SVGElement | null);
  if (!root || root.tagName.toLowerCase() !== 'svg') throw new Error(tp('msg.err_mermaid_unexpected'));
  root.classList.add(cssClass);
  root.removeAttribute('id');
  const vb = root.getAttribute('viewBox');
  const m = vb && /^(\S+)\s+(\S+)\s+(\S+)\s+(\S+)$/.exec(vb);
  if (m) root.style.setProperty('width', Number(m[3]) + 'px');
  for (const n of tpl.content.querySelectorAll('[data-mstyle]')) {
    const decls = (n.getAttribute('data-mstyle') as string);
    n.removeAttribute('data-mstyle');
    for (const decl of decls.split(';')) {
      const i = decl.indexOf(':');
      if (i > 0) (n as SVGElement | HTMLElement).style.setProperty(decl.slice(0, i).trim(), decl.slice(i + 1).trim());
    }
  }
  return root;
}

let mermaidPass: Promise<unknown> = Promise.resolve();
export function renderMermaid() {
  mermaidPass = mermaidPass.then(passMermaid).catch(() => {});
  return mermaidPass;
}
addEventListener('odea:theme', () => { renderMermaid(); });

const aRender = (b: HTMLElement) => mermaidStale(b.dataset, keyMermaid());

async function passMermaid() {
  const blocks = ($$('.mermaid-block') as HTMLElement[]).filter(aRender);
  if (!blocks.length) return;
  let mermaid: MermaidApi;
  try { mermaid = await mermaidWhen(); }
  catch (e) { return; }
  if (mermaidKeyUsed !== keyMermaid()) {
    try { mermaid.initialize(configMermaid()); } catch (e) { return; }
  }
  for (const block of blocks) {
    if (!aRender(block) || !block.isConnected) continue;
    block.dataset.metat = 'encours';
    const theme = (mermaidKeyUsed as string);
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
        const prevSvg = (previousOne as SVGElement);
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
        text: tp('msg.diagram_not_rendered') + (errorInfo(e).message ? String(errorInfo(e).message).slice(0, 200) : tp('msg.mermaid_error')) }));
    }
  }
}

function wireLargeDiagram(block: HTMLElement) {
  if (block.dataset.mgrand || !block.closest('.msg-body')) return;
  block.dataset.mgrand = '1';
  block.setAttribute('title', tp('msg.diagram_zoom_tip'));
  block.addEventListener('click', (ev) => {
    if (typeof window !== 'undefined' && typeof window.getSelection === 'function'
      && window.getSelection()?.toString().trim()) return;
    const svg = (block.querySelector(':scope > svg') as SVGSVGElement | null);
    if (!svg) return;
    ev.stopPropagation();
    const vb = svg.viewBox && svg.viewBox.baseVal;
    const copy = (svg.cloneNode(true) as SVGSVGElement);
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
    openImage('diagramme', attachment, () => Promise.resolve(url), { liste: [attachment], answerable: false });
  });
}

const PHONE = window.matchMedia('(max-width: 640px)');
const wideBlocksObs: ResizeObserver | null = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver((entryList) => {
  for (const e of entryList) {
    const el = (e.target as HTMLElement);
    if (!el.isConnected) { wideBlocksObs?.unobserve(el); continue; }
    if (el.clientWidth <= 0 || el.closest('.doc-body') || el.closest('#view-pourtoi')) continue;
    if (PHONE.matches) {
      const target: HTMLElement | SVGElement | null = el.classList.contains('table-wrap') ? el.querySelector('table')
        : el.classList.contains('mermaid-block') ? el.querySelector('svg') : null;
      if (target) target.style.zoom = '';
    } else {
      adjustScale(el);
    }
  }
});

function renderLazyBlocks(root: Element) {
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

let cardApi: ReturnType<typeof createMessageCardRenderer>;
let streamApi: ReturnType<typeof createMessageStream>;

const actions = createMessageActions({
  getMsgsById: () => msgsById,
  authorName,
  msgHead: (m: CardMessage, deleteBtn?: HTMLElement) => cardApi.msgHead(m, deleteBtn),
  replyLine: (m: CardMessage, byId: Map<number, CardMessage>) => cardApi.replyLine(m, byId),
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
  seriesEl: eventPills.seriesEl,
  addEvent: eventPills.addEvent,
  rebuildEventEl: eventPills.rebuildEventEl,
  messageEl: cardApi.messageEl,
  renderMermaid,
});

export function clearMsgsById(preserveExpanded = false) {
  msgsById = createIndexedMessageMap<CardMessage>();
  eventPills.resetThreadDocs(preserveExpanded);
}

export const { refreshPillsDocuments, expandEventMid, rebuildEventEl } = eventPills;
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

// Inject into attachments.ts to keep import one-way (messages -> attachments); falls back to escaped pre.
wireMarkdown(renderText);
