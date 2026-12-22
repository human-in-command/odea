/*
 * Odea v2 — the user's interface, readers-pptx.js:
 * PowerPoint reader (.pptx via JSZip): reads the slides and their media, then draws each slide
 * on a canvas with its shapes, lists, tables and images. The pure OOXML extraction is in
 * readers-pure.js (re-exported from readers-ooxml-pure.js).
 *
 * Imports `readers-shared.js` and `readers-pure.js`; never imports `readers.js`.
 */

import { tp } from '../i18n/i18n-pure.js';
import { clear, h } from '../core/core.js';
import { extractPptxSlideModel, parsePptxPresentation, parseRelsXml } from './readers-pure.js';
import { buildDomClean, bytesToBase64, imageMimeByName, loadJsZip } from './readers-shared.js';

/**
 * @typedef {import('./readers-shared.js').ReaderContext} ReaderContext
 * @typedef {import('./readers-shared.js').JsZipArchive} JsZipArchive
 */

// ==================== 4. POWERPOINT READER (.pptx via JSZip) ====================

/**
 * @param {JsZipArchive} zip
 * @param {string} filePath
 * @returns {Promise<string>} the text of the entry, or `''` when it is missing
 */
function readZipText(zip, filePath) {
  const f = zip.file(filePath);
  return f ? f.async('string') : Promise.resolve('');
}

/**
 * A reader of the media files of a deck as data URLs, each read once.
 * @param {JsZipArchive} zip
 * @returns {(filePath: string) => Promise<string>}
 */
function makeMediaReader(zip) {
  /** @type {Map<string, string>} */
  const cacheMedia = new Map();
  return async (filePath) => {
    const cached = cacheMedia.get(filePath);
    if (cached !== undefined) return cached;
    const f = zip.file(filePath);
    if (!f) return '';
    const u8 = await f.async('uint8array');
    const url = `data:${imageMimeByName(filePath)};base64,${bytesToBase64(u8)}`;
    cacheMedia.set(filePath, url);
    return url;
  };
}

/**
 * Reads the slides of a deck in their presentation order, with their notes.
 * @param {JsZipArchive} zip
 * @param {{ slides: string[], cx: number, cy: number }} meta
 * @returns {Promise<ReturnType<typeof extractPptxSlideModel>[]>}
 */
async function readPptxSlides(zip, meta) {
  /** @type {ReturnType<typeof extractPptxSlideModel>[]} */
  const diapos = [];
  for (const ch of meta.slides) {
    const folder = ch.split('/').slice(0, -1).join('/');
    const fileName = ch.split('/').pop();
    const pathRels = `${folder}/_rels/${fileName}.rels`;
    const [xml, relsXml] = await Promise.all([readZipText(zip, ch), readZipText(zip, pathRels)]);
    const rels = parseRelsXml(relsXml, folder);
    const targetNotes = Object.values(rels).find((v) => /notesSlides\/notesSlide\d+\.xml$/i.test(v)) || '';
    const notesXml = targetNotes ? await readZipText(zip, targetNotes) : '';
    diapos.push(extractPptxSlideModel(xml, rels, { cx: meta.cx, cy: meta.cy }, notesXml));
  }
  return diapos;
}

/**
 * Builds the canvas of one slide: positioned blocks when every element has a frame, a flow
 * otherwise. Returns `null` when `isCurrent()` turns false while an image loads.
 * @param {ReturnType<typeof extractPptxSlideModel>} d
 * @param {{ ratio: number }} meta
 * @param {(filePath: string) => Promise<string>} readMediaUrl
 * @param {() => boolean} isCurrent
 * @returns {Promise<HTMLElement | null>}
 */
async function renderPptxSlideCanvas(d, meta, readMediaUrl, isCurrent) {
  const positionedAll = d.elements.length > 0 && d.elements.every((e) => !!e.cadre);
  const canvas = h('div', { class: `lct-slide-canvas${positionedAll ? '' : ' flux'}` });
  if (meta.ratio > 0.5 && meta.ratio < 3) canvas.style.aspectRatio = String(meta.ratio);

  if (!d.elements.length) {
    canvas.appendChild(h('div', { class: 'lct-state', text: tp('lect.empty_slide') }));
  }

  for (const el of d.elements) {
    const block = h('div', { class: `lct-slide-block${positionedAll && el.cadre ? ' pos' : ''} role-${el.role || 'corps'}` });
    if (positionedAll && el.cadre) {
      block.style.left = `${el.cadre.xPct}%`;
      block.style.top = `${el.cadre.yPct}%`;
      block.style.width = `${el.cadre.wPct}%`;
      block.style.maxHeight = `${Math.max(12, 100 - el.cadre.yPct)}%`;
    }
    if (el.genre === 'texte') {
      for (const p of el.paragraphes || []) {
        const pEl = h('div', { class: `lct-slide-p${p.puce ? ' chip-tag' : ''}`, text: p.texte });
        if (p.niveau > 0) pEl.style.marginLeft = `${p.niveau * 16}px`;
        if (p.gras && el.role === 'corps') pEl.style.fontWeight = '650';
        block.appendChild(pEl);
      }
    } else if (el.genre === 'image') {
      const url = await readMediaUrl(el.chemin || '');
      if (!isCurrent()) return null;
      if (url) block.appendChild(h('img', { class: 'lct-slide-img', src: url, alt: '' }));
    } else if (el.genre === 'table') {
      const tb = h('table', { class: 'lct-slide-table' });
      (el.rangees || []).forEach((r, ri) => {
        const tr = h('tr');
        for (const c of r) tr.appendChild(h(ri === 0 ? 'th' : 'td', { text: c }));
        tb.appendChild(tr);
      });
      block.appendChild(tb);
    }
    canvas.appendChild(block);
  }
  return canvas;
}

/**
 * Mounts a deck: one slide at a time, with a list of slides on a wide reader, and the arrow keys.
 * @param {ArrayBuffer} buffer
 * @param {ReaderContext} ctx
 * @returns {Promise<(() => void) | null>}
 */
export async function mountPptx(buffer, ctx) {
  const { tools, body, isOpen, inline: online = false } = ctx;
  const JSZip = await loadJsZip();
  if (!isOpen()) return null;
  const zip = await JSZip.loadAsync(buffer);
  if (!isOpen()) return null;

  const readMediaUrl = makeMediaReader(zip);
  const presXml = await readZipText(zip, 'ppt/presentation.xml');
  const presRels = await readZipText(zip, 'ppt/_rels/presentation.xml.rels');
  const namesAll = Object.keys(zip.files);
  const meta = parsePptxPresentation(presXml, presRels, namesAll);

  if (!meta.slides.length) {
    clear(body).appendChild(h('div', { class: 'lct-state', text: tp('lect.no_slides') }));
    return null;
  }

  const diapos = await readPptxSlides(zip, meta);
  if (!isOpen()) return null;

  let idx = 0;
  const lbl = h('span', { class: 'lct-counter' });
  const btnPrec = h('button', { class: 'btn small', type: 'button', text: tp('lect.prev_short') });
  const nextBtn = h('button', { class: 'btn small', type: 'button', text: tp('lect.next_short') });
  clear(tools).append(btnPrec, lbl, nextBtn);

  const nav = !online ? h('nav', { class: 'lct-nav', 'aria-label': tp('lect.slides_aria') },
    h('div', { class: 'lct-nav-t', text: tp('lect.slides_count', { n: diapos.length }) })) : null;
  const main = h('div', { class: 'lct-main' });
  if (nav) {
    clear(body).appendChild(h('div', { class: 'lct-split' }, nav, main));
  } else {
    clear(body).appendChild(main);
  }

  const btnNavs = nav ? diapos.map((d, i) => {
    const b = h('button', { class: 'lct-nav-item', type: 'button', onclick: () => go(i) },
      h('span', { class: 'lct-nav-num', text: `${i + 1}.` }),
      h('span', { text: d.titre || tp('lect.slide_n', { n: i + 1 }) }));
    nav.appendChild(b);
    return b;
  }) : [];

  const go = async (/** @type {number} */ newItem) => {
    idx = Math.min(diapos.length - 1, Math.max(0, newItem));
    const myTurn = idx;
    lbl.textContent = `Slide ${idx + 1} / ${diapos.length}`;
    btnPrec.disabled = idx === 0;
    nextBtn.disabled = idx === diapos.length - 1;
    btnNavs.forEach((b, i) => b.classList.toggle('on', i === idx));

    const canvas = await renderPptxSlideCanvas(diapos[idx], meta, readMediaUrl, () => myTurn === idx && isOpen());
    if (!canvas) return;
    const scene = h('div', { class: 'lct-slide-scène' }, canvas);
    if (diapos[idx].notes) {
      scene.appendChild(h('div', { class: 'lct-slide-notes' },
        h('div', { class: 'lct-slide-notes-t', text: tp('lect.speaker_notes') }),
        h('div', { text: diapos[idx].notes })));
    }
    clear(main).appendChild(scene);
  };

  btnPrec.addEventListener('click', () => go(idx - 1));
  nextBtn.addEventListener('click', () => go(idx + 1));
  /** @param {KeyboardEvent} ev */
  const onKeyboard = (ev) => {
    const target = /** @type {Element | null} */ (ev.target);
    if (target && target.matches && target.matches('input, textarea')) return;
    if (ev.key === 'ArrowLeft') { ev.preventDefault(); go(idx - 1); }
    else if (ev.key === 'ArrowRight') { ev.preventDefault(); go(idx + 1); }
  };
  /** @type {EventTarget} */
  const keyboardTarget = online ? body : document;
  if (online && body) body.tabIndex = 0;
  keyboardTarget.addEventListener('keydown', onKeyboard);
  await go(0);
  return () => keyboardTarget.removeEventListener('keydown', onKeyboard);
}
