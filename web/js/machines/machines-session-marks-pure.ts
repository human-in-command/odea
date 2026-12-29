import { languageLocale } from '../core/formats-pure.ts';

export function sessionInitials(name: string | null | undefined): string {
  const words = String(name || '').split(/[^\p{L}\p{N}]+/u).filter(Boolean);
  if (!words.length) return '?';
  const t = words.length > 1 ? words[0][0] + words[1][0] : words[0].slice(0, 2);
  return t.toLocaleUpperCase(languageLocale());
}
