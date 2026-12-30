// Union of decks-screen.ts and its B5 factories so source-reading tests follow moved code.
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

const JS = fileURLToPath(new URL('../../../web/js/decks/', import.meta.url));

export const DECK_SCREEN_MODULES = [
  'decks-screen.ts',
  'decks-screen-nav.ts',
  'decks-screen-read.ts',
  'decks-screen-review.ts',
  'decks-screen-actions.ts',
  'decks-screen-answer.ts',
  'decks-screen-top.ts',
  'decks-screen-keys.ts',
  'decks-screen-decide.ts',
  'decks-screen-remarks.ts',
  'decks-screen-card.ts',
  'decks-screen-content.ts',
  'decks-screen-card-head.ts',
  'decks-screen-block-modal.ts',
  'decks-screen-left.ts',
  'decks-screen-draw.ts',
  'decks-screen-table.ts',
  'decks-screen-carousel.ts',
];

export const moduleSource = (name) => readFileSync(JS + name, 'utf8');
