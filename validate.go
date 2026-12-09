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
	switch i.Payment {
	case PaymentCash, PaymentCredit:
	default:
		add("Payment must be cash or credit")
	}
	if i.Kind != KindInvoice && i.Kind != KindCreditNote {
		add("Kind must be invoice or credit note")
	}
	if i.Currency != "" && len(i.Currency) != 3 {
		add("Currency must be a 3-letter code")
	}
	if strings.TrimSpace(i.Seller.Name) == "" {
		add("Seller.Name is required")
	}
	if strings.TrimSpace(i.Seller.TaxNumber) == "" {
		add("Seller.TaxNumber is required")
	}
	if strings.TrimSpace(i.Seller.IncomeSourceSequence) == "" {
		add("Seller.IncomeSourceSequence is required")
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
		if d.LineExtension != want.LineExtension {
			add("LineExtension %s does not equal the sum of line amounts %s", d.LineExtension, want.LineExtension)
		}
		if d.Discount != want.Discount {
			add("Discount %s does not equal the sum of line discounts %s", d.Discount, want.Discount)
		}
		if d.TaxExclusive != want.TaxExclusive {
			add("TaxExclusive %s does not equal %s", d.TaxExclusive, want.TaxExclusive)
		}
		if d.Tax != want.Tax {
			add("Tax %s does not equal the sum of line taxes %s", d.Tax, want.Tax)
		}
		if d.TaxInclusive != d.TaxExclusive+d.Tax {
			add("TaxInclusive %s does not equal TaxExclusive plus Tax", d.TaxInclusive)
		}
		if d.Payable != d.TaxInclusive {
			add("Payable %s does not equal TaxInclusive %s", d.Payable, d.TaxInclusive)
		}
	}
	if len(p) > 0 {
		return &ValidationError{Problems: p}
	}
	return nil
}
