# jofotara-go

Go library for building UBL 2.1 invoices and credit notes for Jordan's JoFotara e-invoicing system, submitting them, and testing against a local mock server.

## Disclaimer

- Unofficial. Not affiliated with, endorsed by or connected to the Income and Sales Tax Department (ISTD) or the Ministry of Digital Economy and Entrepreneurship.
- Not tested against the live ISTD system. No public sandbox exists and none was used.
- The ISTD integration guide (v1.5, Arabic) has not been read. It was searched for on istd.gov.jo and the JoFotara portal again and could not be downloaded; the ISTD guides index page lists no technical guide file, and the only portal PDF reachable is the 2022 user manual. Endpoint paths, header names, document structure and response shapes come from secondary public descriptions of the guide and may be wrong. Treat every field below as unverified until checked against the guide.
- Nothing here is tax or legal advice.

## Status

Early. Unverified items, each isolated so it can be corrected in one place:

- Endpoint and headers: `Config` in `client.go` (`SubmitPath`, `ClientIDHeader`, `SecretHeader`). Defaults: `POST /core/invoices/` with `Client-Id` and `Secret-Key`.
- Request body: JSON `{"invoice": "<base64 UBL XML>"}`.
- Response fields: `EINV_STATUS`, `EINV_RESULTS`, `EINV_QR`, `EINV_NUM`, `EINV_INV_UUID`.
- Document type codes: `388` invoice, `381` credit note, with the `name` attribute `PPS` where `PP` is `01` cash or `02` credit and `S` is `1` income, `2` general, `3` special sales.
- Credit-note reference: `cac:BillingReference` with original ID, UUID and amount.
- QR: returned by the server in `EINV_QR` and exposed as `Response.QR`; the library does not generate QR codes.
- Totals: header `LineExtensionAmount` and `TaxExclusiveAmount` are the sum of line amounts after discount, `TaxInclusiveAmount` adds tax, `PayableAmount` equals it, `AllowanceTotalAmount` is the sum of line discounts. This follows plain UBL; the guide's exact rule is unverified. `Invoice.Declared` lets callers supply their own totals and `Validate` rejects any that disagree with the lines.
- Not verified at all: `InvoiceTypeCode` `name` digit meanings beyond the secondary descriptions, `PaymentMeansCode` 10 on credit notes, `ICV` additional document reference, `SellerSupplierParty` carrying the income source sequence, `TaxCurrencyCode`, line `RoundingAmount`, and the base URL.
- Guide section citations: to be added once the guide is read. The 2022 user manual on the portal confirms the three taxpayer types (income, general, special) and API credentials (client id and secret key), and gives no endpoints.

## Install

```
go get github.com/AbdAlrahmanAlQaroot/jofotara-go
```

## Build and submit

```go
inv := jofotara.Invoice{
	Kind:      jofotara.KindInvoice,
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
- Tax categories: `S` standard, `Z` exempt, `O` zero-rated (unverified).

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
 The mock checks required fields, rejects duplicate IDs and UUIDs, unknown or mismatched credit-note references, and credit notes whose total exceeds the original. It checks only what this library models; passing it does not mean ISTD would accept a document. Its QR value is a marked placeholder.

## Licence

Apache-2.0. See `LICENSE`.
