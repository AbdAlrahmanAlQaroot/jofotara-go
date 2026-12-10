# jofotara-go

Go library for building UBL 2.1 invoices and credit notes for Jordan's JoFotara e-invoicing system, submitting them, and testing against a local mock server.

## Status

- Early and unreleased. The API may change.
- Not affiliated with, endorsed by or connected to the Income and Sales Tax Department (ISTD) or the Ministry of Digital Economy and Entrepreneurship.
- The document structure follows public community implementations. It was not checked against ISTD's official guide, and it was not tested against the live ISTD system.
- Nothing here is tax or legal advice.

What it follows:

- `POST https://backend.jofotara.gov.jo/core/invoices/` with `Client-Id`, `Secret-Key` and `Content-Type: application/json`, body `{"invoice": "<base64 UBL XML>"}`.
- Amounts carry `currencyID="JO"` while `DocumentCurrencyCode` and `TaxCurrencyCode` are `JOD`.
- `InvoiceTypeCode` is `388` for invoices and `381` for credit notes, with a three digit `name` (scope, payment, sector).
- A default buyer (`TN` 0, "Cash customer") is sent when none is given.
- The document `AllowanceCharge` and `AllowanceTotalAmount` are emitted only when there is a discount.
- Taxed documents carry one document `TaxSubtotal` per category and rate; income documents carry no tax block.
- Sales returns (general sector credit notes) carry `BaseQuantity` 1 on each line price and a `PrepaidAmount` of 0.
- `Invoice.Validate` checks the UUID format, a numeric income source sequence, and, when `Original.TypeName` is set, that it equals the credit note type name.

Known gaps and open questions:

- Amounts use 3 decimals. The community implementations use 6 and 9, which disagree with each other, so this was left unchanged.
- Cumulative return limits and per-line return tracking are not implemented.
- Special sales: general tax is computed on the line amount plus special tax, while the VAT subtotal `TaxableAmount` is the line amount. Unverified.
- Buyer identification schemes (`NIN`, `PN`, `TN`) and the governorate code list follow one community source; the other differs.
- Acceptance: `Response.Accepted` is true for `SUBMITTED` and `ALREADY_SUBMITTED`; one community client also requires a QR code.
- The QR code comes from the server in `EINV_QR`; none is generated here.

## Sources

Structure and field facts were taken from these public projects (read through their public source, no code copied):

- [jafar-albadarneh/jofotara](https://github.com/jafar-albadarneh/jofotara), PHP SDK, MIT
- [balwahidi/jofotara-kit](https://github.com/balwahidi/jofotara-kit), TypeScript mock, validator and client, MIT

## Install

```
go get github.com/AbdAlrahmanAlQaroot/jofotara-go
```

## Build and submit

```go
inv := jofotara.Invoice{
	Kind:      jofotara.KindInvoice,
	Scope:     jofotara.ScopeLocal,
	Sector:    jofotara.SectorGeneral,
	Payment:   jofotara.PaymentCash,
	ID:        "INV-1001",
	UUID:      "6f1c0c1e-3b7e-4c47-9a3e-2d0f0a5f7a10",
	Counter:   1,
	IssueDate: time.Now(),
	Seller:    jofotara.Party{Name: "Seller", TaxNumber: "1234567", IncomeSourceSequence: "9876543"},
	Lines: []jofotara.Line{{
		Name: "Coffee", Quantity: jofotara.MustAmount("3"), UnitPrice: jofotara.MustAmount("2.500"),
		TaxCategory: jofotara.TaxStandard, TaxRate: 16,
	}},
}

client, _ := jofotara.NewClient(jofotara.DefaultConfig(clientID, secretKey))
res, err := client.Submit(ctx, inv)
```

- Amounts are fixed-point with 3 decimal places; more than 3 is rejected.
- `Invoice.Validate` runs before every build and lists all problems in a `ValidationError`.
- Credit notes set `Kind: KindCreditNote`, `Original` (ID, UUID, amount) and `Reason`.
- Non-success responses return `*APIError` carrying the status code and the raw body.
- Tax categories: `S` standard, `Z` exempt, `O` zero-rated.
- `Invoice.Declared` lets callers supply their own totals; `Validate` rejects any that disagree with the lines .
- Buyer fields: `IDScheme` (`NIN`, `PN`, `TN`), `IDNumber`, `PostalCode`, `CityCode`, `Phone`.

## Mock server

```
go run ./cmd/jofotara-mock -addr 127.0.0.1:8080
```

In Go tests use `mock.NewServer`, which returns the `*httptest.Server` and the `*Mock`:

```go
srv, m := mock.NewServer(mock.Options{ClientID: "id", SecretKey: "secret"})
defer srv.Close()
_ = m
cfg := jofotara.DefaultConfig("id", "secret")
cfg.BaseURL = srv.URL
```
 The mock checks required fields, line and header totals (`TOT-002` to `TOT-008`), returns `ALREADY_SUBMITTED` with the original QR when the same ID and UUID are sent again, rejects an ID or UUID reused with a different counterpart, unknown or mismatched credit-note references, and credit notes whose total exceeds the original. It checks only what this library models; passing it does not mean ISTD would accept a document. Its QR value is a marked placeholder.

## Licence

Apache-2.0. See `LICENSE`.
