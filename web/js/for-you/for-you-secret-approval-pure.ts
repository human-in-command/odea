export type SecretApproval = import('../../../tests/front/types/api.generated.js').UiForYouSecretApprovalJSON;
export type SecretApprovalText = { key: string, values: Record<string, string> };

export function secretRecipientText(card: SecretApproval, tool: string): SecretApprovalText {
  const teams = (card.recipient_teams || []).join(', ');
  const who = card.recipient ? 'own' : card.recipient_owner ? 'other' : 'unknown';
  return {
    key: `sa.to_${who}${teams ? '_team' : ''}`,
    values: { name: card.recipient, owner: card.recipient_owner, tool, teams },
  };
}

export function secretThreadName(card: SecretApproval): string {
  return card.thread_subject || `#${card.thread_id}`;
}

export function secretApprovalsSignature(list: SecretApproval[]): string {
  return JSON.stringify(list);
}
