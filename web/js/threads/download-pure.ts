const LENGTH_MAX = 80;

export function markdownFileName(title: string|null|undefined, id: number|string): string {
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
