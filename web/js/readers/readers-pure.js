// @ts-check
/*
 * Odea v2 — readers-pure.js:
 * pure rules of the 100% front-end universal viewer:
 * - detection of the suitable reader according to the server type and the name's extension
 *   (PDF, Word .docx, spreadsheets .xlsx/.xls/.ods/.csv/.tsv, PowerPoint .pptx, OpenDocument
 *   .odt/.odp, EPUB, ZIP, SVG, JSON/JSONL, Diff/Patch, Markdown, Code);
 * - light XML parser without DOM to cleanly extract OOXML slides (.pptx: EMU → % geometry,
 *   shapes, lists, tables, images, notes) and OpenDocument documents (.odt / .odp);
 * - normalization, filtering and sorting of spreadsheet sheets;
 * - structured splitting of unified patches / diffs.
 *
 * No imports, neither DOM nor network: 100% testable in Node.
 */

import { tp } from '../i18n/i18n-pure.js';
import { attachmentName } from '../attachments/attachments-pure.js';
import {
  allByName, childrenByName, firstByName, localName, nodeText, readXmlPure,
} from './readers-ooxml-pure.js';

/** @typedef {import('./readers-ooxml-pure.js').XmlNode} XmlNode */

export {
  extractPptxSlideModel, parsePptxPresentation, parseRelsXml, readXmlPure, resolveZipPath,
} from './readers-ooxml-pure.js';

/**
 * The reader chosen for an attachment. `langage` is set for code files only.
 * @typedef {{
 *   mode: string, etiquette: string, action: string, ext: string, langage?: string | null
 * }} ReaderInfo
 */

/**
 * One line of a spreadsheet sheet: `num` is its 1-based row, `cellules` its cell texts.
 * @typedef {{ num: number, cellules: string[] }} SheetLine
 */

/**
 * One line of a diff: `type` is `meta`, `hunk`, `add`, `del` or `ctx`.
 * @typedef {{ type: string, ancien: string, nouveau: string, texte: string }} DiffLine
 */

/**
 * One file of a diff, with its counted additions and removals.
 * @typedef {{ fichier: string, ajouts: number, retraits: number, lignes: DiffLine[] }} DiffFile
 */


/**
 * A block of an OpenDocument text or page: heading, paragraph, image, list or table.
 * @typedef {{
 *   genre: string, niveau?: number, texte?: string, chemin?: string, items?: string[],
 *   rangees?: string[][]
 * }} OdfBlock
 */

const EXT_DOCX = new Set(['docx', 'docm', 'dotx', 'dotm']);
const EXT_SPREADSHEET = new Set(['xlsx', 'xlsm', 'xlsb', 'xltx', 'xltm', 'xls', 'ods', 'fods', 'numbers', 'csv', 'tsv']);
const EXT_PPTX = new Set(['pptx', 'pptm', 'ppsx', 'ppsm', 'potx', 'potm']);
const EXT_ODF = new Set(['odt', 'odp']);

/** @type {Record<string, { id: string, nom: string }>} */
const CODE_LANGUAGES = {
  py: { id: 'python', nom: 'Python' },
  pyw: { id: 'python', nom: 'Python' },
  js: { id: 'javascript', nom: 'JavaScript' },
  mjs: { id: 'javascript', nom: 'JavaScript' },
  cjs: { id: 'javascript', nom: 'JavaScript' },
  jsx: { id: 'javascript', nom: 'JSX' },
  ts: { id: 'typescript', nom: 'TypeScript' },
  tsx: { id: 'typescript', nom: 'TSX' },
  go: { id: 'go', nom: 'Go' },
  rs: { id: 'rust', nom: 'Rust' },
  java: { id: 'java', nom: 'Java' },
  kt: { id: 'kotlin', nom: 'Kotlin' },
  swift: { id: 'swift', nom: 'Swift' },
  c: { id: 'c', nom: 'C' },
  h: { id: 'c', nom: 'C/C++' },
  cpp: { id: 'cpp', nom: 'C++' },
  hpp: { id: 'cpp', nom: 'C++' },
  cs: { id: 'csharp', nom: 'C#' },
  rb: { id: 'ruby', nom: 'Ruby' },
  php: { id: 'php', nom: 'PHP' },
  sql: { id: 'sql', nom: 'SQL' },
  sh: { id: 'bash', nom: 'Shell' },
  bash: { id: 'bash', nom: 'Bash' },
  zsh: { id: 'bash', nom: 'Zsh' },
  yaml: { id: 'yaml', nom: 'YAML' },
  yml: { id: 'yaml', nom: 'YAML' },
  toml: { id: 'ini', nom: 'TOML' },
  ini: { id: 'ini', nom: 'INI' },
  cfg: { id: 'ini', nom: 'Config' },
  conf: { id: 'ini', nom: 'Config' },
  html: { id: 'xml', nom: 'HTML' },
  htm: { id: 'xml', nom: 'HTML' },
  xml: { id: 'xml', nom: 'XML' },
  vue: { id: 'xml', nom: 'Vue' },
  svelte: { id: 'xml', nom: 'Svelte' },
  css: { id: 'css', nom: 'CSS' },
  scss: { id: 'scss', nom: 'SCSS' },
  dockerfile: { id: 'dockerfile', nom: 'Dockerfile' },
  makefile: { id: 'makefile', nom: 'Makefile' },
  lua: { id: 'lua', nom: 'Lua' },
  r: { id: 'r', nom: 'R' },
};

/**
 * Normalized lowercase extension of a file name (or a special name like `makefile`).
 * @param {string | null | undefined} name
 * @returns {string}
 */
export function nameExtension(name) {
  const base = (String(name || '').trim().split(/[\\/]/).pop() || '').toLowerCase();
  if (!base) return '';
  if (base === 'dockerfile' || base === 'makefile') return base;
  const idx = base.lastIndexOf('.');
  return idx > 0 && idx < base.length - 1 ? base.slice(idx + 1) : '';
}

/**
 * Determines the rich reader applicable to an attachment (`{ name, type }`), or `null` (images,
 * videos and audio keep their dedicated native readers).
 * @param {{ name?: string, nom?: string, type?: string, content_type?: string } | null | undefined} attachment
 * @returns {ReaderInfo | null}
 */
export function detectAttachmentReader(attachment) {
  if (!attachment) return null;
  const type = String(attachment.type || attachment.content_type || '').toLowerCase();
  const ext = nameExtension(attachmentName(attachment));

  if (type === 'application/pdf' || (ext === 'pdf' && type === 'application/octet-stream')) {
    return { mode: 'pdf', etiquette: 'PDF', action: tp('pieces.read_pdf'), ext: 'pdf' };
  }
  if (EXT_DOCX.has(ext) && (type === 'application/zip' || type === 'application/octet-stream')) {
    return { mode: 'docx', etiquette: 'Word', action: tp('lect.read_doc'), ext };
  }
  if (EXT_PPTX.has(ext) && (type === 'application/zip' || type === 'application/octet-stream')) {
    return { mode: 'pptx', etiquette: 'PowerPoint', action: tp('lect.view_slides'), ext };
  }
  if (EXT_ODF.has(ext) && (type === 'application/zip' || type === 'application/octet-stream')) {
    const isNear = ext === 'odp';
    return { mode: 'odf', etiquette: isNear ? tp('lect.odp_label') : tp('lect.odt_label'),
      action: isNear ? tp('lect.view_slides') : tp('lect.read_doc'), ext };
  }
  if (EXT_SPREADSHEET.has(ext) && (type === 'application/zip' || type === 'text/plain' || type === 'application/octet-stream')) {
    const brief = ext === 'csv' || ext === 'tsv' ? ext.toUpperCase() : tp('lect.sheet_label');
    return { mode: 'tableur', etiquette: brief, action: tp('lect.open_sheet'), ext };
  }
  if (ext === 'epub' && (type === 'application/zip' || type === 'application/octet-stream')) {
    return { mode: 'epub', etiquette: 'EPUB', action: tp('lect.read_book'), ext };
  }
  if (type === 'application/zip') {
    return { mode: 'zip', etiquette: 'ZIP', action: tp('lect.browse_archive'), ext: ext || 'zip' };
  }
  if (type === 'text/plain') {
    if (ext === 'svg') return { mode: 'svg', etiquette: 'SVG', action: tp('lect.view_svg'), ext };
    if (ext === 'json' || ext === 'jsonl') {
      return { mode: 'json', etiquette: ext.toUpperCase(), action: tp('lect.browse_json'), ext };
    }
    if (ext === 'diff' || ext === 'patch') {
      return { mode: 'diff', etiquette: 'Diff', action: tp('lect.read_diff'), ext };
    }
    if (ext === 'md' || ext === 'markdown') {
      return { mode: 'markdown', etiquette: 'Markdown', action: tp('lect.read_large'), ext };
    }
    const languageCode = CODE_LANGUAGES[ext] || null;
    return {
      mode: 'code',
      etiquette: languageCode ? languageCode.nom : (ext ? ext.toUpperCase() : tp('pieces.kind_text')),
      action: tp('lect.read_large'),
      ext,
      langage: languageCode ? languageCode.id : null,
    };
  }
  return null;
}

// -- Spreadsheet (SheetJS / CSV / TSV) -----------------------------------------

/**
 * `0` → `'A'`, `25` → `'Z'`, `26` → `'AA'`.
 * @param {number} index
 * @returns {string}
 */
export function spreadsheetColumnName(index) {
  let n = Math.max(0, Math.floor(Number(index) || 0));
  let s = '';
  while (n >= 0) {
    s = String.fromCharCode(65 + (n % 26)) + s;
    n = Math.floor(n / 26) - 1;
  }
  return s;
}

/**
 * Normalizes a 2D array of cells (from `sheet_to_json(..., { header: 1 })`) into `{
 * colonnes, entetes, lignes }` where each line carries `{ num, cellules }`.
 * @param {unknown[][] | null | undefined} raw
 * @param {number} [maxColonnes]
 * @returns {{ colonnes: number, entetes: string[], lignes: SheetLine[] }}
 */
export function normalizeSpreadsheetSheet(raw, maxColonnes = 100) {
  const rows = Array.isArray(raw) ? raw : [];
  let columnCount = 0;
  for (const r of rows) {
    if (Array.isArray(r) && r.length > columnCount) columnCount = r.length;
  }
  columnCount = Math.min(maxColonnes, columnCount);
  if (columnCount === 0 || rows.length === 0) {
    return { colonnes: 0, entetes: [], lignes: [] };
  }
  const firstOne = Array.isArray(rows[0]) ? rows[0] : [];
  const hasHeader = rows.length > 1 && firstOne.some((v) => v !== null && v !== undefined && String(v).trim() !== '');
  const headers = Array.from({ length: columnCount }, (_, c) => {
    const letter = spreadsheetColumnName(c);
    const name = hasHeader && firstOne[c] != null ? String(firstOne[c]).trim() : '';
    return name ? `${letter} · ${name}` : letter;
  });
  const departure = hasHeader ? 1 : 0;
  /** @type {SheetLine[]} */
  const lines = [];
  for (let i = departure; i < rows.length; i += 1) {
    const r = Array.isArray(rows[i]) ? rows[i] : [];
    const cells = Array.from({ length: columnCount }, (_, c) => (r[c] == null ? '' : String(r[c])));
    if (cells.every((v) => v === '')) continue;
    lines.push({ num: i + 1, cellules: cells });
  }
  return { colonnes: columnCount, entetes: headers, lignes: lines };
}

/**
 * @param {unknown} val
 * @returns {number}
 */
function cellCount(val) {
  const s = String(val == null ? '' : val).trim().replace(/\s+/g, '').replace(',', '.');
  if (!s || !/^[-+]?\d+(\.\d+)?$/.test(s)) return NaN;
  return Number(s);
}

/**
 * Full-text filter and sort by column (`sortDirection`: `'asc'` | `'desc'` | `null`).
 * @param {SheetLine[] | null | undefined} lines
 * @param {string} [search]
 * @param {number | null} [sortColumn]
 * @param {'asc' | 'desc' | null} [sortDirection]
 * @returns {SheetLine[]}
 */
export function filterAndSortTable(lines, search = '', sortColumn = null, sortDirection = null) {
  const q = String(search || '').trim().toLowerCase();
  let res = Array.isArray(lines) ? lines : [];
  if (q) {
    res = res.filter((l) => l.cellules.some((c) => c.toLowerCase().includes(q)));
  } else {
    res = [...res];
  }
  if (sortColumn !== null && sortColumn !== undefined && (sortDirection === 'asc' || sortDirection === 'desc')) {
    const factor = sortDirection === 'desc' ? -1 : 1;
    res.sort((a, b) => {
      const va = a.cellules[sortColumn] ?? '';
      const vb = b.cellules[sortColumn] ?? '';
      if (va === '' && vb === '') return a.num - b.num;
      if (va === '') return 1;
      if (vb === '') return -1;
      const notAvailable = cellCount(va);
      const count = cellCount(vb);
      if (!Number.isNaN(notAvailable) && !Number.isNaN(count)) return (notAvailable - count) * factor || (a.num - b.num);
      return va.localeCompare(vb, 'fr', { numeric: true, sensitivity: 'base' }) * factor || (a.num - b.num);
    });
  }
  return res;
}

// -- Unified Diff / Patch -------------------------------------------------------

/**
 * @param {unknown} text
 * @returns {DiffFile[]}
 */
export function parseDiff(text) {
  const rawLines = String(text || '').replace(/\r\n?/g, '\n').split('\n');
  /** @type {DiffFile[]} */
  const files = [];
  /** @type {DiffFile | null} */
  let current = null;
  let anchorRef = 0;
  let newOne = 0;

  /** @param {string} [name] @returns {DiffFile} */
  const ensure = (name = tp('lect.diff_default')) => {
    if (!current) {
      current = { fichier: name.trim(), ajouts: 0, retraits: 0, lignes: [] };
      files.push(current);
    }
    return current;
  };

  for (const l of rawLines) {
    if (l.startsWith('diff --git ')) {
      const m = /^diff --git a\/(.+?) b\/(.+)$/.exec(l);
      current = { fichier: m ? m[2] : l.slice(11), ajouts: 0, retraits: 0, lignes: [] };
      files.push(current);
      continue;
    }
    if (l.startsWith('--- ') || l.startsWith('+++ ')) {
      if (l.startsWith('+++ ')) {
        const name = l.slice(4).replace(/^[ab]\//, '').split('\t')[0].trim();
        if (!current) ensure(name);
        else if (name && name !== '/dev/null') current.fichier = name;
      }
      ensure().lignes.push({ type: 'meta', ancien: '', nouveau: '', texte: l });
      continue;
    }
    const h = /^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@(.*)$/.exec(l);
    if (h) {
      anchorRef = Number(h[1]);
      newOne = Number(h[2]);
      ensure().lignes.push({ type: 'hunk', ancien: '…', nouveau: '…', texte: l });
      continue;
    }
    if (!current && !l.trim()) continue;
    if (l.startsWith('+')) {
      const f = ensure();
      f.ajouts += 1;
      f.lignes.push({ type: 'add', ancien: '', nouveau: newOne ? String(newOne++) : '+', texte: l.slice(1) });
    } else if (l.startsWith('-')) {
      const f = ensure();
      f.retraits += 1;
      f.lignes.push({ type: 'del', ancien: anchorRef ? String(anchorRef++) : '−', nouveau: '', texte: l.slice(1) });
    } else if (l.startsWith(' ') || current) {
      ensure().lignes.push({
        type: 'ctx',
        ancien: anchorRef ? String(anchorRef++) : '',
        nouveau: newOne ? String(newOne++) : '',
        texte: l.startsWith(' ') ? l.slice(1) : l,
      });
    }
  }
  return files;
}

// -- OpenDocument (.odt / .odp) ------------------------------------------------

/**
 * @param {XmlNode} container
 * @returns {OdfBlock[]}
 */
function extractOdfContainerBlocks(container) {
  /** @type {OdfBlock[]} */
  const blocks = [];
  for (const enf of container.enfants || []) {
    if (enf.local === 'h') {
      const txt = nodeText(enf).trim();
      const level = Math.min(4, Math.max(1, Number(enf.attrs?.['outline-level']) || 2));
      if (txt) blocks.push({ genre: 'titre', niveau: level, texte: txt });
    } else if (enf.local === 'p') {
      const imgs = allByName(enf, 'image').map((im) => im.attrs?.href).filter(Boolean);
      for (const href of imgs) blocks.push({ genre: 'image', chemin: href });
      const txt = nodeText(enf).trim();
      if (txt) blocks.push({ genre: 'paragraphe', texte: txt });
    } else if (enf.local === 'list') {
      const items = allByName(enf, 'list-item').map((li) => nodeText(li).trim()).filter(Boolean);
      if (items.length) blocks.push({ genre: 'liste', items });
    } else if (enf.local === 'table') {
      const rows = childrenByName(enf, 'table-row').map((tr) =>
        childrenByName(tr, 'table-cell').map((tc) => nodeText(tc).trim()));
      if (rows.length) blocks.push({ genre: 'table', rangees: rows });
    } else if (enf.local === 'frame' || enf.local === 'section' || enf.local === 'text-box') {
      blocks.push(...extractOdfContainerBlocks(enf));
    }
  }
  return blocks;
}

/**
 * Extracts the blocks of an `.odt` (`{ type: 'texte', blocs }`) or the pages of an `.odp`
 * (`{ type: 'slides', pages: [{ titre, blocs }] }`) from `content.xml`.
 * @param {unknown} contentXmlText
 * @returns {{ type: 'slides', pages: { titre: string, blocs: OdfBlock[] }[] } | { type: 'texte', blocs: OdfBlock[] }}
 */
export function extractOdfModel(contentXmlText) {
  const tree = readXmlPure(contentXmlText);
  const near = allByName(tree, 'presentation')[0];
  if (near) {
    const pages = childrenByName(near, 'page').map((pg, idx) => {
      const blocks = extractOdfContainerBlocks(pg);
      const firstTextBlock = blocks.find((b) => b.texte);
      const t = pg.attrs?.name || firstTextBlock?.texte || `Slide ${idx + 1}`;
      return { titre: String(t).slice(0, 80), blocs: blocks };
    });
    return { type: 'slides', pages };
  }
  const officeText = allByName(tree, 'text')[0] || tree;
  return { type: 'texte', blocs: extractOdfContainerBlocks(officeText) };
}
