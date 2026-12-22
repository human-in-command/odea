/*
 * Odea v2 — the user's interface, readers-text-archives.js:
 * OpenDocument (.odt/.odp), EPUB, interactive ZIP archive explorer, syntax-highlighted code
 * (Highlight.js), unified diff/patch, collapsible JSON tree, isolated SVG preview, and rich
 * Markdown readers.
 *
 * Imports `readers-shared.js`, `readers-pure.js` and `attachments-pure.js`; never imports
 * `readers.js` or `readers-office.js`.
 */

import { tn, tp } from '../i18n/i18n-pure.js';
import { appendAll, clear, h } from '../core/core.js';
import { readableSize } from '../attachments/attachments-pure.js';
import {
  parseDiff, nameExtension, extractOdfModel, readXmlPure, resolveZipPath,
} from './readers-pure.js';
import {
  buildDomClean, bytesToBase64, getRenderMarkdownFn, imageMimeByName, loadHighlight,
  loadJsZip,
} from './readers-shared.js';

/**
 * @typedef {import('./readers-shared.js').ReaderContext} ReaderContext
 * @typedef {import('./readers-shared.js').JsZipArchive} JsZipArchive
 * @typedef {import('./readers-shared.js').JsZipObject} JsZipObject
 * @typedef {import('./readers-pure.js').OdfBlock} OdfBlock
 * @typedef {import('./readers-pure.js').XmlNode} XmlNode
 */

/**
 * The reader mode of a text file: the language its code is highlighted with, when known.
 * @typedef {{ ext: string, langage?: string | null }} TextInfo
 */

// ==================== 5. ODF (.odt / .odp) & EPUB & ZIP READER ====================

/**
 * @param {OdfBlock[]} blocks
 * @param {JsZipArchive | null} zip
 * @returns {Promise<DocumentFragment>}
 */
async function renderBlocksOdf(blocks, zip) {
  const frag = document.createDocumentFragment();
  for (const b of blocks) {
    if (b.genre === 'titre') frag.appendChild(h(`h${b.niveau}`, { text: b.texte }));
    else if (b.genre === 'paragraphe') frag.appendChild(h('p', { text: b.texte }));
    else if (b.genre === 'liste') frag.appendChild(h('ul', null, (b.items || []).map((it) => h('li', { text: it }))));
    else if (b.genre === 'table') {
      const tb = h('table', { class: 'lct-slide-table' });
      (b.rangees || []).forEach((r, ri) => tb.appendChild(h('tr', null, r.map((c) => h(ri === 0 ? 'th' : 'td', { text: c })))));
      frag.appendChild(tb);
    } else if (b.genre === 'image' && zip && b.chemin) {
      const f = zip.file(b.chemin);
      if (f) {
        const u8 = await f.async('uint8array');
        frag.appendChild(h('img', { src: `data:${imageMimeByName(b.chemin)};base64,${bytesToBase64(u8)}`, alt: '' }));
      }
    }
  }
  return frag;
}

/**
 * Mounts an OpenDocument text, or a presentation as one page per slide.
 * @param {ArrayBuffer} buffer
 * @param {ReaderContext} ctx
 * @returns {Promise<null>}
 */
export async function mountOdf(buffer, ctx) {
  const { tools, body, isOpen } = ctx;
  const JSZip = await loadJsZip();
  if (!isOpen()) return null;
  const zip = await JSZip.loadAsync(buffer);
  const f = zip.file('content.xml');
  if (!f) {
    clear(body).appendChild(h('div', { class: 'lct-state', text: tp('lect.odf_no_content') }));
    return null;
  }
  const xml = await f.async('string');
  const model = extractOdfModel(xml);
  if (model.type === 'slides' && model.pages.length) {
    const pages = model.pages;
    let idx = 0;
    const lbl = h('span', { class: 'lct-counter' });
    const btnP = h('button', { class: 'btn small', type: 'button', text: '◀' });
    const btnS = h('button', { class: 'btn small', type: 'button', text: '▶' });
    clear(tools).append(btnP, lbl, btnS);
    const zone = h('div', { class: 'lct-main' });
    clear(body).appendChild(zone);
    const go = async (/** @type {number} */ n) => {
      idx = Math.min(pages.length - 1, Math.max(0, n));
      lbl.textContent = `Slide ${idx + 1} / ${pages.length}`;
      const pageEl = h('article', { class: 'lct-page-doc' });
      pageEl.appendChild(await renderBlocksOdf(pages[idx].blocs, zip));
      clear(zone).appendChild(pageEl);
    };
    btnP.addEventListener('click', () => go(idx - 1));
    btnS.addEventListener('click', () => go(idx + 1));
    await go(0);
    return null;
  }
  const pageDoc = h('article', { class: 'lct-page-doc' });
  pageDoc.appendChild(await renderBlocksOdf(model.type === 'texte' ? model.blocs : [], zip));
  clear(body).appendChild(h('div', { class: 'lct-main' }, pageDoc));
  return null;
}

/**
 * The full path of the first `rootfile` of an EPUB container, or `''`.
 * @param {XmlNode} n
 * @returns {string}
 */
function findRootfilePath(n) {
  for (const e of n.enfants || []) {
    if (e.local === 'rootfile' && e.attrs?.['full-path']) return e.attrs['full-path'];
    const r = findRootfilePath(e);
    if (r) return r;
  }
  return '';
}

/**
 * Mounts an EPUB: its chapters in reading order, one at a time.
 * @param {ArrayBuffer} buffer
 * @param {ReaderContext} ctx
 * @returns {Promise<null>}
 */
export async function mountEpub(buffer, ctx) {
  const { tools, body, isOpen } = ctx;
  const JSZip = await loadJsZip();
  if (!isOpen()) return null;
  const zip = await JSZip.loadAsync(buffer);
  const contFile = zip.file('META-INF/container.xml');
  const contXml = contFile ? await contFile.async('string') : '';
  const rootfile = contXml ? findRootfilePath(readXmlPure(contXml)) : '';

  /** @type {string[]} */
  let chapters = [];
  const rootEntry = rootfile ? zip.file(rootfile) : null;
  if (rootfile && rootEntry) {
    const folder = rootfile.split('/').slice(0, -1).join('/');
    const opf = readXmlPure(await rootEntry.async('string'));
    /** @type {Record<string, string>} */
    const manifest = {};
    /** @param {XmlNode} n @param {(e: XmlNode) => void} fn */
    const browse = (n, fn) => { for (const e of n.enfants || []) { fn(e); browse(e, fn); } };
    browse(opf, (e) => {
      if (e.local === 'item' && e.attrs?.id && e.attrs?.href) {
        manifest[e.attrs.id] = resolveZipPath(folder, e.attrs.href);
      }
    });
    browse(opf, (e) => {
      if (e.local === 'itemref' && e.attrs?.idref && manifest[e.attrs.idref]) {
        chapters.push(manifest[e.attrs.idref]);
      }
    });
  }
  if (!chapters.length) {
    chapters = Object.keys(zip.files).filter((n) => /\.(xhtml|html|htm)$/i.test(n)).sort();
  }
  if (!chapters.length) {
    clear(body).appendChild(h('div', { class: 'lct-state', text: tp('lect.epub_no_chapters') }));
    return null;
  }

  let idx = 0;
  const lbl = h('span', { class: 'lct-counter' });
  const btnP = h('button', { class: 'btn small', type: 'button', text: tp('lect.prev_chapter') });
  const btnS = h('button', { class: 'btn small', type: 'button', text: tp('lect.next_chapter') });
  clear(tools).append(btnP, lbl, btnS);
  const main = h('div', { class: 'lct-main' });
  clear(body).appendChild(main);

  const show = async (/** @type {number} */ n) => {
    idx = Math.min(chapters.length - 1, Math.max(0, n));
    lbl.textContent = `${idx + 1} / ${chapters.length}`;
    btnP.disabled = idx === 0;
    btnS.disabled = idx === chapters.length - 1;
    const f = zip.file(chapters[idx]);
    const html = f ? await f.async('string') : '';
    clear(main).appendChild(buildDomClean(html, 'article', 'lct-page-doc'));
    main.scrollTop = 0;
  };
  btnP.addEventListener('click', () => show(idx - 1));
  btnS.addEventListener('click', () => show(idx + 1));
  await show(0);
  return null;
}

const ZIP_ENTRY_MAX = 15 * 1024 * 1024;

/**
 * Mounts a ZIP archive: its files in a list, each opened on click (the README first).
 * @param {ArrayBuffer} buffer
 * @param {ReaderContext} ctx
 * @returns {Promise<null>}
 */
export async function mountZip(buffer, ctx) {
  const { tools, body, isOpen } = ctx;
  const JSZip = await loadJsZip();
  if (!isOpen()) return null;
  const zip = await JSZip.loadAsync(buffer);
  /** @type {JsZipObject[]} */
  const entryList = Object.values(zip.files).filter((f) => !f.dir).sort((a, b) => a.name.localeCompare(b.name));
  clear(tools).appendChild(h('span', { class: 'lct-counter', text: tn('pieces.files', entryList.length) }));

  if (!entryList.length) {
    clear(body).appendChild(h('div', { class: 'lct-state', text: tp('lect.empty_zip') }));
    return null;
  }

  const nav = h('nav', { class: 'lct-nav', 'aria-label': tp('lect.zip_files_aria') },
    h('div', { class: 'lct-nav-t', text: tp('lect.zip_contents') }));
  const main = h('div', { class: 'lct-main' },
    h('div', { class: 'lct-state', text: tp('lect.zip_pick') }));
  clear(body).appendChild(h('div', { class: 'lct-split' }, nav, main));

  /** @type {HTMLElement[]} */
  const btns = [];
  /**
   * @param {JsZipObject} f
   * @param {HTMLElement} btn
   */
  const openEntry = async (f, btn) => {
    btns.forEach((x) => x.classList.toggle('on', x === btn));
    const estimatedSize = f._data && f._data.uncompressedSize ? f._data.uncompressedSize : 0;
    if (estimatedSize > ZIP_ENTRY_MAX) {
      clear(main).appendChild(h('div', { class: 'lct-state',
        text: tp('lect.zip_too_large', { taille: readableSize(estimatedSize) }) }));
      return;
    }
    const ext = nameExtension(f.name);
    if (['png', 'jpg', 'jpeg', 'gif', 'webp', 'svg'].includes(ext)) {
      const u8 = await f.async('uint8array');
      if (u8.length > ZIP_ENTRY_MAX) return;
      clear(main).appendChild(h('div', { class: 'lct-svg-scène' },
        h('div', { class: 'lct-svg-frame' },
          h('img', { class: 'lct-svg-img', src: `data:${imageMimeByName(f.name)};base64,${bytesToBase64(u8)}`, alt: f.name }))));
      return;
    }
    const u8 = await f.async('uint8array');
    if (u8.length > ZIP_ENTRY_MAX) return;
    const sample = u8.subarray(0, 512);
    const binary = sample.some((b) => b === 0);
    if (binary) {
      clear(main).appendChild(h('div', { class: 'lct-state',
        text: tp('lect.zip_binary', { nom: f.name, taille: readableSize(u8.length) }) }));
      return;
    }
    const txt = new TextDecoder('utf-8', { fatal: false }).decode(u8);
    clear(main).appendChild(await renderBlockCode(txt.slice(0, 300000), f.name));
  };

  entryList.forEach((f) => {
    const b = h('button', { class: 'lct-nav-item', type: 'button', title: f.name },
      h('span', { text: f.name }));
    b.addEventListener('click', () => openEntry(f, b));
    btns.push(b);
    nav.appendChild(b);
  });
  if (entryList.length > 0) {
    const defaultIdx = Math.max(0, entryList.findIndex((f) => /(^|\/)readme(\.[a-z0-9]+)?$/i.test(f.name)));
    await openEntry(entryList[defaultIdx], btns[defaultIdx]);
  }
  return null;
}

// ==================== 6. CODE, DIFF, JSON, MARKDOWN & SVG ====================

/**
 * Renders a text with its line numbers, highlighted when the library loads and the text has at
 * most 3,000 lines (6,000 lines are shown plain beyond that).
 * @param {string} text
 * @param {string} fileName
 * @param {string | null | undefined} [forceLanguage]
 * @param {boolean} [wrap]
 * @returns {Promise<HTMLElement>}
 */
async function renderBlockCode(text, fileName, forceLanguage = null, wrap = false) {
  const lines = String(text || '').replace(/\r\n?/g, '\n').split('\n');
  if (lines.length > 1 && lines[lines.length - 1] === '') lines.pop();
  const frame = h('div', { class: `lct-code-frame${wrap ? ' wrap' : ''}` });

  // Beyond 3,000 lines, direct display without heavy highlighting
  if (lines.length <= 3000) {
    try {
      const hljs = await loadHighlight();
      const joinedCode = lines.join('\n');
      const res = (forceLanguage && hljs.getLanguage(forceLanguage))
        ? hljs.highlight(joinedCode, { language: forceLanguage, ignoreIllegals: true })
        : hljs.highlightAuto(joinedCode);
      const linesHtml = res.value.split('\n');
      const tb = h('table', { class: 'lct-code-table' });
      const tbody = h('tbody');
      linesHtml.forEach((hl, i) => {
        const tdSrc = buildDomClean(hl || ' ', 'td', 'lct-code-src');
        tbody.appendChild(h('tr', null, h('td', { class: 'lct-code-ln', text: String(i + 1) }), tdSrc));
      });
      tb.appendChild(tbody);
      frame.appendChild(tb);
      return frame;
    } catch (e) { /* numbered plain text fallback */ }
  }

  const tb = h('table', { class: 'lct-code-table' });
  const tbody = h('tbody');
  lines.slice(0, 6000).forEach((l, i) => {
    tbody.appendChild(h('tr', null,
      h('td', { class: 'lct-code-ln', text: String(i + 1) }),
      h('td', { class: 'lct-code-src', text: l || ' ' })));
  });
  tb.appendChild(tbody);
  frame.appendChild(tb);
  return frame;
}

/**
 * @param {string} text
 * @returns {HTMLElement}
 */
function textCopyButton(text) {
  const b = h('button', { class: 'btn small', type: 'button', text: tp('lect.copy') });
  b.addEventListener('click', async () => {
    try {
      await navigator.clipboard.writeText(text);
      b.textContent = tp('lect.copied');
      setTimeout(() => { b.textContent = tp('lect.copy'); }, 1600);
    } catch (e) { b.textContent = tp('lect.copy_denied'); }
  });
  return b;
}

/**
 * Mounts a source file: highlighted, with a toggle for wrapping long lines.
 * @param {string} text
 * @param {TextInfo} info
 * @param {ReaderContext} ctx
 * @returns {Promise<null>}
 */
export async function mountCode(text, info, ctx) {
  const { tools, body } = ctx;
  let wrap = false;
  const btnWrap = h('button', { class: 'btn small', type: 'button', text: tp('lect.word_wrap'),
    'aria-pressed': 'false' });
  const paint = async () => {
    const el = await renderBlockCode(text, info.ext, info.langage, wrap);
    clear(body).appendChild(el);
  };
  btnWrap.addEventListener('click', () => {
    wrap = !wrap;
    btnWrap.setAttribute('aria-pressed', String(wrap));
    const frame = body.querySelector('.lct-code-frame');
    if (frame) frame.classList.toggle('wrap', wrap);
  });
  const nbLines = text.split('\n').length;
  clear(tools).append(
    h('span', { class: 'lct-counter', text: tn('lect.lines', nbLines) }),
    btnWrap,
    textCopyButton(text),
  );
  await paint();
  return null;
}

/**
 * Mounts a unified diff: one section per file, with its additions and removals.
 * @param {string} text
 * @param {ReaderContext} ctx
 * @returns {null}
 */
export function mountDiff(text, ctx) {
  const { tools, body } = ctx;
  const files = parseDiff(text);
  const moreEarly = files.reduce((s, f) => s + f.ajouts, 0);
  const lessEarly = files.reduce((s, f) => s + f.retraits, 0);
  clear(tools).append(
    h('span', { class: 'lct-counter', text: `${tn('pieces.files', files.length)} · +${moreEarly} / −${lessEarly}` }),
    textCopyButton(text),
  );
  const container = h('div', { class: 'lct-main' });
  for (const f of files) {
    const tb = h('table', { class: 'lct-code-table' });
    const tbody = h('tbody');
    for (const l of f.lignes) {
      const prefix = l.type === 'add' ? '+ ' : l.type === 'del' ? '- ' : '  ';
      tbody.appendChild(h('tr', { class: `lct-diff-tr ${l.type}` },
        h('td', { class: 'lct-code-ln', text: l.ancien }),
        h('td', { class: 'lct-code-ln', text: l.nouveau }),
        h('td', { class: 'lct-code-src', text: l.type === 'hunk' || l.type === 'meta' ? l.texte : `${prefix}${l.texte}` })));
    }
    tb.appendChild(tbody);
    container.appendChild(h('section', { class: 'lct-diff-file' },
      h('div', { class: 'lct-diff-header' },
        h('span', { text: f.fichier }),
        h('span', { class: 'lct-diff-stats' },
          h('span', { class: 'lct-diff-more', text: `+${f.ajouts}` }),
          h('span', { class: 'lct-diff-less', text: `−${f.retraits}` }))),
      tb));
  }
  clear(body).appendChild(container);
  return null;
}

/**
 * A collapsible tree of a parsed JSON value, one node per object or array.
 * @param {string | number | null} key
 * @param {unknown} val
 * @param {number} [depth]
 * @returns {HTMLElement}
 */
function buildNodeJson(key, val, depth = 0) {
  const preference = key !== null ? [h('span', { class: 'lct-json-key', text: JSON.stringify(key) }), document.createTextNode(': ')] : [];
  if (val === null) return h('div', null, ...preference, h('span', { class: 'lct-json-null', text: 'null' }));
  if (typeof val === 'boolean') return h('div', null, ...preference, h('span', { class: 'lct-json-bool', text: String(val) }));
  if (typeof val === 'number') return h('div', null, ...preference, h('span', { class: 'lct-json-num', text: String(val) }));
  if (typeof val === 'string') return h('div', null, ...preference, h('span', { class: 'lct-json-str', text: JSON.stringify(val) }));
  const isTab = Array.isArray(val);
  /** @type {Array<[string | number, unknown]>} */
  const entryList = Array.isArray(val)
    ? val.map((x, i) => [i, x])
    : Object.entries(/** @type {Record<string, unknown>} */ (val));
  if (!entryList.length) {
    return h('div', null, ...preference, h('span', { class: 'lct-json-null', text: isTab ? '[]' : '{}' }));
  }
  const summary = isTab ? `[ ${tn('lect.json_items', entryList.length)} ]`
    : `{ ${tn('lect.json_keys', entryList.length)} }`;
  const det = h('details', { class: 'lct-json-node', open: depth < 2 },
    h('summary', null, ...preference, h('span', { text: summary })));
  for (const [k, v] of entryList.slice(0, 500)) {
    det.appendChild(buildNodeJson(k, v, depth + 1));
  }
  if (entryList.length > 500) {
    det.appendChild(h('div', { class: 'lct-json-null', text: tp('lect.json_more', { n: entryList.length - 500 }) }));
  }
  return det;
}

/**
 * Mounts a JSON document as a tree, or as its raw code; a JSON Lines file is one value per line.
 * @param {string} text
 * @param {TextInfo} info
 * @param {ReaderContext} ctx
 * @returns {Promise<null>}
 */
export async function mountJson(text, info, ctx) {
  const { tools, body } = ctx;
  /** @type {unknown} */
  let payload;
  let parseError = null;
  try {
    if (info.ext === 'jsonl') {
      payload = text.split(/\r?\n/).filter((l) => l.trim()).map((l) => JSON.parse(l));
    } else {
      payload = JSON.parse(text);
    }
  } catch (e) {
    parseError = e.message;
  }
  if (parseError) return mountCode(text, { ext: 'json', langage: 'json' }, ctx);

  let rawMode = false;
  const btnMode = h('button', { class: 'btn small', type: 'button', text: tp('lect.raw_code') });
  const expandBtn = h('button', { class: 'btn small', type: 'button', text: tp('lect.expand_all') });
  const paint = async () => {
    if (rawMode) {
      btnMode.textContent = tp('lect.tree_view');
      expandBtn.hidden = true;
      clear(body).appendChild(await renderBlockCode(JSON.stringify(payload, null, 2), 'data.json', 'json'));
    } else {
      btnMode.textContent = tp('lect.raw_code');
      expandBtn.hidden = false;
      clear(body).appendChild(h('div', { class: 'lct-json-tree' }, buildNodeJson(null, payload, 0)));
    }
  };
  btnMode.addEventListener('click', () => { rawMode = !rawMode; paint(); });
  expandBtn.addEventListener('click', () => {
    const dets = /** @type {HTMLDetailsElement[]} */ ([...body.querySelectorAll('.lct-json-node')]);
    const open = dets.some((d) => !d.open);
    dets.forEach((d) => { d.open = open; });
    expandBtn.textContent = open ? tp('lect.collapse_all') : tp('lect.expand_all');
  });
  clear(tools).append(expandBtn, btnMode, textCopyButton(JSON.stringify(payload, null, 2)));
  await paint();
  return null;
}

/**
 * Mounts an SVG image, isolated in an image frame, with its code one click away.
 * @param {ArrayBuffer} buffer
 * @param {string} text
 * @param {ReaderContext} ctx
 * @returns {Promise<null>}
 */
export async function mountSvg(buffer, text, ctx) {
  const { tools, body } = ctx;
  let viewCode = false;
  let lightBackground = false;
  let zoom = 1;
  const u8 = new Uint8Array(buffer);
  const url = `data:image/svg+xml;base64,${bytesToBase64(u8)}`;

  const btnCode = h('button', { class: 'btn small', type: 'button', text: tp('lect.xml_code') });
  const backgroundBtn = h('button', { class: 'btn small', type: 'button', text: tp('lect.light_bg') });
  const lessBtn = h('button', { class: 'btn small', type: 'button', text: '−' });
  const moreBtn = h('button', { class: 'btn small', type: 'button', text: '+' });

  const paint = async () => {
    if (viewCode) {
      btnCode.textContent = tp('lect.svg_preview');
      backgroundBtn.hidden = true; lessBtn.hidden = true; moreBtn.hidden = true;
      clear(body).appendChild(await renderBlockCode(text, 'image.svg', 'xml'));
    } else {
      btnCode.textContent = tp('lect.xml_code');
      backgroundBtn.hidden = false; lessBtn.hidden = false; moreBtn.hidden = false;
      const img = h('img', { class: 'lct-svg-img', src: url, alt: tp('lect.svg_preview') });
      const mVb = /viewBox\s*=\s*["']\s*[-\d.]+\s+[-\d.]+\s+([\d.]+)\s+([\d.]+)/i.exec(text);
      const mW = /<svg[^>]*\bwidth\s*=\s*["']\s*([\d.]+)\s*(?:px)?\s*["']/i.exec(text);
      const svgWidth = mW ? Number(mW[1]) : (mVb ? Number(mVb[1]) : 560);
      if (svgWidth > 0) img.style.width = `min(100%, ${Math.max(160, Math.round(svgWidth))}px)`;
      img.style.transform = `scale(${zoom})`;
      const frame = h('div', { class: `lct-svg-frame${lightBackground ? ' clair' : ''}` }, img);
      clear(body).appendChild(h('div', { class: 'lct-svg-scène' }, frame));
    }
  };
  btnCode.addEventListener('click', () => { viewCode = !viewCode; paint(); });
  backgroundBtn.addEventListener('click', () => { lightBackground = !lightBackground; paint(); });
  lessBtn.addEventListener('click', () => { zoom = Math.max(0.25, zoom - 0.25); paint(); });
  moreBtn.addEventListener('click', () => { zoom = Math.min(4, zoom + 0.25); paint(); });

  clear(tools).append(lessBtn, moreBtn, backgroundBtn, btnCode, textCopyButton(text));
  await paint();
  return null;
}

/**
 * Mounts a Markdown document rendered, or as its source when no renderer is wired.
 * @param {string} text
 * @param {ReaderContext} ctx
 * @returns {Promise<null>}
 */
export async function mountMarkdownRich(text, ctx) {
  const { tools, body } = ctx;
  let raw = false;
  const rawBtn = h('button', { class: 'btn small', type: 'button', text: tp('lect.md_source') });
  const paint = async () => {
    const renderMarkdownFn = getRenderMarkdownFn();
    if (raw || !renderMarkdownFn) {
      rawBtn.textContent = tp('lect.md_rendered');
      clear(body).appendChild(await renderBlockCode(text, 'doc.md', 'markdown', true));
    } else {
      rawBtn.textContent = tp('lect.md_source');
      const art = h('article', { class: 'lct-page-doc msg-body doc-body' }, renderMarkdownFn(text));
      clear(body).appendChild(h('div', { class: 'lct-main' }, art));
    }
  };
  rawBtn.addEventListener('click', () => { raw = !raw; paint(); });
  appendAll(clear(tools), [getRenderMarkdownFn() ? rawBtn : null, textCopyButton(text)]);
  await paint();
  return null;
}
