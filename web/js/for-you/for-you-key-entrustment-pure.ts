export type KeyEntrustmentCard = import('../../../tests/front/types/api.generated.js').UiForYouKeyEntrustmentJSON;
export type KeyEntrustmentLine = { key: string, values: Record<string, string> };

export function keyEntrustmentLines(card: KeyEntrustmentCard): KeyEntrustmentLine[] {
  const values = { machine: card.machine, tools: (card.stops_tools || []).join(', ') };
  const lines = [
    { key: 'ke.found', values },
    { key: 'ke.everywhere', values },
    { key: 'ke.one_way', values },
  ];
  if ((card.stops_tools || []).length) lines.push({ key: 'ke.stops', values });
  return lines;
}

export function keyEntrustmentAwaitsAnswer(card: KeyEntrustmentCard): boolean {
  return card.state === 'pending';
}

export function keyEntrustmentsSignature(list: KeyEntrustmentCard[]): string {
  return JSON.stringify(list);
}
