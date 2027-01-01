# Screens: Zero-Bundler Modules, Pure Logic and Refresh

How the `web/` interface is built and the checks that keep it lean. Colors and style sheets are in [styles.md](styles.md), labels and translations in [interface-texts.md](interface-texts.md), the types of server responses in [api-contract.md](api-contract.md).

## Zero-Bundler Architecture

- **Native ES modules**: one source file is one served file, with the same imports; no bundler, no framework, no `node_modules`, no build step.
- **TypeScript modules**: every screen module under `web/js/` (and `web/guest/`) is strict TypeScript (`.ts`); `js_modules` in `tests/front/architecture-ceilings.json` is empty (`{}`) and no `.js` module is accepted. The server removes its types as it serves it, under the same `.ts` URL, with a source map at `<file>.ts.map`. An import names the real file, `.ts` extension included. Only syntax that erases is accepted: no `enum`, `namespace` or parameter property; a type-only import is written `import type`; a class field that only declares a type is written `declare name: Type;`, otherwise it exists at run time. `web/pwa/` stays JavaScript.
- **One classic script**: `web/js/theme-boot.ts` runs synchronously in `<head>` to set the theme before first render. Every other module of `web/js/` must be imported by another one, besides the entry point `web/js/app.ts`.
- **New module, one line in `sw.js`**: the service worker caches the static shell from a closed `MODULES` array in `web/pwa/sw.js`. Add the module's path there, one path per line, in sorted order. Its set must equal `web/js/**/*.ts` exactly: no missing, no ghost, no duplicate.
- **New style sheet, one `<link>`**: link each `web/css/*.css` from `web/index.html` after `odea.css`; the link order is the cascade order. The set of links must match the sheets exactly.
- **Imports**: only relative specifiers (`./`, `../`, `/static/`). No bare npm specifier. Every literal specifier resolves to an existing file. Template-literal dynamic imports are for vendored libraries only.
- **No dead module**: every `web/js/**/*.ts` is referenced by `index.html` or imported by another module.

These rules are guarded by `tests/front/architecture.test.mjs`, which needs no dependency.

## Pure-Logic vs DOM Boundary (`*-pure.ts`)

- **Non-trivial UI calculations** (sorting, filtering, layout, formatting, 3D math, WCAG tokens) go in `web/js/**/*-pure.ts`, with **zero DOM and zero browser globals**, so they are unit-testable in milliseconds.
- **DOM modules** (any other module of `web/js/`) only render and wire events. They import their pure counterpart and hold no calculation worth testing.
- **Guardrail**: after stripping comments and string literals, a `*-pure.ts` file has no access to `document.`, `window.`, `localStorage.`, `sessionStorage.`, `navigator.`, `HTMLElement`, `MutationObserver`, `ResizeObserver` or `IntersectionObserver`. A data property spelled alike is not the browser global.
- **Imports from a `*-pure.ts`**: only other `*-pure.ts` modules and the frozen allow-list of the architecture test, the single place for shared helpers.

## Typecheck

- `*-pure.ts` files (`tests/front/tsconfig.check.json`): strict TypeScript (`"strict": true`), ES2022 library only (no DOM), zero errors.
- Display modules (`tests/front/tsconfig.screens.json`): strict TypeScript (`"strict": true`), DOM library, zero errors.
- `python3 tools/screens_typecheck.py check` runs both configs and refuses any `// typecheck-ceiling:` comment in `web/js/` or any TypeScript error.
- **TypeScript & test runner guardrail**: keep native Node 22 `node --test` (`erasableSyntaxOnly: true`) and `tsc --noEmit --incremental`; never introduce Vitest or Jest.
- **Never use `@ts-nocheck`, `@ts-ignore`, `@ts-expect-error`, or `any` to silence an error.** Fix with proper types. A real defect goes in a separate PR.

## Shared Helpers

- Never copy a helper into a screen module: import the shared module. All i18n tokens are in `web/js/i18n/i18n-pure.ts`, UI and date formatting in `web/js/core/formats-pure.ts`.
- The account and quota rules have one source of truth, `web/js/plans/account-quota-pure.ts` (see #561): never copy them.

## Refresh Without Losing Focus or Filters

- Polling and SSE refresh reuse DOM nodes: scroll, focus, open menus and active filters survive a refresh. **Never rebuild a subtree the user is interacting with.**
- A language change emits `odea:lang`; formatters re-render the affected nodes without a reload.
- Pagination cursors and screen filters are kept across refresh, under screen-scoped storage keys.
- **A filter sits right above what it filters**, shows what is set and hides a control that could not narrow anything ([filter bar](../web/js/core/filter-bar.ts)). The Documents screen keeps its view but not its filters between visits: a forgotten filter would hide what is waiting.

## HTML and XSS Hygiene

- **No inline event handler (`on*=`) and no inline `style=` in `index.html`**. The CSP allows no inline script either: wire everything from modules.
- `.innerHTML`, `.outerHTML` and `.insertAdjacentHTML` are allowed only in the module and the count the architecture test sets. The count may only go down; prefer `textContent` and explicit DOM nodes.

## Size Caps (`tests/front/architecture.test.mjs`)

- **New TS module**: at most **600 lines**. The bilingual catalogue `i18n-pure.ts` is exempt.
- **CSS sheets**: `web/odea.css` and every `web/css/*.css` sheet are at most **500 lines**; do not append screen rules to `web/odea.css`.
- **Pre-existing files over the cap** may count at most their frozen count in the test's tables. Shrinking passes; growing fails. Raising a frozen entry is never the fix: split the file instead.
- **Lowering a cap**: refactor the file below the new threshold (extract a `*-pure.ts`, split the sheet), then lower its entry in the same PR.
