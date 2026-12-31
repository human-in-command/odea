
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const chemin = fileURLToPath(new URL(
  '../../../web/js/for-you/for-you-pure.ts', import.meta.url));
const P = await import(chemin);

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`FAILED: ${nom}\n  ${e.message}`); }
}

cas('a short first line followed by a body becomes the title', () => {
  const t = P.questionTitle('Terminer les sessions ?\n\n**Le problème** : quatre mécanismes.');
  assert.equal(t.title, 'Terminer les sessions ?');
  assert.equal(t.body, '**Le problème** : quatre mécanismes.');
});

cas('a single-line question: title only, empty body', () => {
  assert.deepEqual(P.questionTitle('  Comment j’enrôle le P52 ?  '), { title: 'Comment j’enrôle le P52 ?', body: '' });
});

cas('the title is read as plain text (Markdown heading, bold)', () => {
  assert.equal(P.questionTitle('## **Partage** : que vois-tu ?\nla suite').title, 'Partage : que vois-tu ?');
});

cas('a first line that is too long stays in the body', () => {
  const long = 'x'.repeat(P.TITLE_MAX + 1);
  assert.deepEqual(P.questionTitle(`${long}\nsuite`), { title: null, body: `${long}\nsuite` });
});

cas('a structural line does not make a title', () => {
  for (const s of ['- un\n- deux', '| a | b |\n|---|---|', '```\ncode\n```', '> citation\nsuite', '1. un\n2. deux']) {
    assert.equal(P.questionTitle(s).title, null, s);
  }
});

cas('empty or missing content', () => {
  assert.deepEqual(P.questionTitle(null), { title: null, body: '' });
});

cas('"choice — impact" splits on the em dash', () => {
  assert.deepEqual(P.splitOption('Oui, tout le plan — Sessions d’abord ; filet de 30 j'),
    { title: 'Oui, tout le plan', detail: 'Sessions d’abord ; filet de 30 j' });
});

cas('the en dash also splits; only the first split counts', () => {
  assert.deepEqual(P.splitOption('Garder – b — c'), { title: 'Garder', detail: 'b — c' });
});

cas('a choice that is only a marker: the impact becomes the label', () => {
  assert.deepEqual(P.splitOption('A — figer = un état : lecture seule'),
    { title: 'figer = un état : lecture seule', detail: null });
  assert.deepEqual(P.splitOption('2) — garder'), { title: 'garder', detail: null });
  assert.deepEqual(P.splitOption('Oui — tout'), { title: 'Oui', detail: 'tout' });
});

cas('without a dash surrounded by spaces, the text alone', () => {
  assert.deepEqual(P.splitOption('Rien ne s’affiche'), { title: 'Rien ne s’affiche', detail: null });
  assert.deepEqual(P.splitOption('Wi-Fi—stable'), { title: 'Wi-Fi—stable', detail: null });
  assert.deepEqual(P.splitOption('Choix — '), { title: 'Choix —', detail: null });
});

// Age is derived from created_at (age_min is no longer sent in the body).
const DEPART = Date.parse('2026-10-20T10:00:00Z');
const q = (id, ageMin) => ({ request_id: id,
  created_at: new Date(DEPART - ageMin * 60000).toISOString() });

cas('a still press is a tap', () => {
  assert.equal(P.classifyGesture(3, -4, 5), 'clic');
});

cas('a clear swipe left: next; swipe right: recommended; upward: nothing', () => {
  assert.equal(P.classifyGesture(-120, 20, 122), 'suiv');
  assert.equal(P.classifyGesture(120, 20, 122), 'reco');
  assert.equal(P.classifyGesture(10, -140, 141), 'rien');
});

cas('a short swipe below 104 px is neither gesture nor tap', () => {
  assert.equal(P.classifyGesture(-40, 0, 40), 'rien');
  assert.equal(P.classifyGesture(-80, 0, 80), 'rien');
  assert.equal(P.classifyGesture(80, 0, 80), 'rien');
  assert.equal(P.classifyGesture(-103, 0, 103), 'rien');
  assert.equal(P.classifyGesture(103, 0, 103), 'rien');
  assert.equal(P.classifyGesture(0, 120, 120), 'rien');
});

cas('a finger that slid then returned is not a tap', () => {
  assert.equal(P.classifyGesture(1, 1, 60), 'rien');
});

cas('initials', () => {
  assert.equal(P.initials('Expert Odea'), 'EO');
  assert.equal(P.initials('demo-ops · jaket'), 'DO');
  assert.equal(P.initials('mabor'), 'MA');
  assert.equal(P.initials('Écrivain'), 'ÉC');
  assert.equal(P.initials(''), '?');
});

cas('isQuestionParagraph detects concise trailing question paragraphs', () => {
  assert.equal(P.isQuestionParagraph('Quel nom unique préfères-tu pour cet objet ?'), true);
  assert.equal(P.isQuestionParagraph('Choose an option?'), true);
  assert.equal(P.isQuestionParagraph('Plain explanation without a question mark.'), false);
  assert.equal(P.isQuestionParagraph(`${'x'.repeat(P.QUESTION_LINE_MAX + 1)}?`), false);
});

console.log(`${n - echecs}/${n} cas passent`);
if (echecs) throw new Error(`${echecs} failure(s)`);
