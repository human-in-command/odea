import { tp } from '../i18n/i18n-pure.ts';
import { compareText } from '../core/formats-pure.ts';
import { attachmentName } from '../attachments/attachments-pure.ts';
import {
  allByName, childrenByName, nodeText, readXmlPure,
} from './readers-ooxml-pure.ts';

import type { XmlNode } from './readers-ooxml-pure.ts';

export type { XmlNode };

export {
  extractPptxSlideModel, parsePptxPresentation, parseRelsXml, readXmlPure, resolveZipPath,
} from './readers-ooxml-pure.ts';

export type ReaderInfo = {
  mode: string;
  etiquette: string;
  action: string;
  ext: string;
  langage?: string | null;
};

export type SheetLine = {
  num: number;
  cellules: string[];
};

export type DiffLine = {
  type: string;
  ancien: string;
  nouveau: string;
  texte: string;
};

export type DiffFile = {
  fichier: string;
  ajouts: number;
  retraits: number;
  lignes: DiffLine[];
};

export type OdfBlock = {
  genre: string;
  niveau?: number;
  texte?: string;
  chemin?: string;
  items?: string[];
  rangees?: string[][];
};

const EXT_DOCX = new Set(['docx', 'docm', 'dotx', 'dotm']);
const EXT_SPREADSHEET = new Set(['xlsx', 'xlsm', 'xlsb', 'xltx', 'xltm', 'xls', 'ods', 'fods', 'numbers', 'csv', 'tsv']);
const EXT_PPTX = new Set(['pptx', 'pptm', 'ppsx', 'ppsm', 'potx', 'potm']);
const EXT_ODF = new Set(['odt', 'odp']);

const CODE_LANGUAGES: Record<string, { id: string; nom: string }> = {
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

export function nameExtension(name: string | null | undefined): string {
  const base = (String(name || '').trim().split(/[\\/]/).pop() || '').toLowerCase();
  if (!base) return '';
  if (base === 'dockerfile' || base === 'makefile') return base;
  const idx = base.lastIndexOf('.');
  return idx > 0 && idx < base.length - 1 ? base.slice(idx + 1) : '';
}

/** Native media (image/video/audio) returns null for dedicated players. */
export function detectAttachmentReader(attachment: { name?: string; nom?: string; type?: string; content_type?: string } | null | undefined): ReaderInfo | null {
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

export function spreadsheetColumnName(index: number): string {
  let n = Math.max(0, Math.floor(Number(index) || 0));
  let s = '';
  while (n >= 0) {
    s = String.fromCharCode(65 + (n % 26)) + s;
    n = Math.floor(n / 26) - 1;
  }
  return s;
}

export function normalizeSpreadsheetSheet(raw: unknown[][] | null | undefined, maxColonnes: number = 100): { colonnes: number; entetes: string[]; lignes: SheetLine[] } {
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
  const lines: SheetLine[] = [];
  for (let i = departure; i < rows.length; i += 1) {
    const r = Array.isArray(rows[i]) ? rows[i] : [];
    const cells = Array.from({ length: columnCount }, (_, c) => (r[c] == null ? '' : String(r[c])));
    if (cells.every((v) => v === '')) continue;
    lines.push({ num: i + 1, cellules: cells });
  }
  return { colonnes: columnCount, entetes: headers, lignes: lines };
}

function cellCount(val: unknown): number {
  const s = String(val == null ? '' : val).trim().replace(/\s+/g, '').replace(',', '.');
  if (!s || !/^[-+]?\d+(\.\d+)?$/.test(s)) return NaN;
  return Number(s);
}

export function filterAndSortTable(lines: SheetLine[] | null | undefined, search: string = '', sortColumn: number | null = null, sortDirection: 'asc' | 'desc' | null = null): SheetLine[] {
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
      return compareText(va, vb, { numeric: true, sensitivity: 'base' }) * factor || (a.num - b.num);
    });
  }
  return res;
}

export function parseDiff(text: unknown): DiffFile[] {
  const rawLines = String(text || '').replace(/\r\n?/g, '\n').split('\n');
  if (rawLines.at(-1) === '') rawLines.pop();
  const files: DiffFile[] = [];
  let current: DiffFile | null = null;
  let oldLine = 0;
  let newLine = 0;
  let oldRemaining = 0;
  let newRemaining = 0;
  let hasFileHeader = false;
  let hasHunk = false;

  const startFile = (name: string): DiffFile => {
    current = { fichier: name.trim(), ajouts: 0, retraits: 0, lignes: [] };
    files.push(current);
    oldLine = newLine = oldRemaining = newRemaining = 0;
    hasFileHeader = hasHunk = false;
    return current;
  };
  const ensure = (name: string = tp('lect.diff_default')): DiffFile => current ?? startFile(name);
  const headerName = (line: string): string => line.slice(4).replace(/^[ab]\//, '').split('\t')[0].trim();
  const meta = (line: string): void => {
    ensure().lignes.push({ type: 'meta', ancien: '', nouveau: '', texte: line });
  };
  const takeOld = (): string => {
    if (oldRemaining <= 0) return '';
    oldRemaining--;
    return String(oldLine++);
  };
  const takeNew = (): string => {
    if (newRemaining <= 0) return '';
    newRemaining--;
    return String(newLine++);
  };

  for (const l of rawLines) {
    if (l.startsWith('diff --git ')) {
      const m = /^diff --git a\/(.+?) b\/(.+)$/.exec(l);
      startFile(m ? m[2] : l.slice(11));
      continue;
    }
    const h = /^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@(.*)$/.exec(l);
    if (h) {
      const f = ensure();
      oldLine = Number(h[1]);
      oldRemaining = Number(h[2] ?? 1);
      newLine = Number(h[3]);
      newRemaining = Number(h[4] ?? 1);
      hasHunk = true;
      f.lignes.push({ type: 'hunk', ancien: '…', nouveau: '…', texte: l });
      continue;
    }
    if (l === '\\ No newline at end of file') {
      meta(l);
      continue;
    }
    const inHunk = oldRemaining > 0 || newRemaining > 0;
    if (!inHunk && l.startsWith('--- ')) {
      if (!current || hasFileHeader || hasHunk) startFile(headerName(l));
      hasFileHeader = true;
      meta(l);
      continue;
    }
    if (!inHunk && l.startsWith('+++ ')) {
      const name = headerName(l);
      const f = ensure(name);
      if (name && name !== '/dev/null') f.fichier = name;
      meta(l);
      continue;
    }
    if (!current && !l.trim()) continue;
    if (l.startsWith('+')) {
      const f = ensure();
      f.ajouts += 1;
      f.lignes.push({ type: 'add', ancien: '', nouveau: takeNew() || '+', texte: l.slice(1) });
    } else if (l.startsWith('-')) {
      const f = ensure();
      f.retraits += 1;
      f.lignes.push({ type: 'del', ancien: takeOld() || '−', nouveau: '', texte: l.slice(1) });
    } else if (l.startsWith(' ') || (l === '' && oldRemaining > 0 && newRemaining > 0)) {
      ensure().lignes.push({ type: 'ctx', ancien: takeOld(), nouveau: takeNew(), texte: l.slice(1) });
    } else if (current) {
      meta(l);
    }
  }
  return files;
}

function extractOdfContainerBlocks(container: XmlNode): OdfBlock[] {
  const blocks: OdfBlock[] = [];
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

export function extractOdfModel(contentXmlText: unknown): { type: 'slides'; pages: { titre: string; blocs: OdfBlock[] }[] } | { type: 'texte'; blocs: OdfBlock[] } {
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
