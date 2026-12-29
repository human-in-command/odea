# API Contract: Response Types, OpenAPI and Generated Screen Types

The server decides, the screen displays: their contract comes from the Go response types ([axiom 6](axioms.md#the-architecture)).

## Response Types

- A response is a named Go structure, one type per shape. No `map[string]any` and no `any` field. JSON that is free by nature is a `json.RawMessage`.
- A value from a closed list is a named type of `domain/`, sent as a code. The screen writes the sentence.
- **Before changing the type of a value, find every place that reads it.** `v, _ := x["key"].(bool)` becomes `false` without any error when the type changes.
- A nil pointer stored in an `any` field is written as `null`, not left absent.
- A type with its own `MarshalJSON` declares its shape with a `WebContractType() string` method returning a constant; the generator fails otherwise.
- **A route or payload change updates `server/api/openapi.v3.yaml` in the same change.** Its `2xx` schemas and component schemas are generated from the Go types: regenerate them with `cd server && go run ./cmd/odea-webcontract -openapi api/openapi.v3.yaml -write-openapi`. The summaries, parameters, non-2xx responses, security and `x-*` extensions are written by hand.
- When adding a route whose neighbors disagree on `security`, declare its `security` and `summary` in the document first, then regenerate.
- **A request body is read from the struct its handler decodes.** The words of the `api` tag are in `server/internal/webcontract/request_tags.go`. A body decoded into a map is written from a declared struct, whose fields the generator compares with the keys read; a route the document omits, or whose body is not read from a struct, is listed in `server/internal/webcontract/request_scope.go`. A map re-encoded into a struct needs, in its handler's package, a test that holds the struct's fields to the accepted keys. A field the document and the server disagree on is recorded in `server/internal/webcontract/testdata/request_gaps.txt`, which a test compares. Raw JSON stored whole is documented as a named struct, named by the `type=` or `items=` word of the tag.

## Generated Screen Types

- `tests/front/types/api.generated.d.ts` is written from the Go response types by `cd server && go run ./cmd/odea-webcontract`. **Never edit it by hand.** CI runs `go run ./cmd/odea-webcontract -check` and fails when the file differs from the Go types.
- **A live event** is a closed list in `domain/live_events.go`. A new event adds its name, its payload struct and its line in `LiveEvents`.
- **A screen names the route it reads** on its `api()` call, with `/** @type {Reply<'GET /api/v3/ui/usage'>} */`. `tests/front/web-contract.test.mjs` checks that the named route is the one the call reads. A response kept in a module variable carries the type of its route too.
- **The `Untyped` count has a descending ceiling** in `tests/front/types/api-untyped-ceiling.json`. Type the Go response, regenerate, and lower the ceiling in the same change.
- Only the generated types in `tests/front/types/api.generated.d.ts` exist; hand-written `api.d.ts` has been removed.
