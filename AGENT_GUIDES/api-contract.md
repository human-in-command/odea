# API Contract: Response Types, OpenAPI and Generated Screen Types

The server decides, the screen displays: their contract comes from the Go response types ([axiom 6](axioms.md#the-architecture)).

## Response Types

- A response is a named Go structure, one type per shape, with no `map[string]any` and no `any` field. JSON that is free by nature is a `json.RawMessage`.
- A value from a closed list is a named type of `server/internal/domain/`, sent as a code. The screen writes the sentence.
- Before changing the type of a value, find every place that reads it: `v, _ := x["key"].(bool)` becomes false without any error when the type changes.
- A nil pointer stored in an `any` field is written as `null` instead of being absent.
- A route or payload change updates `server/api/openapi.v3.yaml` in the same change.
- `server/api/openapi.v3.yaml` keeps hand-written operation summaries, parameters, the request
  bodies not generated yet,
  non-2xx responses, security, and custom `x-*` extensions; its `2xx` response schemas, component
  response schemas, and missing Go routes are generated from Go types by
  `cd server && go run ./cmd/odea-webcontract -openapi api/openapi.v3.yaml -write-openapi` (when adding
  a route whose neighbors disagree on `security`, declare its `security` and `summary` in
  `server/api/openapi.v3.yaml`, then run `-write-openapi`). CI runs
  `cd server && go run ./cmd/odea-webcontract -openapi api/openapi.v3.yaml` and fails when
  `server/api/openapi.v3.yaml` differs from what the Go types produce.
- The request bodies are generated from the struct each handler decodes and its `api` tag (`apiui` for the screen routes,
  words in `request_tags.go`). The fields on which the document and the server differ are recorded in
  `server/internal/webcontract/testdata/request_gaps.txt`, which a test compares, a nested field
  named by its path. The routes the document omits, and those whose body is not read from a struct, are listed in
  `server/internal/webcontract/request_scope.go`. A body a handler decodes into a map
  is written from a declared struct, whose fields the generator compares with the keys read, unless the handler re-encodes
  the map into that struct, whose fields a test of its package then holds to the accepted keys. Where a handler reads raw JSON or stores
  it whole, its documented form is a struct named by the `type=` or `items=` word of the tag.

## Generated Screen Types

- `tests/front/types/api.generated.d.ts` is written from the Go response types by
  `cd server && go run ./cmd/odea-webcontract`: one interface per Go type a route writes, and `Routes`,
  the response of each JSON route keyed by its Go pattern. Never edit it by hand: CI runs
  `go run ./cmd/odea-webcontract -check` and fails when the file differs from the Go types.
- Live events are the closed list of `server/internal/domain/live_events.go`: a new event adds its name, its
  payload struct and its line in `LiveEvents`, which the generator declares as `DomainLiveEvents`.
- A screen names the route it reads on its `api()` call: `/** @type {Reply<'GET /api/v3/ui/usage'>} */`,
  with a `Reply` typedef importing the generated file. `tests/front/web-contract.test.mjs` checks that
  the named route is the one the call reads. A response kept in a module variable carries the type of its
  route too: `/** @type {Reply<'GET /api/v3/ui/usage'> | null} */ let usage = null;`.
- Mapping: a pointer, slice or map may encode as `null` (`T | null`, `T[] | null`); `omitempty` and
  `omitzero` make the key optional; `time.Time` is a `string`; a named string type with constants is the
  union of its values; an interface with an unexported method is the union of the package types that
  implement it; `any`, `map[string]any` and `json.RawMessage` are `Untyped`. A type with its own
  `MarshalJSON` declares its shape with a `WebContractType() string` method returning a constant,
  otherwise the generator fails.
- The `Untyped` count has a descending ceiling in `tests/front/types/api-untyped-ceiling.json`: type the
  Go response, regenerate, and lower the ceiling in the same change.
- The hand-written types of `tests/front/types/api.d.ts` give way to the generated ones, screen by screen.
