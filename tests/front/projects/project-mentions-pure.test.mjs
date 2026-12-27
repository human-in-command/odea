import { test } from 'node:test';
import assert from 'node:assert/strict';
import { buildProjectMentioner, mentionEntries } from '../../../web/js/projects/project-mentions-pure.js';

const ODEA = { key: 'odea', names: ['Odea', 'odea'] };
const ODEA_WEB = { key: 'odea-web', names: ['Odea Web', 'odea-web'] };
const ACME = { key: 'acme-tools', names: ['Acme Tools', 'acme-tools'] };

/** @param {string} text @param {import('../../../web/js/projects/project-mentions-pure.js').MentionEntry[]} entries */
function mentioned(text, entries = [ODEA]) {
  return buildProjectMentioner(entries)(text).filter((p) => p.key !== null).map((p) => [p.text, p.key]);
}

test('a whole-word name is a mention, whatever its case', () => {
  assert.deepEqual(mentioned('Voir ODEA maintenant'), [['ODEA', 'odea']]);
  assert.deepEqual(mentioned('odea'), [['odea', 'odea']]);
});

test('a trailing period or comma still ends the name', () => {
  assert.deepEqual(mentioned('Le projet odea.'), [['odea', 'odea']]);
  assert.deepEqual(mentioned('odea, puis autre chose'), [['odea', 'odea']]);
});

test('a name inside a longer word is not a mention', () => {
  assert.deepEqual(mentioned('odeas et xodea et odea_x et odea2'), []);
});

test('paths, addresses and file names are not mentions', () => {
  assert.deepEqual(mentioned('dans web/odea et odea/web'), []);
  assert.deepEqual(mentioned('user@odea et ~/odea'), []);
  assert.deepEqual(mentioned('odea.fr et sous.odea.x'), []);
  assert.deepEqual(mentioned('odea:8080 et odea-web'), []);
  assert.deepEqual(mentioned('https://odea/x'), []);
});

test('the longer of two nested names wins where both start at the same word', () => {
  const pieces = buildProjectMentioner([ODEA, ODEA_WEB])('odea web et odea-web et odea');
  assert.deepEqual(pieces.filter((p) => p.key !== null).map((p) => [p.text, p.key]), [
    ['odea web', 'odea-web'],
    ['odea-web', 'odea-web'],
    ['odea', 'odea'],
  ]);
});

test('a display name that differs from its slug is matched too', () => {
  assert.deepEqual(mentioned('Acme Tools prêt', [ACME]), [['Acme Tools', 'acme-tools']]);
  assert.deepEqual(mentioned('acme-tools prêt', [ACME]), [['acme-tools', 'acme-tools']]);
});

test('regular expression characters in a name are taken literally', () => {
  const entry = { key: 'c-plus', names: ['C++ Tools', 'c-plus'] };
  assert.deepEqual(mentioned('C++ Tools ok', [entry]), [['C++ Tools', 'c-plus']]);
  assert.deepEqual(mentioned('Cxx Tools ok', [entry]), []);
});

test('a name shorter than two characters is never a mention', () => {
  assert.deepEqual(mentioned('a b c', [{ key: 'a', names: ['a'] }]), []);
});

test('an empty catalog returns the text as one plain piece', () => {
  assert.deepEqual(buildProjectMentioner([])('odea'), [{ text: 'odea', key: null }]);
});

test('the pieces always rebuild the original text', () => {
  const text = 'Dans odea-web, ODEA et acme tools; odea/x. Fin';
  const pieces = buildProjectMentioner([ODEA, ODEA_WEB, ACME])(text);
  assert.equal(pieces.map((p) => p.text).join(''), text);
});

test('mentionEntries keeps only projects with a key and lists name and slug', () => {
  assert.deepEqual(
    mentionEntries([
      { color_key: 'odea', display_name: 'Odea' },
      { color_key: '', display_name: 'Sans clé' },
    ]),
    [{ key: 'odea', names: ['Odea', 'odea'], capitalNames: [] }],
  );
});

test('a full name, path included, is matched whatever its case', () => {
  const lien = mentionEntries([{ color_key: 'lien', display_name: 'perso/lien' }]);
  assert.deepEqual(mentioned('PERSO/LIEN ok', lien), [['PERSO/LIEN', 'lien']]);
  assert.deepEqual(mentioned('perso/lien ok', lien), [['perso/lien', 'lien']]);
});

test('a short name taken from a display path is matched only with a capital', () => {
  const cartes = mentionEntries([{ color_key: 'cartes', display_name: 'perso/gamedev/cartes' }]);
  assert.deepEqual(mentioned('Cartes ok', cartes), [['Cartes', 'cartes']]);
  assert.deepEqual(mentioned('cartes et lien', cartes), []);
  const nexus = mentionEntries([{ color_key: 'nexus', display_name: 'perso/nexus' }]);
  assert.deepEqual(mentioned('Nexus oui', nexus), [['Nexus', 'nexus']]);
});

test('a display name without a path keeps matching in any case', () => {
  const lien = mentionEntries([{ color_key: 'lien', display_name: 'Lien' }]);
  assert.deepEqual(mentioned('lien LIEN Lien', lien), [['lien', 'lien'], ['LIEN', 'lien'], ['Lien', 'lien']]);
});

test('a name with a dash or underscore matches in any case, and spaced when each word is capitalised', () => {
  const notes = mentionEntries([{ color_key: 'acme-notes', display_name: 'demo/acme_notes' }]);
  assert.deepEqual(
    mentioned('acme_notes ACME_NOTES Acme Notes acme notes', notes),
    [
      ['acme_notes', 'acme-notes'],
      ['ACME_NOTES', 'acme-notes'],
      ['Acme Notes', 'acme-notes'],
    ],
  );
});
