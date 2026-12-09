package mock

import (
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"math"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
)

type Options struct {
	ClientID  string
	SecretKey string
	Path      string
}

type Mock struct {
	opts Options
	mu   sync.Mutex
	docs map[string]stored
	ids  map[string]bool
	byID map[string]stored
	seq  int
}

type stored struct {
	ID       string
	UUID     string
	Total    float64
	Returned float64
	QR       string
	Number   string
}

func New(opts Options) *Mock {
	if opts.Path == "" {
		opts.Path = "/core/invoices/"
	}
	return &Mock{opts: opts, docs: map[string]stored{}, ids: map[string]bool{}, byID: map[string]stored{}}
}

func NewServer(opts Options) (*httptest.Server, *Mock) {
	m := New(opts)
	return httptest.NewServer(m), m
}

type message struct {
	Type     string `json:"type"`
	Status   string `json:"status"`
	Code     string `json:"EINV_CODE"`
	Message  string `json:"EINV_MESSAGE"`
	Category string `json:"EINV_CATEGORY"`
}

type results struct {
	Status   string    `json:"status"`
	Info     []message `json:"INFO"`
	Warnings []message `json:"WARNINGS"`
	Errors   []message `json:"ERRORS"`
}

type reply struct {
	Results   results `json:"EINV_RESULTS"`
	Status    string  `json:"EINV_STATUS"`
	Signed    *string `json:"EINV_SINGED_INVOICE"`
	QR        *string `json:"EINV_QR"`
	Number    *string `json:"EINV_NUM"`
	InvoiceID *string `json:"EINV_INV_UUID"`
}

type doc struct {
	XMLName  xml.Name `xml:"Invoice"`
	Profile  string   `xml:"ProfileID"`
	ID       string   `xml:"ID"`
	UUID     string   `xml:"UUID"`
	Issue    string   `xml:"IssueDate"`
	TypeCode struct {
		Value string `xml:",chardata"`
		Name  string `xml:"name,attr"`
	} `xml:"InvoiceTypeCode"`
	Currency string `xml:"DocumentCurrencyCode"`
	Billing  struct {
		Ref struct {
			ID     string `xml:"ID"`
			UUID   string `xml:"UUID"`
			Amount string `xml:"DocumentDescription"`
		} `xml:"InvoiceDocumentReference"`
	} `xml:"BillingReference"`
	Refs []struct {
		ID   string `xml:"ID"`
		UUID string `xml:"UUID"`
	} `xml:"AdditionalDocumentReference"`
	Seller struct {
		Party struct {
			Tax struct {
				CompanyID string `xml:"CompanyID"`
			} `xml:"PartyTaxScheme"`
			Legal struct {
				Name string `xml:"RegistrationName"`
			} `xml:"PartyLegalEntity"`
		} `xml:"Party"`
	} `xml:"AccountingSupplierParty"`
	SellerSupplier struct {
		Party struct {
			ID struct {
				ID string `xml:"ID"`
			} `xml:"PartyIdentification"`
		} `xml:"Party"`
	} `xml:"SellerSupplierParty"`
	Allowance struct {
		Amount string `xml:"Amount"`
	} `xml:"AllowanceCharge"`
	Tax struct {
		Amount string `xml:"TaxAmount"`
	} `xml:"TaxTotal"`
	Monetary struct {
		TaxExclusive   string `xml:"TaxExclusiveAmount"`
		TaxInclusive   string `xml:"TaxInclusiveAmount"`
		AllowanceTotal string `xml:"AllowanceTotalAmount"`
		Payable        string `xml:"PayableAmount"`
	} `xml:"LegalMonetaryTotal"`
	Lines []struct {
		ID            string `xml:"ID"`
		Qty           string `xml:"InvoicedQuantity"`
		LineExtension string `xml:"LineExtensionAmount"`
		Tax           struct {
			Amount   string `xml:"TaxAmount"`
			Rounding string `xml:"RoundingAmount"`
		} `xml:"TaxTotal"`
		Price struct {
			Amount   string `xml:"PriceAmount"`
			Discount string `xml:"AllowanceCharge>Amount"`
		} `xml:"Price"`
	} `xml:"InvoiceLine"`
}

func (m *Mock) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != m.opts.Path {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	cid, sk := r.Header.Get("Client-Id"), r.Header.Get("Secret-Key")
	if cid == "" || sk == "" || (m.opts.ClientID != "" && (cid != m.opts.ClientID || sk != m.opts.SecretKey)) {
		write(w, http.StatusUnauthorized, fail("AUTH-001", "invalid credentials"))
		return
	}
	var body struct {
		Invoice string `json:"invoice"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Invoice == "" {
		write(w, http.StatusBadRequest, fail("REQ-001", "body must be JSON with an invoice field"))
		return
	}
	raw, err := base64.StdEncoding.DecodeString(body.Invoice)
	if err != nil {
		write(w, http.StatusBadRequest, fail("REQ-002", "invoice is not valid base64"))
		return
	}
	var d doc
	if err := xml.Unmarshal(raw, &d); err != nil {
		write(w, http.StatusBadRequest, fail("XML-001", "invoice is not well-formed UBL XML"))
		return
	}
	if errs := check(d); len(errs) > 0 {
		write(w, http.StatusBadRequest, reply{Status: "NOT_SUBMITTED", Results: results{Status: "ERROR", Errors: errs}})
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if prev, ok := m.byID[d.ID]; ok {
		if prev.UUID != d.UUID {
			write(w, http.StatusBadRequest, fail("DUP-001", "invoice ID already submitted with a different UUID"))
			return
		}
		write(w, http.StatusOK, accepted("ALREADY_SUBMITTED", prev.QR, prev.Number, prev.UUID))
		return
	}
	if m.ids[d.UUID] {
		write(w, http.StatusBadRequest, fail("DUP-002", "invoice UUID already submitted with a different ID"))
		return
	}
	total := parseAmount(d.Monetary.Payable)
	if d.TypeCode.Value == "381" {
		orig, ok := m.docs[d.Billing.Ref.UUID]
		if !ok {
			write(w, http.StatusBadRequest, fail("REF-001", "referenced invoice was not found"))
			return
		}
		if orig.ID != d.Billing.Ref.ID {
			write(w, http.StatusBadRequest, fail("REF-002", "referenced invoice ID does not match its UUID"))
			return
		}
		if orig.Returned+total > orig.Total+0.0005 {
			write(w, http.StatusBadRequest, fail("REF-003", "credit note exceeds the original invoice amount"))
			return
		}
		orig.Returned += total
		m.docs[d.Billing.Ref.UUID] = orig
	}
	m.seq++
	qr := base64.StdEncoding.EncodeToString([]byte("JOFOTARA-GO MOCK|NOT A TAX DOCUMENT|" + d.UUID))
	num := strconv.Itoa(m.seq)
	if d.TypeCode.Value != "381" {
		m.docs[d.UUID] = stored{ID: d.ID, Total: total}
	}
	m.ids[d.UUID] = true
	m.byID[d.ID] = stored{ID: d.ID, UUID: d.UUID, QR: qr, Number: num}
	write(w, http.StatusOK, accepted("SUBMITTED", qr, num, d.UUID))
}

func accepted(status, qr, num, uuid string) reply {
	return reply{
		Status:    status,
		Results:   results{Status: "PASS", Info: []message{{Type: "INFO", Status: "PASS", Code: "XSD_VALID", Message: "Complied with UBL 2.1 standards", Category: "XSD validation"}}},
		QR:        &qr,
		Number:    &num,
		InvoiceID: &uuid,
	}
}

func check(d doc) []message {
	var out []message
	req := func(ok bool, code, msg string) {
		if !ok {
			out = append(out, message{Type: "ERROR", Status: "ERROR", Code: code, Message: msg, Category: "Validation"})
		}
	}
	req(d.ID != "", "ID-001", "cbc:ID is required")
	req(d.UUID != "", "UUID-001", "cbc:UUID is required")
	req(d.Issue != "", "DATE-001", "cbc:IssueDate is required")
	req(d.TypeCode.Value == "388" || d.TypeCode.Value == "381", "TYPE-001", "InvoiceTypeCode must be 388 or 381")
	req(len(d.TypeCode.Name) == 3, "TYPE-002", "InvoiceTypeCode name attribute must be a 3-digit code")
	req(d.Currency != "", "CUR-001", "cbc:DocumentCurrencyCode is required")
	req(d.Seller.Party.Tax.CompanyID != "", "SELLER-001", "seller tax number is required")
	req(d.Seller.Party.Legal.Name != "", "SELLER-002", "seller registration name is required")
	req(d.SellerSupplier.Party.ID.ID != "", "SELLER-003", "income source sequence is required")
	icv := false
	for _, r := range d.Refs {
		if r.ID == "ICV" && r.UUID != "" {
			icv = true
		}
	}
	req(icv, "ICV-001", "ICV additional document reference is required")
	req(len(d.Lines) > 0, "LINE-001", "at least one InvoiceLine is required")
	req(d.Monetary.Payable != "", "TOT-001", "PayableAmount is required")
	if len(d.Lines) > 0 && d.Monetary.Payable != "" {
		var gross, disc, rounding, tax int64
		for n, l := range d.Lines {
			g := mulMilli(l.Qty, l.Price.Amount)
			gross += g
			disc += milli(l.Price.Discount)
			req(milli(l.LineExtension) == g-milli(l.Price.Discount), "TOT-006", "LineExtensionAmount of line "+strconv.Itoa(n+1)+" must equal quantity times unit price minus discount")
			if l.Tax.Rounding != "" {
				rounding += milli(l.Tax.Rounding)
				tax += milli(l.Tax.Amount)
			} else {
				rounding += milli(l.LineExtension)
			}
		}
		req(milli(d.Monetary.TaxExclusive) == gross, "TOT-002", "TaxExclusiveAmount must equal the sum of quantity times unit price")
		req(milli(d.Monetary.AllowanceTotal) == disc, "TOT-003", "AllowanceTotalAmount must equal the sum of line discounts")
		req(milli(d.Allowance.Amount) == disc, "TOT-007", "document AllowanceCharge amount must equal the sum of line discounts")
		req(milli(d.Monetary.TaxInclusive) == rounding, "TOT-004", "TaxInclusiveAmount must equal the sum of line rounding amounts")
		req(milli(d.Monetary.Payable) == rounding, "TOT-005", "PayableAmount must equal the sum of line rounding amounts")
		if d.Tax.Amount != "" {
			req(milli(d.Tax.Amount) == tax, "TOT-008", "TaxAmount must equal the sum of line tax amounts")
		}
	}
	if d.TypeCode.Value == "381" {
		req(d.Billing.Ref.ID != "" && d.Billing.Ref.UUID != "", "REF-000", "credit note requires a BillingReference with ID and UUID")
	}
	return out
}

func mulMilli(a, b string) int64 {
	return int64(math.Round(float64(milli(a)) * float64(milli(b)) / 1000))
}

func milli(s string) int64 {
	return int64(math.Round(parseAmount(s) * 1000))
}

func parseAmount(s string) float64 {
	f, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return f
}

func fail(code, msg string) reply {
	return reply{Status: "NOT_SUBMITTED", Results: results{Status: "ERROR", Errors: []message{{Type: "ERROR", Status: "ERROR", Code: code, Message: msg, Category: "Validation"}}}}
}

func write(w http.ResponseWriter, status int, v reply) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
