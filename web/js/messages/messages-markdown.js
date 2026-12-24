/*
 * Odea v2 — messages-markdown.js:
 * Markdown block and inline renderer, GFM tables, safe http(s)/mailto links and images,
 * inline `$...$` math detection, and Odea reference links (`[[thread:N]]`, `[[msg:T/M]]`,
 * backtick object refs). Instantiated per `messages.js` module so KaTeX/refs stay isolated.
 *
 * Native ES module, no build tool; wired by messages.js.
 */

import { copyButton, h } from '../core/core.js';
import { tp } from '../i18n/i18n-pure.js';
import { parseBlocks, parseMarkdownChunks } from '../composer/markdown-pure.js';
import { innerPath } from '../core/paths-pure.js';
import { renderRefText, resolveInlineCodeRef, splitRefs } from '../core/refs-pure.js';

/** @typedef {import('../composer/markdown-pure.js').MarkdownBlock} MarkdownBlock */
/** @typedef {import('../core/refs-pure.js').RefSegment} RefSegment */
/** @typedef {ReturnType<typeof import('../core/refs-pure.js').createRefsStore>} RefsStore */

/**
 * A list of rendered nodes, possibly nested: the children `h()` takes.
 * @typedef {Array<Node | NodeList>} NodeList
 */

/**
 * What the engine needs from `messages.js`: the references resolved so far, the KaTeX
 * callbacks, and the wide-block observer.
 * @typedef {{
 *   resolvedRefs: RefsStore,
 *   mathEl: (content: string, display: boolean) => Node | null,
 *   waitingInMaths: (content: string, display: boolean) => HTMLElement,
 *   observeWideBlock: ((el: Element) => void) | null
 * }} MarkdownDeps
 */

const LINK_SCHEMA = /^(https?:\/\/|mailto:)/i;
const SCHEMA_IMAGE = /^https?:\/\//i;

/**
 * Does the `$...$` pair found in `s` (content, index of the opening one, index just after the
 * closing one) trigger a math rendering?
 * @param {string} s
 * @param {string} content
 * @param {number} open
 * @param {number} afterClose
 */
function validMathPair(s, content, open, afterClose) {
  if (!content) return false;
  if (/\s/.test(content[0]) || /\s/.test(content[content.length - 1])) return false;
  if (s[open - 1] === '$' || s[afterClose] === '$') return false;
  if (afterClose < s.length && /[0-9]/.test(s[afterClose])) return false;
  return true;
}

/**
 * The URL of a Markdown link, normalized by the browser parser (quotes and special
 * characters encoded), if its scheme is allowed; else null.
 * @param {string} raw
 * @returns {string | null}
 */
function linkUrl(raw) {
  if (!LINK_SCHEMA.test(raw)) return null;
  let u;
  try { u = new URL(raw); } catch (e) { return null; }
  return ['http:', 'https:', 'mailto:'].includes(u.protocol) ? u.href : null;
}

/**
 * The URL of a Markdown image, same normalization as `linkUrl`, bounded to http(s); else null.
 * @param {string} raw
 * @returns {string | null}
 */
function urlImage(raw) {
  if (!SCHEMA_IMAGE.test(raw)) return null;
  let u;
  try { u = new URL(raw); } catch (e) { return null; }
  return ['http:', 'https:'].includes(u.protocol) ? u.href : null;
}

/**
 * The link of an Odea reference segment, titled by the reference when it adds to its text.
 * @param {RefSegment} seg
 */
function refLinkEl(seg) {
  /** @type {Record<string, string>} */
  const attrs = { class: 'ref-link', href: seg.ref?.path ?? '', text: seg.text };
  if (seg.ref && seg.ref.title && seg.ref.title !== seg.text) attrs.title = seg.ref.title;
  return h('a', attrs);
}

/**
 * Plain text -> nodes where resolved Odea references (`[[thread:635]]`, `[[msg:635/5913]]`,
 * `msg 5913`...) are links displaying their thread/document title (and author/time for messages).
 * Unresolved, inaccessible or thread-mismatched references stay plain text (refs-pure.js).
 * `withoutLink`: inside a link, text stays text.
 * @param {MarkdownDeps} deps
 * @param {string} text
 * @param {boolean} [withoutLink]
 * @returns {Node[]}
 */
function refNodes(deps, text, withoutLink) {
  /** @type {Node[]} */
  const out = [];
  for (const seg of splitRefs(text, deps.resolvedRefs)) {
    if (seg.ref && !withoutLink) {
      out.push(refLinkEl(seg));
    } else {
      out.push(document.createTextNode(seg.text));
    }
  }
  return out;
}

/**
 * The text of a line break-separated block: each line through `refNodes`, `<br>` between.
 * @param {MarkdownDeps} deps
 * @param {string} s
 * @param {boolean} [withoutLink]
 * @returns {NodeList}
 */
function lines(deps, s, withoutLink) {
  /** @type {NodeList} */
  const out = [];
  s.split('\n').forEach((l, i) => { if (i) out.push(h('br')); out.push(...refNodes(deps, l, withoutLink)); });
  return out;
}

/**
 * Inline Markdown: bold, italic, code, links, images and math, with the text between them.
 * @param {MarkdownDeps} deps
 * @param {string} s
 * @param {boolean} [withoutLink]
 * @returns {NodeList}
 */
function inline(deps, s, withoutLink) {
  /** @type {NodeList} */
  const nodes = [];
  // Bold before italic: `**x**` must not be eaten as two `*x*`. Italic only recognizes the
  // asterisk, never the underscore, which ate snake_case identifiers. Bold and italic can
  // contain inline code, even with an asterisk inside (**`parcourir`**).
  const re = /(`[^`\n]+`|\*\*(?:[^*`\n]|`[^`\n]*`|`(?![^`\n]*`))+\*\*|\*(?:[^*`\n]|`[^`\n]*`|`(?![^`\n]*`))+\*|\$[^$\n]+\$|!?\[[^[\]\n]+\]\((?:[^()\s]|\([^()\s]*\))+\))/g;
  let last = 0, m;
  while ((m = re.exec(s))) {
    const tok = m[0];
    /** @type {Node | null} */
    let node = null;
    if (tok[0] === '`') {
      const content = tok.slice(1, -1);
      const refSeg = !withoutLink ? resolveInlineCodeRef(content, deps.resolvedRefs) : null;
      node = refSeg ? refLinkEl(refSeg) : h('code', { text: content });
    }
    else if (tok.slice(0, 2) === '**') node = h('strong', null, inline(deps, tok.slice(2, -2), withoutLink));
    else if (tok[0] === '*') node = h('em', null, inline(deps, tok.slice(1, -1), withoutLink));
    else if (tok[0] === '!') {
      const body = tok.slice(1);
      const end = body.indexOf('](');
      const url = urlImage(body.slice(end + 2, -1));
      if (!url) {
        re.lastIndex = m.index + 1;
        continue;
      }
      node = h('img', { class: 'msg-img', src: url, alt: body.slice(1, end), loading: 'lazy' });
    }
    else if (tok[0] === '[') {
      const end = tok.indexOf('](');
      const url = !withoutLink ? linkUrl(tok.slice(end + 2, -1)) : null;
      if (!url) {
        re.lastIndex = m.index + 1;
        continue;
      }
      // A link to this instance stays in the app: a new tab would open one more
      // window of the installed application.
      const own = innerPath(url, globalThis.location?.origin) !== null;
      node = h('a', { href: url, target: own ? null : '_blank', rel: 'noopener noreferrer' },
        inline(deps, tok.slice(1, end), true));
    }
    else {
      const content = tok.slice(1, -1);
      node = validMathPair(s, content, m.index, m.index + tok.length)
        ? (deps.mathEl(content, false) || deps.waitingInMaths(content, false)) : null;
      if (!node) {
        re.lastIndex = m.index + 1;
        continue;
      }
    }
    if (m.index > last) nodes.push(lines(deps, s.slice(last, m.index), withoutLink));
    if (node) nodes.push(node);
    last = m.index + tok.length;
  }
  if (last < s.length) nodes.push(lines(deps, s.slice(last), withoutLink));
  return nodes;
}

/**
 * The table: header, body, column alignment; each cell goes through `inline`.
 * `.table-wrap` makes the table alone scroll on mobile, never the page.
 * @param {MarkdownDeps} deps
 * @param {MarkdownBlock} t
 */
function tableEl(deps, t) {
  const head = t.head || [];
  const rows = t.rows || [];
  const aligns = t.aligns || [];
  const long = head.map((_, k) => rows.some((r) => (r[k] || '').length > 40));
  /** @param {string} tagName @param {string} txt @param {string | undefined} a @param {number} k */
  const cell = (tagName, txt, a, k) => {
    const cls = [a && a !== 'l' ? `ta-${a}` : '', tagName === 'td' && long[k] ? 'col-long' : '']
      .filter(Boolean).join(' ');
    return h(tagName, { class: cls || null }, inline(deps, txt));
  };
  const wrap = h('div', { class: 'table-wrap' },
    h('table', null,
      h('thead', null, h('tr', null, head.map((c, k) => cell('th', c, aligns[k], k)))),
      h('tbody', null, rows.map((r) => h('tr', null,
        head.map((_, k) => cell('td', k < r.length ? r[k] : '', aligns[k], k)))))));
  if (deps.observeWideBlock) deps.observeWideBlock(wrap);
  return wrap;
}

/**
 * A (possibly nested) list block.
 * @param {MarkdownDeps} deps
 * @param {MarkdownBlock} l
 * @returns {Node}
 */
function listEl(deps, l) {
  return h(l.ordered ? 'ol' : 'ul', l.ordered && (l.start || 0) > 1 ? { start: l.start } : null,
    (l.items || []).map((it) => h('li', null, inline(deps, it.text), (it.children || []).map((c) => listEl(deps, c)))));
}

/**
 * One parsed block as nodes.
 * @param {MarkdownDeps} deps
 * @param {MarkdownBlock} b
 * @returns {Node}
 */
function blockEl(deps, b) {
  switch (b.type) {
    case 'heading': return h('h' + b.level, null, inline(deps, b.text || ''));
    case 'hr': return h('hr');
    case 'table': return tableEl(deps, b);
    case 'quote': return h('blockquote', { class: 'md-quote' }, (b.children || []).map((c) => blockEl(deps, c)));
    case 'list': return listEl(deps, b);
    default: return h('p', null, inline(deps, b.text || ''));
  }
}

/**
 * The code-like block of a fenced chunk: a Mermaid block, a code block, or a math block.
 * @param {{ language: string, content: string }} chunk
 * @param {MarkdownDeps} deps
 * @returns {Node | null}
 */
function fencedEl(chunk, deps) {
  const { language: langTag, content } = chunk;
  if (langTag === 'math') {
    const el = content.trim()
      ? (deps.mathEl(content, true) || deps.waitingInMaths(content, true)) : null;
    return el || h('pre', null, h('code', { text: content }));
  }
  if (langTag === 'mermaid') {
    return content.trim()
      ? h('div', { class: 'mermaid-block', dataset: { mcode: content } },
        h('pre', null, h('code', { text: content })))
      : h('pre', null, h('code', { text: content }));
  }
  return h('div', { class: 'code-block' }, h('pre', null, h('code', { text: content })),
    copyButton(() => content, tp('msg.copy_block')));
}

/**
 * Agent text -> nodes: paragraphs, `#` headings, bulleted and numbered lists, ```code```
 * blocks (including ```math``` and ```mermaid```), tables, $$...$$ blocks, `code`, **bold**,
 * [text](url) links, ![alt](url) images over http(s) and inline $maths$.
 * @param {MarkdownDeps} deps
 * @param {string | null | undefined} text absent text renders as nothing
 * @returns {Node[]}
 */
function renderText(deps, text) {
  /** @type {Node[]} */
  const out = [];
  for (const chunk of parseMarkdownChunks(text)) {
    if (chunk.type === 'blocks') {
      for (const b of parseBlocks(chunk.lines || [])) out.push(blockEl(deps, b));
      continue;
    }
    if (chunk.type === 'math') {
      const content = chunk.content || '';
      out.push(deps.mathEl(content, true) || deps.waitingInMaths(content, true)
        || h('pre', null, h('code', { text: content })));
      continue;
    }
    const el = fencedEl({ language: chunk.language || '', content: chunk.content || '' }, deps);
    if (el) out.push(el);
  }
  return out;
}

/**
 * Builds the Markdown and Odea-reference rendering functions bound to a `messages.js`
 * instance's refs store, KaTeX callbacks, and wide-block ResizeObserver.
 * @param {MarkdownDeps} deps
 */
export function createMarkdownEngine(deps) {
  return {
    /** @param {string | null | undefined} text @returns {Node[]} */
    renderText: (text) => renderText(deps, text),
    /**
     * Inline Markdown only (bold, italic, code, links, images, $maths$): the caption of a block,
     * a one-line text without block structure.
     * @param {unknown} text
     */
    renderInline: (text) => inline(deps, String(text || '')),
    /** @param {string} text @param {boolean} [withoutLink] */
    refNodes: (text, withoutLink) => refNodes(deps, text, withoutLink),
    /** Plain readable text with resolved Odea references expanded to their labels (for aria-label, title). @param {unknown} text */
    refPlainText: (text) => renderRefText(text, deps.resolvedRefs),
  };
}
