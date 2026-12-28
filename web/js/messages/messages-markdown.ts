
import { copyButton, h } from '../core/core.ts';
import { tp } from '../i18n/i18n-pure.js';
import { parseBlocks, parseMarkdownChunks } from '../composer/markdown-pure.js';
import { innerPath } from '../core/paths-pure.ts';
import { renderRefText, resolveInlineCodeRef, splitRefs } from '../core/refs-pure.ts';
import { linkUrl, splitAutolinks } from './markdown-autolink-pure.ts';

export type MarkdownBlock = import('../composer/markdown-pure.js').MarkdownBlock;
export type RefSegment = import('../core/refs-pure.ts').RefSegment;
export type RefsStore = ReturnType<typeof import('../core/refs-pure.ts').createRefsStore>;

export type NodeList = Array<Node | NodeList>;

export type MarkdownDeps = {
  resolvedRefs: RefsStore,
  mathEl: (content: string, display: boolean) => Node | null,
  waitingInMaths: (content: string, display: boolean) => HTMLElement,
  observeWideBlock: ((el: Element) => void) | null
};

const SCHEMA_IMAGE = /^https?:\/\//i;

function validMathPair(s: string, content: string, open: number, afterClose: number) {
  if (!content) return false;
  if (/\s/.test(content[0]) || /\s/.test(content[content.length - 1])) return false;
  if (s[open - 1] === '$' || s[afterClose] === '$') return false;
  if (afterClose < s.length && /[0-9]/.test(s[afterClose])) return false;
  return true;
}

function urlImage(raw: string): string | null {
  if (!SCHEMA_IMAGE.test(raw)) return null;
  let u;
  try { u = new URL(raw); } catch (e) { return null; }
  return ['http:', 'https:'].includes(u.protocol) ? u.href : null;
}

function refLinkEl(seg: RefSegment) {
  const attrs: Record<string, string> = { class: 'ref-link', href: seg.ref?.path ?? '', text: seg.text };
  if (seg.ref && seg.ref.title && seg.ref.title !== seg.text) attrs.title = seg.ref.title;
  return h('a', attrs);
}

function refNodes(deps: MarkdownDeps, text: string, withoutLink?: boolean): Node[] {
  const out: Node[] = [];
  const origin = globalThis.location?.origin;
  for (const seg of splitRefs(text, deps.resolvedRefs)) {
    if (seg.ref && !withoutLink) {
      out.push(refLinkEl(seg));
    } else if (!withoutLink) {
      for (const part of splitAutolinks(seg.text, origin)) {
        if (part.link) {
          out.push(h('a', {
            href: part.link.href,
            target: part.link.internal ? null : '_blank',
            rel: 'noopener noreferrer',
            text: part.text,
          }));
        } else {
          out.push(document.createTextNode(part.text));
        }
      }
    } else {
      out.push(document.createTextNode(seg.text));
    }
  }
  return out;
}

function lines(deps: MarkdownDeps, s: string, withoutLink?: boolean): NodeList {
  const out: NodeList = [];
  s.split('\n').forEach((l, i) => { if (i) out.push(h('br')); out.push(...refNodes(deps, l, withoutLink)); });
  return out;
}

function inline(deps: MarkdownDeps, s: string, withoutLink?: boolean): NodeList {
  const nodes: NodeList = [];
  // Bold before italic so **x** is not split; italic uses * only so snake_case stays intact.
  const re = /(`[^`]+`|\*\*(?:[^*`]|`[^`]*`|`(?![^`]*`))+\*\*|\*(?:[^*`]|`[^`]*`|`(?![^`]*`))+\*|\$[^$]+\$|!?\[[^[\]]+\]\((?:[^()\s]|\([^()\s]*\))+\))/g;
  let last = 0, m;
  while ((m = re.exec(s))) {
    const tok = m[0];
    let node: Node | null = null;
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
      // Keep in-app links in the same window; _blank would open a second PWA window.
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

// .table-wrap scrolls horizontally on mobile instead of widening the page.
function tableEl(deps: MarkdownDeps, t: MarkdownBlock) {
  const head = t.head || [];
  const rows = t.rows || [];
  const aligns = t.aligns || [];
  const long = head.map((_, k) => rows.some((r) => (r[k] || '').length > 40));
  const cell = (tagName: string, txt: string, a: string | undefined, k: number) => {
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

function listEl(deps: MarkdownDeps, l: MarkdownBlock): Node {
  return h(l.ordered ? 'ol' : 'ul', l.ordered && (l.start || 0) > 1 ? { start: l.start } : null,
    (l.items || []).map((it) => h('li', null, inline(deps, it.text), (it.children || []).map((c) => listEl(deps, c)))));
}

function blockEl(deps: MarkdownDeps, b: MarkdownBlock): Node {
  switch (b.type) {
    case 'heading': return h('h' + b.level, null, inline(deps, b.text || ''));
    case 'hr': return h('hr');
    case 'table': return tableEl(deps, b);
    case 'quote': return h('blockquote', { class: 'md-quote' }, (b.children || []).map((c) => blockEl(deps, c)));
    case 'list': return listEl(deps, b);
    default: return h('p', null, inline(deps, b.text || ''));
  }
}

function fencedEl(chunk: { language: string, content: string }, deps: MarkdownDeps): Node | null {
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

function renderText(deps: MarkdownDeps, text: string | null | undefined): Node[] {
  const out: Node[] = [];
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

export function createMarkdownEngine(deps: MarkdownDeps) {
  return {
    renderText: (text: string | null | undefined): Node[] => renderText(deps, text),
    renderInline: (text: unknown) => inline(deps, String(text || '')),
    refNodes: (text: string, withoutLink?: boolean) => refNodes(deps, text, withoutLink),
    /** Plain text. */
    refPlainText: (text: unknown) => renderRefText(text, deps.resolvedRefs),
  };
}
