export type OwnService = import('../../../tests/front/types/api.generated.js').OwnServiceJSON;

export function serviceExposureSummary(service: OwnService) {
  const exp = service && service.exposure;
  if (!exp) {
    return {
      measured: false,
      dangerous: false,
      scope: '',
      authRequired: false,
      summary: '',
    };
  }
  const audit = service.exposure_audit || null;
  return {
    measured: true,
    dangerous: Boolean(audit && audit.dangerous_gap),
    scope: String(exp.bind_scope || (exp.public ? 'public' : 'private')),
    authRequired: Boolean(exp.auth_required),
    summary: String((audit && audit.summary) || ''),
  };
}

/** Ground truth: resolve to null on read failure to distinguish unread from none published. */
export function readServices(request: Promise<import('../../../tests/front/types/api.generated.js').ServicesPayload>) {
  return request.then((reply) => (reply && reply.items) || [], () => null);
}

export function servicesCard(items: Array<import('../../../tests/front/types/api.generated.js').ServiceItemJSON>|null|undefined): {unread: boolean, items: OwnService[]}|null {
  if (items === null) return { unread: true, items: [] };
  const published = (items || []).filter(
    (s): s is OwnService => s.own !== false && s.state === 'published');
  return published.length ? { unread: false, items: published } : null;
}
