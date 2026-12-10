package jofotara

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"strconv"
)

const (
	nsInvoice = "urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"
	nsCAC     = "urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2"
	nsCBC     = "urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2"
	nsEXT     = "urn:oasis:names:specification:ubl:schema:xsd:CommonExtensionComponents-2"

	amountCurrency = "JO"
)

type writer struct {
	buf    bytes.Buffer
	indent int
}

func esc(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func (w *writer) open(tag string, attrs ...string) {
	w.pad()
	w.buf.WriteString("<" + tag)
	for i := 0; i+1 < len(attrs); i += 2 {
		w.buf.WriteString(" " + attrs[i] + "=\"" + esc(attrs[i+1]) + "\"")
	}
	w.buf.WriteString(">\n")
	w.indent++
}

func (w *writer) close(tag string) {
	w.indent--
	w.pad()
	w.buf.WriteString("</" + tag + ">\n")
}

func (w *writer) leaf(tag, value string, attrs ...string) {
	w.pad()
	w.buf.WriteString("<" + tag)
	for i := 0; i+1 < len(attrs); i += 2 {
		w.buf.WriteString(" " + attrs[i] + "=\"" + esc(attrs[i+1]) + "\"")
	}
	w.buf.WriteString(">" + esc(value) + "</" + tag + ">\n")
}

func (w *writer) pad() {
	for i := 0; i < w.indent; i++ {
		w.buf.WriteString("  ")
	}
}

func (i Invoice) currency() string {
	if i.Currency == "" {
		return "JOD"
	}
	return i.Currency
}

func (i Invoice) Build() ([]byte, error) {
	if err := i.Validate(); err != nil {
		return nil, err
	}
	cur := i.currency()
	tot := i.Totals()
	w := &writer{}
	w.buf.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	w.open("Invoice", "xmlns", nsInvoice, "xmlns:cac", nsCAC, "xmlns:cbc", nsCBC, "xmlns:ext", nsEXT)
	w.leaf("cbc:ProfileID", "reporting:1.0")
	w.leaf("cbc:ID", i.ID)
	w.leaf("cbc:UUID", i.UUID)
	w.leaf("cbc:IssueDate", i.IssueDate.Format("2006-01-02"))
	w.leaf("cbc:InvoiceTypeCode", i.TypeCode(), "name", i.TypeName())
	if i.Note != "" {
		w.leaf("cbc:Note", i.Note)
	}
	w.leaf("cbc:DocumentCurrencyCode", cur)
	w.leaf("cbc:TaxCurrencyCode", cur)

	if i.Kind == KindCreditNote {
		w.open("cac:BillingReference")
		w.open("cac:InvoiceDocumentReference")
		w.leaf("cbc:ID", i.Original.ID)
		w.leaf("cbc:UUID", i.Original.UUID)
		w.leaf("cbc:DocumentDescription", i.Original.Amount.String())
		w.close("cac:InvoiceDocumentReference")
		w.close("cac:BillingReference")
	}

	w.open("cac:AdditionalDocumentReference")
	w.leaf("cbc:ID", "ICV")
	w.leaf("cbc:UUID", strconv.FormatInt(i.Counter, 10))
	w.close("cac:AdditionalDocumentReference")

	w.open("cac:AccountingSupplierParty")
	i.writeSeller(w)
	w.close("cac:AccountingSupplierParty")

	w.open("cac:AccountingCustomerParty")
	i.writeBuyer(w, i.buyer())
	w.close("cac:AccountingCustomerParty")

	w.open("cac:SellerSupplierParty")
	w.open("cac:Party")
	w.open("cac:PartyIdentification")
	w.leaf("cbc:ID", i.Seller.IncomeSourceSequence)
	w.close("cac:PartyIdentification")
	w.close("cac:Party")
	w.close("cac:SellerSupplierParty")

	if i.Kind == KindCreditNote {
		w.open("cac:PaymentMeans")
		w.leaf("cbc:PaymentMeansCode", "10", "listID", "UN/ECE 4461")
		w.leaf("cbc:InstructionNote", i.Reason)
		w.close("cac:PaymentMeans")
	}

	if tot.Discount > 0 {
		w.open("cac:AllowanceCharge")
		w.leaf("cbc:ChargeIndicator", "false")
		w.leaf("cbc:AllowanceChargeReason", "discount")
		w.leaf("cbc:Amount", tot.Discount.String(), "currencyID", amountCurrency)
		w.close("cac:AllowanceCharge")
	}

	taxed := i.Sector != SectorIncome
	if taxed {
		w.open("cac:TaxTotal")
		w.leaf("cbc:TaxAmount", tot.Tax.String(), "currencyID", amountCurrency)
		for _, g := range i.taxGroups() {
			w.open("cac:TaxSubtotal")
			w.leaf("cbc:TaxableAmount", g.taxable.String(), "currencyID", amountCurrency)
			w.leaf("cbc:TaxAmount", g.tax.String(), "currencyID", amountCurrency)
			w.open("cac:TaxCategory")
			w.leaf("cbc:ID", string(g.category), "schemeAgencyID", "6", "schemeID", "UN/ECE 5305")
			w.leaf("cbc:Percent", strconv.FormatInt(g.rate, 10))
			w.open("cac:TaxScheme")
			w.leaf("cbc:ID", "VAT", "schemeAgencyID", "6", "schemeID", "UN/ECE 5153")
			w.close("cac:TaxScheme")
			w.close("cac:TaxCategory")
			w.close("cac:TaxSubtotal")
		}
		w.close("cac:TaxTotal")
	}

	salesReturn := i.Kind == KindCreditNote && i.Sector == SectorGeneral
	w.open("cac:LegalMonetaryTotal")
	w.leaf("cbc:TaxExclusiveAmount", tot.TaxExclusive.String(), "currencyID", amountCurrency)
	w.leaf("cbc:TaxInclusiveAmount", tot.TaxInclusive.String(), "currencyID", amountCurrency)
	if tot.Discount > 0 {
		w.leaf("cbc:AllowanceTotalAmount", tot.Discount.String(), "currencyID", amountCurrency)
	}
	if salesReturn {
		w.leaf("cbc:PrepaidAmount", "0.000", "currencyID", amountCurrency)
	}
	w.leaf("cbc:PayableAmount", tot.Payable.String(), "currencyID", amountCurrency)
	w.close("cac:LegalMonetaryTotal")

	special := i.Sector == SectorSpecial
	for n, l := range i.Lines {
		lt := l.Totals()
		unit := l.UnitCode
		if unit == "" {
			unit = "PCE"
		}
		w.open("cac:InvoiceLine")
		w.leaf("cbc:ID", strconv.Itoa(n+1))
		w.leaf("cbc:InvoicedQuantity", l.Quantity.String(), "unitCode", unit)
		w.leaf("cbc:LineExtensionAmount", lt.Net.String(), "currencyID", amountCurrency)
		if taxed {
			withBase := i.Kind == KindCreditNote || special
			w.open("cac:TaxTotal")
			w.leaf("cbc:TaxAmount", lt.Tax.String(), "currencyID", amountCurrency)
			w.leaf("cbc:RoundingAmount", lt.Rounding.String(), "currencyID", amountCurrency)
			if special {
				w.open("cac:TaxSubtotal")
				w.leaf("cbc:TaxableAmount", lt.Net.String(), "currencyID", amountCurrency)
				w.leaf("cbc:TaxAmount", lt.Special.String(), "currencyID", amountCurrency)
				w.open("cac:TaxCategory")
				w.leaf("cbc:ID", "S", "schemeAgencyID", "6", "schemeID", "UN/ECE 5305")
				w.open("cac:TaxScheme")
				w.leaf("cbc:ID", "OTH", "schemeAgencyID", "6", "schemeID", "UN/ECE 5153")
				w.close("cac:TaxScheme")
				w.close("cac:TaxCategory")
				w.close("cac:TaxSubtotal")
			}
			w.open("cac:TaxSubtotal")
			if withBase {
				w.leaf("cbc:TaxableAmount", lt.Net.String(), "currencyID", amountCurrency)
			}
			w.leaf("cbc:TaxAmount", lt.Tax.String(), "currencyID", amountCurrency)
			w.open("cac:TaxCategory")
			w.leaf("cbc:ID", string(l.TaxCategory), "schemeAgencyID", "6", "schemeID", "UN/ECE 5305")
			w.leaf("cbc:Percent", strconv.FormatInt(effectiveRate(l), 10))
			w.open("cac:TaxScheme")
			w.leaf("cbc:ID", "VAT", "schemeAgencyID", "6", "schemeID", "UN/ECE 5153")
			w.close("cac:TaxScheme")
			w.close("cac:TaxCategory")
			w.close("cac:TaxSubtotal")
			w.close("cac:TaxTotal")
		}
		w.open("cac:Item")
		w.leaf("cbc:Name", l.Name)
		w.close("cac:Item")
		w.open("cac:Price")
		w.leaf("cbc:PriceAmount", l.UnitPrice.String(), "currencyID", amountCurrency)
		if salesReturn {
			w.leaf("cbc:BaseQuantity", "1", "unitCode", "C62")
		}
		w.open("cac:AllowanceCharge")
		w.leaf("cbc:ChargeIndicator", "false")
		w.leaf("cbc:AllowanceChargeReason", "DISCOUNT")
		w.leaf("cbc:Amount", l.Discount.String(), "currencyID", amountCurrency)
		w.close("cac:AllowanceCharge")
		w.close("cac:Price")
		w.close("cac:InvoiceLine")
	}
	w.close("Invoice")
	return w.buf.Bytes(), nil
}

type taxGroup struct {
	category TaxCategory
	rate     int64
	taxable  Amount
	tax      Amount
}

func (i Invoice) taxGroups() []taxGroup {
	var out []taxGroup
	for _, l := range i.Lines {
		lt := l.Totals()
		r := effectiveRate(l)
		found := false
		for k := range out {
			if out[k].category == l.TaxCategory && out[k].rate == r {
				out[k].taxable += lt.Net
				out[k].tax += lt.Tax
				found = true
				break
			}
		}
		if !found {
			out = append(out, taxGroup{category: l.TaxCategory, rate: r, taxable: lt.Net, tax: lt.Tax})
		}
	}
	return out
}

func (i Invoice) buyer() Party {
	if i.Buyer != nil {
		return *i.Buyer
	}
	return Party{IDScheme: "TN", IDNumber: "0", Name: "Cash customer"}
}

func effectiveRate(l Line) int64 {
	if l.TaxCategory == TaxStandard {
		return l.TaxRate
	}
	return 0
}

func (i Invoice) writeSeller(w *writer) {
	p := i.Seller
	w.open("cac:Party")
	w.open("cac:PostalAddress")
	w.open("cac:Country")
	w.leaf("cbc:IdentificationCode", "JO")
	w.close("cac:Country")
	w.close("cac:PostalAddress")
	w.open("cac:PartyTaxScheme")
	w.leaf("cbc:CompanyID", p.TaxNumber)
	w.open("cac:TaxScheme")
	w.leaf("cbc:ID", "VAT")
	w.close("cac:TaxScheme")
	w.close("cac:PartyTaxScheme")
	w.open("cac:PartyLegalEntity")
	w.leaf("cbc:RegistrationName", p.Name)
	w.close("cac:PartyLegalEntity")
	w.close("cac:Party")
}

func (i Invoice) writeBuyer(w *writer, p Party) {
	w.open("cac:Party")
	if p.IDScheme != "" {
		w.open("cac:PartyIdentification")
		w.leaf("cbc:ID", p.IDNumber, "schemeID", p.IDScheme)
		w.close("cac:PartyIdentification")
	}
	w.open("cac:PostalAddress")
	if p.PostalCode != "" {
		w.leaf("cbc:PostalZone", p.PostalCode)
	}
	if p.CityCode != "" {
		w.leaf("cbc:CountrySubentityCode", p.CityCode)
	}
	w.open("cac:Country")
	w.leaf("cbc:IdentificationCode", "JO")
	w.close("cac:Country")
	w.close("cac:PostalAddress")
	w.open("cac:PartyTaxScheme")
	if p.TaxNumber != "" {
		w.leaf("cbc:CompanyID", p.TaxNumber)
	}
	w.open("cac:TaxScheme")
	w.leaf("cbc:ID", "VAT")
	w.close("cac:TaxScheme")
	w.close("cac:PartyTaxScheme")
	w.open("cac:PartyLegalEntity")
	w.leaf("cbc:RegistrationName", p.Name)
	w.close("cac:PartyLegalEntity")
	w.close("cac:Party")
	if p.Phone != "" {
		w.open("cac:AccountingContact")
		w.leaf("cbc:Telephone", p.Phone)
		w.close("cac:AccountingContact")
	}
}

func (i Invoice) RequestBody() ([]byte, error) {
	x, err := i.Build()
	if err != nil {
		return nil, err
	}
	return EncodeBody(x), nil
}

func EncodeBody(xmlDoc []byte) []byte {
	b, _ := jsonMarshal(map[string]string{"invoice": base64.StdEncoding.EncodeToString(xmlDoc)})
	return b
}
