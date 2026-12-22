// Card figures (card-signals-pure.js): the confidence of each option and the declared stakes.
// A card without a figure displays nothing new.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { CARD_STAKES, optionConfidenceText, stakesKey } from '../../../web/js/messages/card-signals-pure.js';
import { TEXTS } from '../../../web/js/i18n/i18n-messages-pure.js';

test('each option reads its own confidence, in option order, in the language asked', () => {
  const confidences = [62, 25, 3];
  assert.equal(optionConfidenceText(confidences, 0, 'en'), '62%');
  assert.equal(optionConfidenceText(confidences, 1, 'en'), '25%');
  assert.equal(optionConfidenceText(confidences, 2, 'fr'), '3 %');
  assert.equal(optionConfidenceText(confidences, 0, 'fr'), '62 %');
});

test('the bounds 0 and 100 are valid figures', () => {
  assert.equal(optionConfidenceText([0, 100], 0, 'en'), '0%');
  assert.equal(optionConfidenceText([0, 100], 1, 'en'), '100%');
});

test('a card without confidence displays nothing: the card looks as before', () => {
  assert.equal(optionConfidenceText(undefined, 0, 'fr'), null);
  assert.equal(optionConfidenceText(null, 0, 'fr'), null);
  assert.equal(optionConfidenceText([], 0, 'fr'), null);
});

test('an option without a valid figure displays nothing', () => {
  assert.equal(optionConfidenceText([62], 1, 'en'), null, 'option past the list');
  assert.equal(optionConfidenceText([101], 0, 'en'), null, 'above 100');
  assert.equal(optionConfidenceText([-1], 0, 'en'), null, 'below 0');
  assert.equal(optionConfidenceText([1.5], 0, 'en'), null, 'not an integer');
  assert.equal(optionConfidenceText(['62'], 0, 'en'), null, 'not a number');
});

test('the closed list of stakes is the seven values of the contract', () => {
  assert.deepEqual([...CARD_STAKES], ['none', 'access', 'publication', 'spending', 'deletion', 'max_level', 'other']);
});

test('every declared stakes value has its text key, and none is shown as a stake', () => {
  for (const value of CARD_STAKES) {
    assert.equal(stakesKey(value), `card.stakes.${value}`);
    assert.ok(TEXTS.fr[`card.stakes.${value}`], `fr text for ${value}`);
    assert.ok(TEXTS.en[`card.stakes.${value}`], `en text for ${value}`);
  }
  assert.equal(stakesKey('none'), 'card.stakes.none');
});

test('an absent or unknown stakes value displays nothing', () => {
  assert.equal(stakesKey(undefined), null);
  assert.equal(stakesKey(null), null);
  assert.equal(stakesKey(''), null);
  assert.equal(stakesKey('Access'), null, 'closed list is case-sensitive');
  assert.equal(stakesKey('unknown'), null);
});

test('the card labels exist in both catalogs', () => {
  for (const lang of ['fr', 'en']) {
    assert.ok(TEXTS[lang]['card.stakes_label'], `${lang} stakes label`);
    assert.ok(TEXTS[lang]['card.confidence_tip'], `${lang} confidence tip`);
  }
});
