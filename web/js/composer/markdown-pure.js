// @ts-check
// Lazy continuation extends paragraphs/lists; single line breaks break only inside quotes (#2358).

/**
 * @typedef {object} MarkdownChunk
 * @property {string} type
 * @property {string[]} [lines]
 * @property {(string|null)} [language]
 * @property {string} [content]
 *
 * @typedef {object} MarkdownListItem
 * @property {string} text
 * @property {MarkdownBlock[]} children
 *
 * @typedef {object} MarkdownBlock
 * @property {string} type
 * @property {string} [text]
 * @property {number} [level]
 * @property {string[]} [head]
 * @property {string[]} [aligns]
 * @property {string[][]} [rows]
 * @property {MarkdownBlock[]} [children]
 * @property {boolean} [ordered]
 * @property {number} [start]
 * @property {MarkdownListItem[]} [items]
 *
 * @typedef {object} HeadingParts
 * @property {number} level
 * @property {string} text
 *
 * @typedef {object} ListItemParts
 * @property {number} indent
 * @property {boolean} ordered
 * @property {number} num
 * @property {string} text
 *
 * @typedef {object} TableStart
 * @property {string[]} head
 * @property {string[]} aligns
 * @property {string[][]} rows
 * @property {number} next
 *
 * @typedef {object} MathBlock
 * @property {string} content
 * @property {number} end
 */

// `#35` without a space is a ticket reference, not a heading.
/**
 * @param {string} line
 * @returns {HeadingParts | null}
 */
function readTitle(line) {
  const m = /^(#{1,3}) +(.+)$/.exec(line);
  return m ? { level: m[1].length, text: m[2] } : null;
}

// Tested before lists so `---` is not parsed as an empty list item.
/**
 * @param {string} line
 */
export function isSeparator(line) {
  return /^ {0,3}([-*_])(?: *\1){2,} *$/.test(line);
}

/**
 * @param {string} line
 * @returns {ListItemParts | null}
 */
function readItem(line) {
  const m = /^(\s*)([-*]|\d+\.) +(.*)$/.exec(line);
  if (!m) return null;
  let indent = 0;
  for (const c of m[1]) indent += c === '\t' ? 4 : 1;
  return { indent, ordered: m[2] !== '-' && m[2] !== '*', num: Number(m[2]) || 0, text: m[3] };
}

/**
 * @param {string} line
 */
function readQuote(line) {
  const m = /^ {0,3}> ?(.*)$/.exec(line);
  return m ? m[1] : null;
}

/** @param {string} line */
function splitCells(line) {
  const s = String(line).trim().replace(/^\|/, '').replace(/\|$/, '');
  /** @type {string[]} */
  const cells = [];
  let cur = '';
  for (let i = 0; i < s.length; i++) {
    if (s[i] === '\\' && s[i + 1] === '|') { cur += '|'; i++; }
    else if (s[i] === '|') { cells.push(cur.trim()); cur = ''; }
    else cur += s[i];
  }
  cells.push(cur.trim());
  return cells;
}

/**
 * @param {string | undefined} line
 */
function alignments(line) {
  if (!line || !line.includes('-')) return null;
  const out = [];
  for (const c of splitCells(line)) {
    const m = /^(:?)-+(:?)$/.exec(c.replace(/\s+/g, ''));
    if (!m) return null;
    out.push(m[1] && m[2] ? 'c' : m[2] ? 'r' : 'l');
  }
  return out.length ? out : null;
}

/**
 * @param {string[]} lines
 * @param {number} i
 * @returns {TableStart | null}
 */
function readTable(lines, i) {
  const head = lines[i];
  if (!head || !head.trim() || !head.includes('|')) return null;
  const aligns = alignments(lines[i + 1]);
  if (!aligns) return null;
  const cols = splitCells(head);
  if (cols.length !== aligns.length) return null;
  const rowList = [];
  let j = i + 2;
  while (j < lines.length && lines[j].trim() && lines[j].includes('|')) {
    rowList.push(splitCells(lines[j]));
    j++;
  }
  return { head: cols, aligns, rows: rowList, next: j };
}

/**
 * @param {string[]} lines
 * @param {number} j
 */
function opensBlock(lines, j) {
  const l = lines[j];
  return !!(readTitle(l) || isSeparator(l) || readItem(l) || readQuote(l) !== null
    || readTable(lines, j));
}

/**
 * @param {string[]} lines
 * @returns {MarkdownBlock[]}
 */
export function parseBlocks(lines, lineBreak = ' ') {
  /** @type {MarkdownBlock[]} */
  const out = [];
  /** @type {string[]} */
  let buf = [];
  /** @type {{ block: MarkdownBlock & { items: MarkdownListItem[] }, indent: number, ordered: boolean, last: MarkdownListItem }[]} */
  let stack = [];
  let followUpItem = false;
  const flushParagraph = () => {
    if (!buf.length) return;
    const text = buf.join(lineBreak).trim();
    if (text) out.push({ type: 'para', text: text });
    buf = [];
  };
  /** @param {ListItemParts} it */
  const openListing = (it) => {
    const top = stack[stack.length - 1];
    /** @type {MarkdownListItem} */
    const item = { text: it.text, children: [] };
    const block = { type: 'list', ordered: it.ordered, start: it.ordered && it.num > 1 ? it.num : 1, items: [item] };
    if (top) top.last.children.push(block); else out.push(block);
    stack.push({ block, indent: it.indent, ordered: it.ordered, last: item });
  };
  /** @param {ListItemParts} it */
  const setItem = (it) => {
    while (stack.length && it.indent < stack[stack.length - 1].indent) stack.pop();
    const top = stack[stack.length - 1];
    // Marker change at same indent starts a sibling list.
    if (top && it.indent === top.indent && it.ordered !== top.ordered) stack.pop();
    const hostName = stack[stack.length - 1];
    if (hostName && it.indent === hostName.indent && it.ordered === hostName.ordered) {
      /** @type {MarkdownListItem} */
      const item = { text: it.text, children: [] };
      hostName.block.items.push(item);
      hostName.last = item;
      return;
    }
    openListing(it);
  };
  for (let j = 0; j < lines.length; j++) {
    const tbl = readTable(lines, j);
    if (tbl) {
      flushParagraph(); stack = []; followUpItem = false;
      out.push({ type: 'table', head: tbl.head, aligns: tbl.aligns, rows: tbl.rows });
      j = tbl.next - 1;
      continue;
    }
    const line = lines[j];
    if (!line.trim()) { flushParagraph(); followUpItem = false; continue; }
    const title = readTitle(line);
    if (title) {
      flushParagraph(); stack = []; followUpItem = false;
      out.push({ type: 'heading', level: title.level, text: title.text });
      continue;
    }
    if (isSeparator(line)) { flushParagraph(); stack = []; followUpItem = false; out.push({ type: 'hr' }); continue; }
    if (readQuote(line) !== null) {
      flushParagraph(); stack = []; followUpItem = false;
      // Extend quote with lazy continuation lines unless interrupted by a blank line or block.
      /** @type {string[]} */
      const inner = [];
      let k = j;
      for (; k < lines.length; k++) {
        const c = readQuote(lines[k]);
        if (c !== null) { inner.push(c); continue; }
        const previousEntry = inner[inner.length - 1];
        if (!lines[k].trim() || opensBlock(lines, k)
          || !previousEntry || !previousEntry.trim() || readTitle(previousEntry) || isSeparator(previousEntry)) break;
        inner.push(lines[k]);
      }
      out.push({ type: 'quote', children: parseBlocks(inner, '\n') });
      j = k - 1;
      continue;
    }
    const it = readItem(line);
    if (it) { flushParagraph(); setItem(it); followUpItem = true; continue; }
    if (stack.length && followUpItem) {
      const latest = stack[stack.length - 1].last;
      latest.text = (latest.text + lineBreak + line.trim()).trim();
      continue;
    }
    stack = [];
    buf.push(line);
  }
  flushParagraph();
  return out;
}

// Unclosed $$ must not swallow text across blank lines or fences (LaTeX rejects blank lines in $$).
/** @param {string[]} lines @param {number} i @returns {MathBlock | null} */
function dollarsBlock(lines, i) {
  const t = lines[i].trim();
  if (!t.startsWith('$$')) return null;
  if (t.length > 2 && t.endsWith('$$')) {
    const content = t.slice(2, -2);
    return content.trim() && !content.includes('$$') ? { content, end: i } : null;
  }
  const chunkList = [t.slice(2)];
  for (let j = i + 1; j < lines.length; j++) {
    const tj = lines[j].trim();
    if (!tj || /^\s*```/.test(lines[j])) return null;
    if (tj.endsWith('$$')) {
      chunkList.push(tj.slice(0, -2));
      const content = chunkList.join('\n').replace(/^\n+|\n+$/g, '');
      return content.trim() ? { content, end: j } : null;
    }
    chunkList.push(lines[j]);
  }
  return null;
}

/**
 * @param {string | null | undefined} text
 */
export function parseMarkdownChunks(text) {
  /** @type {MarkdownChunk[]} */
  const out = [];
  const lines = String(text || '').split('\n');
  /** @type {string[]} */
  let textLines = [];
  /** @type {string | null} */
  let language = null;
  /** @type {string[] | null} */
  let body = null;
  const flushText = () => {
    if (textLines.length) {
      out.push({ type: 'blocks', lines: textLines });
      textLines = [];
    }
  };
  const closeFence = () => {
    out.push({ type: 'fence', language, content: closingContent(body || []) });
    language = null;
    body = null;
  };
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i];
    const dollars = body === null ? dollarsBlock(lines, i) : null;
    if (dollars) {
      flushText();
      out.push({ type: 'math', content: dollars.content });
      i = dollars.end;
      continue;
    }
    const m = /^(\s*)```/.exec(line);
    if (!m) {
      if (body === null) textLines.push(line); else body.push(line);
      continue;
    }
    const after = line.slice(m[0].length);
    if (body === null) { flushText(); language = after.trim(); body = []; }
    else if (after.trim()) body.push(line);
    else closeFence();
  }
  if (body !== null) closeFence();
  else flushText();
  return out;
}

/**
 * @param {string[]} body
 */
export function closingContent(body) {
  return body.join('\n').replace(/\n$/, '');
}

/**
 * @param {{ secret?: unknown, deleted?: boolean } | null | undefined} m
 * @param {string | null | undefined} text
 */
export function textToCopy(m, text) {
  if (!m || m.secret || m.deleted) return '';
  const t = String(text == null ? '' : text);
  return t.trim() ? t : '';
}
