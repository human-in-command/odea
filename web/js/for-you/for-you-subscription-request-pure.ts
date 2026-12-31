export type SubscriptionRequestCard = import('../../../tests/front/types/api.generated.js').UiForYouSubscriptionRequestJSON;
export type SubscriptionRequestLine = { key: string, values: Record<string, string> };

export function asksKey(card: SubscriptionRequestCard): boolean {
  return card.setting === 'entrust_key';
}

export function keyRequestLines(card: SubscriptionRequestCard): SubscriptionRequestLine[] {
  const values = { machine: card.machine, tools: (card.stops_tools || []).join(', ') };
  const lines = [
    { key: 'ke.found', values },
    { key: 'ke.everywhere', values },
    { key: 'ke.one_way', values },
  ];
  if ((card.stops_tools || []).length) lines.push({ key: 'ke.stops', values });
  return lines;
}

export function settingValueKey(setting: string, value: string): string | null {
  if (setting === 'mode') return `abonnements.arb_${value}`;
  if (value === 'none') return 'sr.no_tool';
  if (value === 'default') return 'sr.default_ttl';
  return null;
}

export function modeConsequenceKeys(card: SubscriptionRequestCard): string[] {
  if (card.setting !== 'mode') return [];
  const keys = [`sr.mode_${card.value}`];
  if (card.value === 'auto' && card.paid) keys.push('sr.paid');
  return keys;
}

export function requestAwaitsAnswer(card: SubscriptionRequestCard): boolean {
  return card.state === 'pending';
}

export function subscriptionRequestsSignature(list: SubscriptionRequestCard[]): string {
  return JSON.stringify(list);
}
