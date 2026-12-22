/*
 * Odea v2 — the user's interface, readers-office.js:
 * rich binary/office attachment readers: PDF (PDF.js), Word (.docx via Mammoth) and
 * Spreadsheets (.xlsx/.xls/.ods/.csv/.tsv via SheetJS). PowerPoint lives in `readers-pptx.js`.
 *
 * Imports `readers-shared.js` and `readers-pure.js`; never imports `readers.js` or
 * `readers-text-archives.js`.
 */

import { tn, tp } from '../i18n/i18n-pure.js';
import { clear, h } from '../core/core.js';
import {
  nameExtension, filterAndSortTable, normalizeSpreadsheetSheet,
} from './readers-pure.js';
import {
  buildDomClean, loadMammoth, loadPdfJs, loadXlsx,
} from './readers-shared.js';

/**
 * @typedef {import('./readers-shared.js').ReaderContext} ReaderContext
 * @typedef {import('./readers-shared.js').PdfDocument} PdfDocument
 * @typedef {import('./readers-shared.js').PdfJsModule} PdfJsModule
 * @typedef {import('./readers-shared.js').PdfViewport} PdfViewport
 * @typedef {import('./readers-shared.js').JsZipArchive} JsZipArchive
 * @typedef {{ num: number, boite: HTMLElement, rendueEchelle: number, enCours: boolean }} PdfPageView
 */

/**
 * The state of an open PDF reader, shared by its paint, zoom and search steps.
 * @typedef {{
 *   pdf: PdfDocument, pdfjs: PdfJsModule, total: number, unitVp: PdfViewport, online: boolean,
 *   isOpen: () => boolean, scroller: HTMLElement, stream: HTMLElement, lblPage: HTMLElement,
 *   lblZoom: HTMLElement, rech: HTMLInputElement, rechInfo: HTMLElement,
 *   obs: IntersectionObserver | null, scale: number, currentPage: number, zoomManuel: boolean,
 *   viewsPages: PdfPageView[], pagesTexts: string[] | null, rechResults: number[], idxRech: number
 * }} PdfView
 */

// ==================== 1. PDF READER (PDF.js) ====================

/**
 * Sizes a page box: at its natural size, or fitted to the width when the reader is inline.
 * @param {PdfView} view
 * @param {HTMLElement} box
 * @param {number} wPx
 * @param {number} hPx
 */
function fitPdfBox(view, box, wPx, hPx) {
  box.style.width = `${wPx}px`;
  if (view.online && !view.zoomManuel) {
    box.style.maxWidth = '100%';
    box.style.height = 'auto';
    box.style.aspectRatio = `${view.unitVp.width} / ${view.unitVp.height}`;
  } else {
    box.style.maxWidth = 'none';
    box.style.height = `${hPx}px`;
    box.style.aspectRatio = '';
  }
}

/**
 * Scrolls to a page (clamped to the document) and shows its number.
 * @param {PdfView} view
 * @param {number} num
 */
function goPdfPage(view, num) {
  const n = Math.min(view.total, Math.max(1, num));
  view.currentPage = n;
  view.lblPage.textContent = `${n} / ${view.total}`;
  const el = view.viewsPages[n - 1] && view.viewsPages[n - 1].boite;
  if (el) view.scroller.scrollTo({ top: Math.max(0, el.offsetTop - 12), behavior: 'smooth' });
}

/**
 * Draws a page at the current scale, then its text layer, once.
 * @param {PdfView} view
 * @param {PdfPageView | undefined} entry
 * @returns {Promise<void>}
 */
async function paintPdfPage(view, entry) {
  if (!entry || entry.rendueEchelle === view.scale || entry.enCours || !view.isOpen()) return;
  entry.enCours = true;
  try {
    const page = await view.pdf.getPage(entry.num);
    if (!view.isOpen()) return;
    const vp = page.getViewport({ scale: view.scale });
    const dpr = Math.min(window.devicePixelRatio || 1, 2);
    const canvas = h('canvas', { class: 'lct-pdf-canvas' });
    canvas.width = Math.floor(vp.width * dpr);
    canvas.height = Math.floor(vp.height * dpr);
    fitPdfBox(view, entry.boite, Math.floor(vp.width), Math.floor(vp.height));
    const canvasCtx = canvas.getContext('2d');
    canvasCtx.setTransform(dpr, 0, 0, dpr, 0, 0);
    await page.render({ canvasContext: canvasCtx, viewport: vp }).promise;

    const layerTxt = h('div', { class: 'lct-pdf-txt' });
    const tc = await page.getTextContent();
    for (const item of tc.items) {
      if (!item.str) continue;
      const tx = view.pdfjs.Util.transform(vp.transform, item.transform);
      const fontHeight = Math.hypot(tx[2], tx[3]);
      if (!(fontHeight > 1)) continue;
      const sp = h('span', { text: item.str });
      sp.style.left = `${tx[4]}px`;
      sp.style.top = `${tx[5] - fontHeight * 0.85}px`;
      sp.style.fontSize = `${fontHeight}px`;
      layerTxt.appendChild(sp);
    }
    clear(entry.boite).append(
      canvas,
      layerTxt,
      h('span', { class: 'lct-pdf-num', text: `${entry.num} / ${view.total}` }),
    );
    entry.rendueEchelle = view.scale;
  } finally {
    entry.enCours = false;
  }
}

/**
 * Rebuilds every page box at the current scale; paints the first two pages right away.
 * @param {PdfView} view
 */
function rebuildPdfStream(view) {
  if (view.obs) view.obs.disconnect();
  view.viewsPages.length = 0;
  clear(view.stream);
  const wDef = Math.floor(view.unitVp.width * view.scale);
  const hDef = Math.floor(view.unitVp.height * view.scale);
  for (let i = 1; i <= view.total; i += 1) {
    const box = h('div', { class: 'lct-pdf-page', dataset: { page: String(i) } },
      h('span', { class: 'lct-pdf-num', text: `${i} / ${view.total}` }));
    fitPdfBox(view, box, wDef, hDef);
    /** @type {PdfPageView} */
    const entry = { num: i, boite: box, rendueEchelle: 0, enCours: false };
    view.viewsPages.push(entry);
    view.stream.appendChild(box);
    if (view.obs) view.obs.observe(box);
  }
  view.lblZoom.textContent = `${Math.round(view.scale * 100)} %`;
  // Paint the first two pages right away even if the parent container is still laying out
  if (view.viewsPages[0]) paintPdfPage(view, view.viewsPages[0]);
  if (view.viewsPages[1]) paintPdfPage(view, view.viewsPages[1]);
}

/**
 * Finds the pages containing the query: the first match, or the next one when `next` is set.
 * @param {PdfView} view
 * @param {boolean} [next]
 * @returns {Promise<void>}
 */
async function searchPdf(view, next = false) {
  const q = view.rech.value.trim().toLowerCase();
  for (const p of view.viewsPages) p.boite.classList.remove('cible');
  if (!q) { view.rechResults = []; view.idxRech = -1; view.rechInfo.textContent = ''; return; }
  if (!view.pagesTexts) {
    view.rechInfo.textContent = tp('lect.indexing');
    /** @type {string[]} */
    const texts = [];
    view.pagesTexts = texts;
    for (let i = 1; i <= view.total; i += 1) {
      const pg = await view.pdf.getPage(i);
      const tc = await pg.getTextContent();
      texts.push(tc.items.map((x) => x.str).join(' ').toLowerCase());
    }
  }
  const pagesTexts = view.pagesTexts;
  if (!next || !view.rechResults.length) {
    view.rechResults = [];
    pagesTexts.forEach((txt, idx) => { if (txt.includes(q)) view.rechResults.push(idx + 1); });
    view.idxRech = view.rechResults.length ? 0 : -1;
  } else {
    view.idxRech = (view.idxRech + 1) % view.rechResults.length;
  }
  if (!view.rechResults.length) {
    view.rechInfo.textContent = tp('lect.zero_pages');
    return;
  }
  const target = view.rechResults[view.idxRech];
  view.rechInfo.textContent = `p. ${target} (${view.idxRech + 1}/${view.rechResults.length})`;
  view.viewsPages[target - 1].boite.classList.add('cible');
  goPdfPage(view, target);
}

/**
 * Mounts a PDF with PDF.js: a page stream painted as the pages come into view, zoom, page
 * buttons and a text search.
 * @param {ArrayBuffer} buffer
 * @param {ReaderContext} ctx
 * @returns {Promise<(() => void) | null>}
 */
export async function mountPdf(buffer, ctx) {
  const { tools, body, isOpen, inline: online = false } = ctx;
  const pdfjs = await loadPdfJs();
  if (!isOpen()) return null;
  // pdf.js moves the bytes it is given to its worker, which empties them here: it gets a copy.
  const task = pdfjs.getDocument({ data: new Uint8Array(buffer.slice(0)), isEvalSupported: false });
  const pdf = await task.promise;
  if (!isOpen()) { pdf.destroy(); return null; }

  const total = pdf.numPages;
  const pageFirst = await pdf.getPage(1);
  if (!isOpen()) { pdf.destroy(); return null; }
  const unitVp = pageFirst.getViewport({ scale: 1 });
  const conteneurWidth = (body && body.clientWidth) ? body.clientWidth : 0;
  const scale = online && conteneurWidth > 160
    ? Math.min(1.15, Math.max(0.5, Math.round(((conteneurWidth - 28) / unitVp.width) * 100) / 100))
    : (online ? 0.95 : 1.25);

  const stream = h('div', { class: 'lct-pdf-stream' });
  const scroller = h('div', { class: 'lct-body lct-pdf-scroll' }, stream);
  clear(body).appendChild(scroller);

  const lblPage = h('span', { class: 'lct-counter', text: `1 / ${total}` });
  const lblZoom = h('span', { class: 'lct-counter', text: `${Math.round(scale * 100)} %` });
  const btnPrec = h('button', { class: 'btn small', type: 'button', text: '◀', title: tp('lect.prev_page') });
  const nextBtn = h('button', { class: 'btn small', type: 'button', text: '▶', title: tp('lect.next_page') });
  const lessBtn = h('button', { class: 'btn small', type: 'button', text: '−', title: tp('lect.zoom_out') });
  const moreBtn = h('button', { class: 'btn small', type: 'button', text: '+', title: tp('lect.zoom_in') });
  const rech = h('input', { class: 'lct-rech', type: 'search', placeholder: tp('lect.search_ph'),
    'aria-label': tp('lect.search_pdf_aria') });
  const rechInfo = h('span', { class: 'lct-counter' });

  /** @type {PdfView} */
  const view = {
    pdf, pdfjs, total, unitVp, online, isOpen, scroller, stream, lblPage, lblZoom, rech, rechInfo,
    obs: null, scale, currentPage: 1, zoomManuel: false, viewsPages: [], pagesTexts: null,
    rechResults: [], idxRech: -1,
  };
  view.obs = typeof IntersectionObserver !== 'undefined' ? new IntersectionObserver((entries) => {
    for (const e of entries) {
      if (!e.isIntersecting) continue;
      const idx = Number(/** @type {HTMLElement} */ (e.target).dataset.page) - 1;
      if (view.viewsPages[idx]) paintPdfPage(view, view.viewsPages[idx]);
    }
  }, { root: scroller, rootMargin: '600px 0px' }) : null;

  scroller.addEventListener('scroll', () => {
    const middle = scroller.scrollTop + scroller.clientHeight * 0.35;
    for (const p of view.viewsPages) {
      if (p.boite.offsetTop + p.boite.offsetHeight >= middle) {
        view.currentPage = p.num;
        lblPage.textContent = `${view.currentPage} / ${total}`;
        break;
      }
    }
  }, { passive: true });

  btnPrec.addEventListener('click', () => goPdfPage(view, view.currentPage - 1));
  nextBtn.addEventListener('click', () => goPdfPage(view, view.currentPage + 1));
  lessBtn.addEventListener('click', () => {
    view.zoomManuel = true;
    view.scale = Math.max(0.5, Math.round((view.scale - 0.25) * 100) / 100);
    rebuildPdfStream(view);
  });
  moreBtn.addEventListener('click', () => {
    view.zoomManuel = true;
    view.scale = Math.min(3, Math.round((view.scale + 0.25) * 100) / 100);
    rebuildPdfStream(view);
  });
  rech.addEventListener('input', () => searchPdf(view, false));
  rech.addEventListener('keydown', (/** @type {KeyboardEvent} */ ev) => {
    if (ev.key === 'Enter') { ev.preventDefault(); searchPdf(view, true); }
  });

  clear(tools).append(btnPrec, lblPage, nextBtn, lessBtn, lblZoom, moreBtn, rech, rechInfo);
  rebuildPdfStream(view);

  return () => { if (view.obs) view.obs.disconnect(); pdf.destroy(); };
}

// ==================== 2. WORD READER (.docx via Mammoth) ====================

/**
 * Mounts a Word document as HTML, with a filter on its blocks and, on a wide reader, a table of
 * contents built from its headings.
 * @param {ArrayBuffer} buffer
 * @param {ReaderContext} ctx
 * @returns {Promise<null>}
 */
export async function mountDocx(buffer, ctx) {
  const { tools, body, isOpen, inline: online = false } = ctx;
  const mammoth = await loadMammoth();
  if (!isOpen()) return null;
  const res = await mammoth.convertToHtml({ arrayBuffer: buffer });
  if (!isOpen()) return null;

  const pageDoc = buildDomClean(res.value || `<p>${tp('lect.empty_doc')}</p>`, 'article', 'lct-page-doc');
  /** @type {HTMLElement[]} */
  const titles = [...pageDoc.querySelectorAll('h1, h2, h3')].map((t) => /** @type {HTMLElement} */ (t));
  const rech = h('input', { class: 'lct-rech', type: 'search', placeholder: tp('lect.filter_ph'),
    'aria-label': tp('lect.search_doc_aria') });
  const counter = h('span', { class: 'lct-counter' });
  rech.addEventListener('input', () => {
    const q = rech.value.trim().toLowerCase();
    let seenOnes = 0;
    for (const block of /** @type {HTMLElement[]} */ ([...pageDoc.children])) {
      const ok = !q || (block.textContent || '').toLowerCase().includes(q);
      block.hidden = !ok;
      if (ok) seenOnes += 1;
    }
    counter.textContent = q ? tn('lect.blocks', seenOnes) : '';
  });
  clear(tools).append(rech, counter);

  const main = h('div', { class: 'lct-main' }, pageDoc);
  if (!online && titles.length >= 2) {
    const nav = h('nav', { class: 'lct-nav', 'aria-label': tp('lect.toc_aria') },
      h('div', { class: 'lct-nav-t', text: tp('lect.toc') }));
    titles.forEach((tEl, idx) => {
      const btn = h('button', { class: 'lct-nav-item', type: 'button' },
        h('span', { class: 'lct-nav-num', text: `${idx + 1}.` }),
        h('span', { text: (tEl.textContent || '').trim().slice(0, 70) }));
      btn.addEventListener('click', () => {
        main.scrollTo({ top: Math.max(0, tEl.offsetTop - 16), behavior: 'smooth' });
      });
      nav.appendChild(btn);
    });
    clear(body).appendChild(h('div', { class: 'lct-split' }, nav, main));
  } else {
    clear(body).appendChild(main);
  }
  return null;
}

// ==================== 3. SPREADSHEET READER (SheetJS / CSV / TSV) ====================

const LINES_BY_SLICE = 600;

/**
 * Mounts a workbook: one tab per sheet, a full-text filter, sorting by column and rows shown by
 * slices of 600.
 * @param {ArrayBuffer} buffer
 * @param {string} fileName
 * @param {ReaderContext} ctx
 * @returns {Promise<null>}
 */
export async function mountSpreadsheet(buffer, fileName, ctx) {
  const { tools, body, isOpen } = ctx;
  const XLSX = await loadXlsx();
  if (!isOpen()) return null;
  const ext = nameExtension(fileName);
  const wb = (ext === 'csv' || ext === 'tsv')
    ? XLSX.read(new TextDecoder('utf-8').decode(buffer), { type: 'string', FS: ext === 'tsv' ? '\t' : undefined })
    : XLSX.read(buffer, { type: 'array' });

  const sheetsNames = wb.SheetNames || [];
  if (!sheetsNames.length) {
    clear(body).appendChild(h('div', { class: 'lct-state', text: tp('lect.no_sheets') }));
    return null;
  }

  let idxSheet = 0;
  let search = '';
  /** @type {number | null} */
  let sortColumn = null;
  /** @type {'asc' | 'desc' | null} */
  let sortDirection = null;
  let limit = LINES_BY_SLICE;

  const rech = h('input', { class: 'lct-rech', type: 'search', placeholder: tp('lect.filter_rows_ph'),
    'aria-label': tp('lect.filter_rows_aria') });
  const summary = h('span', { class: 'lct-counter' });
  clear(tools).append(rech, summary);

  const tabsBar = h('div', { class: 'lct-tabs-bar', hidden: sheetsNames.length <= 1 });
  const wrapTable = h('div', { class: 'lct-table-wrap' });
  clear(body).append(tabsBar, wrapTable);

  const readSheetCurrent = () => {
    const sh = wb.Sheets[sheetsNames[idxSheet]];
    const raw = XLSX.utils.sheet_to_json(sh, { header: 1, raw: false, defval: '' });
    return normalizeSpreadsheetSheet(raw);
  };

  let model = readSheetCurrent();

  const drawTabs = () => {
    clear(tabsBar);
    tabsBar.hidden = sheetsNames.length <= 1;
    sheetsNames.forEach((name, idx) => {
      tabsBar.appendChild(h('button', {
        class: `chip${idx === idxSheet ? ' on' : ''}`, type: 'button', text: name,
        'aria-pressed': String(idx === idxSheet),
        onclick: () => {
          idxSheet = idx;
          sortColumn = null;
          sortDirection = null;
          limit = LINES_BY_SLICE;
          model = readSheetCurrent();
          drawTabs();
          drawTable();
        },
      }));
    });
  };

  const drawTable = () => {
    clear(wrapTable);
    if (!model.colonnes) {
      summary.textContent = tp('lect.empty_sheet');
      wrapTable.appendChild(h('div', { class: 'lct-state', text: tp('lect.sheet_is_empty') }));
      return;
    }
    const filtered = filterAndSortTable(model.lignes, search, sortColumn, sortDirection);
    const nbTxt = filtered.length !== model.lignes.length ? `${filtered.length} / ${model.lignes.length}` : String(filtered.length);
    summary.textContent = tp(filtered.length > 1 ? 'lect.rows_cols_many' : 'lect.rows_cols_one', { n: nbTxt, cols: model.colonnes });

    const trHead = h('tr', null, h('th', { class: 'col-num', text: '#' }));
    model.entetes.forEach((ent, c) => {
      const isActive = sortColumn === c && sortDirection;
      const fl = isActive ? (sortDirection === 'asc' ? ' ▲' : ' ▼') : '';
      const th = h('th', { class: isActive ? 'sort' : null, text: `${ent}${fl}`, title: tp('lect.sort_col') });
      th.addEventListener('click', () => {
        if (sortColumn !== c) { sortColumn = c; sortDirection = 'asc'; }
        else if (sortDirection === 'asc') sortDirection = 'desc';
        else { sortColumn = null; sortDirection = null; }
        drawTable();
      });
      trHead.appendChild(th);
    });

    const tbody = h('tbody');
    for (const l of filtered.slice(0, limit)) {
      const tr = h('tr', null, h('td', { class: 'col-num', text: String(l.num) }));
      for (const val of l.cellules) tr.appendChild(h('td', { text: val, title: val.length > 36 ? val : null }));
      tbody.appendChild(tr);
    }
    wrapTable.appendChild(h('table', { class: 'lct-table' }, h('thead', null, trHead), tbody));

    if (filtered.length > limit) {
      wrapTable.appendChild(h('div', { class: 'lct-state' },
        h('button', {
          class: 'btn small', type: 'button',
          text: tp('lect.show_more_rows', { n: Math.min(LINES_BY_SLICE, filtered.length - limit), vu: limit, total: filtered.length }),
          onclick: () => { limit += LINES_BY_SLICE; drawTable(); },
        })));
    }
  };

  rech.addEventListener('input', () => {
    search = rech.value;
    limit = LINES_BY_SLICE;
    drawTable();
  });

  drawTabs();
  drawTable();
  return null;
}
