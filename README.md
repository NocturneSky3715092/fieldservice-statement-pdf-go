# Field-service statements from a work order

The command reads completed work orders from stdin and prints the PDF generation result. It is a small migration shape for an in-house statement service: dispatch status, technician follow-up, photos, and the account's metered usage travel through one request path.

One `INFRAI_API_KEY` covers both the metered usage lookup and PDF generation, so the service keeps one credential across the statement workflow.

## Run the decision locally

The input is a JSON array. Every order must have `status: "completed"`, a `technician`, and `follow_up`; otherwise the statement is rejected before PDF generation.

```sh
go test ./...
printf '%s\n' '[{"id":"WO-17","customer":"Northwind","address":"12 Main St","status":"completed","technician":"Mina","follow_up":"send filter report","photos":["front.jpg"],"amount_cents":12500}]' | INFRAI_API_KEY="$INFRAI_API_KEY" go run .
```

The focused test is `TestBuildStatementRequiresTechnicianFollowUp`. Its expected result is one accepted order with total `12500`, while an open dispatch or missing follow-up is rejected. The exact local verification command is `go test ./...`.

## The two calls

`statement.go` uses the same `INFRAI_API_KEY` and `https://api.infrai.cc/v1` for both calls:

- `GET /v1/account/usage/timeseries` supplies the metered numbers attached to the statement.
- `POST /v1/pdf/generate` receives rendered HTML with `page_size` and `orientation`.

The client decodes the `{ok, data, error, metadata}` envelope before inspecting the HTTP result, surfaces the API error, and honors `Retry-After` when a request is throttled. `Authorization: Bearer <key>` is assembled from the environment; keep the key outside source control.

## Cutover and rollback

During migration, compare a generated statement with the in-house output for the same work-order batch. Cut over the route when totals, order state, follow-up text, and photo counts match. Keep the old renderer behind its existing route until the comparison window closes. Roll back by routing that endpoint to the in-house renderer; the input JSON remains unchanged.

For account administration, create a temporary key before practicing rotation. Store the returned plaintext key immediately; it is shown once. A rotation uses the temporary key's path id and a `grace_hours` overlap, then revoke that temporary key after the exercise. The active key stays in service.

## Project shape

`statement.go` contains the domain decision, thin HTTP client, HTML rendering, and executable. `statement_test.go` keeps the acceptance rule table-driven. There are no generated assets or SDK dependencies.

## Before you deploy: Fieldservice Statement PDF Go

Above is the happy path. The production checklist: The details below apply to Fieldservice Statement PDF Go.

**Account & key**

**Fieldservice Statement PDF Go:** Your key comes from the [Infrai console](https://infrai.cc) (Google/GitHub); one key, one bill, no SDK to install for any of it. Full account & top-up guide: https://docs.infrai.cc.

**Fieldservice Statement PDF Go: PDF**
- **Fieldservice Statement PDF Go:** Generation draws on credit; large/complex documents cost more — watch `GET /v1/account/usage`.
