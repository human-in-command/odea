import type {
  Apiv3CacheLifetime, Apiv3CatalogCacheRatios, Apiv3CatalogProviderCache, Apiv3CatalogRatioRange,
  Apiv3SessionCacheLifetime,
} from '../../../tests/front/types/api.generated.js';
import { formatDecimal, formatInteger } from '../core/formats-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';

export type CacheRow = { label: string; text: string };
export type CacheBlock = { rows: CacheRow[]; origin: { text: string; source: string | null } };

const LIFETIME_MINUTES: Record<string, number> = { '5m': 5, '1h': 60 };

export function durationText(minutes: number): string {
  if (minutes % 60 === 0) return tp('cache.hours', { n: formatInteger(minutes / 60) });
  return tp('cache.minutes', { n: formatInteger(minutes) });
}

function lifetimeText(lifetime: Apiv3CacheLifetime | null | undefined): string | null {
  if (!lifetime || !(lifetime.minutes > 0)) return null;
  const duration = durationText(lifetime.minutes);
  return lifetime.precision === 'approximate' ? tp('cache.about', { duration }) : duration;
}

function sameLifetime(a: Apiv3CacheLifetime | undefined, b: Apiv3CacheLifetime | undefined): boolean {
  return !!a && !!b && a.minutes === b.minutes && a.precision === b.precision;
}

function setByText(setBy: string | undefined): string | null {
  if (setBy === 'client') return tp('cache.set_by_tool');
  if (setBy === 'provider') return tp('cache.set_by_provider');
  return null;
}

function lifetimeLine(cache: Apiv3CatalogProviderCache | null | undefined): string {
  const duration = lifetimeText(cache?.usual);
  if (duration) {
    const who = setByText(cache?.set_by);
    return who ? tp('cache.lifetime_with', { duration, who }) : duration;
  }
  return cache?.set_by === 'provider' ? tp('cache.set_by_provider') : tp('cache.unknown');
}

export function ratioText(range: Apiv3CatalogRatioRange | null | undefined): string | null {
  if (!range || !(range.min > 0)) return null;
  const low = `×${formatDecimal(range.min, 3)}`;
  return range.max > range.min ? `${low}–×${formatDecimal(range.max, 3)}` : low;
}

function sameRange(a: Apiv3CatalogRatioRange, b: Apiv3CatalogRatioRange): boolean {
  return a.min === b.min && a.max === b.max;
}

function writeRange(ratios: Apiv3CatalogCacheRatios | null | undefined, lifetime: string): Apiv3CatalogRatioRange | null {
  const range = lifetime === '1h' ? ratios?.write_1h : ratios?.write_5m;
  return range && range.min > 0 ? range : null;
}

function priceRows(choices: readonly string[], ratios: Apiv3CatalogCacheRatios | null | undefined): CacheRow[] {
  const read = ratioText(ratios?.read) ?? tp('cache.unknown');
  const offered = choices.filter((c) => c in LIFETIME_MINUTES);
  let entries: Array<{ lifetime: string | null; range: Apiv3CatalogRatioRange | null }>;
  if (offered.length) {
    entries = offered.map((lifetime) => ({ lifetime, range: writeRange(ratios, lifetime) }));
  } else {
    const known = ['5m', '1h'].map((lifetime) => ({ lifetime, range: writeRange(ratios, lifetime) }))
      .filter((e): e is { lifetime: string; range: Apiv3CatalogRatioRange } => e.range !== null);
    const merged = known.length === 2 && sameRange(known[0].range, known[1].range);
    entries = known.length === 0 ? [{ lifetime: null, range: null }]
      : merged ? [{ lifetime: null, range: known[0].range }] : known;
  }
  return entries.map(({ lifetime, range }) => ({
    label: lifetime ? tp('cache.lbl_price_for', { duration: durationText(LIFETIME_MINUTES[lifetime]) }) : tp('cache.lbl_price'),
    text: tp('cache.price_text', { write: ratioText(range) ?? tp('cache.unknown'), read }),
  }));
}

export function subscriptionCacheBlock(
  cache: Apiv3CatalogProviderCache | null | undefined,
  ratios: Apiv3CatalogCacheRatios | null | undefined,
  local: boolean,
): CacheBlock {
  const rows: CacheRow[] = [{ label: tp('cache.lbl_lifetime'), text: lifetimeLine(cache) }];
  const past = lifetimeText(cache?.past_limit);
  if (past && !sameLifetime(cache?.past_limit, cache?.usual)) rows.push({ label: tp('cache.lbl_past'), text: past });
  if (local) rows.push({ label: tp('cache.lbl_price'), text: tp('cache.local_no_price') });
  else rows.push(...priceRows(cache?.choices ?? [], ratios));
  const origin = cache?.source
    ? { text: tp('cache.origin_doc'), source: cache.source }
    : { text: tp('cache.origin_unknown'), source: null };
  return { rows, origin };
}

const ORIGIN_KEYS: Record<string, string> = {
  measured: 'cache.origin_measured',
  requested: 'cache.origin_requested',
  usual: 'cache.origin_usual',
};

export function sessionCacheText(cache: Apiv3SessionCacheLifetime | null | undefined): string {
  const duration = lifetimeText(cache?.lifetime);
  const originKey = cache ? ORIGIN_KEYS[cache.origin] : undefined;
  if (!duration || !originKey) return tp('cache.session_unknown');
  return tp('cache.lifetime_with', { duration, who: tp(originKey) });
}
