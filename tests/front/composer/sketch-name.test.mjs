import test, { after } from 'node:test';
import assert from 'node:assert/strict';
import { sketchName, pendingSketchName } from '../../../web/js/composer/sketch-pure.ts';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';

const date = new Date('2026-11-22T08:45:12Z');
const later = new Date('2026-11-23T10:00:00Z');
after(() => setAppLanguage('fr'));

test('a drawing is named in the language of the interface', () => {
  setAppLanguage('en');
  assert.match(sketchName(date), /^sketch-2026-11-22-\d{6}\.png$/);
  setAppLanguage('fr');
  assert.match(sketchName(date), /^croquis-2026-11-22-\d{6}\.png$/);
});

test('a pending drawing edited twice keeps its name, whatever the language', () => {
  setAppLanguage('en');
  const first = { name: pendingSketchName(null, date), isSketch: true };
  setAppLanguage('fr');
  const second = { name: pendingSketchName(first, later), isSketch: true };
  assert.equal(second.name, first.name);
  assert.equal(pendingSketchName(second, later), first.name);
});

test('an annotated image is a new drawing, even when its name looks like one', () => {
  setAppLanguage('en');
  assert.match(pendingSketchName({ name: 'croquis-2026-01-01-000000.png' }, date), /^sketch-2026-11-22-/);
});
