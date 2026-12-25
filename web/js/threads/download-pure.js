// @ts-check

const LENGTH_MAX = 80;

/** @param {string|null|undefined} title @param {number|string} id @returns {string} */
export function markdownFileName(title, id) {
  let base = String(title == null ? '' : title)
    .normalize('NFC')
    .replace(/\.md$/i, '')
    .replace(/[^\p{L}\p{N}_.\- ]+/gu, ' ')
    .trim()
    .replace(/\s+/g, '-')
    .replace(/-{2,}/g, '-')
    .replace(/^[.-]+/, '')
    .slice(0, LENGTH_MAX)
    .replace(/[.-]+$/, '');
  if (!base) base = `document-${id}`;
  return `${base}.md`;
}
