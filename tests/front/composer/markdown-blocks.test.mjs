
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const dossier = '../../../web/js/composer/';
const M = await import(fileURLToPath(new URL(dossier + 'markdown-pure.ts', import.meta.url)));

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`FAIL: ${nom}\n  ${e.message}`); }
}
const A = (texte) => M.parseBlocks(texte.split('\n'));
const p = (text) => ({ type: 'para', text });

cas('single-line quote', () => {
  assert.deepEqual(A('> bonjour'), [{ type: 'quote', children: [p('bonjour')] }]);
});

cas('multi-line quote: single quote, single paragraph, without ">"', () => {
  assert.deepEqual(A('> première ligne\n> deuxième ligne\n> troisième'),
    [{ type: 'quote', children: [p('première ligne\ndeuxième ligne\ntroisième')] }]);
});

cas('">" without space and indentation up to three spaces', () => {
  assert.deepEqual(A('>collé\n   > indenté'),
    [{ type: 'quote', children: [p('collé\nindenté')] }]);
});

cas('empty ">" line: separates two paragraphs inside a quote', () => {
  assert.deepEqual(A('> un\n>\n> deux'),
    [{ type: 'quote', children: [p('un'), p('deux')] }]);
});

cas('nested quote "> >"', () => {
  assert.deepEqual(A('> externe\n> > interne\n> > suite'),
    [{ type: 'quote', children: [p('externe'), { type: 'quote', children: [p('interne\nsuite')] }] }]);
});

cas('quote containing a list and a heading', () => {
  assert.deepEqual(A('> ## Titre\n> - a\n> - b'),
    [{ type: 'quote', children: [
      { type: 'heading', level: 2, text: 'Titre' },
      { type: 'list', ordered: false, start: 1, items: [
        { text: 'a', children: [] }, { text: 'b', children: [] }] }] }]);
});

cas('lazy continuation: a line without ">" after a quote line extends it', () => {
  assert.deepEqual(A('> début\nsuite'), [{ type: 'quote', children: [p('début\nsuite')] }]);
});

cas('blank line: quote closes, next paragraph is separate', () => {
  assert.deepEqual(A('> cité\n\nnormal'), [{ type: 'quote', children: [p('cité')] }, p('normal')]);
});

cas('a heading, separator, or bullet after a quote closes it', () => {
  assert.deepEqual(A('> cité\n# T'), [{ type: 'quote', children: [p('cité')] }, { type: 'heading', level: 1, text: 'T' }]);
  assert.deepEqual(A('> cité\n---'), [{ type: 'quote', children: [p('cité')] }, { type: 'hr' }]);
  assert.deepEqual(A('> cité\n- puce'),
    [{ type: 'quote', children: [p('cité')] },
      { type: 'list', ordered: false, start: 1, items: [{ text: 'puce', children: [] }] }]);
});

cas('paragraph then quote without blank line: paragraph is interrupted', () => {
  assert.deepEqual(A('avant\n> cité'), [p('avant'), { type: 'quote', children: [p('cité')] }]);
});

cas('">" in the middle of a line is not a quote', () => {
  assert.deepEqual(A('a > b'), [p('a > b')]);
});

cas('simple bullet list', () => {
  assert.deepEqual(A('- a\n- b\n* c'),
    [{ type: 'list', ordered: false, start: 1, items: [
      { text: 'a', children: [] }, { text: 'b', children: [] }, { text: 'c', children: [] }] }]);
});

cas('numbered list not starting at 1 keeps its start index', () => {
  assert.deepEqual(A('3. a\n4. b'),
    [{ type: 'list', ordered: true, start: 3, items: [
      { text: 'a', children: [] }, { text: 'b', children: [] }] }]);
});

cas('list item text wrapped onto next line: single item', () => {
  assert.deepEqual(A('1. premier élément qui\ncontinue ici\n2. deuxième'),
    [{ type: 'list', ordered: true, start: 1, items: [
      { text: 'premier élément qui continue ici', children: [] },
      { text: 'deuxième', children: [] }] }]);
});

cas('indented continuation of an item, bullet or numbered', () => {
  assert.deepEqual(A('- une puce\n  qui continue\n  encore\n- autre'),
    [{ type: 'list', ordered: false, start: 1, items: [
      { text: 'une puce qui continue encore', children: [] }, { text: 'autre', children: [] }] }]);
});

cas('continuation after a nested list: extends the last item', () => {
  assert.deepEqual(A('- a\n  - b\n  suite de b'),
    [{ type: 'list', ordered: false, start: 1, items: [
      { text: 'a', children: [{ type: 'list', ordered: false, start: 1, items: [
        { text: 'b suite de b', children: [] }] }] }] }]);
});

cas('nested lists by indentation', () => {
  assert.deepEqual(A('- a\n  - b\n- c'),
    [{ type: 'list', ordered: false, start: 1, items: [
      { text: 'a', children: [{ type: 'list', ordered: false, start: 1, items: [
        { text: 'b', children: [] }] }] },
      { text: 'c', children: [] }] }]);
});

cas('bullets then numbers at the same level: two sibling lists', () => {
  const r = A('- a\n1. b');
  assert.equal(r.length, 2);
  assert.equal(r[0].ordered, false);
  assert.equal(r[1].ordered, true);
});

cas('a list survives a blank line between two items', () => {
  assert.deepEqual(A('- a\n\n- b'),
    [{ type: 'list', ordered: false, start: 1, items: [
      { text: 'a', children: [] }, { text: 'b', children: [] }] }]);
});

cas('blank line then non-item text: list closes, separate paragraph', () => {
  assert.deepEqual(A('- a\n\ntexte'),
    [{ type: 'list', ordered: false, start: 1, items: [{ text: 'a', children: [] }] }, p('texte')]);
});

cas('a heading, separator, quote, or table interrupts the item', () => {
  assert.deepEqual(A('- a\n## T').map((b) => b.type), ['list', 'heading']);
  assert.deepEqual(A('- a\n---').map((b) => b.type), ['list', 'hr']);
  assert.deepEqual(A('- a\n> q').map((b) => b.type), ['list', 'quote']);
  assert.deepEqual(A('- a\n| x | y |\n|---|---|\n| 1 | 2 |').map((b) => b.type), ['list', 'table']);
});

cas('`**bold**` at start of line after an item: continuation, not a bullet', () => {
  assert.deepEqual(A('- a\n**gras** suite'),
    [{ type: 'list', ordered: false, start: 1, items: [{ text: 'a **gras** suite', children: [] }] }]);
});

cas('paragraph lines joined into one', () => {
  assert.deepEqual(A('une ligne\nla suite\n\nautre'), [p('une ligne la suite'), p('autre')]);
});

cas('headings 1 to 3; #35 and #### are not headings', () => {
  assert.deepEqual(A('# a\n## b\n### c'), [
    { type: 'heading', level: 1, text: 'a' }, { type: 'heading', level: 2, text: 'b' },
    { type: 'heading', level: 3, text: 'c' }]);
  assert.deepEqual(A('#35'), [p('#35')]);
  assert.deepEqual(A('#### x'), [p('#### x')]);
});

cas('separators --- *** ___ and "* * *" (not a bullet)', () => {
  for (const s of ['---', '***', '___', '* * *', '- - -']) assert.deepEqual(A(s), [{ type: 'hr' }], s);
});

cas('GFM table: header, alignments, rows; separated from following paragraph', () => {
  assert.deepEqual(A('| a | b |\n|:--|--:|\n| 1 | 2 |\n\nfin'), [
    { type: 'table', head: ['a', 'b'], aligns: ['l', 'r'], rows: [['1', '2']] }, p('fin')]);
});

cas('cell with escaped \\|', () => {
  const t = A('| a |\n|---|\n| x\\|y |')[0];
  assert.deepEqual(t.rows, [['x|y']]);
});

cas('empty text and blank lines: nothing', () => {
  assert.deepEqual(A(''), []);
  assert.deepEqual(A('\n\n'), []);
});

const chunks = (texte) => M.parseMarkdownChunks(texte);
const fence = (language, content) => ({ type: 'fence', language, content });

cas('block opened with four backticks is closed only by four or more', () => {
  assert.deepEqual(chunks('````md\nbefore\n```js\nx\n```\nafter\n````\nthen **bold**'),
    [fence('md', 'before\n```js\nx\n```\nafter'), { type: 'blocks', lines: ['then **bold**'] }]);
});

cas('closing fence may be longer than the opening one', () => {
  assert.deepEqual(chunks('```js\nx\n`````'), [fence('js', 'x')]);
});

cas('backtick line followed by text does not open a block', () => {
  assert.deepEqual(chunks('```js``` and some text'), [{ type: 'blocks', lines: ['```js``` and some text'] }]);
});

cas('tilde block is closed only by tildes', () => {
  assert.deepEqual(chunks('~~~py\n```\nx\n~~~\nafter'),
    [fence('py', '```\nx'), { type: 'blocks', lines: ['after'] }]);
});

cas('unclosed block runs to the end', () => {
  assert.deepEqual(chunks('````\nx\n```'), [fence('', 'x\n```')]);
});

console.log(`${n - echecs}/${n} cases`);
if (echecs) throw new Error(`${echecs} failure(s)`);
