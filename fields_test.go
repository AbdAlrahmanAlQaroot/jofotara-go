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

func TestDocumentTaxSubtotals(t *testing.T) {
	x := build(t, cases()["general"])
	head := x[:strings.Index(x, "<cac:LegalMonetaryTotal>")]
	if strings.Count(head, "<cac:TaxSubtotal>") != 2 {
		t.Fatal("expected one document subtotal per category and rate")
	}
	inc := build(t, cases()["income"])
	if strings.Contains(inc, "TaxTotal") {
		t.Fatal("income carries no tax")
	}
}

func TestDiscountConditional(t *testing.T) {
	inv := cases()["general"]
	for i := range inv.Lines {
		inv.Lines[i].Discount = 0
	}
	x := build(t, inv)
	if strings.Contains(x, "AllowanceTotalAmount") || strings.Contains(x[:strings.Index(x, "<cac:InvoiceLine>")], "<cac:AllowanceCharge>") {
		t.Fatal("zero discount must not emit document allowance")
	}
	if !strings.Contains(build(t, cases()["general"]), "AllowanceTotalAmount") {
		t.Fatal("discount must emit allowance total")
	}
}

func TestSalesReturnFields(t *testing.T) {
	x := build(t, cases()["credit_note"])
	if strings.Count(x, `<cbc:BaseQuantity unitCode="C62">1</cbc:BaseQuantity>`) != 2 {
		t.Fatal("BaseQuantity missing")
	}
	if strings.Index(x, "PrepaidAmount") > strings.Index(x, "<cbc:PayableAmount") || !strings.Contains(x, "PrepaidAmount") {
		t.Fatal("PrepaidAmount must precede PayableAmount")
	}
	g := build(t, cases()["general"])
	if strings.Contains(g, "BaseQuantity") || strings.Contains(g, "PrepaidAmount") {
		t.Fatal("only sales returns carry these")
	}
}

func TestFieldValidation(t *testing.T) {
	inv := cases()["general"]
	inv.UUID = "not-a-uuid"
	if inv.Validate() == nil {
		t.Fatal("bad uuid accepted")
	}
	inv = cases()["general"]
	inv.Seller.IncomeSourceSequence = "12ab"
	if inv.Validate() == nil {
		t.Fatal("non numeric sequence accepted")
	}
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

func TestRequestHeaders(t *testing.T) {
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
