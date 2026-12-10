package jofotara

import "time"

type Sector string

const (
	SectorIncome  Sector = "1"
	SectorGeneral Sector = "2"
	SectorSpecial Sector = "3"
)

type Payment string

const (
	PaymentCash   Payment = "1"
	PaymentCredit Payment = "2"
)

type Scope string

const (
	ScopeLocal           Scope = "0"
	ScopeExport          Scope = "1"
	ScopeDevelopmentZone Scope = "2"
	ScopeTransit         Scope = "3"
	ScopeForeignTrade    Scope = "4"
	ScopeFreeZone        Scope = "5"
)

type DocumentKind int

const (
	KindInvoice DocumentKind = iota
	KindCreditNote
)

const (
	CodeInvoice    = "388"
	CodeCreditNote = "381"
)

type TaxCategory string

const (
	TaxStandard  TaxCategory = "S"
	TaxExempt    TaxCategory = "Z"
	TaxZeroRated TaxCategory = "O"
)

type Party struct {
	Name                 string
	TaxNumber            string
	IncomeSourceSequence string
	IDScheme             string
	IDNumber             string
	PostalCode           string
	CityCode             string
	Phone                string
}

type Line struct {
	Name        string
	Quantity    Amount
	UnitPrice   Amount
	Discount    Amount
	SpecialTax  Amount
	TaxCategory TaxCategory
	TaxRate     int64
	UnitCode    string
}

type OriginalInvoice struct {
	ID       string
	UUID     string
	Amount   Amount
	TypeName string
}

type Invoice struct {
	Kind          DocumentKind
	Scope         Scope
	Sector        Sector
	Payment       Payment
	ID            string
	UUID          string
	Counter       int64
	IssueDate     time.Time
	Currency      string
	JODEquivalent Amount
	Note          string
	Seller        Party
	Buyer         *Party
	Lines         []Line
	Original      *OriginalInvoice
	Reason        string
	Declared      *Totals
}

type Totals struct {
	LineExtension Amount
	Discount      Amount
	TaxExclusive  Amount
	Special       Amount
	Tax           Amount
	TaxInclusive  Amount
	Payable       Amount
}

type LineTotals struct {
	Gross    Amount
	Net      Amount
	Special  Amount
	Tax      Amount
	Rounding Amount
}

func (i Invoice) TypeCode() string {
	if i.Kind == KindCreditNote {
		return CodeCreditNote
	}
	return CodeInvoice
}

func (i Invoice) TypeName() string {
	scope := i.Scope
	if scope == "" {
		scope = ScopeLocal
	}
	return string(scope) + string(i.Payment) + string(i.Sector)
}

func (l Line) Totals() LineTotals {
	gross := l.Quantity.Mul(l.UnitPrice)
	net := gross - l.Discount
	rate := l.TaxRate
	if l.TaxCategory != TaxStandard {
		rate = 0
	}
	tax := (net + l.SpecialTax).Percent(rate)
	return LineTotals{Gross: gross, Net: net, Special: l.SpecialTax, Tax: tax, Rounding: net + l.SpecialTax + tax}
}

func (i Invoice) Totals() Totals {
	var t Totals
	var rounding Amount
	for _, l := range i.Lines {
		lt := l.Totals()
		t.LineExtension += lt.Net
		t.Discount += l.Discount
		t.TaxExclusive += lt.Gross
		t.Special += lt.Special
		t.Tax += lt.Tax
		rounding += lt.Rounding
	}
	t.TaxInclusive = rounding
	t.Payable = rounding
	return t
}
