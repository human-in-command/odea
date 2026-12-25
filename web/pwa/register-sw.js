// Separate script required by CSP (script-src 'self'); silent failure keeps SW optional while unregistering legacy /v2/ui/.
if ('serviceWorker' in navigator) {
  addEventListener('load', () => {
    navigator.serviceWorker.getRegistrations().then((regs) => {
      for (const r of regs) if (new URL(r.scope).pathname !== '/') r.unregister();
    }).catch(() => {});
    navigator.serviceWorker.register('/sw.js', { scope: '/' }).catch(() => {});
  });
}
