
import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const chemin = fileURLToPath(new URL(
  '../../../web/js/threads/download-pure.js', import.meta.url));
const { markdownFileName } = await import(chemin);

test('simple title: spaces become hyphens, .md extension', () => {
  assert.equal(markdownFileName('Plan de reprise', 5), 'Plan-de-reprise.md');
});

test('accents preserved, path and control characters stripped', () => {
  assert.equal(markdownFileName('Bilan été: a/b\\c*?"<>|\n', 5), 'Bilan-été-a-b-c.md');
});

test('empty title or no safe character: falls back to document-<id>', () => {
  assert.equal(markdownFileName('', 42), 'document-42.md');
  assert.equal(markdownFileName('///', 42), 'document-42.md');
  assert.equal(markdownFileName(null, 42), 'document-42.md');
});

test('length capped at 80 characters before .md, no trailing hyphen', () => {
  const n = markdownFileName('mot '.repeat(60), 1);
  assert.ok(n.endsWith('.md'));
  assert.ok(n.length <= 83);
  assert.ok(!n.endsWith('-.md'));
});

test('leading dot stripped (no hidden file), existing .md not doubled', () => {
  assert.equal(markdownFileName('..secret', 1), 'secret.md');
  assert.equal(markdownFileName('notes.md', 1), 'notes.md');
});
