/*
 * Odea v2 — the user's interface, readers-shared.js:
 * vendored library lazy loaders (PDF.js, Mammoth, SheetJS, JSZip, Highlight.js), base64 and
 * MIME helpers, strict DOM HTML sanitizer (`buildDomClean`), and Markdown renderer wiring
 * shared across the attachment reader modules (`readers.js`, `readers-office.js`,
 * `readers-text-archives.js`).
 *
 * Leaf module: never imports `readers.js`, `readers-office.js` or `readers-text-archives.js`.
 */

import { innerPath } from '../core/paths-pure.js';
import { tp } from '../i18n/i18n-pure.js';
import { h } from '../core/core.js';
import { nameExtension } from './readers-pure.js';

const VENDOR_BASE = '/static/vendor/lecteurs/';
/** @type {Map<string, Promise<unknown>>} */
const scriptsCharges = new Map();
/** @type {Promise<PdfJsModule> | null} */
let promiseJsPdf = null;
/** @type {((text: string) => unknown) | null} */
var renderMarkdownFn = null;

/*
 * The parts of the vendored libraries the readers use. The vendored files are not typed, so
 * these types declare exactly the calls made on them, in the reader modules.
 */

/**
 * What a reader mounts into: `tools` (its toolbar), `body` (its scrollable content), `isOpen()`
 * (false once the reader is closed, so a late step stops) and `inline` (true when the reader sits
 * in the page instead of the full-screen viewer).
 * @typedef {{ tools: HTMLElement, body: HTMLElement, isOpen: () => boolean, inline?: boolean }} ReaderContext
 */

/** @typedef {{ width: number, height: number, transform: number[] }} PdfViewport */
/** @typedef {{ getViewport: (o: { scale: number }) => PdfViewport,
 *   getTextContent: () => Promise<{ items: { str: string, transform: number[] }[] }>,
 *   render: (o: { canvasContext: CanvasRenderingContext2D, viewport: PdfViewport }) => { promise: Promise<unknown> } }} PdfPage */
/** @typedef {{ numPages: number, getPage: (n: number) => Promise<PdfPage>, destroy: () => void }} PdfDocument */
/** @typedef {{ GlobalWorkerOptions: { workerSrc: string },
 *   getDocument: (src: { data: Uint8Array, isEvalSupported: boolean }) => { promise: Promise<PdfDocument> },
 *   Util: { transform: (m: number[], n: number[]) => number[] } }} PdfJsModule */
/** @typedef {{ convertToHtml: (input: { arrayBuffer: ArrayBuffer }) => Promise<{ value: string }> }} MammothLib */
/** @typedef {{ SheetNames: string[], Sheets: Record<string, unknown> }} XlsxWorkbook */
/** @typedef {{ read: (data: unknown, opts: Record<string, unknown>) => XlsxWorkbook,
 *   utils: { sheet_to_json: (sheet: unknown, opts: Record<string, unknown>) => unknown[][] } }} XlsxLib */
/** @typedef {{ async: ((type: 'string') => Promise<string>) & ((type: 'uint8array') => Promise<Uint8Array>) }} JsZipEntry */
/** @typedef {{ name: string, dir: boolean, _data?: { uncompressedSize?: number } } & JsZipEntry} JsZipObject */
/** @typedef {{ file: (path: string) => JsZipObject | null, files: Record<string, JsZipObject> }} JsZipArchive */
/** @typedef {{ getLanguage: (name: string) => unknown,
 *   highlight: (code: string, opts: { language: string, ignoreIllegals: boolean }) => { value: string },
 *   highlightAuto: (code: string) => { value: string } }} HighlightLib */
/** @typedef {{ loadAsync: (data: ArrayBuffer) => Promise<JsZipArchive> }} JsZipLib */

/**
 * Registers the Markdown renderer the text readers use for their "rendered" view.
 * @param {unknown} fn
 */
export function wireMarkdownReader(fn) {
  renderMarkdownFn = typeof fn === 'function' ? /** @type {(text: string) => unknown} */ (fn) : null;
}

/** @returns {((text: string) => unknown) | null} */
export function getRenderMarkdownFn() {
  return renderMarkdownFn;
}

/**
 * Reads a library the vendored script exposes as a browser global, by its name. The globals
 * are not declared to the typecheck; the caller states the library's type where it uses it.
 * @template T
 * @param {string} name
 * @returns {T | undefined}
 */
function vendorGlobal(name) {
  return /** @type {Record<string, T | undefined>} */ (/** @type {unknown} */ (globalThis))[name];
}

/**
 * Loads a classic vendored script once and resolves with the global it exposes.
 * @template T
 * @param {string} file
 * @param {() => T | undefined} readGlobal
 * @returns {Promise<T>}
 */
function loadScriptUmd(file, readGlobal) {
  if (!scriptsCharges.has(file)) {
    const p = /** @type {Promise<T>} */ (new Promise((ok, ko) => {
      const already = readGlobal();
      if (already) { ok(already); return; }
      const s = document.createElement('script');
      s.src = VENDOR_BASE + file;
      s.async = true;
      s.onload = () => {
        const g = readGlobal();
        if (g) ok(g); else ko(new Error(tp('lect.lib_unavailable', { fichier: file })));
      };
      s.onerror = () => ko(new Error(tp('lect.lib_load_err', { fichier: file })));
      document.head.appendChild(s);
    }));
    p.catch(() => scriptsCharges.delete(file));
    scriptsCharges.set(file, p);
  }
  return /** @type {Promise<T>} */ (scriptsCharges.get(file));
}

/** @returns {Promise<PdfJsModule>} */
export async function loadPdfJs() {
  if (!promiseJsPdf) {
    // The module is a vendored ES module loaded by a runtime URL: its exports are not typed here.
    promiseJsPdf = /** @type {Promise<PdfJsModule>} */ (import(`${VENDOR_BASE}pdf.min.mjs`)).then((mod) => {
      mod.GlobalWorkerOptions.workerSrc = `${VENDOR_BASE}pdf.worker.min.mjs`;
      return mod;
    });
    promiseJsPdf.catch(() => { promiseJsPdf = null; });
  }
  return promiseJsPdf;
}

/** @returns {Promise<MammothLib>} */
export const loadMammoth = () => loadScriptUmd('mammoth.browser.min.js', () => vendorGlobal('mammoth'));
/** @returns {Promise<XlsxLib>} */
export const loadXlsx = () => loadScriptUmd('xlsx.full.min.js', () => vendorGlobal('XLSX'));
/** @returns {Promise<JsZipLib>} */
export const loadJsZip = () => loadScriptUmd('jszip.min.js', () => vendorGlobal('JSZip'));
/** @returns {Promise<HighlightLib>} */
export const loadHighlight = () => loadScriptUmd('highlight.min.js', () => vendorGlobal('hljs'));

/**
 * @param {Uint8Array} u8
 * @returns {string}
 */
export function bytesToBase64(u8) {
  let bin = '';
  const step = 0x8000;
  for (let i = 0; i < u8.length; i += step) {
    bin += String.fromCharCode(...u8.subarray(i, i + step));
  }
  return btoa(bin);
}

/**
 * @param {string} name
 * @returns {string}
 */
export function imageMimeByName(name) {
  const ext = nameExtension(name);
  return ({ png: 'image/png', jpg: 'image/jpeg', jpeg: 'image/jpeg', gif: 'image/gif',
    webp: 'image/webp', svg: 'image/svg+xml' })[ext] || 'image/png';
}

// -- Strict DOM sanitizing (Mammoth / EPUB / Highlight) ------------------------------------

const DOC_TAGS = new Set([
  'h1', 'h2', 'h3', 'h4', 'h5', 'h6', 'p', 'ul', 'ol', 'li', 'blockquote',
  'pre', 'code', 'strong', 'b', 'em', 'i', 'u', 's', 'sup', 'sub', 'br', 'hr',
  'table', 'thead', 'tbody', 'tr', 'th', 'td', 'span', 'div', 'section', 'article',
]);

/**
 * Copies a parsed node into the document, keeping only the allowed tags and attributes.
 * @param {Node} node
 * @returns {Node | null}
 */
function cloneClean(node) {
  if (node.nodeType === Node.TEXT_NODE) return document.createTextNode(node.textContent || '');
  if (node.nodeType !== Node.ELEMENT_NODE) return null;
  const elem = /** @type {Element} */ (node);
  const tag = elem.tagName.toLowerCase();
  if (tag === 'script' || tag === 'style' || tag === 'iframe' || tag === 'object') return null;
  if (tag === 'img') {
    const src = elem.getAttribute('src') || '';
    if (!/^data:image\/(png|jpe?g|gif|webp);base64,/i.test(src)) return null;
    return h('img', { src, alt: elem.getAttribute('alt') || '' });
  }
  if (tag === 'a') {
    const href = (elem.getAttribute('href') || '').trim();
    const ok = /^https?:\/\/|^mailto:|^#/i.test(href);
    const el = ok
      ? h('a', { href, rel: 'noopener noreferrer',
        target: href.startsWith('#') || innerPath(href, globalThis.location?.origin) !== null ? null : '_blank' })
      : h('span');
    for (const c of elem.childNodes) { const x = cloneClean(c); if (x) el.appendChild(x); }
    return el;
  }
  const tagTarget = DOC_TAGS.has(tag) ? tag : 'span';
  /** @type {Record<string, string>} */
  const attrs = {};
  if (tagTarget === 'th' || tagTarget === 'td') {
    for (const k of ['colspan', 'rowspan']) {
      const v = elem.getAttribute(k);
      if (v && /^\d+$/.test(v)) attrs[k] = v;
    }
  }
  const cls = (elem.getAttribute('class') || '').split(/\s+/).filter((c) => /^hljs-[\w-]+$/.test(c));
  if (cls.length) attrs.class = cls.join(' ');
  const el = h(tagTarget, attrs);
  for (const c of elem.childNodes) {
    const x = cloneClean(c);
    if (x) el.appendChild(x);
  }
  return el;
}

/**
 * Sanitizes an HTML string into a DOM subtree (scripts, styles, frames and unknown
 * attributes are dropped).
 * @param {string} rawHtml
 * @param {string} [conteneurTag]
 * @param {string} [cssClass]
 * @returns {HTMLElement}
 */
export function buildDomClean(rawHtml, conteneurTag = 'div', cssClass = '') {
  const doc = new DOMParser().parseFromString(`<body>${rawHtml}</body>`, 'text/html');
  const root = h(conteneurTag, cssClass ? { class: cssClass } : null);
  for (const c of doc.body.childNodes) {
    const x = cloneClean(c);
    if (x) root.appendChild(x);
  }
  return root;
}
