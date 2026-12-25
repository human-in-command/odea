// Union of decks-screen.js and its B5 factories so source-reading tests follow moved code.
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

const JS = fileURLToPath(new URL('../../../web/js/decks/', import.meta.url));

export const DECK_SCREEN_MODULES = [
  'decks-screen.js',
  'decks-screen-nav.js',
  'decks-screen-read.js',
  'decks-screen-review.js',
  'decks-screen-actions.js',
  'decks-screen-answer.js',
  'decks-screen-top.js',
  'decks-screen-keys.js',
  'decks-screen-decide.js',
  'decks-screen-remarks.js',
  'decks-screen-card.js',
  'decks-screen-content.js',
  'decks-screen-card-head.js',
  'decks-screen-block-modal.js',
  'decks-screen-left.js',
  'decks-screen-draw.js',
  'decks-screen-table.js',
];

export const moduleSource = (name) => readFileSync(JS + name, 'utf8');
