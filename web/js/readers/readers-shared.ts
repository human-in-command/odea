// Leaf module: never import readers.ts, readers-office.ts, or readers-text-archives.ts (avoids cycles).
import { innerPath } from '../core/paths-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { h } from '../core/core-dom.ts';
import { nameExtension } from './readers-pure.ts';

const VENDOR_BASE = '/static/vendor/lecteurs/';
const scriptsCharges = new Map<string, Promise<unknown>>();
let promiseJsPdf: Promise<PdfJsModule> | null = null;
var renderMarkdownFn: ((text: string) => unknown) | null = null;

// Local contracts for untyped vendored libraries.
/**
 * `isOpen()` turns false on close so pending async steps abort.
 */
export type ReaderContext = {
  tools: HTMLElement;
  body: HTMLElement;
  isOpen: () => boolean;
  inline?: boolean;
};

export type PdfViewport = {
  width: number;
  height: number;
  transform: number[];
};

export type PdfPage = {
  getViewport: (o: { scale: number }) => PdfViewport;
  getTextContent: () => Promise<{ items: { str: string; transform: number[] }[] }>;
  render: (o: { canvasContext: CanvasRenderingContext2D; viewport: PdfViewport }) => { promise: Promise<unknown> };
};

export type PdfDocument = {
  numPages: number;
  getPage: (n: number) => Promise<PdfPage>;
  destroy: () => void;
};

export type PdfJsModule = {
  GlobalWorkerOptions: { workerSrc: string };
  getDocument: (src: { data: Uint8Array; isEvalSupported: boolean }) => { promise: Promise<PdfDocument> };
  Util: { transform: (m: number[], n: number[]) => number[] };
};

export type MammothLib = {
  convertToHtml: (input: { arrayBuffer: ArrayBuffer }) => Promise<{ value: string }>;
};

export type XlsxWorkbook = {
  SheetNames: string[];
  Sheets: Record<string, unknown>;
};

export type XlsxLib = {
  read: (data: unknown, opts: Record<string, unknown>) => XlsxWorkbook;
  utils: { sheet_to_json: (sheet: unknown, opts: Record<string, unknown>) => unknown[][] };
};

export type JsZipEntry = {
  async: ((type: 'string') => Promise<string>) & ((type: 'uint8array') => Promise<Uint8Array>);
};

export type JsZipObject = {
  name: string;
  dir: boolean;
  _data?: { uncompressedSize?: number };
} & JsZipEntry;

export type JsZipArchive = {
  file: (path: string) => JsZipObject | null;
  files: Record<string, JsZipObject>;
};

export type HighlightLib = {
  getLanguage: (name: string) => unknown;
  highlight: (code: string, opts: { language: string; ignoreIllegals: boolean }) => { value: string };
  highlightAuto: (code: string) => { value: string };
};

export type JsZipLib = {
  loadAsync: (data: ArrayBuffer) => Promise<JsZipArchive>;
};

export function toolButton(text: string, key: string): HTMLButtonElement {
  const label = tp(key);
  return h('button', { class: 'btn small', type: 'button', text, title: label, 'aria-label': label });
}

export function wireMarkdownReader(fn: unknown) {
  renderMarkdownFn = typeof fn === 'function' ? (fn as (text: string) => unknown) : null;
}

export function getRenderMarkdownFn(): ((text: string) => unknown) | null {
  return renderMarkdownFn;
}

/** Vendored globals are untyped; callers assert the library type. */
function vendorGlobal<T>(name: string): T | undefined {
  return ((globalThis as unknown) as Record<string, T | undefined>)[name];
}

function loadScriptUmd<T>(file: string, readGlobal: () => T | undefined): Promise<T> {
  if (!scriptsCharges.has(file)) {
    const p = new Promise<T>((ok, ko) => {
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
    });
    p.catch(() => scriptsCharges.delete(file));
    scriptsCharges.set(file, p);
  }
  return scriptsCharges.get(file) as Promise<T>;
}

export async function loadPdfJs(): Promise<PdfJsModule> {
  if (!promiseJsPdf) {
    // The module is a vendored ES module loaded by a runtime URL: its exports are not typed here.
    promiseJsPdf = (import(`${VENDOR_BASE}pdf.min.mjs`) as Promise<PdfJsModule>).then((mod) => {
      mod.GlobalWorkerOptions.workerSrc = `${VENDOR_BASE}pdf.worker.min.mjs`;
      return mod;
    });
    promiseJsPdf.catch(() => { promiseJsPdf = null; });
  }
  return promiseJsPdf;
}

export const loadMammoth = (): Promise<MammothLib> => loadScriptUmd('mammoth.browser.min.js', () => vendorGlobal('mammoth'));
export const loadXlsx = (): Promise<XlsxLib> => loadScriptUmd('xlsx.full.min.js', () => vendorGlobal('XLSX'));
export const loadJsZip = (): Promise<JsZipLib> => loadScriptUmd('jszip.min.js', () => vendorGlobal('JSZip'));
export const loadHighlight = (): Promise<HighlightLib> => loadScriptUmd('highlight.min.js', () => vendorGlobal('hljs'));

export function bytesToBase64(u8: Uint8Array): string {
  let bin = '';
  const step = 0x8000;
  for (let i = 0; i < u8.length; i += step) {
    bin += String.fromCharCode(...u8.subarray(i, i + step));
  }
  return btoa(bin);
}

export function imageMimeByName(name: string): string {
  const ext = nameExtension(name);
  return ({ png: 'image/png', jpg: 'image/jpeg', jpeg: 'image/jpeg', gif: 'image/gif',
    webp: 'image/webp', svg: 'image/svg+xml' })[ext] || 'image/png';
}

const DOC_TAGS = new Set([
  'h1', 'h2', 'h3', 'h4', 'h5', 'h6', 'p', 'ul', 'ol', 'li', 'blockquote',
  'pre', 'code', 'strong', 'b', 'em', 'i', 'u', 's', 'sup', 'sub', 'br', 'hr',
  'table', 'thead', 'tbody', 'tr', 'th', 'td', 'span', 'div', 'section', 'article',
]);

// Security boundary: attachment HTML (Mammoth, EPUB, highlighting) is untrusted, so only
// whitelisted tags and attributes are copied into the DOM (scripts, styles, frames dropped).
function cloneClean(node: Node): Node | null {
  if (node.nodeType === Node.TEXT_NODE) return document.createTextNode(node.textContent || '');
  if (node.nodeType !== Node.ELEMENT_NODE) return null;
  const elem = node as Element;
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
  const attrs: Record<string, string> = {};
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

export function buildDomClean(rawHtml: string, conteneurTag: string = 'div', cssClass: string = ''): HTMLElement {
  const doc = new DOMParser().parseFromString(`<body>${rawHtml}</body>`, 'text/html');
  const root = h(conteneurTag, cssClass ? { class: cssClass } : null);
  for (const c of doc.body.childNodes) {
    const x = cloneClean(c);
    if (x) root.appendChild(x);
  }
  return root;
}
