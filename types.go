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
	PaymentCash   Payment = "01"
	PaymentCredit Payment = "02"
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
	PostalCode           string
	Phone                string
}

type Line struct {
	Name        string
	Quantity    Amount
	UnitPrice   Amount
	Discount    Amount
	TaxCategory TaxCategory
	TaxRate     int64
	UnitCode    string
}

type OriginalInvoice struct {
	ID     string
	UUID   string
	Amount Amount
}

type Invoice struct {
	Kind      DocumentKind
	Sector    Sector
	Payment   Payment
	ID        string
	UUID      string
	Counter   int64
	IssueDate time.Time
	Currency  string
	Note      string
	Seller    Party
	Buyer     *Party
	Lines     []Line
	Original  *OriginalInvoice
	Reason    string
	Declared  *Totals
}

type Totals struct {
	LineExtension Amount
	Discount      Amount
	TaxExclusive  Amount
	Tax           Amount
	TaxInclusive  Amount
	Payable       Amount
}

type LineTotals struct {
	Gross Amount
	Net   Amount
	Tax   Amount
}

func (i Invoice) TypeCode() string {
	if i.Kind == KindCreditNote {
		return CodeCreditNote
	}
	return CodeInvoice
}

func (i Invoice) TypeName() string {
	return string(i.Payment) + string(i.Sector)[0:1]
}

func (l Line) Totals() LineTotals {
	gross := l.Quantity.Mul(l.UnitPrice)
	net := gross - l.Discount
	rate := l.TaxRate
	if l.TaxCategory != TaxStandard {
		rate = 0
	}
	return LineTotals{Gross: gross, Net: net, Tax: net.Percent(rate)}
}

func (i Invoice) Totals() Totals {
	var t Totals
	for _, l := range i.Lines {
		lt := l.Totals()
		t.LineExtension += lt.Net
		t.Discount += l.Discount
		t.TaxExclusive += lt.Net
		t.Tax += lt.Tax
	}
	t.TaxInclusive = t.TaxExclusive + t.Tax
	t.Payable = t.TaxInclusive
	return t
}
