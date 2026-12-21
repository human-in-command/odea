// Contract tests for rich attachment reader detection/rendering and block version payloads.
// Runs with Node's built-in test runner without DOM or network.

import test from 'node:test';
import assert from 'node:assert/strict';

import {
  attachmentAuthor,
  attachmentName,
  attachmentSize,
} from '../../../web/js/attachments/attachments-pure.js';
import {
  responseVersions,
  versionHasAttachment,
} from '../../../web/js/decks/decks-pure.js';
import { detectAttachmentReader } from '../../../web/js/readers/readers-pure.js';

test('detectAttachmentReader accepts canonical v3 name/size fields across all rich formats', () => {
  const cases = [
    [{ name: 'spec.pdf', type: 'application/pdf', size: 1200 }, 'pdf'],
    [{ name: 'report.docx', type: 'application/zip', size: 4200 }, 'docx'],
    [{ name: 'slides.pptx', type: 'application/zip', size: 8400 }, 'pptx'],
    [{ name: 'budget.xlsx', type: 'application/zip', size: 3100 }, 'tableur'],
    [{ name: 'export.csv', type: 'text/plain', size: 512 }, 'tableur'],
    [{ name: 'notes.odt', type: 'application/zip', size: 2200 }, 'odf'],
    [{ name: 'deck.odp', type: 'application/zip', size: 2800 }, 'odf'],
    [{ name: 'book.epub', type: 'application/zip', size: 9500 }, 'epub'],
    [{ name: 'diagram.svg', type: 'text/plain', size: 900 }, 'svg'],
    [{ name: 'config.json', type: 'text/plain', size: 400 }, 'json'],
    [{ name: 'change.diff', type: 'text/plain', size: 300 }, 'diff'],
    [{ name: 'README.md', type: 'text/plain', size: 600 }, 'markdown'],
    [{ name: 'main.go', type: 'text/plain', size: 700 }, 'code'],
    [{ name: 'archive.zip', content_type: 'application/zip', size_bytes: 1500 }, 'zip'],
  ];
  for (const [att, expectedMode] of cases) {
    const info = detectAttachmentReader(att);
    assert.ok(info, `expected reader for ${att.name}`);
    assert.equal(info.mode, expectedMode, `wrong reader mode for ${att.name}`);
  }
  assert.equal(detectAttachmentReader({ name: 'photo.png', type: 'image/png', size: 100 }), null);
});

test('attachmentName, attachmentSize, and attachmentAuthor resolve canonical fields with legacy fallbacks', () => {
  assert.equal(attachmentName({ name: 'v3.pdf', nom: 'v2.pdf' }), 'v3.pdf');
  assert.equal(attachmentName({ nom: 'legacy.pdf' }), 'legacy.pdf');
  assert.equal(attachmentName(null), '');

  assert.equal(attachmentSize({ size: 0, size_bytes: 10, taille: 20 }), 0);
  assert.equal(attachmentSize({ size_bytes: 512, taille: 999 }), 512);
  assert.equal(attachmentSize({ taille: 256 }), 256);
  assert.equal(attachmentSize(null), 0);

  const v3Author = { name: 'owner' };
  const legacyAuthor = { name: 'legacy' };
  assert.equal(attachmentAuthor({ author: v3Author, auteur: legacyAuthor }), v3Author);
  assert.equal(attachmentAuthor({ auteur: legacyAuthor }), legacyAuthor);
  assert.equal(attachmentAuthor(null), null);
});

test('responseVersions and versionHasAttachment handle canonical and legacy block version payloads', () => {
  const v3 = [{ version: 2, attachment: { id: 9 } }];
  const legacy = [{ version: 1, piece_id: 5 }];
  assert.deepEqual(responseVersions({ versions: v3, items: legacy }), v3);
  assert.deepEqual(responseVersions({ items: legacy }), legacy);
  assert.deepEqual(responseVersions(null), []);

  assert.equal(versionHasAttachment({ attachment: { id: 9 } }), true);
  assert.equal(versionHasAttachment({ piece_id: 5 }), true);
  assert.equal(versionHasAttachment({ content: 'text only' }), false);
  assert.equal(versionHasAttachment(null), false);
});
