// @ts-check
/*
 * Odea v2 — the user's interface, viewer-register.js:
 * the images the full-screen viewer knows per thread (noted from the attachments, the messages
 * and the documents), merged one per id, and the author name of an image.
 *
 * Testable through viewer-pure.js (mergeImages). Native ES module, no build tool.
 */

import { doSessionName } from '../core/core.js';
import { mergeImages } from './viewer-pure.js';

/**
 * @typedef {import('./viewer-pure.js').ViewerImage} ViewerImage
 */

// -- known images, per thread ----------------------------------------------------------

/** @type {Map<number | string, ViewerImage[]>} */
const register = new Map();

/**
 * The name of the author of an image: the server gives an identity or a name, or nothing.
 * @param {ViewerImage} p
 * @returns {string}
 */
export function imageAuthor(p) {
  return p.auteur ? doSessionName(/** @type {import('../core/core-ident.js').Identity | string} */ (p.auteur)) : '';
}

/**
 * Notes the images of a thread: `{ id, nom, type, taille, created_at, message_id, auteur }`;
 * other types are discarded.
 * @param {number | string} tid
 * @param {Array<Partial<ViewerImage>>} attachments
 */
export function recordImages(tid, attachments) {
  register.set(tid, mergeImages(register.get(tid), attachments));
}

/**
 * The images already noted for thread `tid`, if any.
 * @param {number | string} tid
 * @returns {ViewerImage[] | undefined}
 */
export function knownImages(tid) {
  return register.get(tid);
}

