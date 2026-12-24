---
PLAN: "fix: crud answers the caller the error of a WaitForReply external call"
EXECUTOR: jules
REVIEWER: none
---

> Read AGENTS.md at the repo root before any change.
> **Finish by yourself:** when the delivery check passes, commit, push and open the pull request. Never ask whether to
> proceed or finalize — nobody answers, and a session that waits ends without your work. Commit after every stage.
> Never run `git reset`, `git restore`, `git checkout -- <file>` or `git stash` on your own work.
> **Publishing:** you publish only by OPENING THE PULL REQUEST. Submit after EACH stage that compiles and keep committing.
> **Never ask a yes/no question about progress**; ask only when a signature in this plan is wrong, and name the symbol.

## Status: executed locally (2026-12-24), owner chose option A

Deviations from the stages below, already applied:
- `ErrCallTimedOut` is `model.Unreachable` (new type in `webtyp.com/model`, kind `ErrorUnreachable`, 503), not a private
  type in crud: `langc` only extracts `model` error types, so a private type left the 503 text untranslated. `langc`
  now also extracts `model.Forbidden` (it was missing) and `model.Unreachable`; skill **langc** updated.
- `TestExternalCalls_WaitForReply`: the timeout step runs last (its call never returns; a later step raced with it).
- `langc sync .` leaves 3 reuse warnings that predate this plan: they are typed constants (`model.Invalid`…), which
  cannot be split the way `fmt.Err` can.
- Gates: model ✅, lang ✅, crud ✅, alert_manager ✅ (local replace), publicsite ✅, organization ✅,
  appointment_booking `TestOnline*` ✅ against local crud (replace removed afterwards).

## The defect

A rule answers `crud.ApplyAndPublish(SomeCall{})` for a call declared `Mode: model.WaitForReply`. crud commits the
write, then runs the call inline (`executeReplies` → `executeWaitForReply` in `call_exec.go`). When the call returns an
error or does not answer within `MaxWaitSeconds`, `executeWaitForReply` only calls `Queue.MarkFailedAttempt` and
returns nothing: the handler answers success (`200` with the record on create, `204` on update/delete).

The browser cannot tell the call failed, let alone why. Seen in production code:

| Consumer | Call | What the person sees today when the call fails |
|---|---|---|
| `veltylabs/modules/payment_manager` `OnlinePaymentRequest` | `GatewayStart` returns `ErrGatewayFailed` (`model.Invalid`) | `ui/paymentstep.go` gets `err == nil` and runs `Navigate("")` (empty `RedirectUrl`) |
| `cerover/modules/appointment_booking` `OnlineReservation` | `Process` | reservation stays `pending`; the pay button later shows the generic `ErrPaymentsUnavailable` |
| `webtyp/alert_manager` `AlertChannelReload` | `Reload` returns the configuration problem | nothing; its doc says «si hay un problema de configuración lo devuelve» but it never arrives |
| `webtyp/publicsite` (local) | could not use `ExternalCalls` for «Publicar» for this reason; the publish runs inside the Update rule instead | — |

The current test even asserts the defect: `tests/external_calls_test.go` step 2,
`"create itself succeeded, call failed in background"`.

## Owner decision (pending)

**Q1 — What does the caller get when a `WaitForReply` call fails after the commit?**

**A (recommended) — the write stays saved, the caller gets the call's error.** One change in crud; consumers keep
their code (their UIs already handle `err != nil`).

```go
// call_exec.go — executeReplies answers the first failure; every queued call still runs.
func executeReplies(entity StoredEntity, user CurrentUser, replies []pendingReply) error

// stored_entity_create.go (and update, delete, file) — after publishing:
if err := executeReplies(c.entity, currentUser, allReplies); err != nil {
	router.WriteError(ctx, err) // model.Invalid("gateway request failed") → 400 with its text; unclassified → 500 «internal error», logged
	return
}
```

| Call result | Today | With A |
|---|---|---|
| answered in time, nil error | `200` record / `204` | same |
| `model.Kinded` error (e.g. `model.Invalid("gateway request failed")`) | `200` / `204` | status of its kind, its text |
| unclassified error (`fmt.Err`, driver error) | `200` / `204` | `500` «internal error», text in the log only |
| no answer within `MaxWaitSeconds` | `200` / `204` | `503` `ErrCallTimedOut` |

Cost: the record is committed although the caller got an error. A client that retries a create **with the same id**
hits `alreadyStored` (`stored_entity_create.go:50`) and the call does not run again; a new press (new id, or a new
update) runs it again. The three consumers above use a new id or a new update on each press.

**B — the record carries the failure, the call answers success.** Each definition names a field crud fills with the
error text (`ExternalCallDefinition{..., SavesFailureIn: "failure"}`); the client reads it from the returned record.
Needs a new field in `model`, `definitionc` and `definitioncheck`, works only for create (update/delete answer `204`
with no body), and every consumer's UI must learn to read the field. Not recommended: three repos and a second way to
report an error.

**Q2 — out of this plan, to note:** on timeout the goroutine keeps running and its late result is thrown away, and the
call is marked `failed` (`externalcalls.failAttempt` retries only `RetryInBackground`). `docs/EXTERNAL_CALLS_DRAFT.md`
says instead «if it times out the intent stays `pending` and the executor takes over (no lost charge)». For a payment,
a charge that succeeds after the timeout is recorded as failed. This plan does not change it; it needs its own plan
in `crud` + `externalcalls`.

## Tools

```bash
go install webtyp.com/devflow/cmd/gotest@latest
go install webtyp.com/lang/cmd/langc@latest
export PATH="$PATH:$(go env GOPATH)/bin"
export GOPRIVATE='webtyp.com/*,github.com/veltylabs/*' GOFLAGS=-mod=mod
```

Never write lines into `go.mod`/`go.sum` by hand; only `go get` and `go mod tidy` write them. If a module cannot be
fetched, stop and say so in the PR.

## APIs used

| Symbol | Signature | Where |
|---|---|---|
| `router.WriteError` | `func WriteError(ctx Context, err error)` — status from `model.KindOf(err)`; `ErrorInternal` answers «internal error» and keeps the text for the log | `webtyp.com/router` `problem_write.go` |
| `model.ErrorUnreachable` | `ErrorKind`; `router.StatusOf` maps it to `503` | `webtyp.com/model` `error.go` |
| `model.Kinded` | `interface { error; Kind() ErrorKind }` | `webtyp.com/model` `error.go` |
| `CallQueue.MarkFailedAttempt` | `MarkFailedAttempt(id string, call model.ExternalCallDefinition, reason string) error` | this repo, `result.go` |
| `crud.LoopbackActingAsWithQueue` | `func(pub events.Publisher, userID string, q CallQueue, mods ...Module) router.Caller` | this repo, `loopback.go` |

If a signature in the published tag differs from this table, stop and name the symbol in the PR; never adapt it by guessing.

## Stage 1 — diagram

`docs/diagrams/WRITE_FLOW.md`: replace the line

```
    EC -->|"WaitForReply"| EX["run inline within MaxWaitSeconds"]
```

with

```
    EC -->|"WaitForReply"| EX["run inline within MaxWaitSeconds"]
    EX -->|"answered, nil error"| EXOK["save the fields it returned; answer the write"]
    EX -->|"error"| EXERR["call marked failed; the write stays saved; the caller gets the error (its kind, or 500)"]
    EX -->|"no answer in time"| EXTO["call marked failed; the write stays saved; the caller gets ErrCallTimedOut (503)"]
```

and add walkthrough item 10:

> 10. **WaitForReply answers the caller:** after the commit and the publish, crud runs each `WaitForReply` call inline.
> Every queued call runs; the first failure is the answer of the write. A classified error (`model.Kinded`) reaches the
> caller with its status and text; an unclassified one becomes `500` «internal error» with the detail in the log; no
> answer within `MaxWaitSeconds` is `ErrCallTimedOut` (`503`). The record stays saved in every case.

## Stage 2 — failing tests

`tests/external_calls_test.go`, in `TestExternalCalls_WaitForReply`:

- add `"strings"` to the imports;
- in the call function, `case "fail":` returns `nil, model.Invalid("card declined")` (was `fmt.Err("card declined")`);
- add `case "unclassified": return nil, fmt.Err("driver broke")`;
- replace step 2 and step 3 with:

```go
	// 2. Failure: the provider refused -> the call fails without retry and the caller gets its text.
	callBehavior = "fail"
	err = nil
	caller.Call(operationOf(model.Create), &crud.CreateArgs{Records: []model.Model{&tRec{ID: "r-fail", Name: "item"}}}, nil, func(e error) { err = e })
	if err == nil || !strings.Contains(err.Error(), "card declined") {
		t.Fatalf("expected the caller to get 'card declined', got %v", err)
	}
	if queue.calls["call-2"].state != "failed" || queue.calls["call-2"].lastError != "card declined" {
		t.Fatalf("expected call-2 failed with 'card declined', got %s %q", queue.calls["call-2"].state, queue.calls["call-2"].lastError)
	}
	var saved tRec
	if e := store.ReadOne(&saved, "r-fail"); e != nil {
		t.Fatalf("the write must stay saved when its call fails: %v", e)
	}

	// 3. Timeout: no answer within MaxWaitSeconds -> marked failed, the caller gets ErrCallTimedOut.
	callBehavior = "timeout"
	err = nil
	caller.Call(operationOf(model.Create), &crud.CreateArgs{Records: []model.Model{&tRec{ID: "r-timeout", Name: "item"}}}, nil, func(e error) { err = e })
	if err == nil || !strings.Contains(err.Error(), string(crud.ErrCallTimedOut)) {
		t.Fatalf("expected ErrCallTimedOut, got %v", err)
	}
	if queue.calls["call-3"].state != "failed" || queue.calls["call-3"].lastError != "timeout" {
		t.Fatalf("expected call-3 failed with 'timeout', got %s %q", queue.calls["call-3"].state, queue.calls["call-3"].lastError)
	}

	// 4. Unclassified error -> the caller gets the generic internal error, never the detail.
	callBehavior = "unclassified"
	err = nil
	caller.Call(operationOf(model.Create), &crud.CreateArgs{Records: []model.Model{&tRec{ID: "r-raw", Name: "item"}}}, nil, func(e error) { err = e })
	if err == nil || strings.Contains(err.Error(), "driver broke") {
		t.Fatalf("expected a generic error without the detail, got %v", err)
	}
```

New test in the same file, for the update path (`204` today):

```go
// TestExternalCalls_WaitForReplyErrorReachesTheUpdateCaller: an update whose WaitForReply call fails answers the error, not 204.
func TestExternalCalls_WaitForReplyErrorReachesTheUpdateCaller(t *testing.T) {
	store := newMemStore()
	queue := newFakeQueue(store)
	callDef := model.ExternalCallDefinition{Name: "publish", Mode: model.WaitForReply, MaxWaitSeconds: 1}
	mod := &testModule{
		table: crud.StoredEntity{
			Model:         &tRec{},
			NewList:       func() model.ModelSlice { return &tRecList{} },
			Store:         store,
			Rules:         declareRules(model.AllActions, model.Update),
			ExternalCalls: []model.ExternalCallDefinition{callDef},
			Calls: map[string]crud.ExternalCallFunc{
				"publish": func(a crud.CurrentUser, rec model.Model, key crud.IdempotencyKey) (crud.FieldsToSave, error) {
					return nil, model.Conflict("site not published: turn it on first")
				},
			},
			Update: func(a crud.CurrentUser, tx crud.Tx, old, next model.Model, fields []string) (crud.RuleAnswer, error) {
				return crud.ApplyWithoutPublishing(fakeCall{name: "publish"}), nil
			},
		},
	}
	caller := crud.LoopbackActingAsWithQueue(&eventRecorder{}, "u1", queue, mod)
	var err error
	caller.Call(operationOf(model.Create), &crud.CreateArgs{Records: []model.Model{&tRec{ID: "s1", Name: "site"}}}, nil, func(e error) { err = e })
	if err != nil {
		t.Fatalf("setup create: %v", err)
	}
	caller.Call(operationOf(model.Update), &crud.UpdateArgs{IDs: []string{"s1"}, Fields: []string{"name"}, Record: &tRec{Name: "site 2"}}, nil, func(e error) { err = e })
	if err == nil || !strings.Contains(err.Error(), "turn it on first") {
		t.Fatalf("expected the update caller to get the call's error, got %v", err)
	}
	var saved tRec
	_ = store.ReadOne(&saved, "s1")
	if saved.Name != "site 2" {
		t.Fatalf("the update must stay saved when its call fails, got name %q", saved.Name)
	}
}
```

`docs/TESTS.md`: change the row of `TestExternalCalls_WaitForReply` to
`| [TestExternalCalls_WaitForReply](../tests/external_calls_test.go) | WaitForReply answered in time updates fields; an error or timeout fails without retry, keeps the write and answers the caller the error (its kind, ErrCallTimedOut 503, or a generic 500) |`
and add below it
`| [TestExternalCalls_WaitForReplyErrorReachesTheUpdateCaller](../tests/external_calls_test.go) | an update whose WaitForReply call fails answers the error instead of 204 and keeps the update |`.

Run `gotest`: these tests must fail now. Commit.

## Stage 3 — the fix

`errors.go`, after the `ruleError` block, add:

```go
// callTimedOut is a WaitForReply call that did not answer within MaxWaitSeconds: the other side is unreachable (503).
type callTimedOut string

func (e callTimedOut) Error() string           { return string(e) }
func (callTimedOut) Kind() model.ErrorKind     { return model.ErrorUnreachable }

const ErrCallTimedOut callTimedOut = "crud: the external service did not answer in time; the change was saved"

// ErrNoCallHandler is a call declared in ExternalCalls with no function in Calls: a wiring bug, answered as 500.
const ErrNoCallHandler ruleError = "crud: no function is registered for this external call"
```

`call_exec.go`: replace `executeReplies` and `executeWaitForReply` with:

```go
// executeReplies runs every WaitForReply call of a committed write and answers the first failure, nil when all answered.
func executeReplies(entity StoredEntity, user CurrentUser, replies []pendingReply) error {
	var first error
	for _, pr := range replies {
		if err := executeWaitForReply(entity, user, pr.rec, pr.id, pr.callID, pr.def); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// executeWaitForReply runs one call inline, settles it in the queue and answers why it failed, nil when it answered.
func executeWaitForReply(entity StoredEntity, user CurrentUser, rec model.Model, recordID, callID string, def model.ExternalCallDefinition) error {
	fn := entity.Calls[def.Name]
	if fn == nil {
		_ = entity.Queue.MarkFailedAttempt(callID, def, ErrNoCallHandler.Error()+": "+def.Name)
		return ErrNoCallHandler
	}
	waitMs := int(def.MaxWaitSeconds * 1000)
	if waitMs <= 0 {
		waitMs = 10000
	}

	type callResult struct {
		fields FieldsToSave
		err    error
	}
	done := make(chan callResult, 1)
	go func() {
		fields, err := fn(user, rec, IdempotencyKey(callID))
		done <- callResult{fields: fields, err: err}
	}()

	timedOut := make(chan struct{})
	timer := time.AfterFunc(waitMs, func() {
		close(timedOut)
	})
	defer timer.Stop()

	select {
	case res := <-done:
		if res.err != nil {
			_ = entity.Queue.MarkFailedAttempt(callID, def, res.err.Error())
			return res.err
		}
		if len(res.fields) > 0 {
			if err := entity.Store.UpdateFields(rec, recordID, res.fields); err != nil {
				_ = entity.Queue.MarkFailedAttempt(callID, def, err.Error())
				return err
			}
		}
		_ = entity.Queue.MarkDone(callID)
		return nil
	case <-timedOut:
		_ = entity.Queue.MarkFailedAttempt(callID, def, "timeout")
		return ErrCallTimedOut
	}
}
```

The four call sites — replace `executeReplies(...)` alone on its line with the block below, keeping their arguments:

| File | Line today | Arguments |
|---|---|---|
| `stored_entity_create.go` | 178 | `c.entity, currentUser, allReplies` |
| `stored_entity_update.go` | 174 | `entity, currentUser, allReplies` |
| `stored_entity_delete.go` | 102 | `entity, currentUser, allReplies` |
| `stored_entity_file.go` | 82 | `c.entity, currentUser, res.replies` |

```go
		if err := executeReplies(c.entity, currentUser, allReplies); err != nil {
			router.WriteError(ctx, err)
			return
		}
```

Keep the order: publish first, then `executeReplies` (the write is committed and announced whatever the call does).

Check: `grep -n "executeReplies(" stored_entity_*.go` → 4 lines, each inside `if err := ...`.

Run `gotest`. Commit.

## Stage 4 — translations

Run `langc sync .`, fill every empty value it reports for the two new texts (and any other empty value it lists) in all
languages of `lang.json`. `langc sync .` must end with zero untranslated keys and zero reuse warnings. Commit.

## Stage 5 — documentation

- `docs/ARCHITECTURE.md` line 28: replace «`WaitForReply` runs inline with a timeout;» with «`WaitForReply` runs inline
  after the commit within `MaxWaitSeconds`, and its failure is the answer of the write (its kind, `ErrCallTimedOut`
  503, or a generic 500) while the write stays saved;».
- `../docs/EXTERNAL_CALLS_DRAFT.md` is in another repo: do not touch it.

Commit.

## Delivery check

1. `gotest` passes (it builds and vets). A PR that does not compile, or whose tests could not run, is a failed delivery.
2. `grep -n '"create itself succeeded' tests/external_calls_test.go` → empty.
3. `langc sync .` → zero untranslated keys, zero reuse warnings.

Stuck for 30 minutes: open the PR anyway, listing what fails.

## After this plan (not for the executor)

- `publicsite`: move «Publicar» from the Update rule to `ExternalCalls: {Name: "Publish", Mode: model.WaitForReply}`.
- `payment_manager`, `appointment_booking`, `alert_manager`: their UIs already show `err`; check each in the browser.
- Q2 (late answer after a timeout) gets its own plan.

## Stages

| # | Stage | Files |
|---|---|---|
| 1 | Diagram | `docs/diagrams/WRITE_FLOW.md` |
| 2 | Failing tests | `tests/external_calls_test.go`, `docs/TESTS.md` |
| 3 | Fix | `errors.go`, `call_exec.go`, `stored_entity_create.go`, `stored_entity_update.go`, `stored_entity_delete.go`, `stored_entity_file.go` |
| 4 | Translations | `lang.json` |
| 5 | Documentation | `docs/ARCHITECTURE.md` |
