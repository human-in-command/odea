# Screens: Zero-Bundler Modules, Pure Logic and Refresh

How the `web/` interface is built and the checks that keep it lean. Colors and style sheets are in [styles.md](styles.md), labels and translations in [interface-texts.md](interface-texts.md), the types of server responses in [api-contract.md](api-contract.md).

## Zero-Bundler Architecture

- **Native ES modules**: one source file is one served file, with the same imports; no bundler, no framework, no `node_modules`, no build step. A `.js` module is served as it is.
- **TypeScript modules**: a new module is `.ts`, under `web/js/`, and the `js_modules` counts of `tests/front/architecture-ceilings.json` only go down. The server removes its types as it serves it, under the same `.ts` URL, with a source map at `<file>.ts.map`. An import names the real file, `.ts` extension included. Only syntax that erases is accepted: no `enum`, `namespace` or parameter property; a type-only import is written `import type`; a class field that only declares a type is written `declare name: Type;`, otherwise it exists at run time. `web/pwa/` stays JavaScript.
- **One classic script**: `web/js/theme-boot.js` runs synchronously in `<head>` to set the theme before first render. Every other module of `web/js/` (`.js` or `.ts`) must be imported by another one, besides the entry point `web/js/app.js`.
- **New module, one line in `sw.js`**: the service worker caches the static shell from a closed `MODULES` array in `web/pwa/sw.js`. Add the module's path there, one path per line, in sorted order. Its set must equal `web/js/**/*.{js,ts}` exactly: no missing, no ghost, no duplicate.
- **New style sheet, one `<link>`**: link each `web/css/*.css` from `web/index.html` after `odea.css`; the link order is the cascade order. The set of links must match the sheets exactly.
- **Imports**: only relative specifiers (`./`, `../`, `/static/`). No bare npm specifier. Every literal specifier resolves to an existing file. Template-literal dynamic imports are for vendored libraries only.
- **No dead module**: every `web/js/**/*.{js,ts}` is referenced by `index.html` or imported by another module.

These rules are guarded by `tests/front/architecture.test.mjs`, which needs no dependency.

## Pure-Logic vs DOM Boundary (`*-pure.js`, `*-pure.ts`)

- **Non-trivial UI calculations** (sorting, filtering, layout, formatting, 3D math, WCAG tokens) go in `web/js/**/*-pure.{js,ts}`, with **zero DOM and zero browser globals**, so they are unit-testable in milliseconds.
- **DOM modules** (any other module of `web/js/`) only render and wire events. They import their pure counterpart and hold no calculation worth testing.
- **Guardrail**: after stripping comments and string literals, a `*-pure.js` file has no access to `document.`, `window.`, `localStorage.`, `sessionStorage.`, `navigator.`, `HTMLElement`, `MutationObserver`, `ResizeObserver` or `IntersectionObserver`. A data property spelled alike is not the browser global.
- **Imports from a `*-pure.js`**: only other `*-pure.js` modules and the frozen allow-list of the architecture test, the single place for shared helpers.

## Typecheck

- `*-pure.js` and `*-pure.ts` files: zero errors, `// @ts-check` on line 1 of a `.js` one, ES2022 library only (no DOM).
- Display modules: errors are driven to zero by ceilings. `python3 tools/screens_typecheck.py check` compares each file with its `// typecheck-ceiling: N` on line 1 (absent means 0). A file over its ceiling fails, and a file under it fails too until its ceiling is lowered in the same change.
- Strict check (`noImplicitAny`, `strictNullChecks`): the same command also runs it against `tests/front/screens-strict-ceilings.json`. A new module has zero strict errors. `write-strict` only lowers ceilings after errors are fixed.
- **TypeScript & test runner guardrail**: keep native Node 22 `node --test` (`erasableSyntaxOnly: true`) and `tsc --noEmit --incremental`; never introduce Vitest or Jest.
- **Never raise a ceiling, never use `@ts-nocheck`, never use `any`.** Fix with JSDoc annotations or casts. A real defect goes in a separate PR.

## Shared Helpers

- Never copy a helper into a screen module: import the shared module. All i18n tokens are in `web/js/i18n/i18n-pure.js`, UI and date formatting in `web/js/core/formats-pure.js`.
- The account and quota rules have one source of truth, `web/js/plans/account-quota-pure.js` (see #561): never copy them.

## Refresh Without Losing Focus or Filters

- Polling and SSE refresh reuse DOM nodes: scroll, focus, open menus and active filters survive a refresh. **Never rebuild a subtree the user is interacting with.**
- A language change emits `odea:lang`; formatters re-render the affected nodes without a reload.
- Pagination cursors and screen filters are kept across refresh, under screen-scoped storage keys.

## HTML and XSS Hygiene

- **No inline event handler (`on*=`) and no inline `style=` in `index.html`**. The CSP allows no inline script either: wire everything from modules.
- `.innerHTML`, `.outerHTML` and `.insertAdjacentHTML` are allowed only in the module and the count the architecture test sets. The count may only go down; prefer `textContent` and explicit DOM nodes.

## Size Caps (`tests/front/architecture.test.mjs`)

- **New JS module**: at most **600 lines**. The bilingual catalogue `i18n-pure.js` is exempt.
- **New CSS sheet**: at most **500 lines**. `web/odea.css` is growth-frozen at **2452 lines**: do not append screen rules there.
- **Pre-existing files over the cap** may count at most their frozen count in the test's tables. Shrinking passes; growing fails. Raising a frozen entry is never the fix: split the file instead.
- **Lowering a cap**: refactor the file below the new threshold (extract a `*-pure.js`, split the sheet), then lower its entry in the same PR.
