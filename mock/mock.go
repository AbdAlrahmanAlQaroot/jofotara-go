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
	seq  int
}

type stored struct {
	ID       string
	Total    float64
	Returned float64
}

func New(opts Options) *Mock {
	if opts.Path == "" {
		opts.Path = "/core/invoices/"
	}
	return &Mock{opts: opts, docs: map[string]stored{}, ids: map[string]bool{}}
}

func NewServer(opts Options) (*httptest.Server, *Mock) {
	m := New(opts)
	return httptest.NewServer(m), m
}

type message struct {
	Type     string `json:"EINV_TYPE"`
	Status   string `json:"EINV_STATUS"`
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
	Status    string  `json:"EINV_STATUS"`
	Results   results `json:"EINV_RESULTS"`
	QR        string  `json:"EINV_QR,omitempty"`
	Number    string  `json:"EINV_NUM,omitempty"`
	InvoiceID string  `json:"EINV_INV_UUID,omitempty"`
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
	Tax struct {
		Amount string `xml:"TaxAmount"`
	} `xml:"TaxTotal"`
	Monetary struct {
		LineExtension string `xml:"LineExtensionAmount"`
		TaxExclusive  string `xml:"TaxExclusiveAmount"`
		TaxInclusive  string `xml:"TaxInclusiveAmount"`
		Payable       string `xml:"PayableAmount"`
	} `xml:"LegalMonetaryTotal"`
	Lines []struct {
		ID            string `xml:"ID"`
		Qty           string `xml:"InvoicedQuantity"`
		LineExtension string `xml:"LineExtensionAmount"`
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
		write(w, http.StatusBadRequest, reply{Status: "ERROR", Results: results{Status: "ERROR", Errors: errs}})
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ids[d.UUID] || m.ids["id:"+d.ID] {
		write(w, http.StatusBadRequest, fail("DUP-001", "invoice UUID or ID already submitted"))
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
	} else {
		m.docs[d.UUID] = stored{ID: d.ID, Total: total}
	}
	m.ids[d.UUID] = true
	m.ids["id:"+d.ID] = true
	m.seq++
	qr := base64.StdEncoding.EncodeToString([]byte("JOFOTARA-GO MOCK|NOT A TAX DOCUMENT|" + d.UUID))
	write(w, http.StatusOK, reply{
		Status:    "SUBMITTED",
		Results:   results{Status: "PASS", Info: []message{{Type: "INFO", Status: "PASS", Code: "XSD_VALID", Message: "Complied with UBL 2.1 standards in line with ISTD requirements", Category: "XSD validation"}}},
		QR:        qr,
		Number:    strconv.Itoa(m.seq),
		InvoiceID: d.UUID,
	})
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
		var sum int64
		for _, l := range d.Lines {
			sum += milli(l.LineExtension)
		}
		req(milli(d.Monetary.LineExtension) == sum, "TOT-002", "LineExtensionAmount must equal the sum of line amounts")
		req(milli(d.Monetary.TaxExclusive) == sum, "TOT-003", "TaxExclusiveAmount must equal the sum of line amounts")
		req(milli(d.Monetary.TaxInclusive) == milli(d.Monetary.TaxExclusive)+milli(d.Tax.Amount), "TOT-004", "TaxInclusiveAmount must equal TaxExclusiveAmount plus tax")
		req(milli(d.Monetary.Payable) == milli(d.Monetary.TaxInclusive), "TOT-005", "PayableAmount must equal TaxInclusiveAmount")
	}
	if d.TypeCode.Value == "381" {
		req(d.Billing.Ref.ID != "" && d.Billing.Ref.UUID != "", "REF-000", "credit note requires a BillingReference with ID and UUID")
	}
	return out
}

func milli(s string) int64 {
	return int64(math.Round(parseAmount(s) * 1000))
}

func parseAmount(s string) float64 {
	f, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return f
}

func fail(code, msg string) reply {
	return reply{Status: "ERROR", Results: results{Status: "ERROR", Errors: []message{{Type: "ERROR", Status: "ERROR", Code: code, Message: msg, Category: "Validation"}}}}
}

func write(w http.ResponseWriter, status int, v reply) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
