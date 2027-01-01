import type { DomainAccountKind } from '../../../tests/front/types/api.generated.js';

export type ScreenDefinition = {
  id: string;
  route: string;
  formerRoutes: readonly string[];
  module: string;
  titleKey: string | null;
  shortTitleKey?: string | null;
  helpKey?: string | null;
  ariaKey: string | null;
  nav: boolean;
  more: boolean;
  menu: boolean;
  adminOnly?: boolean;
  administration?: boolean;
  badge?: 'for_you' | 'documents' | 'enrollments' | null;
  insertAfter?: string | null;
  filtered: boolean;
  fastBeat: boolean;
  pollZone: string | null;
};

export const DEFAULT_SCREEN = 'pourtoi';

export const ADMINISTRATION_SCREEN = 'admin';

export const SCREENS: readonly ScreenDefinition[] = [
  {
    id: 'pourtoi',
    route: '',
    formerRoutes: ['pourtoi', 'pour-toi', 'for-you'],
    module: '../for-you/for-you.ts',
    titleKey: 'nav.pourtoi',
    ariaKey: 'nav.pourtoi',
    nav: true,
    more: false,
    menu: false,
    badge: 'for_you',
    filtered: true,
    fastBeat: false,
    pollZone: null,
  },
  {
    id: 'threads',
    route: 'threads',
    formerRoutes: ['fils'],
    module: '../threads/thread-list.ts',
    titleKey: 'nav.threads',
    ariaKey: 'nav.threads',
    nav: true,
    more: false,
    menu: false,
    badge: null,
    filtered: true,
    fastBeat: false,
    pollZone: '.thread-side',
  },
  {
    id: 'depots',
    route: 'projects',
    formerRoutes: ['depots', 'repositories'],
    module: '../projects/repositories.ts',
    titleKey: 'nav.depots',
    ariaKey: 'nav.depots',
    nav: true,
    more: true,
    menu: false,
    badge: null,
    filtered: true,
    fastBeat: false,
    pollZone: null,
  },
  {
    id: 'documents',
    route: 'documents',
    formerRoutes: [],
    module: '../documents/all-documents.ts',
    titleKey: 'nav.documents',
    ariaKey: 'nav.documents',
    nav: true,
    more: false,
    menu: false,
    badge: 'documents',
    filtered: true,
    fastBeat: false,
    pollZone: null,
  },
  {
    id: 'reseau',
    route: 'network',
    formerRoutes: ['reseau'],
    module: '../network/network.ts',
    titleKey: 'nav.reseau',
    ariaKey: 'shell.overview',
    nav: true,
    more: true,
    menu: false,
    badge: null,
    filtered: true,
    fastBeat: false,
    pollZone: null,
  },
  {
    id: 'personnes',
    route: 'people',
    formerRoutes: ['personnes', 'teams', 'equipes'],
    module: '../people/people.ts',
    titleKey: 'nav.personnes',
    ariaKey: 'nav.personnes',
    nav: true,
    more: true,
    menu: false,
    badge: null,
    insertAfter: 'reseau',
    filtered: true,
    fastBeat: false,
    pollZone: null,
  },
  {
    id: 'structures',
    route: 'structures',
    formerRoutes: [],
    module: '../structures/structures.ts',
    titleKey: 'nav.structures',
    ariaKey: 'nav.structures',
    nav: true,
    more: true,
    menu: false,
    badge: null,
    insertAfter: 'personnes',
    filtered: false,
    fastBeat: false,
    pollZone: null,
  },
  {
    id: 'consommation',
    route: 'usage',
    formerRoutes: ['consommation'],
    module: '../usage/usage.ts',
    titleKey: 'nav.consommation',
    shortTitleKey: 'nav.consommation_short',
    ariaKey: 'nav.consommation',
    nav: true,
    more: true,
    menu: false,
    badge: null,
    filtered: true,
    fastBeat: false,
    pollZone: null,
  },
  {
    id: 'sessions',
    route: 'sessions',
    formerRoutes: [],
    module: '../sessions/sessions.ts',
    titleKey: 'nav.sessions',
    ariaKey: 'nav.sessions',
    nav: true,
    more: false,
    menu: false,
    badge: null,
    filtered: true,
    fastBeat: false,
    pollZone: null,
  },
  {
    id: 'abonnements',
    route: 'subscriptions',
    formerRoutes: [],
    module: '../subscriptions/subscriptions.ts',
    titleKey: 'nav.abonnements',
    ariaKey: 'nav.abonnements',
    nav: true,
    more: true,
    menu: false,
    badge: null,
    filtered: false,
    fastBeat: false,
    pollZone: null,
  },
  {
    id: 'postes',
    route: 'machines',
    formerRoutes: ['postes', 'enrolements', 'enrollments', 'machine-tokens'],
    module: '../machines/machines.ts',
    titleKey: 'nav.postes',
    ariaKey: 'nav.postes',
    nav: true,
    more: true,
    menu: false,
    badge: 'enrollments',
    filtered: true,
    fastBeat: true,
    pollZone: null,
  },
  {
    id: 'admin',
    route: 'admin',
    formerRoutes: [],
    module: '../admin/admin-console.ts',
    titleKey: null,
    ariaKey: null,
    nav: true,
    more: false,
    menu: true,
    adminOnly: true,
    administration: true,
    badge: null,
    filtered: false,
    fastBeat: false,
    pollZone: null,
  },
  {
    id: 'account',
    route: 'logins',
    formerRoutes: ['connexions'],
    module: '../account/account.ts',
    titleKey: 'menu.account',
    helpKey: 'menu.account_help',
    ariaKey: 'menu.account',
    nav: false,
    more: false,
    menu: true,
    administration: true,
    badge: null,
    filtered: false,
    fastBeat: false,
    pollZone: null,
  },
];

const BY_ID: Map<string, ScreenDefinition> = new Map(SCREENS.map((s) => [s.id, s]));

const BY_ROUTE: Map<string, ScreenDefinition> = new Map(SCREENS.map((s) => [s.route, s]));

export function screenById(id: string | null | undefined): ScreenDefinition | null {
  return (id && BY_ID.get(id)) || null;
}

export function screenByRoute(head: string | null | undefined): ScreenDefinition | null {
  return BY_ROUTE.get(String(head || '')) || null;
}

export function viewForPathHead(head: string | null | undefined): string {
  const found = screenByRoute(head);
  return found ? found.id : DEFAULT_SCREEN;
}

export function routeOfScreen(id: string | null | undefined): string {
  const found = screenById(id);
  return found ? found.route : '';
}

export function redirectForAccount(kind: DomainAccountKind, pathname: string): string | null {
  if (kind !== 'administration') return null;
  const head = pathname.split('/').find(Boolean) || '';
  return screenByRoute(head)?.administration ? null : `/${routeOfScreen(ADMINISTRATION_SCREEN)}`;
}

export function formerScreenHeads(): Record<string, string> {
  const out: Record<string, string> = {};
  for (const s of SCREENS) {
    for (const former of s.formerRoutes) {
      out[former] = s.route;
    }
  }
  return out;
}

export function filteredViewIds(): string[] {
  return SCREENS.filter((s) => s.filtered).map((s) => s.id);
}

export function fastBeatViewIds(): string[] {
  return SCREENS.filter((s) => s.fastBeat).map((s) => s.id);
}

export function moreViewIds(): string[] {
  return SCREENS.filter((s) => s.more).map((s) => s.id);
}

export function pollZoneOf(view: string | null | undefined): string | null {
  const s = screenById(view);
  return s ? s.pollZone : null;
}

// Empty body ignored so the next read resumes from the same point (#2020).
export function isRecentReadingAnswer(r: unknown): r is Record<string, unknown> {
  return !!r && typeof r === 'object';
}
