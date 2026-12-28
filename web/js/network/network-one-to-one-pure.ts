// Server accepts participants by handle#code (or handle), not an agent field.

export function oneToOneRequest(subject: string, address: string): { subject: string, participants: string[] } {
  return { subject: subject, participants: [address] };
}
