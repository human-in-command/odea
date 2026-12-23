// @ts-check
/*
 * Odea v2 — documents-pure.js: the documents of a thread, pure rules side. Markdown
 * documents and review decks are mixed in a single list, most recent first; exchanged files
 * are no longer card lines but the bottom line ("N files exchanged in the thread"), which
 * opens the grid of the layer. Neither DOM nor network: testable by node alone
 * (tests/front/documents/documents.test.mjs, tests/front/documents/thread-documents-layer.test.mjs).
 * The rail has only ONE "Documents" card: all the documents of the thread (to decide or to
 * read), the 5 most recent and "+ N others" unfolding the list in the card; no more Images
 * or Other files cards, no more full-screen view with filters: everything opens in the
 * thread layer (documents-screen.js), a single layer.
 * The label of news since the last visit (`ajoutes`, `modifies`, `remarques`, `reponses`). A
 * single function, shared by the document screen, the thread card and "For You".
 */

export * from './documents-names-pure.js';
export * from './documents-paths-pure.js';
export * from './documents-erase-pure.js';
export * from './documents-thread-pure.js';
