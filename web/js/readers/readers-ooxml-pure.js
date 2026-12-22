// @ts-check
/*
 * Odea v2 — readers-ooxml-pure.js:
 * pure XML reading for the Office Open XML and OpenDocument parts (no DOM, no network): a light
 * parser of the `.pptx` slides (EMU to % geometry, shapes, lists, tables, images, notes), of the
 * relationship and presentation files, and the helpers the OpenDocument reader shares. The names
 * of readers-pure.js are re-exported from there.
 *
 * Testable by node alone (tests/front/readers/).
 */

/**
 * A parsed XML element. Text runs are read as `texte`; the fields of an element are optional in
 * the type because a text run carries none of them.
 * @typedef {{
 *   tag?: string, local?: string, attrs?: Record<string, string>, enfants?: XmlNode[], texte?: string
 * }} XmlNode
 */

/**
 * The paragraph of a `.pptx` text shape.
 * @typedef {{ texte: string, niveau: number, puce: boolean, gras: boolean, taillePt: number | null }} OoxmlParagraph
 */

/**
 * A rectangle in percent of the slide canvas.
 * @typedef {{ xPct: number, yPct: number, wPct: number, hPct: number }} Frame
 */

/**
 * An element of a `.pptx` slide: a text shape, an image or a table.
 * @typedef {{
 *   genre: string, role?: string, cadre: Frame | null, paragraphes?: OoxmlParagraph[],
 *   chemin?: string, rangees?: string[][]
 * }} PptxElement
 */

// -- Pure XML parser (OOXML .pptx & OpenDocument .odt / .odp) -------------------

/**
 * @param {unknown} s
 * @returns {string}
 */
function decodeXmlEntities(s) {
  return String(s || '').replace(/&(#x[0-9a-fA-F]+|#\d+|amp|lt|gt|quot|apos);/g, (_, e) => {
    if (e === 'amp') return '&';
    if (e === 'lt') return '<';
    if (e === 'gt') return '>';
    if (e === 'quot') return '"';
    if (e === 'apos') return "'";
    const code = e.startsWith('#x') ? parseInt(e.slice(2), 16) : parseInt(e.slice(1), 10);
    return Number.isFinite(code) && code > 0 ? String.fromCodePoint(code) : '';
  });
}

/**
 * @param {string} tag
 * @returns {string}
 */
export function localName(tag) {
  const idx = tag.indexOf(':');
  return idx >= 0 ? tag.slice(idx + 1) : tag;
}

/**
 * @param {string} raw
 * @returns {Record<string, string>}
 */
function readXmlAttributes(raw) {
  /** @type {Record<string, string>} */
  const attrs = {};
  const re = /([\w:-]+)\s*=\s*(?:"([^"]*)"|'([^']*)')/g;
  /** @type {RegExpExecArray | null} */
  let m;
  while ((m = re.exec(raw))) {
    const key = m[1];
    const val = decodeXmlEntities(m[2] !== undefined ? m[2] : m[3]);
    attrs[key] = val;
    attrs[localName(key)] = val;
  }
  return attrs;
}

/**
 * Light and deterministic XML tree parser (ignores comments, PIs and DOCTYPE).
 * @param {unknown} xml
 * @returns {XmlNode}
 */
export function readXmlPure(xml) {
  const src = String(xml || '');
  /** @type {XmlNode} */
  const root = { tag: '#racine', local: '#racine', attrs: {}, enfants: [] };
  /** @type {XmlNode[]} */
  const stack = [root];
  const re = /<!\[CDATA\[([\s\S]*?)\]\]>|<!--[\s\S]*?-->|<\?[\s\S]*?\?>|<![^>]*>|<\/([\w:-]+)\s*>|<([\w:-]+)([^>]*?)(\/?)>/g;
  let cursor = 0;
  /** @type {RegExpExecArray | null} */
  let m;

  while ((m = re.exec(src))) {
    if (m.index > cursor) {
      const txt = decodeXmlEntities(src.slice(cursor, m.index));
      if (txt) stack[stack.length - 1].enfants?.push({ texte: txt });
    }
    cursor = re.lastIndex;
    if (m[1] !== undefined) {
      if (m[1]) stack[stack.length - 1].enfants?.push({ texte: m[1] });
    } else if (m[2] !== undefined) {
      const close = localName(m[2]);
      for (let i = stack.length - 1; i >= 1; i -= 1) {
        if (stack[i].local === close) {
          stack.length = i;
          break;
        }
      }
    } else if (m[3] !== undefined) {
      /** @type {XmlNode} */
      const node = {
        tag: m[3],
        local: localName(m[3]),
        attrs: readXmlAttributes(m[4] || ''),
        enfants: [],
      };
      stack[stack.length - 1].enfants?.push(node);
      if (!m[5]) stack.push(node);
    }
  }
  if (cursor < src.length) {
    const remainder = decodeXmlEntities(src.slice(cursor));
    if (remainder) stack[stack.length - 1].enfants?.push({ texte: remainder });
  }
  return root;
}

/**
 * @param {XmlNode | null | undefined} node
 * @param {string} local
 * @returns {XmlNode[]}
 */
export function childrenByName(node, local) {
  return (node && node.enfants ? node.enfants : []).filter((x) => x.local === local);
}
/**
 * @param {XmlNode | null | undefined} node
 * @param {string} local
 * @returns {XmlNode | null}
 */
export function firstByName(node, local) {
  return childrenByName(node, local)[0] || null;
}
/**
 * @param {XmlNode | null | undefined} node
 * @param {string} local
 * @param {XmlNode[]} [acc]
 * @returns {XmlNode[]}
 */
export function allByName(node, local, acc = []) {
  if (!node || !node.enfants) return acc;
  for (const e of node.enfants) {
    if (e.local === local) acc.push(e);
    if (e.enfants) allByName(e, local, acc);
  }
  return acc;
}
/**
 * @param {XmlNode | null | undefined} node
 * @returns {string}
 */
export function nodeText(node) {
  if (!node) return '';
  if (node.texte !== undefined) return node.texte;
  return (node.enfants || []).map(nodeText).join('');
}

/**
 * Normalizes a relative OOXML path (`../media/image1.png` from `ppt/slides`).
 * @param {string | null | undefined} baseFolder
 * @param {string | null | undefined} target
 * @returns {string}
 */
export function resolveZipPath(baseFolder, target) {
  const br = String(target || '').trim().replace(/^\/+/, '');
  if (!br || /^https?:|^mailto:/i.test(br)) return '';
  if (!(target || '').startsWith('.') && br.startsWith('ppt/')) return br;
  const shares = (baseFolder ? `${baseFolder}/${br}` : br).split('/');
  /** @type {string[]} */
  const out = [];
  for (const p of shares) {
    if (!p || p === '.') continue;
    if (p === '..') out.pop();
    else out.push(p);
  }
  return out.join('/');
}

/**
 * Reads an OOXML `.rels` file and returns `{ [rId]: normalizedZipPath }`.
 * @param {unknown} relsXml
 * @param {string} [baseFolder]
 * @returns {Record<string, string>}
 */
export function parseRelsXml(relsXml, baseFolder = 'ppt/slides') {
  const tree = readXmlPure(relsXml);
  /** @type {Record<string, string>} */
  const map = {};
  for (const rel of allByName(tree, 'Relationship')) {
    const id = rel.attrs?.Id;
    const target = rel.attrs?.Target;
    if (id && target && rel.attrs?.TargetMode !== 'External') {
      map[id] = resolveZipPath(baseFolder, target);
    }
  }
  return map;
}

/**
 * Determines the real order of the slides and the EMU canvas size from `presentation.xml`.
 * @param {unknown} presentationXml
 * @param {unknown} presentationRelsXml
 * @param {string[]} [allNames]
 * @returns {{ cx: number, cy: number, ratio: number, slides: string[] }}
 */
export function parsePptxPresentation(presentationXml, presentationRelsXml, allNames = []) {
  const tree = readXmlPure(presentationXml);
  const rels = parseRelsXml(presentationRelsXml, 'ppt');
  const sldSz = allByName(tree, 'sldSz')[0];
  const cx = Number(sldSz?.attrs?.cx) || 9144000;
  const cy = Number(sldSz?.attrs?.cy) || 5143500;

  /** @type {string[]} */
  const paths = [];
  for (const sldId of allByName(tree, 'sldId')) {
    const rid = sldId.attrs?.['r:id'] || sldId.attrs?.id;
    if (rid && rels[rid]) paths.push(rels[rid]);
  }
  if (!paths.length) {
    const backup = allNames
      .filter((n) => /^ppt\/slides\/slide\d+\.xml$/i.test(n))
      .sort((a, b) => a.localeCompare(b, 'en', { numeric: true }));
    paths.push(...backup);
  }
  return { cx, cy, ratio: cx / cy, slides: paths };
}

/**
 * @param {XmlNode} node
 * @param {number} cxSum
 * @param {number} cySum
 * @returns {Frame | null}
 */
function extractEmuFrame(node, cxSum, cySum) {
  const xfrm = allByName(node, 'xfrm')[0];
  if (!xfrm) return null;
  const off = firstByName(xfrm, 'off');
  const ext = firstByName(xfrm, 'ext');
  if (!off || !ext) return null;
  const x = Number(off.attrs?.x);
  const y = Number(off.attrs?.y);
  const w = Number(ext.attrs?.cx);
  const h = Number(ext.attrs?.cy);
  if (!(w > 0 && h > 0) || Number.isNaN(x) || Number.isNaN(y)) return null;
  /** @param {number} v */
  const clamp = (v) => Math.max(0, Math.min(100, Math.round(v * 100) / 100));
  return {
    xPct: clamp((x / cxSum) * 100),
    yPct: clamp((y / cySum) * 100),
    wPct: Math.max(4, clamp((w / cxSum) * 100)),
    hPct: Math.max(4, clamp((h / cySum) * 100)),
  };
}

/**
 * @param {XmlNode} container
 * @returns {OoxmlParagraph[]}
 */
function extractOoxmlParagraphs(container) {
  /** @type {OoxmlParagraph[]} */
  const paragraphList = [];
  for (const p of childrenByName(container, 'p')) {
    const pPr = firstByName(p, 'pPr');
    const tier = Number(pPr?.attrs?.lvl) || 0;
    const withoutChip = !!(pPr && firstByName(pPr, 'buNone'));
    const hasExplicitBullet = !!(pPr && (firstByName(pPr, 'buChar') || firstByName(pPr, 'buAutoNum')));
    /** @type {string[]} */
    const chunkList = [];
    let bold = false;
    /** @type {number | null} */
    let sizePt = null;
    for (const enf of p.enfants || []) {
      if (enf.local === 'r' || enf.local === 'fld') {
        const rPr = firstByName(enf, 'rPr');
        if (rPr?.attrs?.b === '1') bold = true;
        if (rPr?.attrs?.sz && !sizePt) sizePt = Math.round(Number(rPr.attrs.sz) / 100);
        const t = firstByName(enf, 't');
        if (t) chunkList.push(nodeText(t));
      } else if (enf.local === 'br') {
        chunkList.push('\n');
      }
    }
    const text = chunkList.join('').trim();
    if (text) {
      paragraphList.push({ texte: text, niveau: tier, puce: !withoutChip && (hasExplicitBullet || tier > 0), gras: bold, taillePt: sizePt });
    }
  }
  return paragraphList;
}

/**
 * Extracts the structured model of a `.pptx` slide: `{ titre, elements, notes }` where each
 * element is `texte`, `image` or `table`.
 * @param {unknown} slideXml
 * @param {Record<string, string>} [relsMap]
 * @param {{ cx: number, cy: number }} [dims]
 * @param {unknown} [notesXml]
 * @returns {{ titre: string, elements: PptxElement[], notes: string }}
 */
export function extractPptxSlideModel(slideXml, relsMap = {}, dims = { cx: 9144000, cy: 5143500 }, notesXml = '') {
  const tree = readXmlPure(slideXml);
  const spTree = allByName(tree, 'spTree')[0] || tree;
  /** @type {PptxElement[]} */
  const elementList = [];
  let title = '';

  for (const enf of spTree.enfants || []) {
    if (enf.local === 'sp') {
      const txBody = firstByName(enf, 'txBody');
      if (!txBody) continue;
      const ph = allByName(firstByName(enf, 'nvSpPr') || enf, 'ph')[0];
      const placeholderType = ph ? (ph.attrs?.type || '') : '';
      const isTitle = placeholderType === 'title' || placeholderType === 'ctrTitle';
      const isSubtitle = placeholderType === 'subTitle';
      const paragraphs = extractOoxmlParagraphs(txBody);
      if (!paragraphs.length) continue;
      if (isTitle && !title) title = paragraphs.map((p) => p.texte).join(' ');
      elementList.push({
        genre: 'texte',
        role: isTitle ? 'titre' : isSubtitle ? 'sous-titre' : 'corps',
        cadre: extractEmuFrame(enf, dims.cx, dims.cy),
        paragraphes: paragraphs,
      });
    } else if (enf.local === 'pic') {
      const blip = allByName(enf, 'blip')[0];
      const rid = blip && (blip.attrs?.['r:embed'] || blip.attrs?.embed);
      const filePath = rid ? relsMap[rid] : '';
      if (filePath) {
        elementList.push({
          genre: 'image',
          chemin: filePath,
          cadre: extractEmuFrame(enf, dims.cx, dims.cy),
        });
      }
    } else if (enf.local === 'graphicFrame') {
      const tbl = allByName(enf, 'tbl')[0];
      if (!tbl) continue;
      /** @type {string[][]} */
      const rows = [];
      for (const tr of childrenByName(tbl, 'tr')) {
        const cells = childrenByName(tr, 'tc').map((tc) => {
          const tx = firstByName(tc, 'txBody');
          return tx ? extractOoxmlParagraphs(tx).map((p) => p.texte).join('\n') : '';
        });
        rows.push(cells);
      }
      if (rows.length) {
        elementList.push({
          genre: 'table',
          cadre: extractEmuFrame(enf, dims.cx, dims.cy),
          rangees: rows,
        });
      }
    }
  }

  if (!title) {
    const firstText = elementList.find((e) => e.genre === 'texte' && e.paragraphes && e.paragraphes.length);
    if (firstText?.paragraphes) title = firstText.paragraphes[0].texte.slice(0, 90);
  }

  let notes = '';
  if (notesXml) {
    const notesTree = readXmlPure(notesXml);
    /** @type {string[]} */
    const noteLines = [];
    for (const sp of allByName(notesTree, 'sp')) {
      const ph = allByName(sp, 'ph')[0];
      if (ph && ph.attrs?.type === 'sldNum') continue;
      const tx = firstByName(sp, 'txBody');
      if (tx) {
        for (const p of extractOoxmlParagraphs(tx)) noteLines.push(p.texte);
      }
    }
    notes = noteLines.join('\n').trim();
  }

  return { titre: title, elements: elementList, notes };
}
