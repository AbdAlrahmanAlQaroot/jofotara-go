# jofotara-go

Go library for building UBL 2.1 invoices and credit notes for Jordan's JoFotara e-invoicing system, submitting them, and testing against a local mock server.

## Status

- Early and unreleased. The API may change.
- Unofficial. Not affiliated with, endorsed by or connected to the Income and Sales Tax Department (ISTD) or the Ministry of Digital Economy and Entrepreneurship.
- Built against ISTD's JoFotara technical guide for linking to the national invoicing system, version 1.5 (Arabic, dated 2026/5/12, approved 2026/5/14, 107 pages). Page numbers below are that guide's. Re-check the current guide before relying on this library.
- Cross-checked with two community implementations (both MIT). Where they differ from the guide, the guide is followed.
- Not tested against the live ISTD system.
- Nothing here is tax or legal advice.

What it follows in the guide:

- Submission (p.96): `POST https://backend.jofotara.gov.jo/core/invoices/` with `Client-Id`, `Secret-Key` and `Content-Type: application/json`, body `{"invoice": "<base64 UBL XML>"}`.
- Structure (p.10, p.102): UBL 2.1 `Invoice` with the `cac`, `cbc` and `ext` namespaces, the opening `Invoice` tag on a single line.
- Amounts (p.18, p.39): `currencyID="JO"` on amounts while `DocumentCurrencyCode` and `TaxCurrencyCode` are `JOD`.
- Type code and name (p.12, p.24, p.58): `388` for invoices and `381` for returns, with a three digit `name` for scope, payment and sector; a return takes the type name and currency of the original.
- Income documents (p.11-31): no tax block. General and special documents (p.32-84): a document `TaxTotal` with `TaxAmount` only.
- Totals (p.18, p.39, p.64-66): the document `AllowanceCharge` and `AllowanceTotalAmount` are always present; `TaxExclusiveAmount` is the sum of quantity times price, `TaxInclusiveAmount` and `PayableAmount` the sum of line rounding amounts.
- Lines (p.20, p.41, p.67): `LineExtensionAmount` is quantity times price minus discount; `S`, `Z` and `O` tax categories with `Percent` (p.42); special sector lines carry the special tax subtotal (`OTH`) before the general one.
- Returns (p.23-31, p.45-56, p.72-84): `BillingReference`, `PaymentMeans` with the reason, return line subtotals with `TaxableAmount`; general sector returns add `BaseQuantity` 1 to each line price (p.53).
- Buyer (p.16-17, p.101): identification types `NIN`, `PN`, `TN`, postal code up to 5 digits, governorate codes, phone 9 to 14 digits, buyer name required for credit invoices and for cash invoices above 10000 JOD or the equivalent in foreign currencies.
- Currency (p.13): `Invoice.Currency` is restricted to the 17 listed codes (USD, EUR, SAR, AED, OMR, GBP, QAR, KWD, BHD, AUD, CAD, JPY, CHF, TRY, SYP, EGP, SEK) plus the default JOD; one currency for the whole invoice.
- Response (p.97-100): `EINV_STATUS` of `SUBMITTED`, `ALREADY_SUBMITTED` or `NOT_SUBMITTED`, `EINV_RESULTS`, `EINV_QR`, `EINV_NUM`, `EINV_INV_UUID`.

Where the guide is silent and a community choice was kept:

- Foreign-currency cash invoices: the guide defines no exchange rate field, says a currency change applies to the whole invoice (p.13), and its samples label every amount `currencyID="JO"` (p.18), so this library cannot compute the JOD equivalent from the document. Set `Invoice.JODEquivalent` to the JOD value of the invoice and the 10000 JOD limit is applied to it; when it is not set, the buyer name is required for every foreign-currency cash invoice. `JODEquivalent` is never sent to ISTD.

- A default buyer (`TN` 0, "Cash customer") is sent when none is given and the buyer is optional.
- `Invoice.Validate` requires a numeric income source sequence and, when `Original.TypeName` is set, that it equals the credit note type name. The UUID is only required to be non-empty, since the guide's own sample UUID is not in canonical form.
- No explicit `Accept` header is sent.

Known gaps and open questions:

- Amounts use 3 decimals. The guide allows up to 9 with a tolerance of 0.001 (p.20, p.39), so more than 3 is rejected here.
- Cumulative return limits and per-line return tracking (p.23) are not implemented.
- Tax `Percent` accepts 0 to 100. The guide lists 16, 10, 8, 7, 5, 4, 3, 2, 1 and 0 (p.42) and says other rates return HTTP 500 (p.101).
- Acceptance: `Response.Accepted` is true for `SUBMITTED` and `ALREADY_SUBMITTED`; one community client also requires a QR code.
- The QR code comes from the server in `EINV_QR`; none is generated here.

## Sources

- ISTD technical guide v1.5, published on istd.gov.jo (not redistributed here).
- Community implementations, read through their public source, no code copied:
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
- `Invoice.Declared` lets callers supply their own totals; `Validate` rejects any that disagree with the lines.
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
