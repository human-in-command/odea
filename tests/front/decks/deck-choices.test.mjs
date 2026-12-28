
import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const T = await import(fileURLToPath(new URL('../../../web/js/decks/decks-pure.js', import.meta.url)));

const OUI_NON = [{ key: 'oui', label: 'Oui', resumes: false }, { key: 'non', label: 'Non', resumes: true },
  { key: 'je_ne_sais_pas', label: 'Je ne sais pas', resumes: false }];
const SENT = OUI_NON.map((c) => ({ key: c.key, label: c.label, resume: c.resumes }));
const bloc = (id, status, extra = {}) => ({ id, type: 'text', content: `Bloc ${id}`, status, version: 1, archived: false,
  remarks: [], ...extra });
const BLOCS = [bloc(1, 'oui'), bloc(2, 'non'), bloc(3, 'to_review'), bloc(4, 'oui'), bloc(5, 'je_ne_sais_pas'),
  bloc(6, 'oui', { archived: true })];

test('document choices: those given by the server, none for a read-kind document', () => {
  assert.deepEqual(T.documentChoices({ choices: SENT }).map((c) => c.key), ['oui', 'non', 'je_ne_sais_pas']);
  for (const none of [{}, null, { choices: [] }]) assert.deepEqual(T.documentChoices(none), []);
  // to_review is reserved; duplicate keys do not create two buttons
  assert.deepEqual(T.documentChoices({ choices: [{ key: 'to_review', label: 'x' }, ...SENT, SENT[0]] }).map((c) => c.key),
    ['oui', 'non', 'je_ne_sais_pas']);
});

test('filters follow choices; the three defaults stay plural', () => {
  assert.deepEqual(T.filtersOf(OUI_NON), [['tout', 'Tous'], ['to_review', 'À voir'], ['oui', 'Oui'], ['non', 'Non'],
    ['je_ne_sais_pas', 'Je ne sais pas'], ['captures', 'Fichiers']]);
  assert.deepEqual(T.filtersOf(), [['tout', 'Tous'], ['to_review', 'À voir'], ['kept', 'Retenus'],
    ['to_redo', 'Reprendre'], ['discarded', 'Écartés'], ['captures', 'Fichiers']]);
  // a "Tout" choice does not take the place of the "Tous" filter
  assert.equal(T.filterId('tout'), 'ch_tout');
  const tout = [{ key: 'tout', label: 'Tout' }, { key: 'rien', label: 'Rien' }];
  assert.deepEqual(T.filteredView([bloc(1, 'tout'), bloc(2, 'rien')], 'ch_tout', tout).cards.map((b) => b.id), [1]);
  assert.equal(T.accounts([bloc(1, 'tout'), bloc(2, 'rien')], tout).tout, 2);
});

test('panels with different choices: only filters that match something keep their button', () => {
  const f = ['a', 'b', 'c', 'd', 'e'].map((k) => [k, k.toUpperCase()]);
  const tous = [['tout', 'Tous'], ['to_review', 'À voir'], ...f, ['captures', 'Fichiers']];
  const shown = (counts, courant) => T.usefulFilters(tous, counts, courant).map(([k]) => k);
  assert.deepEqual(shown({ a: 0, b: 2 }, 'tout'), ['tout', 'to_review', 'b', 'captures']);
  assert.deepEqual(shown({ a: 0, b: 2 }, 'd'), ['tout', 'to_review', 'b', 'd', 'captures']);
  // four choices at most: each keeps its button, even at zero
  assert.equal(T.usefulFilters(T.filtersOf(OUI_NON), {}, 'tout').length, 6);
});

test('filter, counts, and summary of a Yes / No / I do not know document', () => {
  const ids = (f) => T.filteredView(BLOCS, f, OUI_NON).cards.map((b) => b.id);
  assert.deepEqual(ids('oui'), [1, 4]);
  assert.deepEqual(ids('to_review'), [3]);
  assert.deepEqual(ids('kept'), [1, 2, 3, 4, 5, 6]);
  assert.deepEqual(T.accounts(BLOCS, OUI_NON), { tout: 5, to_review: 1, captures: 0, oui: 2, non: 1, je_ne_sais_pas: 1 });
  const b = T.summary(BLOCS, OUI_NON);
  assert.equal(b.decided, 4);
  assert.deepEqual(b.parts.map((p) => [p.status, p.pct, p.cssClass]), [['oui', 40, 'st-neutre ch-1'], ['non', 20, 'st-neutre ch-2'],
    ['je_ne_sais_pas', 20, 'st-neutre ch-3'], ['commente', 0, 'st-commente']]);
  // a status outside the choices counts as decided, without a counter
  assert.equal(T.summary([bloc(1, 'kept')], OUI_NON).decided, 1);
});

test('without choices, default counts and summary', () => {
  const v = [bloc(1, 'kept'), bloc(2, 'to_review'), bloc(3, 'discarded')];
  assert.deepEqual(T.accounts(v), { tout: 3, to_review: 1, kept: 1, discarded: 1, to_redo: 0, captures: 0 });
  assert.deepEqual(T.summary(v).parts.map((p) => p.cssClass), ['st-kept', 'st-to_redo', 'st-discarded', 'st-commente']);
});

test('shortcuts: 1 to 6 in choice order, R F E for defaults', () => {
  assert.deepEqual(T.keyStroke('1', OUI_NON), { status: 'oui' });
  assert.deepEqual(T.keyStroke('3', OUI_NON), { status: 'je_ne_sais_pas' });
  assert.equal(T.keyStroke('4', OUI_NON), null);
  assert.equal(T.keyStroke('r', OUI_NON), null);
  assert.equal(T.keyStroke('e', OUI_NON), null);
  assert.deepEqual(T.keyStroke('j', OUI_NON), { move: 1 });
  assert.deepEqual(T.keyStroke('1'), { status: 'kept' });
  assert.deepEqual(T.keyStroke('2'), { status: 'to_redo' });
  assert.deepEqual(T.keyStroke('R'), { status: 'kept' });
  assert.deepEqual(OUI_NON.map((c, i) => T.choiceShortcut(c, i)), ['1', '2', '3']);
  assert.deepEqual(T.DEFAULT_CHOICE.map((c, i) => T.choiceShortcut(c, i)), ['R', 'F', 'E']);
});

test('labels: agent choice as-is, neutral color; the three defaults keep theirs', () => {
  assert.equal(T.statusLabel('je_ne_sais_pas', OUI_NON), 'Je ne sais pas');
  assert.equal(T.statusLabel('to_review', OUI_NON), 'À voir');
  assert.equal(T.statusLabel('kept', OUI_NON), 'Garder');
  assert.deepEqual(T.blockSign(bloc(1, 'non'), OUI_NON), { key: 'neutre', label: 'Non' });
  assert.deepEqual(T.blockSign(bloc(1, 'kept')), { key: 'kept', label: 'Garder' });
  assert.equal(T.blockSign(bloc(1, 'to_review'), OUI_NON), null);
  assert.equal(T.statusClass('oui'), 'neutre');
  assert.equal(T.statusClass('discarded'), 'discarded');
  assert.equal(T.accountLabel('oui', 2, OUI_NON), '2 Oui');
  assert.equal(T.accountLabel('kept', 2, OUI_NON), '2 retenus');
  const c = T.conflict({ status: 409, body: { error: 'stale_version', block: bloc(1, 'je_ne_sais_pas') } }, null, OUI_NON);
  assert.match(c.message, /« je ne sais pas »/);
  assert.equal(T.filterBanner('oui', 0, 4, T.filtersOf(OUI_NON)).text, 'Aucun panneau « Oui » : le filtre « Oui » masque les 4 panneaux du document.');
});

test('end of stack with agent choices', () => {
  assert.equal(T.stackBottom([bloc(1, 'oui'), bloc(2, 'to_review')], new Set([2]), OUI_NON).subtitle, '1 panneau tranché sur 2 · 1 à voir.');
});

test('choice keys that are stored status names take the name blocks carry', () => {
  // the server sends the default choices with their stored keys, and block statuses translated
  const stored = [{ key: 'kept', label: 'Garder', resume: false, default: true },
    { key: 'to_redo', label: 'Reprendre', resume: true, default: true },
    { key: 'discarded', label: 'Écarter', resume: false, default: true }];
  const ch = T.documentChoices({ choices: stored });
  assert.deepEqual(ch.map((c) => c.key), ['kept', 'to_redo', 'discarded']);
  assert.deepEqual(ch.map((c) => c.label), ['Garder', 'Reprendre', 'Écarter']);
  const blocks = [bloc(1, 'kept'), bloc(2, 'discarded'), bloc(3, 'to_review')];
  const s = T.summary(blocks, ch);
  assert.equal(s.decided, 2);
  assert.equal(s.counts.kept, 1);
  assert.equal(s.counts.discarded, 1);
  assert.equal(T.statusLabel('kept', ch), 'Garder');
  const mixed = T.documentChoices({ choices: [stored[0], { key: 'pas_assez', label: 'Pas assez', resume: true }, stored[2]] });
  assert.deepEqual(mixed.map((c) => c.key), ['kept', 'pas_assez', 'discarded']);
});

test('only the choices the server marks as defaults are translated; an author label is shown as written', () => {
  const authored = T.documentChoices({ choices: [
    { key: 'garder', label: 'Garder', resume: false, default: false },
    { key: 'kept', label: 'Keep it', resume: false, default: false },
    { key: 'a_refaire', label: 'À refaire', resume: true, default: false },
  ] });
  assert.deepEqual(authored.map((c) => c.key), ['garder', 'kept', 'to_redo']);
  assert.deepEqual(authored.map((c) => c.label), ['Garder', 'Keep it', 'À refaire']);
  assert.equal(T.documentChoices({ choices: [{ key: 'retenu', label: 'Retenu', resume: false }] })[0].label, 'Retenu');
});

test('a set mixing default and agent choices keeps digit shortcuts', () => {
  const mixed = [{ key: 'kept', label: 'Retenu' }, { key: 'pas_assez', label: 'Pas assez' }, { key: 'discarded', label: 'Écarté' }];
  assert.deepEqual(mixed.map((c, i) => T.choiceShortcut(c, i, mixed)), ['1', '2', '3']);
  assert.deepEqual(T.DEFAULT_CHOICE.map((c, i) => T.choiceShortcut(c, i, T.DEFAULT_CHOICE)), ['R', 'F', 'E']);
  assert.equal(T.choiceShortcut(T.DEFAULT_CHOICE[0], 0), 'R');
});
