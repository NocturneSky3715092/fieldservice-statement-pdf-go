package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const infraiBaseURL = "https://api.infrai.cc/v1"

type WorkOrder struct {
	ID          string   `json:"id"`
	Customer    string   `json:"customer"`
	Address     string   `json:"address"`
	Status      string   `json:"status"`
	Technician  string   `json:"technician"`
	FollowUp    string   `json:"follow_up"`
	Photos      []string `json:"photos"`
	AmountCents int      `json:"amount_cents"`
}

type Statement struct {
	Customer string
	Period   string
	Orders   []WorkOrder
	Usage    json.RawMessage
	Total    int
}

func ReadyForStatement(order WorkOrder) bool {
	return order.Status == "completed" && order.Technician != "" && order.FollowUp != ""
}

func BuildStatement(orders []WorkOrder, usage json.RawMessage, period string) (Statement, error) {
	if len(orders) == 0 {
		return Statement{}, errors.New("no work orders")
	}
	for _, order := range orders {
		if !ReadyForStatement(order) {
			return Statement{}, fmt.Errorf("work order %s is not ready", order.ID)
		}
	}
	total := 0
	for _, order := range orders {
		total += order.AmountCents
	}
	return Statement{Customer: orders[0].Customer, Period: period, Orders: orders, Usage: usage, Total: total}, nil
}

type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type envelope struct {
	OK       bool            `json:"ok"`
	Data     json.RawMessage `json:"data"`
	Error    APIError        `json:"error"`
	Metadata json.RawMessage `json:"metadata"`
}

type Client struct {
	key        string
	httpClient *http.Client
	baseURL    string
}

func NewClient(key string) *Client {
	return &Client{key: key, httpClient: &http.Client{Timeout: 20 * time.Second}, baseURL: strings.TrimSuffix(infraiBaseURL, "/v1")}
}

func (c *Client) do(method, path string, body []byte) (envelope, error) {
	for attempt := 0; attempt < 4; attempt++ {
		var reader io.Reader
		if body != nil {
			reader = bytes.NewReader(body)
		}
		req, err := http.NewRequest(method, c.baseURL+path, reader)
		if err != nil {
			return envelope{}, err
		}
		req.Header.Set("Authorization", "Bearer "+c.key)
		req.Header.Set("Content-Type", "application/json")
		res, err := c.httpClient.Do(req)
		if err != nil {
			return envelope{}, err
		}
		payload, readErr := io.ReadAll(res.Body)
		res.Body.Close()
		if readErr != nil {
			return envelope{}, readErr
		}
		var env envelope
		if err := json.Unmarshal(payload, &env); err != nil {
			return envelope{}, fmt.Errorf("decode response: %w", err)
		}
		if res.StatusCode == http.StatusTooManyRequests && attempt < 3 {
			delay := time.Duration(1<<attempt) * 100 * time.Millisecond
			if value := res.Header.Get("Retry-After"); value != "" {
				if seconds, parseErr := strconv.Atoi(value); parseErr == nil {
					delay = time.Duration(seconds) * time.Second
				}
			}
			time.Sleep(delay)
			continue
		}
		if !env.OK {
			return env, fmt.Errorf("infrai: %s: %s", env.Error.Code, env.Error.Message)
		}
		if res.StatusCode >= 500 {
			return envelope{}, fmt.Errorf("infrai server response: %s", res.Status)
		}
		return env, nil
	}
	return envelope{}, errors.New("request retry limit reached")
}

func (c *Client) UsageTimeseries() (json.RawMessage, error) {
	env, err := c.do(http.MethodGet, "/v1/account/usage/timeseries", nil)
	return env.Data, err
}

func (c *Client) GeneratePDF(markup string) (json.RawMessage, error) {
	body, err := json.Marshal(map[string]any{
		"html":        markup,
		"page_size":   "A4",
		"orientation": "portrait",
	})
	if err != nil {
		return nil, err
	}
	env, err := c.do(http.MethodPost, "/v1/pdf/generate", body)
	return env.Data, err
}

func RenderHTML(statement Statement) (string, error) {
	const page = `<html><body><h1>Account statement</h1><p>{{.Customer}} · {{.Period}}</p>{{range .Orders}}<h2>{{.ID}} - {{.Address}}</h2><p>Status: {{.Status}} | Technician: {{.Technician}}</p><p>Follow-up: {{.FollowUp}}</p><p>Photos: {{len .Photos}}</p>{{end}}<h2>Total: {{.Total}}</h2><p>Metered usage: attached in the account usage response.</p></body></html>`
	t, err := template.New("statement").Parse(page)
	if err != nil {
		return "", err
	}
	var out bytes.Buffer
	if err := t.Execute(&out, statement); err != nil {
		return "", err
	}
	return out.String(), nil
}

func loadOrders() ([]WorkOrder, error) {
	data, err := io.ReadAll(os.Stdin)
	if err != nil {
		return nil, err
	}
	var orders []WorkOrder
	if err := json.Unmarshal(data, &orders); err != nil {
		return nil, fmt.Errorf("read work orders: %w", err)
	}
	return orders, nil
}

func main() {
	key := os.Getenv("INFRAI_API_KEY")
	if key == "" {
		fmt.Fprintln(os.Stderr, "set INFRAI_API_KEY")
		os.Exit(1)
	}
	orders, err := loadOrders()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	client := NewClient(key)
	usage, err := client.UsageTimeseries()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	statement, err := BuildStatement(orders, usage, time.Now().Format("2006-01"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	markup, err := RenderHTML(statement)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	data, err := client.GeneratePDF(markup)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(strings.TrimSpace(string(data)))
}
