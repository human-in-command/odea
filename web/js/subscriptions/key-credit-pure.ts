export type CreditFacts = {
  credit_per_month_usd?: number|null;
  credit_renews_on?: string|null;
  credit_used_percent?: number|null;
};

export type CreditChange = {credit_per_month_usd?: number|null, credit_renews_on?: string|null};

export function creditChange(stored: CreditFacts, amount: string, date: string): CreditChange|null {
  const change: CreditChange = {};
  const typedAmount = amount === '' ? null : Number(amount);
  const typedDate = date || null;
  if (typedAmount !== (stored.credit_per_month_usd ?? null)) change.credit_per_month_usd = typedAmount;
  if (typedDate !== (stored.credit_renews_on ?? null)) change.credit_renews_on = typedDate;
  return Object.keys(change).length ? change : null;
}

export function creditStatus(facts: CreditFacts): {key: string, percent: number|null} {
  const amount = facts.credit_per_month_usd != null;
  const date = !!facts.credit_renews_on;
  if (!amount && !date) return {key: 'abonnements.credit_missing_both', percent: null};
  if (!amount) return {key: 'abonnements.credit_missing_amount', percent: null};
  if (!date) return {key: 'abonnements.credit_missing_date', percent: null};
  const percent = facts.credit_used_percent ?? null;
  return {key: percent == null ? 'abonnements.credit_unknown' : 'abonnements.credit_used', percent};
}
