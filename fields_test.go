package jofotara_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	jo "github.com/AbdAlrahmanAlQaroot/jofotara-go"
)

func build(t *testing.T, inv jo.Invoice) string {
	t.Helper()
	x, err := inv.Build()
	if err != nil {
		t.Fatal(err)
	}
	return string(x)
}

func TestAmountCurrencyAndNamespace(t *testing.T) {
	x := build(t, cases()["general"])
	if !strings.Contains(x, "xmlns:ext=") {
		t.Fatal("missing ext namespace")
	}
	if strings.Contains(x, `currencyID="JOD"`) || !strings.Contains(x, `currencyID="JO"`) {
		t.Fatal("amount currencyID must be JO")
	}
	if !strings.Contains(x, "<cbc:DocumentCurrencyCode>JOD</cbc:DocumentCurrencyCode>") {
		t.Fatal("currency code must stay JOD")
	}
}

func TestWalkInBuyer(t *testing.T) {
	inv := cases()["general"]
	inv.Buyer = nil
	x := build(t, inv)
	if !strings.Contains(x, `schemeID="TN">0</cbc:ID>`) || !strings.Contains(x, "Cash customer") {
		t.Fatal("default buyer missing")
	}
}

func TestGuideP39HeaderTaxTotalHasNoSubtotal(t *testing.T) {
	x := build(t, cases()["general"])
	head := x[:strings.Index(x, "<cac:LegalMonetaryTotal>")]
	if strings.Count(head, "<cac:TaxSubtotal>") != 0 || strings.Count(head, "<cac:TaxTotal>") != 1 {
		t.Fatal("document TaxTotal carries TaxAmount only")
	}
	inc := build(t, cases()["income"])
	if strings.Contains(inc, "TaxTotal") {
		t.Fatal("income carries no tax")
	}
}

func TestGuideP18P39DiscountAlwaysEmitted(t *testing.T) {
	for name, inv := range cases() {
		for i := range inv.Lines {
			inv.Lines[i].Discount = 0
		}
		x := build(t, inv)
		head := x[:strings.Index(x, "<cac:InvoiceLine>")]
		if !strings.Contains(head, "<cbc:AllowanceChargeReason>discount</cbc:AllowanceChargeReason>") || !strings.Contains(head, "<cbc:AllowanceTotalAmount currencyID=\"JO\">0.000") {
			t.Fatal(name, "document discount must be emitted even when zero")
		}
		if strings.Count(x, "<cbc:AllowanceChargeReason>DISCOUNT</cbc:AllowanceChargeReason>") != len(inv.Lines) {
			t.Fatal(name, "line discount must be emitted even when zero")
		}
	}
}

func TestGuideP53SalesReturnLines(t *testing.T) {
	x := build(t, cases()["credit_note"])
	if strings.Count(x, `<cbc:BaseQuantity unitCode="C62">1</cbc:BaseQuantity>`) != 2 {
		t.Fatal("BaseQuantity missing")
	}
	if strings.Contains(x, "PrepaidAmount") {
		t.Fatal("PrepaidAmount is not in the guide")
	}
	for _, name := range []string{"general", "special", "income"} {
		if strings.Contains(build(t, cases()[name]), "BaseQuantity") {
			t.Fatal(name, "must not carry BaseQuantity")
		}
	}
}

func TestGuideP102SingleLineInvoiceTag(t *testing.T) {
	for name, inv := range cases() {
		x := build(t, inv)
		start := strings.Index(x, "<Invoice")
		end := strings.Index(x[start:], ">")
		if strings.Contains(x[start:start+end], "\n") {
			t.Fatal(name, "Invoice start tag must be on one line")
		}
		for _, ns := range []string{"xmlns=", "xmlns:cac=", "xmlns:cbc=", "xmlns:ext="} {
			if !strings.Contains(x[start:start+end], ns) {
				t.Fatal(name, "missing", ns)
			}
		}
	}
}

func TestGuideP14UUIDNotConstrainedToCanonicalForm(t *testing.T) {
	inv := cases()["general"]
	inv.UUID = "0043e15e-740b-4e1b-889d-504afdb1d1d"
	if err := inv.Validate(); err != nil {
		t.Fatal(err)
	}
	inv.UUID = ""
	if inv.Validate() == nil {
		t.Fatal("empty uuid accepted")
	}
}

func TestGuideP16P101BuyerNameRequired(t *testing.T) {
	inv := cases()["general"]
	inv.Buyer = nil
	if err := inv.Validate(); err != nil {
		t.Fatal(err)
	}
	inv.Payment = jo.PaymentCredit
	if inv.Validate() == nil {
		t.Fatal("credit invoice without buyer accepted")
	}
	inv.Buyer = &jo.Party{Name: "Buyer"}
	if err := inv.Validate(); err != nil {
		t.Fatal(err)
	}
	big := cases()["general"]
	big.Buyer = nil
	big.Lines = []jo.Line{{Name: "Machine", Quantity: jo.MustAmount("1"), UnitPrice: jo.MustAmount("10000.001"), TaxCategory: jo.TaxExempt}}
	if big.Validate() == nil {
		t.Fatal("cash invoice above 10000 without buyer accepted")
	}
	big.Lines[0].UnitPrice = jo.MustAmount("10000")
	if err := big.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestGuideP43GeneralSampleTotals(t *testing.T) {
	inv := cases()["general"]
	inv.Lines = []jo.Line{
		{Name: "Biscuit", Quantity: jo.MustAmount("33"), UnitPrice: jo.MustAmount("2"), Discount: jo.MustAmount("2"), TaxCategory: jo.TaxStandard, TaxRate: 7},
		{Name: "Choclate", Quantity: jo.MustAmount("10"), UnitPrice: jo.MustAmount("5"), TaxCategory: jo.TaxExempt},
	}
	g := inv.Totals()
	if g.TaxExclusive.String() != "116.000" || g.Tax.String() != "4.480" || g.TaxInclusive.String() != "118.480" || g.Discount.String() != "2.000" || g.Payable.String() != "118.480" {
		t.Fatal(g)
	}
	if inv.Lines[0].Totals().Rounding.String() != "68.480" {
		t.Fatal(inv.Lines[0].Totals())
	}
}

func TestGuideP66P69SpecialSampleTotals(t *testing.T) {
	inv := cases()["special"]
	line := jo.Line{Quantity: jo.MustAmount("10"), UnitPrice: jo.MustAmount("50"), Discount: jo.MustAmount("5"), SpecialTax: jo.MustAmount("10"), TaxCategory: jo.TaxStandard, TaxRate: 10}
	line.Name = "Malboro"
	l2 := line
	l2.Name = "Malboro2"
	inv.Lines = []jo.Line{line, l2}
	g := inv.Totals()
	if g.TaxExclusive.String() != "1000.000" || g.Tax.String() != "101.000" || g.TaxInclusive.String() != "1111.000" || g.Discount.String() != "10.000" || g.Payable.String() != "1111.000" {
		t.Fatal(g)
	}
	if lt := line.Totals(); lt.Net.String() != "495.000" || lt.Tax.String() != "50.500" || lt.Rounding.String() != "555.500" {
		t.Fatal(lt)
	}
}

func TestGuideP24ReturnTypeFollowsOriginal(t *testing.T) {
	cn := cases()["credit_note"]
	cn.Original.TypeName = "022"
	if cn.Validate() == nil {
		t.Fatal("mismatched original type accepted")
	}
	cn.Original.TypeName = "012"
	if err := cn.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestGuideP27P50P77ReturnReason(t *testing.T) {
	x := build(t, cases()["credit_note"])
	if !strings.Contains(x, `<cbc:PaymentMeansCode listID="UN/ECE 4461">10</cbc:PaymentMeansCode>`) || !strings.Contains(x, "<cbc:InstructionNote>Customer return</cbc:InstructionNote>") {
		t.Fatal("return reason missing")
	}
}

func TestSequenceDigitsOnly(t *testing.T) {
	inv := cases()["general"]
	inv.Seller.IncomeSourceSequence = "12ab"
	if inv.Validate() == nil {
		t.Fatal("non numeric sequence accepted")
	}
}

func TestGuideP96RequestHeaders(t *testing.T) {
	var got http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer srv.Close()
	cfg := jo.DefaultConfig("cid", "sec")
	cfg.BaseURL = srv.URL
	c, err := jo.NewClient(cfg)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = c.SubmitXML(context.Background(), []byte("<x/>"))
	if got.Get("Accept") != "" && !strings.Contains(got.Get("Accept"), "*/*") {
		t.Fatal("explicit Accept header sent:", got.Get("Accept"))
	}
	if got.Get("Client-Id") != "cid" || got.Get("Secret-Key") != "sec" || got.Get("Content-Type") != "application/json" {
		t.Fatal(got)
	}
}

func TestCurrencyListGuideP13(t *testing.T) {
	codes := []string{"USD", "EUR", "SAR", "AED", "OMR", "GBP", "QAR", "KWD", "BHD", "AUD", "CAD", "JPY", "CHF", "TRY", "SYP", "EGP", "SEK"}
	for _, c := range codes {
		inv := cases()["general"]
		inv.Currency = c
		if err := inv.Validate(); err != nil {
			t.Fatalf("%s rejected: %v", c, err)
		}
	}
	for _, c := range []string{"XXX", "usd", "INR", "USDD", "US"} {
		inv := cases()["general"]
		inv.Currency = c
		if err := inv.Validate(); err == nil {
			t.Fatalf("%s accepted", c)
		}
	}
}

func TestBuyerNameForeignCurrencyGuideP16P101(t *testing.T) {
	inv := cases()["general"]
	inv.Currency = "USD"
	inv.Buyer = nil
	if err := inv.Validate(); err == nil {
		t.Fatal("foreign cash invoice without buyer name and without JOD equivalent accepted")
	}
	inv.JODEquivalent = jo.MustAmount("9999.999")
	if err := inv.Validate(); err != nil {
		t.Fatalf("below limit with JOD equivalent rejected: %v", err)
	}
	inv.JODEquivalent = jo.MustAmount("10000.001")
	if err := inv.Validate(); err == nil {
		t.Fatal("above limit with JOD equivalent accepted without buyer name")
	}
	inv.Buyer = &jo.Party{Name: "Buyer"}
	if err := inv.Validate(); err != nil {
		t.Fatalf("buyer name given but rejected: %v", err)
	}
}
