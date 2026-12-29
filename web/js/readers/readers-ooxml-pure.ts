/**
 * Element fields are optional because text runs only carry `texte`.
 */
export type XmlNode = {
  tag?: string;
  local?: string;
  attrs?: Record<string, string>;
  enfants?: XmlNode[];
  texte?: string;
};

export type OoxmlParagraph = {
  texte: string;
  niveau: number;
  puce: boolean;
  gras: boolean;
  taillePt: number | null;
};

export type Frame = {
  xPct: number;
  yPct: number;
  wPct: number;
  hPct: number;
};

export type PptxElement = {
  genre: string;
  role?: string;
  cadre: Frame | null;
  paragraphes?: OoxmlParagraph[];
  chemin?: string;
  rangees?: string[][];
};

function decodeXmlEntities(s: unknown): string {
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

export function localName(tag: string): string {
  const idx = tag.indexOf(':');
  return idx >= 0 ? tag.slice(idx + 1) : tag;
}

function readXmlAttributes(raw: string): Record<string, string> {
  const attrs: Record<string, string> = {};
  const re = /([\w:-]+)\s*=\s*(?:"([^"]*)"|'([^']*)')/g;
  let m: RegExpExecArray | null;
  while ((m = re.exec(raw))) {
    const key = m[1];
    const val = decodeXmlEntities(m[2] !== undefined ? m[2] : m[3]);
    attrs[key] = val;
    attrs[localName(key)] = val;
  }
  return attrs;
}

export function readXmlPure(xml: unknown): XmlNode {
  const src = String(xml || '');
  const root: XmlNode = { tag: '#racine', local: '#racine', attrs: {}, enfants: [] };
  const stack: XmlNode[] = [root];
  const re = /<!\[CDATA\[([\s\S]*?)\]\]>|<!--[\s\S]*?-->|<\?[\s\S]*?\?>|<![^>]*>|<\/([\w:-]+)\s*>|<([\w:-]+)([^>]*?)(\/?)>/g;
  let cursor = 0;
  let m: RegExpExecArray | null;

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
      const node: XmlNode = {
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

export function childrenByName(node: XmlNode | null | undefined, local: string): XmlNode[] {
  return (node && node.enfants ? node.enfants : []).filter((x) => x.local === local);
}
export function firstByName(node: XmlNode | null | undefined, local: string): XmlNode | null {
  return childrenByName(node, local)[0] || null;
}
export function allByName(node: XmlNode | null | undefined, local: string, acc: XmlNode[] = []): XmlNode[] {
  if (!node || !node.enfants) return acc;
  for (const e of node.enfants) {
    if (e.local === local) acc.push(e);
    if (e.enfants) allByName(e, local, acc);
  }
  return acc;
}
export function nodeText(node: XmlNode | null | undefined): string {
  if (!node) return '';
  if (node.texte !== undefined) return node.texte;
  return (node.enfants || []).map(nodeText).join('');
}

export function resolveZipPath(baseFolder: string | null | undefined, target: string | null | undefined): string {
  const br = String(target || '').trim().replace(/^\/+/, '');
  if (!br || /^https?:|^mailto:/i.test(br)) return '';
  if (!(target || '').startsWith('.') && br.startsWith('ppt/')) return br;
  const shares = (baseFolder ? `${baseFolder}/${br}` : br).split('/');
  const out: string[] = [];
  for (const p of shares) {
    if (!p || p === '.') continue;
    if (p === '..') out.pop();
    else out.push(p);
  }
  return out.join('/');
}

export function parseRelsXml(relsXml: unknown, baseFolder: string = 'ppt/slides'): Record<string, string> {
  const tree = readXmlPure(relsXml);
  const map: Record<string, string> = {};
  for (const rel of allByName(tree, 'Relationship')) {
    const id = rel.attrs?.Id;
    const target = rel.attrs?.Target;
    if (id && target && rel.attrs?.TargetMode !== 'External') {
      map[id] = resolveZipPath(baseFolder, target);
    }
  }
  return map;
}

export function parsePptxPresentation(presentationXml: unknown, presentationRelsXml: unknown, allNames: string[] = []): { cx: number; cy: number; ratio: number; slides: string[] } {
  const tree = readXmlPure(presentationXml);
  const rels = parseRelsXml(presentationRelsXml, 'ppt');
  const sldSz = allByName(tree, 'sldSz')[0];
  const cx = Number(sldSz?.attrs?.cx) || 9144000;
  const cy = Number(sldSz?.attrs?.cy) || 5143500;

  const paths: string[] = [];
  for (const sldId of allByName(tree, 'sldId')) {
    const rid = sldId.attrs?.['r:id'] || sldId.attrs?.id;
    if (rid && rels[rid]) paths.push(rels[rid]);
  }
  if (!paths.length) {
    const slideNum = (p: string) => Number(p.match(/(\d+)\.xml$/i)?.[1] || 0);
    const backup = allNames
      .filter((n) => /^ppt\/slides\/slide\d+\.xml$/i.test(n))
      .sort((a, b) => slideNum(a) - slideNum(b));
    paths.push(...backup);
  }
  return { cx, cy, ratio: cx / cy, slides: paths };
}

function extractEmuFrame(node: XmlNode, cxSum: number, cySum: number): Frame | null {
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
  const clamp = (v: number) => Math.max(0, Math.min(100, Math.round(v * 100) / 100));
  return {
    xPct: clamp((x / cxSum) * 100),
    yPct: clamp((y / cySum) * 100),
    wPct: Math.max(4, clamp((w / cxSum) * 100)),
    hPct: Math.max(4, clamp((h / cySum) * 100)),
  };
}

function extractOoxmlParagraphs(container: XmlNode): OoxmlParagraph[] {
  const paragraphList: OoxmlParagraph[] = [];
  for (const p of childrenByName(container, 'p')) {
    const pPr = firstByName(p, 'pPr');
    const tier = Number(pPr?.attrs?.lvl) || 0;
    const withoutChip = !!(pPr && firstByName(pPr, 'buNone'));
    const hasExplicitBullet = !!(pPr && (firstByName(pPr, 'buChar') || firstByName(pPr, 'buAutoNum')));
    const chunkList: string[] = [];
    let bold = false;
    let sizePt: number | null = null;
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

export function extractPptxSlideModel(slideXml: unknown, relsMap: Record<string, string> = {}, dims: { cx: number; cy: number } = { cx: 9144000, cy: 5143500 }, notesXml: unknown = ''): { titre: string; elements: PptxElement[]; notes: string } {
  const tree = readXmlPure(slideXml);
  const spTree = allByName(tree, 'spTree')[0] || tree;
  const elementList: PptxElement[] = [];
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
      const rows: string[][] = [];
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
    const noteLines: string[] = [];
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
