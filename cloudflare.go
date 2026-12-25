package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const cloudflareAPI = "https://api.cloudflare.com/client/v4"

type DNSRecord struct {
	ID      string `json:"id,omitempty"`
	Type    string `json:"type"`
	Name    string `json:"name"`
	Content string `json:"content"`
	Comment string `json:"comment,omitempty"`
	Proxied bool   `json:"proxied"`
	TTL     int    `json:"ttl"`
}

type cloudflareEnvelope[T any] struct {
	Success bool `json:"success"`
	Errors  []struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"errors"`
	Result T `json:"result"`
}

type cloudflareClient struct {
	token string
	http  *http.Client
}

func newCloudflareClient(token string) *cloudflareClient {
	return &cloudflareClient{
		token: token,
		http:  &http.Client{Timeout: 30 * time.Second},
	}
}

func (c *cloudflareClient) request(ctx context.Context, method, path string, body any, target any) error {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode Cloudflare request: %w", err)
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, cloudflareAPI+path, reader)
	if err != nil {
		return fmt.Errorf("create Cloudflare request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("call Cloudflare API: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
		return fmt.Errorf("Cloudflare API %s %s returned %s: %s", method, path, resp.Status, strings.TrimSpace(string(data)))
	}
	if target == nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}
	if err := json.NewDecoder(resp.Body).Decode(target); err != nil {
		return fmt.Errorf("decode Cloudflare response: %w", err)
	}
	return nil
}

func (c *cloudflareClient) listRecords(ctx context.Context, zoneID string) ([]DNSRecord, error) {
	var records []DNSRecord
	for page := 1; ; page++ {
		path := "/zones/" + url.PathEscape(zoneID) + "/dns_records?per_page=100&page=" + strconv.Itoa(page)
		var response cloudflareEnvelope[[]DNSRecord]
		if err := c.request(ctx, http.MethodGet, path, nil, &response); err != nil {
			return nil, err
		}
		if !response.Success {
			return nil, cloudflareErrors(response.Errors)
		}
		records = append(records, response.Result...)
		if len(response.Result) < 100 {
			return records, nil
		}
	}
}

func (c *cloudflareClient) createRecord(ctx context.Context, zoneID string, record DNSRecord) error {
	var response cloudflareEnvelope[DNSRecord]
	path := "/zones/" + url.PathEscape(zoneID) + "/dns_records"
	if err := c.request(ctx, http.MethodPost, path, record, &response); err != nil {
		return err
	}
	if !response.Success {
		return cloudflareErrors(response.Errors)
	}
	return nil
}

func (c *cloudflareClient) updateRecord(ctx context.Context, zoneID string, record DNSRecord) error {
	var response cloudflareEnvelope[DNSRecord]
	path := "/zones/" + url.PathEscape(zoneID) + "/dns_records/" + url.PathEscape(record.ID)
	if err := c.request(ctx, http.MethodPatch, path, record, &response); err != nil {
		return err
	}
	if !response.Success {
		return cloudflareErrors(response.Errors)
	}
	return nil
}

func (c *cloudflareClient) deleteRecord(ctx context.Context, zoneID, recordID string) error {
	var response cloudflareEnvelope[struct{}]
	path := "/zones/" + url.PathEscape(zoneID) + "/dns_records/" + url.PathEscape(recordID)
	if err := c.request(ctx, http.MethodDelete, path, nil, &response); err != nil {
		return err
	}
	if !response.Success {
		return cloudflareErrors(response.Errors)
	}
	return nil
}

func cloudflareErrors(items []struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}) error {
	if len(items) == 0 {
		return fmt.Errorf("Cloudflare returned success=false without details")
	}
	messages := make([]string, 0, len(items))
	for _, item := range items {
		messages = append(messages, fmt.Sprintf("%d: %s", item.Code, item.Message))
	}
	return fmt.Errorf("Cloudflare API error: %s", strings.Join(messages, "; "))
}
