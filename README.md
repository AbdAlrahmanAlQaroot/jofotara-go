# jofotara-go

Go library for building UBL 2.1 invoices and credit notes for Jordan's JoFotara e-invoicing system, submitting them, and testing against a local mock server.

## Disclaimer

- Unofficial. Not affiliated with, endorsed by or connected to the Income and Sales Tax Department (ISTD) or the Ministry of Digital Economy and Entrepreneurship.
- Not tested against the live ISTD system. No public sandbox exists and none was used.
- Written against the ISTD technical guide for linking to the national invoicing system (Arabic), version 1.5, dated 2026/5/12, approved 2026/5/14, 107 pages, published on istd.gov.jo. Page numbers below refer to that PDF. Re-check the current guide before relying on this library; it can change.
- Nothing here is tax or legal advice.

## Status

Checked against the guide (page numbers are the guide's):

- Endpoint and headers (p.96): `POST https://backend.jofotara.gov.jo/core/invoices/` with headers `Client-Id`, `Secret-Key` and `Content-Type: application/json`. Body `{"invoice": "<base64 UBL XML>"}`. Configurable in `Config` (`BaseURL`, `SubmitPath`, `ClientIDHeader`, `SecretHeader`).
- Response (p.97-100): `EINV_RESULTS` (`status`, `INFO`, `WARNINGS`, `ERRORS` with `type`, `status`, `EINV_CODE`, `EINV_CATEGORY`, `EINV_MESSAGE`), `EINV_STATUS` (`SUBMITTED`, `ALREADY_SUBMITTED`, `NOT_SUBMITTED`), `EINV_SINGED_INVOICE` (spelled that way in the guide), `EINV_QR`, `EINV_NUM`, `EINV_INV_UUID`. `Response.Accepted` is true only for `SUBMITTED` and `ALREADY_SUBMITTED`. `NOT_SUBMITTED` is returned with a non-200 status and surfaces as `*APIError`.
- Type codes (p.12, p.33, p.58): `388` invoice, `381` credit note. The `name` attribute is three digits: invoice scope, payment, sector. Scope is `0` local, `1` export, `2` development zone, `3` transit, `4` foreign trade, `5` free-zone transfer. Payment is `1` cash, `2` credit. Sector is `1` income, `2` general sales, `3` special sales. Export, transit, foreign trade and free-zone invoices must be 0 percent with category `O` for sales sectors; development-zone invoices need the buyer tax number.
- Invoice header (p.12-14, p.33-35): `ProfileID`, `ID`, `UUID`, `IssueDate` (yyyy-mm-dd), `InvoiceTypeCode`, `Note`, `DocumentCurrencyCode`, `TaxCurrencyCode`, and the `ICV` `AdditionalDocumentReference` with the taxpayer counter.
- Seller (p.15, p.35): postal address country `JO`, `PartyTaxScheme` with the tax number and `VAT`, `PartyLegalEntity` registration name. Income source sequence goes in `SellerSupplierParty` (p.18, p.38).
- Buyer (p.16-17, p.36-37): `PartyIdentification` with `schemeID` `NIN`, `PN` or `TN`, postal zone (max 5 digits), governorate code (`JO-AM`, `JO-IR` and so on), tax scheme `VAT`, name, and `AccountingContact/Telephone` (9 to 14 digits).
- Credit notes (p.22-31, p.45-56): `BillingReference/InvoiceDocumentReference` with original `ID`, `UUID` and total in `DocumentDescription`, `PaymentMeans` code `10` with the reason in `InstructionNote`, and line `TaxableAmount` in the tax subtotal.
- Totals (p.18-19, p.39-41): `TaxExclusiveAmount` is the sum of quantity times unit price before discount. `TaxInclusiveAmount` and `PayableAmount` are the sum of line `RoundingAmount` (line amount after discount plus tax). `AllowanceTotalAmount` and the document-level `AllowanceCharge` are the sum of line discounts, because the system does not accept a discount on the invoice as a whole (p.39). There is no header `LineExtensionAmount`. Header `TaxTotal` is the sum of line tax and is omitted for income invoices.
- Lines (p.20-21, p.41-44): `LineExtensionAmount` is quantity times unit price minus discount. `TaxAmount` is that amount times the rate, `RoundingAmount` is the amount plus tax. Categories `S` (rate above 0), `Z` (exempt), `O` (zero rated). Income invoices have no line tax block.
- Special sales (p.57-71): lines can carry `SpecialTax`; it is emitted as an `OTH` tax subtotal, general tax is computed on the line amount plus special tax, and `RoundingAmount` is the line amount plus special tax plus general tax.

Not covered or not settled by the guide text:

- Consumer price (`سعر المستهلك`) handling for general and special tax (p.85-94) is not implemented.
- Special-tax amounts are taken as given from the caller; their calculation rules are not modelled.
- Accepted `Percent` values: the guide lists 16, 10, 8, 7, 5, 4, 3, 2, 1, 0 in one place and `1,2,3,4,5,7,8,10,16..` in another. The library accepts 0 to 100 and leaves enforcement to ISTD (a rate outside the approved list returns HTTP 500, p.101).
- Credit-note buyer data must match the original invoice (p.26); the library does not store originals, so it cannot check this.
- Amount precision: the guide allows up to 9 decimals; this library uses 3.
- The QR code is returned by the server in `EINV_QR` and exposed as `Response.QR`; the library does not generate QR codes.
- Behaviour against the live service is unverified.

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
- Tax categories: `S` standard, `Z` exempt, `O` zero-rated (guide p.42).
- `Invoice.Declared` lets callers supply their own totals; `Validate` rejects any that disagree with the lines under the guide's rules.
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
 The mock checks required fields, line and header totals under the guide's rules (`TOT-002` to `TOT-008`), returns `ALREADY_SUBMITTED` with the original QR when the same ID and UUID are sent again, rejects an ID or UUID reused with a different counterpart, unknown or mismatched credit-note references, and credit notes whose total exceeds the original. It checks only what this library models; passing it does not mean ISTD would accept a document. Its QR value is a marked placeholder.

## Licence

Apache-2.0. See `LICENSE`.
