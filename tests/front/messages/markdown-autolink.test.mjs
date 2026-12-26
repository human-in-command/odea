import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const A = await import(fileURLToPath(new URL('../../../web/js/messages/markdown-autolink-pure.js', import.meta.url)));
const R = await import(fileURLToPath(new URL('../../../web/js/core/refs-pure.js', import.meta.url)));

test('linkUrl validates http(s) and mailto schemes and rejects unsafe or malformed URLs', () => {
  assert.equal(A.linkUrl('https://example.com'), 'https://example.com/');
  assert.equal(A.linkUrl('http://example.com/a?b=1#c'), 'http://example.com/a?b=1#c');
  assert.equal(A.linkUrl('HTTPS://EXAMPLE.COM/Path'), 'https://example.com/Path');
  assert.equal(A.linkUrl('mailto:user@example.com'), 'mailto:user@example.com');
  assert.equal(A.linkUrl('javascript:alert(1)'), null);
  assert.equal(A.linkUrl('data:text/html,hi'), null);
  assert.equal(A.linkUrl('ftp://example.com/file'), null);
  assert.equal(A.linkUrl('https://'), null);
  assert.equal(A.linkUrl('/threads/42'), null);
});

test('splitAutolinks converts bare http(s) URLs and preserves surrounding text', () => {
  assert.deepEqual(A.splitAutolinks(''), []);
  assert.deepEqual(A.splitAutolinks('no links here'), [{ text: 'no links here' }]);
  assert.deepEqual(
    A.splitAutolinks('See https://example.com/docs and http://example.org:8080/x?a=1&b=2#top now.'),
    [
      { text: 'See ' },
      { text: 'https://example.com/docs', link: { href: 'https://example.com/docs', internal: false } },
      { text: ' and ' },
      { text: 'http://example.org:8080/x?a=1&b=2#top', link: { href: 'http://example.org:8080/x?a=1&b=2#top', internal: false } },
      { text: ' now.' },
    ],
  );
});

test('splitAutolinks strips trailing punctuation while keeping balanced parentheses and IPv6 brackets', () => {
  const cases = [
    ['See https://example.com.', 'https://example.com', '.'],
    ['Wait, https://example.com, ok?', 'https://example.com', ', ok?'],
    ['Check: https://example.com;', 'https://example.com', ';'],
    ['What: https://example.com:', 'https://example.com', ':'],
    ['Wow https://example.com!', 'https://example.com', '!'],
    ['Really https://example.com?', 'https://example.com', '?'],
    ['More https://example.com...', 'https://example.com', '...'],
    ['Quoted "https://example.com".', 'https://example.com', '".'],
    ["Single 'https://example.com'.", 'https://example.com', "'."],
    ['French «https://example.com».', 'https://example.com', '».'],
    ['Ellipsis https://example.com…', 'https://example.com', '…'],
    ['(see https://example.com)', 'https://example.com', ')'],
    ['[https://example.com]', 'https://example.com', ']'],
    ['<https://example.com>', 'https://example.com', '>'],
    [
      'https://en.wikipedia.org/wiki/Function_(mathematics)',
      'https://en.wikipedia.org/wiki/Function_(mathematics)',
      '',
    ],
    [
      'See https://en.wikipedia.org/wiki/Function_(mathematics).',
      'https://en.wikipedia.org/wiki/Function_(mathematics)',
      '.',
    ],
    [
      '(see https://en.wikipedia.org/wiki/Function_(mathematics)).',
      'https://en.wikipedia.org/wiki/Function_(mathematics)',
      ').',
    ],
    [
      'http://[::1]:8080/status',
      'http://[::1]:8080/status',
      '',
    ],
  ];
  for (const [input, expectedText, expectedTail] of cases) {
    const segs = A.splitAutolinks(input);
    const linked = segs.find((s) => s.link);
    assert.ok(linked, `expected link in ${input}`);
    assert.equal(linked.text, expectedText, `link text mismatch for ${input}`);
    const tail = segs.slice(segs.indexOf(linked) + 1).map((s) => s.text).join('');
    assert.equal(tail, expectedTail, `tail mismatch for ${input}`);
  }
});

test('splitAutolinks ignores alphanumeric-prefixed tokens and bare invalid schemes', () => {
  assert.deepEqual(A.splitAutolinks('foohttps://example.com'), [{ text: 'foohttps://example.com' }]);
  assert.deepEqual(A.splitAutolinks('bar2http://example.com'), [{ text: 'bar2http://example.com' }]);
  assert.deepEqual(A.splitAutolinks('https://'), [{ text: 'https://' }]);
  const prefixed = A.splitAutolinks('url:https://example.com');
  assert.equal(prefixed.length, 2);
  assert.equal(prefixed[0].text, 'url:');
  assert.equal(prefixed[1].link?.href, 'https://example.com/');
});

test('splitAutolinks marks same-origin non-reserved URLs as internal and reserved/external as external', () => {
  const origin = 'https://odea.example';
  const segs = A.splitAutolinks(
    'internal https://odea.example/threads/42#m101 api https://odea.example/api/v1/threads ext https://other.example/threads/42',
    origin,
  );
  const links = segs.filter((s) => s.link);
  assert.equal(links.length, 3);
  assert.equal(links[0].link?.internal, true);
  assert.equal(links[1].link?.internal, false);
  assert.equal(links[2].link?.internal, false);
});

class FakeNode {
  constructor(nodeType, tagName = '') {
    this.nodeType = nodeType;
    this.tagName = tagName;
    this.childNodes = [];
    this.attributes = {};
    this.data = '';
    this.className = '';
  }
  setAttribute(k, v) { this.attributes[k] = String(v); }
  getAttribute(k) { return Object.hasOwn(this.attributes, k) ? this.attributes[k] : null; }
  addEventListener() {}
  appendChild(child) { this.childNodes.push(child); return child; }
  get textContent() { return this.nodeType === 3 ? this.data : this.childNodes.map((c) => c.textContent).join(''); }
  set textContent(v) {
    this.childNodes = [];
    if (v !== null && v !== undefined && v !== '') {
      const t = new FakeNode(3);
      t.data = String(v);
      this.childNodes.push(t);
    }
  }
}

function installFakeDom(origin) {
  const prevDoc = globalThis.document;
  const prevLoc = globalThis.location;
  const prevNode = globalThis.Node;
  globalThis.Node = FakeNode;
  globalThis.document = {
    createElement: (tag) => new FakeNode(1, String(tag).toLowerCase()),
    createTextNode: (text) => {
      const n = new FakeNode(3);
      n.data = String(text);
      return n;
    },
  };
  globalThis.location = { origin };
  return () => {
    globalThis.document = prevDoc;
    globalThis.location = prevLoc;
    globalThis.Node = prevNode;
  };
}

function collectTags(nodes, tag, out = []) {
  for (const n of nodes) {
    if (Array.isArray(n)) { collectTags(n, tag, out); continue; }
    if (n && n.nodeType === 1) {
      if (n.tagName === tag) out.push(n);
      collectTags(n.childNodes, tag, out);
    }
  }
  return out;
}

const ORIGIN = 'https://odea.example';

const { createMarkdownEngine } = await import(
  fileURLToPath(new URL('../../../web/js/messages/messages-markdown.js', import.meta.url))
);

function makeEngine() {
  const refs = R.createRefsStore();
  R.mergeRefs(refs, {
    threads: { 42: { title: 'Test thread' } },
  });
  return createMarkdownEngine({
    resolvedRefs: refs,
    mathEl: (content) => {
      const el = globalThis.document.createElement('span');
      el.className = 'katex-mock';
      el.textContent = content;
      return el;
    },
    waitingInMaths: (content) => {
      const el = globalThis.document.createElement('span');
      el.textContent = content;
      return el;
    },
    observeWideBlock: null,
  });
}

test('createMarkdownEngine autolinks bare URLs in paragraphs, emphasis, headings, quotes, lists, and tables', (t) => {
  t.after(installFakeDom(ORIGIN));
  const md = makeEngine();
  const nodes = md.renderText([
    'Plain https://example.com/a and **https://odea.example/threads/42** and *http://example.org*.',
    '',
    '# Heading https://example.com/h',
    '',
    '> Quote https://example.com/q',
    '',
    '- List https://example.com/l',
    '',
    '| Col |',
    '| --- |',
    '| https://example.com/t |',
  ].join('\n'));

  const anchors = collectTags(nodes, 'a');
  assert.equal(anchors.length, 7);
  assert.equal(anchors[0].getAttribute('href'), 'https://example.com/a');
  assert.equal(anchors[0].getAttribute('target'), '_blank');
  assert.equal(anchors[0].getAttribute('rel'), 'noopener noreferrer');

  assert.equal(anchors[1].getAttribute('href'), 'https://odea.example/threads/42');
  assert.equal(anchors[1].getAttribute('target'), null);
  assert.equal(anchors[1].getAttribute('rel'), 'noopener noreferrer');

  assert.equal(anchors[2].getAttribute('href'), 'http://example.org/');
  assert.equal(anchors[3].getAttribute('href'), 'https://example.com/h');
  assert.equal(anchors[4].getAttribute('href'), 'https://example.com/q');
  assert.equal(anchors[5].getAttribute('href'), 'https://example.com/l');
  assert.equal(anchors[6].getAttribute('href'), 'https://example.com/t');
});

test('createMarkdownEngine never autolinks inside inline code, fenced blocks, math, explicit links, images, or object refs', (t) => {
  t.after(installFakeDom(ORIGIN));
  const md = makeEngine();
  const nodes = md.renderText([
    'Inline `https://example.com/code` and math $https://example.com/math$.',
    '',
    'Explicit [https://example.com/label](https://other.example/dest) and [see https://example.com/inner](https://other.example/dest2).',
    '',
    'Image ![https://example.com/alt](https://example.com/img.png).',
    '',
    'Object ref [[thread:42|https://example.com/reflabel]].',
    '',
    '```',
    'https://example.com/fenced',
    '```',
    '',
    '$$',
    'https://example.com/display-math',
    '$$',
  ].join('\n'));

  const anchors = collectTags(nodes, 'a');
  assert.equal(anchors.length, 3);
  assert.equal(anchors[0].getAttribute('href'), 'https://other.example/dest');
  assert.equal(anchors[0].textContent, 'https://example.com/label');
  assert.equal(anchors[1].getAttribute('href'), 'https://other.example/dest2');
  assert.equal(anchors[1].textContent, 'see https://example.com/inner');
  assert.equal(anchors[2].getAttribute('href'), '/threads/42');
  assert.equal(anchors[2].textContent, 'https://example.com/reflabel');
});
