package jofotara_test

import (
	"context"
	"encoding/xml"
	"errors"
	"flag"
	"os"
	"strings"
	"testing"
	"time"

	jo "github.com/AbdAlrahmanAlQaroot/jofotara-go"
	"github.com/AbdAlrahmanAlQaroot/jofotara-go/mock"
)

var update = flag.Bool("update", false, "")

func base(sector jo.Sector, pay jo.Payment, id, uuid string) jo.Invoice {
	return jo.Invoice{
		Sector: sector, Payment: pay, ID: id, UUID: uuid, Counter: 1,
		IssueDate: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
		Seller:    jo.Party{Name: "Test Seller", TaxNumber: "1234567", IncomeSourceSequence: "9876543"},
		Buyer:     &jo.Party{Name: "Test Buyer", TaxNumber: "7654321"},
		Lines: []jo.Line{
			{Name: "Coffee", Quantity: jo.MustAmount("3"), UnitPrice: jo.MustAmount("2.500"), Discount: jo.MustAmount("0.750"), TaxCategory: jo.TaxStandard, TaxRate: 16},
			{Name: "Bread", Quantity: jo.MustAmount("2"), UnitPrice: jo.MustAmount("0.750"), TaxCategory: jo.TaxExempt},
		},
	}
}

func cases() map[string]jo.Invoice {
	inc := base(jo.SectorIncome, jo.PaymentCash, "INC-1", "11111111-1111-1111-1111-111111111111")
	for i := range inc.Lines {
		inc.Lines[i].TaxCategory = jo.TaxExempt
		inc.Lines[i].TaxRate = 0
	}
	gen := base(jo.SectorGeneral, jo.PaymentCash, "GEN-1", "22222222-2222-2222-2222-222222222222")
	spc := base(jo.SectorSpecial, jo.PaymentCredit, "SPC-1", "33333333-3333-3333-3333-333333333333")
	cn := base(jo.SectorGeneral, jo.PaymentCash, "CN-1", "44444444-4444-4444-4444-444444444444")
	cn.Kind = jo.KindCreditNote
	cn.Counter = 2
	cn.Reason = "Customer return"
	cn.Original = &jo.OriginalInvoice{ID: "GEN-1", UUID: "22222222-2222-2222-2222-222222222222", Amount: gen.Totals().Payable}
	return map[string]jo.Invoice{"income": inc, "general": gen, "special": spc, "credit_note": cn}
}

func TestGolden(t *testing.T) {
	for name, inv := range cases() {
		got, err := inv.Build()
		if err != nil {
			t.Fatal(name, err)
		}
		if err := xml.Unmarshal(got, new(struct{ XMLName xml.Name })); err != nil {
			t.Fatal(name, err)
		}
		p := "testdata/" + name + ".xml"
		if *update {
			os.WriteFile(p, got, 0o644)
		}
		want, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if string(want) != string(got) {
			t.Errorf("%s differs from golden", name)
		}
	}
}

func TestTotals(t *testing.T) {
	g := cases()["general"].Totals()
	if g.TaxExclusive.String() != "9.000" || g.Discount.String() != "0.750" || g.TaxInclusive.String() != "9.330" || g.Payable != g.TaxInclusive {
		t.Fatal(g)
	}
	if g.Tax.String() != "1.080" {
		t.Fatalf("tax %s", g.Tax)
	}
	if _, err := jo.ParseAmount("1.2345"); err == nil {
		t.Fatal("expected error")
	}
	if jo.MustAmount("-1.5").String() != "-1.500" {
		t.Fatal("neg")
	}
}

func TestNegative(t *testing.T) {
	tests := map[string]func(i *jo.Invoice){
		"no id":           func(i *jo.Invoice) { i.ID = "" },
		"no uuid":         func(i *jo.Invoice) { i.UUID = "" },
		"no seller tax":   func(i *jo.Invoice) { i.Seller.TaxNumber = "" },
		"no income seq":   func(i *jo.Invoice) { i.Seller.IncomeSourceSequence = "" },
		"no lines":        func(i *jo.Invoice) { i.Lines = nil },
		"bad category":    func(i *jo.Invoice) { i.Lines[0].TaxCategory = "E" },
		"exempt rate":     func(i *jo.Invoice) { i.Lines[1].TaxRate = 16 },
		"zero qty":        func(i *jo.Invoice) { i.Lines[0].Quantity = 0 },
		"big discount":    func(i *jo.Invoice) { i.Lines[0].Discount = jo.MustAmount("100") },
		"bad sector":      func(i *jo.Invoice) { i.Sector = "9" },
		"credit no orig":  func(i *jo.Invoice) { i.Kind = jo.KindCreditNote },
		"orig on invoice": func(i *jo.Invoice) { i.Original = &jo.OriginalInvoice{ID: "a", UUID: "b", Amount: 1} },
	}
	for name, mut := range tests {
		inv := cases()["general"]
		mut(&inv)
		_, err := inv.Build()
		var ve *jo.ValidationError
		if !errors.As(err, &ve) {
			t.Errorf("%s: expected ValidationError, got %v", name, err)
		}
	}
}

func newClient(t *testing.T, opts mock.Options) *jo.Client {
	srv, _ := mock.NewServer(opts)
	t.Cleanup(srv.Close)
	cfg := jo.DefaultConfig("cid", "sec")
	cfg.BaseURL = srv.URL
	c, err := jo.NewClient(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestClientFlow(t *testing.T) {
	c := newClient(t, mock.Options{})
	cs := cases()
	ctx := context.Background()
	res, err := c.Submit(ctx, cs["general"])
	if err != nil || !res.Accepted() || res.QR == "" {
		t.Fatalf("%v %+v", err, res)
	}
	again, err := c.Submit(ctx, cs["general"])
	if err != nil || again.Status != "ALREADY_SUBMITTED" || again.QR != res.QR {
		t.Fatalf("%v %+v", err, again)
	}
	clash := cs["general"]
	clash.UUID = "77777777-7777-7777-7777-777777777777"
	if _, err := c.Submit(ctx, clash); err == nil {
		t.Fatal("id clash accepted")
	}
	if _, err := c.Submit(ctx, cs["credit_note"]); err != nil {
		t.Fatal(err)
	}
	over := cs["credit_note"]
	over.ID, over.UUID, over.Counter = "CN-2", "55555555-5555-5555-5555-555555555555", 3
	_, err = c.Submit(ctx, over)
	var ae *jo.APIError
	if !errors.As(err, &ae) || !strings.Contains(string(ae.Body), "REF-003") {
		t.Fatalf("over-return accepted: %v", err)
	}
	orphan := cs["credit_note"]
	orphan.ID, orphan.UUID = "CN-3", "66666666-6666-6666-6666-666666666666"
	orphan.Original = &jo.OriginalInvoice{ID: "X", UUID: "unknown", Amount: 1}
	_, err = c.Submit(ctx, orphan)
	if !errors.As(err, &ae) || !strings.Contains(string(ae.Body), "REF-001") {
		t.Fatalf("orphan accepted: %v", err)
	}
	if _, err := c.Submit(ctx, cs["income"]); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Submit(ctx, cs["special"]); err != nil {
		t.Fatal(err)
	}
}

func TestClientAuthAndBadXML(t *testing.T) {
	c := newClient(t, mock.Options{ClientID: "good", SecretKey: "good"})
	_, err := c.Submit(context.Background(), cases()["general"])
	var ae *jo.APIError
	if !errors.As(err, &ae) || ae.StatusCode != 401 {
		t.Fatalf("%v", err)
	}
	c2 := newClient(t, mock.Options{})
	_, err = c2.SubmitXML(context.Background(), []byte("<nope"))
	if !errors.As(err, &ae) || ae.StatusCode != 400 {
		t.Fatalf("%v", err)
	}
	_, err = c2.SubmitXML(context.Background(), []byte(`<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"></Invoice>`))
	if !errors.As(err, &ae) || !strings.Contains(string(ae.Body), "ID-001") {
		t.Fatalf("%v", err)
	}
	if _, err := jo.NewClient(jo.Config{}); err == nil {
		t.Fatal("expected config error")
	}
}

func TestDeclaredTotals(t *testing.T) {
	inv := cases()["general"]
	good := inv.Totals()
	inv.Declared = &good
	if err := inv.Validate(); err != nil {
		t.Fatal(err)
	}
	bad := good
	bad.TaxExclusive -= jo.MustAmount("0.750")
	inv.Declared = &bad
	err := inv.Validate()
	var ve *jo.ValidationError
	if !errors.As(err, &ve) || !strings.Contains(err.Error(), "TaxExclusive") {
		t.Fatalf("got %v", err)
	}
	bad = good
	bad.Payable += jo.MustAmount("1")
	inv.Declared = &bad
	if inv.Validate() == nil {
		t.Fatal("payable mismatch accepted")
	}
}

func TestGuideSample(t *testing.T) {
	inv := cases()["income"]
	inv.Lines = []jo.Line{
		{Name: "Biscuit", Quantity: jo.MustAmount("33"), UnitPrice: jo.MustAmount("2"), Discount: jo.MustAmount("2"), TaxCategory: jo.TaxExempt},
		{Name: "Chocolate", Quantity: jo.MustAmount("10"), UnitPrice: jo.MustAmount("5"), Discount: jo.MustAmount("5"), TaxCategory: jo.TaxExempt},
	}
	g := inv.Totals()
	if g.TaxExclusive.String() != "116.000" || g.TaxInclusive.String() != "109.000" || g.Discount.String() != "7.000" || g.Payable.String() != "109.000" {
		t.Fatal(g)
	}
	x, err := inv.Build()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(x), "TaxTotal") || strings.Contains(string(x), "cbc:LineExtensionAmount currencyID=\"JO\">116") {
		t.Fatal("income invoice shape")
	}
	if inv.TypeName() != "011" {
		t.Fatal(inv.TypeName())
	}
	spc := cases()["special"]
	spc.Scope = jo.ScopeExport
	if spc.TypeName() != "123" {
		t.Fatal(spc.TypeName())
	}
}

func TestMockTamperedTotals(t *testing.T) {
	c := newClient(t, mock.Options{})
	inv := cases()["general"]
	x, err := inv.Build()
	if err != nil {
		t.Fatal(err)
	}
	for code, from := range map[string]string{
		"TOT-002": "<cbc:TaxExclusiveAmount currencyID=\"JO\">9.000",
		"TOT-004": "<cbc:TaxInclusiveAmount currencyID=\"JO\">9.330",
		"TOT-005": "<cbc:PayableAmount currencyID=\"JO\">9.330",
	} {
		bad := strings.Replace(string(x), from, from[:len(from)-1]+"1", 1)
		if bad == string(x) {
			t.Fatal("no replacement", code)
		}
		_, err := c.SubmitXML(context.Background(), []byte(bad))
		var ae *jo.APIError
		if !errors.As(err, &ae) || !strings.Contains(string(ae.Body), code) {
			t.Fatalf("%s: %v", code, err)
		}
	}
}
