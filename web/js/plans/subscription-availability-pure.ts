import { isUnmeasuredConnected } from './account-quota-pure.ts';
import { parseIsoTime } from './plan-metering-core-pure.ts';

// Lives in account-quota-pure.js so the ribbon orphan filter avoids an import cycle (#942).
export { isUnmeasuredConnected };

export type SubscriptionAccount = import('./account-quota-pure.ts').SubscriptionAccount;
export type RibbonEntry = import('./account-quota-pure.ts').RibbonEntry;
export type AvailabilityVerdict = {
  available: boolean;
  excluded: boolean;
  reason: string|null;
  noMeter?: boolean;
};

export function providerHasMeter(cs: SubscriptionAccount[]|null|undefined): boolean {
  return (Array.isArray(cs) ? cs : []).some((c) =>
    (c && Array.isArray(c.quotas) ? c.quotas : []).some((q) => q && q.source !== 'out_of_credit'));
}


export function fullReset(cs: SubscriptionAccount|SubscriptionAccount[]|null|undefined): string|null {
  let earliest: {ms: number, iso: string}|null = null;
  for (const c of Array.isArray(cs) ? cs : (cs ? [cs] : [])) {
    const a = c && c.availability;
    if (!a || a.reason !== 'full' || !a.resets_at) continue;
    const ms = parseIsoTime(a.resets_at);
    if (ms != null && (earliest == null || ms < earliest.ms)) earliest = { ms, iso: a.resets_at };
  }
  return earliest ? earliest.iso : null;
}

function accountVerdict(c: SubscriptionAccount|null|undefined): AvailabilityVerdict {
  const a = c && c.availability;
  if (!a) return { available: false, excluded: true, reason: 'absent' };
  const plain = a.reason === 'ready' || a.reason === 'unmeasured';
  return {
    available: a.available,
    excluded: a.excluded,
    reason: plain ? null : a.reason,
    noMeter: a.reason === 'unmeasured',
  };
}

export function subscriptionAvailable(item: RibbonEntry|null|undefined): AvailabilityVerdict {
  const cs: SubscriptionAccount[] = item && Array.isArray(item.cs) && item.cs.length ? item.cs : (item ? [item] : []);
  if (!cs.length) return { available: false, excluded: true, reason: 'absent' };
  const verdicts = cs.map(accountVerdict);
  const availableOne = verdicts.find((v) => v.available && v.reason == null)
    ?? verdicts.find((v) => v.available);
  if (availableOne) return availableOne;
  // A suspended sibling never hides a full or paused one; verdict uses remaining accounts.
  return verdicts.find((v) => !v.excluded) ?? verdicts[0];
}
