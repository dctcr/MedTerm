package fhir

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type ClientOptions struct {
	BaseURL     string
	BearerToken string
	HTTPTimeout time.Duration
}

type Client struct {
	base  string
	token string
	http  *http.Client
}

func NewClient(o ClientOptions) *Client {
	timeout := o.HTTPTimeout
	if timeout == 0 {
		timeout = 15 * time.Second
	}
	base := strings.TrimRight(o.BaseURL, "/")
	return &Client{
		base:  base,
		token: o.BearerToken,
		http:  &http.Client{Timeout: timeout},
	}
}

func (c *Client) CapabilityStatement(ctx context.Context) (CapabilityInfo, error) {
	u := c.base + "/metadata?_summary=true"
	var out capabilityStatement
	if err := c.getJSON(ctx, u, &out); err != nil {
		return CapabilityInfo{}, err
	}
	return CapabilityInfo{
		FHIRVersion:  out.FHIRVersion,
		SoftwareName: out.Software.Name,
	}, nil
}

// ValueSet $expand: GET [base]/ValueSet/$expand?url=...&filter=...&count=...&offset=...
// Filtering + paging are commonly used for autocomplete/search UIs. :contentReference[oaicite:4]{index=4}
func (c *Client) ExpandValueSet(ctx context.Context, valuesetURL, filter string, count, offset int) (ValueSetExpansion, error) {
	q := url.Values{}
	q.Set("url", valuesetURL)
	if strings.TrimSpace(filter) != "" {
		q.Set("filter", filter)
	}
	if count > 0 {
		q.Set("count", fmt.Sprintf("%d", count))
	}
	if offset > 0 {
		q.Set("offset", fmt.Sprintf("%d", offset))
	}

	u := c.base + "/ValueSet/$expand?" + q.Encode()

	var vs valueSetExpandResponse
	if err := c.getJSON(ctx, u, &vs); err != nil {
		return ValueSetExpansion{}, err
	}

	out := ValueSetExpansion{}
	for _, c := range vs.Expansion.Contains {
		out.Contains = append(out.Contains, Concept{
			System:  c.System,
			Code:    c.Code,
			Display: c.Display,
		})
	}
	return out, nil
}

// CodeSystem $lookup: given a code + system, return display/definition/properties. :contentReference[oaicite:5]{index=5}
func (c *Client) LookupCode(ctx context.Context, system, code string) (LookupResult, error) {
	q := url.Values{}
	q.Set("system", system)
	q.Set("code", code)
	u := c.base + "/CodeSystem/$lookup?" + q.Encode()

	var p parameters
	if err := c.getJSON(ctx, u, &p); err != nil {
		return LookupResult{}, err
	}

	res := LookupResult{System: system, Code: code}
	for _, param := range p.Parameter {
		switch param.Name {
		case "display":
			res.Display = param.ValueString
		case "definition":
			res.Definition = param.ValueString
		}
	}
	return res, nil
}

func (c *Client) getJSON(ctx context.Context, u string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/fhir+json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		// best-effort decode OperationOutcome later; for now show status
		return fmt.Errorf("http %d from %s", resp.StatusCode, u)
	}

	return json.NewDecoder(resp.Body).Decode(v)
}
