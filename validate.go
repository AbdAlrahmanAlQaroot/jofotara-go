package jofotara

import (
	"fmt"
	"strings"
)

type ValidationError struct {
	Problems []string
}

func (e *ValidationError) Error() string {
	return "jofotara: invalid invoice: " + strings.Join(e.Problems, "; ")
}

func (i Invoice) Validate() error {
	var p []string
	add := func(format string, a ...any) { p = append(p, fmt.Sprintf(format, a...)) }

	if strings.TrimSpace(i.ID) == "" {
		add("ID is required")
	}
	if strings.TrimSpace(i.UUID) == "" {
		add("UUID is required")
	}
	if i.Counter <= 0 {
		add("Counter must be positive")
	}
	if i.IssueDate.IsZero() {
		add("IssueDate is required")
	}
	switch i.Sector {
	case SectorIncome, SectorGeneral, SectorSpecial:
	default:
		add("Sector must be income, general or special")
	}
	switch i.Scope {
	case "", ScopeLocal, ScopeExport, ScopeDevelopmentZone, ScopeTransit, ScopeForeignTrade, ScopeFreeZone:
	default:
		add("Scope must be local, export, development zone, transit, foreign trade or free zone")
	}
	switch i.Payment {
	case PaymentCash, PaymentCredit:
	default:
		add("Payment must be cash or credit")
	}
	if i.Kind != KindInvoice && i.Kind != KindCreditNote {
		add("Kind must be invoice or credit note")
	}
	if i.Currency != "" && i.Currency != "JOD" && !currencyCodes[i.Currency] {
		add("Currency must be one of the codes listed on guide p.13 or JOD")
	}
	if i.JODEquivalent < 0 {
		add("JODEquivalent must not be negative")
	}
	if strings.TrimSpace(i.Seller.Name) == "" {
		add("Seller.Name is required")
	}
	if strings.TrimSpace(i.Seller.TaxNumber) == "" {
		add("Seller.TaxNumber is required")
	}
	if strings.TrimSpace(i.Seller.IncomeSourceSequence) == "" {
		add("Seller.IncomeSourceSequence is required")
	} else if !isDigits(i.Seller.IncomeSourceSequence) {
		add("Seller.IncomeSourceSequence must be digits only")
	}
	if i.Buyer != nil {
		validateBuyer(*i.Buyer, add)
	}
	if i.buyerNameRequired() && (i.Buyer == nil || strings.TrimSpace(i.Buyer.Name) == "") {
		add("Buyer.Name is required for credit invoices and for cash invoices above 10000 JOD or the equivalent in foreign currencies")
	}
	if i.Scope == ScopeDevelopmentZone && (i.Buyer == nil || (i.Buyer.TaxNumber == "" && i.Buyer.IDScheme != "TN")) {
		add("development zone invoices require the buyer tax number")
	}
	if len(i.Lines) == 0 {
		add("at least one line is required")
	}
	for n, l := range i.Lines {
		pos := n + 1
		if strings.TrimSpace(l.Name) == "" {
			add("line %d: Name is required", pos)
		}
		if l.Quantity <= 0 {
			add("line %d: Quantity must be positive", pos)
		}
		if l.UnitPrice < 0 {
			add("line %d: UnitPrice must not be negative", pos)
		}
		if l.Discount < 0 || l.Discount > l.Quantity.Mul(l.UnitPrice) {
			add("line %d: Discount must be between zero and the line amount", pos)
		}
		switch l.TaxCategory {
		case TaxStandard:
			if l.TaxRate < 0 || l.TaxRate > 100 {
				add("line %d: TaxRate must be between 0 and 100", pos)
			}
		case TaxExempt, TaxZeroRated:
			if l.TaxRate != 0 {
				add("line %d: TaxRate must be 0 for category %s", pos, l.TaxCategory)
			}
		default:
			add("line %d: TaxCategory must be S, Z or O", pos)
		}
		if i.Sector == SectorIncome && l.TaxCategory == TaxStandard && l.TaxRate != 0 {
			add("line %d: income sector invoices carry no tax", pos)
		}
		if l.SpecialTax < 0 || (l.SpecialTax != 0 && i.Sector != SectorSpecial) {
			add("line %d: SpecialTax is only allowed on special sector invoices and must not be negative", pos)
		}
		if i.Sector != SectorIncome && i.Scope != "" && i.Scope != ScopeLocal && l.TaxCategory != TaxZeroRated {
			add("line %d: non-local invoices require TaxCategory O at 0 percent", pos)
		}
	}
	if i.Kind == KindCreditNote {
		if i.Original == nil {
			add("Original is required for a credit note")
		} else {
			if strings.TrimSpace(i.Original.ID) == "" {
				add("Original.ID is required")
			}
			if strings.TrimSpace(i.Original.UUID) == "" {
				add("Original.UUID is required")
			}
			if i.Original.Amount <= 0 {
				add("Original.Amount must be positive")
			}
			if i.Original.TypeName != "" && i.Original.TypeName != i.TypeName() {
				add("Original.TypeName %s must equal the credit note type name %s", i.Original.TypeName, i.TypeName())
			}
		}
		if strings.TrimSpace(i.Reason) == "" {
			add("Reason is required for a credit note")
		}
	} else if i.Original != nil {
		add("Original is only allowed on a credit note")
	}
	if i.Declared != nil && len(i.Lines) > 0 {
		want := i.Totals()
		d := *i.Declared
		if d.Discount != want.Discount {
			add("Discount %s does not equal the sum of line discounts %s", d.Discount, want.Discount)
		}
		if d.TaxExclusive != want.TaxExclusive {
			add("TaxExclusive %s does not equal the sum of quantity times unit price %s", d.TaxExclusive, want.TaxExclusive)
		}
		if d.Tax != want.Tax {
			add("Tax %s does not equal the sum of line taxes %s", d.Tax, want.Tax)
		}
		if d.TaxInclusive != want.TaxInclusive {
			add("TaxInclusive %s does not equal the sum of line rounding amounts %s", d.TaxInclusive, want.TaxInclusive)
		}
		if d.Payable != want.Payable {
			add("Payable %s does not equal the sum of line rounding amounts %s", d.Payable, want.Payable)
		}
	}
	if len(p) > 0 {
		return &ValidationError{Problems: p}
	}
	return nil
}

var cityCodes = map[string]bool{
	"JO-BA": true, "JO-MN": true, "JO-MD": true, "JO-MA": true, "JO-KA": true, "JO-JA": true,
	"JO-IR": true, "JO-AZ": true, "JO-AT": true, "JO-AQ": true, "JO-AM": true, "JO-AJ": true,
}

func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

func validateBuyer(b Party, add func(string, ...any)) {
	if (b.IDScheme == "") != (b.IDNumber == "") {
		add("Buyer.IDScheme and Buyer.IDNumber must be set together")
	}
	if b.IDScheme != "" {
		switch b.IDScheme {
		case "NIN", "PN", "TN":
		default:
			add("Buyer.IDScheme must be NIN, PN or TN")
		}
		if !isDigits(b.IDNumber) {
			add("Buyer.IDNumber must be digits only")
		}
	}
	if b.PostalCode != "" && (len(b.PostalCode) > 5 || !isDigits(b.PostalCode)) {
		add("Buyer.PostalCode must be at most 5 digits")
	}
	if b.CityCode != "" && !cityCodes[b.CityCode] {
		add("Buyer.CityCode must be a governorate code such as JO-AM")
	}
	if b.Phone != "" && (len(b.Phone) < 9 || len(b.Phone) > 14 || !isDigits(b.Phone)) {
		add("Buyer.Phone must be 9 to 14 digits")
	}
}

func (i Invoice) buyerNameRequired() bool {
	if i.Payment == PaymentCredit {
		return true
	}
	limit := Amount(10000 * scale)
	if i.currency() == "JOD" {
		return i.Totals().Payable > limit
	}
	if i.JODEquivalent > 0 {
		return i.JODEquivalent > limit
	}
	return true
}

var currencyCodes = map[string]bool{
	"USD": true, "EUR": true, "SAR": true, "AED": true, "OMR": true, "GBP": true,
	"QAR": true, "KWD": true, "BHD": true, "AUD": true, "CAD": true, "JPY": true,
	"CHF": true, "TRY": true, "SYP": true, "EGP": true, "SEK": true,
}
