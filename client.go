package jofotara

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Config struct {
	BaseURL        string
	SubmitPath     string
	ClientIDHeader string
	SecretHeader   string
	ClientID       string
	SecretKey      string
	HTTPClient     *http.Client
}

func DefaultConfig(clientID, secretKey string) Config {
	return Config{
		BaseURL:        "https://backend.jofotara.gov.jo",
		SubmitPath:     "/core/invoices/",
		ClientIDHeader: "Client-Id",
		SecretHeader:   "Secret-Key",
		ClientID:       clientID,
		SecretKey:      secretKey,
	}
}

type Client struct {
	cfg Config
}

func NewClient(cfg Config) (*Client, error) {
	if strings.TrimSpace(cfg.BaseURL) == "" {
		return nil, fmt.Errorf("jofotara: BaseURL is required")
	}
	if cfg.ClientID == "" || cfg.SecretKey == "" {
		return nil, fmt.Errorf("jofotara: ClientID and SecretKey are required")
	}
	d := DefaultConfig("", "")
	if cfg.SubmitPath == "" {
		cfg.SubmitPath = d.SubmitPath
	}
	if cfg.ClientIDHeader == "" {
		cfg.ClientIDHeader = d.ClientIDHeader
	}
	if cfg.SecretHeader == "" {
		cfg.SecretHeader = d.SecretHeader
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: 30 * time.Second}
	}
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	return &Client{cfg: cfg}, nil
}

const (
	StatusSubmitted        = "SUBMITTED"
	StatusAlreadySubmitted = "ALREADY_SUBMITTED"
	StatusNotSubmitted     = "NOT_SUBMITTED"
)

type Message struct {
	Type     string `json:"type,omitempty"`
	Status   string `json:"status,omitempty"`
	Code     string `json:"EINV_CODE,omitempty"`
	Message  string `json:"EINV_MESSAGE,omitempty"`
	Category string `json:"EINV_CATEGORY,omitempty"`
}

type Results struct {
	Status   string    `json:"status"`
	Info     []Message `json:"INFO"`
	Warnings []Message `json:"WARNINGS"`
	Errors   []Message `json:"ERRORS"`
}

type Response struct {
	Status     string  `json:"EINV_STATUS"`
	Results    Results `json:"EINV_RESULTS"`
	Signed     *string `json:"EINV_SINGED_INVOICE"`
	QR         string  `json:"EINV_QR"`
	Number     string  `json:"EINV_NUM"`
	InvoiceID  string  `json:"EINV_INV_UUID"`
	HTTPStatus int     `json:"-"`
	Raw        []byte  `json:"-"`
}

func (r *Response) Accepted() bool {
	if r == nil {
		return false
	}
	if len(r.Results.Errors) > 0 {
		return false
	}
	return strings.EqualFold(r.Status, StatusSubmitted) || strings.EqualFold(r.Status, StatusAlreadySubmitted)
}

type APIError struct {
	StatusCode int
	Body       []byte
	Parsed     *Response
}

func (e *APIError) Error() string {
	if e.Parsed != nil && len(e.Parsed.Results.Errors) > 0 {
		m := e.Parsed.Results.Errors[0]
		return fmt.Sprintf("jofotara: http %d: %s %s", e.StatusCode, m.Code, m.Message)
	}
	return fmt.Sprintf("jofotara: http %d", e.StatusCode)
}

func (c *Client) Submit(ctx context.Context, inv Invoice) (*Response, error) {
	body, err := inv.RequestBody()
	if err != nil {
		return nil, err
	}
	return c.SubmitBody(ctx, body)
}

func (c *Client) SubmitXML(ctx context.Context, xmlDoc []byte) (*Response, error) {
	return c.SubmitBody(ctx, EncodeBody(xmlDoc))
}

func (c *Client) SubmitBody(ctx context.Context, body []byte) (*Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.BaseURL+c.cfg.SubmitPath, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set(c.cfg.ClientIDHeader, c.cfg.ClientID)
	req.Header.Set(c.cfg.SecretHeader, c.cfg.SecretKey)
	res, err := c.cfg.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	parsed := &Response{HTTPStatus: res.StatusCode, Raw: raw}
	jerr := json.Unmarshal(raw, parsed)
	parsed.HTTPStatus = res.StatusCode
	parsed.Raw = raw
	if res.StatusCode < 200 || res.StatusCode > 299 {
		var p *Response
		if jerr == nil {
			p = parsed
		}
		return nil, &APIError{StatusCode: res.StatusCode, Body: raw, Parsed: p}
	}
	if jerr != nil {
		return nil, &APIError{StatusCode: res.StatusCode, Body: raw}
	}
	if !parsed.Accepted() {
		return parsed, &APIError{StatusCode: res.StatusCode, Body: raw, Parsed: parsed}
	}
	return parsed, nil
}
