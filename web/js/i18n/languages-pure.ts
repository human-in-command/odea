export type LocaleCatalog = Record<string, string>;

export interface LanguageDef {
  readonly code: string;
  readonly locale: string;
  readonly nativeName: string;
  readonly load: () => Promise<LocaleCatalog>;
}

export const FALLBACK_LANGUAGE = 'en';

export const LANGUAGE_REGISTRY: readonly LanguageDef[] = Object.freeze([
  {
    code: 'en',
    locale: 'en-US',
    nativeName: 'English',
    load: () => import('./locales/en/index-pure.ts').then((m) => m.CATALOG),
  },
  {
    code: 'fr',
    locale: 'fr-FR',
    nativeName: 'Français',
    load: () => import('./locales/fr/index-pure.ts').then((m) => m.CATALOG),
  },
]);
