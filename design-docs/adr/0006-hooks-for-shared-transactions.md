# ADR 0006: Hooks for changes that span modules in one transaction

- **Date**: 2026-12-18
- **Status**: Proposed (records how the code already works; proposed by Claude in the pre-release review)
- **Related**: [ADR 0005](0005-module-table-ownership.md), [C4 level 3](../12-c4-l3-components.md), LEND-050, WISH-040

## Context

Each module owns its tables (ADR 0005). Some changes must still change two modules at once, atomically:

- A copy leaves the library (sold, lost, deleted as a mistake): its open loan in `lending` must close with the same reason.
- A copy joins the library: the adder's matching open wishlist entry in `wish` must close as "got it".

Both are started by `catalog`, but `lending` and `wish` already depend on `catalog` (they ask it about copies and items). Calling them from `catalog` would make an import cycle; an event bus or outbox would make the second change happen later, so a crash in between would leave a loan open on a copy that is gone.

## Decision

The module that starts the change declares a hook type and calls it **inside its own transaction**, passing the `*sql.Tx`:

```go
// catalog
type CopyLeftHook  func(ctx context.Context, tx *sql.Tx, a identity.Actor, now time.Time, copyID, reason string) error
type CopyAddedHook func(ctx context.Context, tx *sql.Tx, a identity.Actor, now time.Time, itemID string) error
```

`app` connects them once at start (`Catalog.CopyLeft = Lending.CopyLeft`, `Catalog.CopyAdded = Wish.CopyAdded`). Since 1.0.1 `identity` has one too: `Identity.OnUserRemoved = Shares.UserRemoved` ends the shared lists of a removed family member. The hook writes only its own module's tables. If it returns an error, the whole change is rolled back.

## Consequences

- No import cycles; dependencies still point one way (`lending`, `wish` → `catalog`).
- Both changes commit or neither does. Tests of `catalog` run with no hook or a fake one.
- A hook runs inside the writer transaction, so it must be short and must not call the network. Slow follow-up work is queued as a job in the same transaction instead (outbox, C4 level 3).
- New hooks are added the same way: a type in the starting module, wiring in `app`, a test in the receiving module.
