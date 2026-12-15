// Package webhook delivers best-effort change notifications to a single
// configured URL. Delivery is fire-and-forget: failures are logged, never
// surfaced to the API caller whose request triggered them.
package webhook

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"time"
)

type Dispatcher struct {
	url    string
	client *http.Client
}

func New(url string) *Dispatcher {
	return &Dispatcher{
		url:    url,
		client: &http.Client{Timeout: 5 * time.Second},
	}
}

type event struct {
	Event    string `json:"event"`
	Resource string `json:"resource"`
	ID       string `json:"id"`
}

func (d *Dispatcher) Notify(evt, resource, id string) {
	if d.url == "" {
		return
	}
	go d.deliver(evt, resource, id)
}

func (d *Dispatcher) deliver(evt, resource, id string) {
	body, err := json.Marshal(event{Event: evt, Resource: resource, ID: id})
	if err != nil {
		log.Printf("webhook: failed to encode payload: %v", err)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.url, bytes.NewReader(body))
	if err != nil {
		log.Printf("webhook: failed to build request: %v", err)
		return
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := d.client.Do(req)
	if err != nil {
		log.Printf("webhook: delivery to %s failed: %v", d.url, err)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		log.Printf("webhook: delivery to %s returned status %d", d.url, resp.StatusCode)
	}
}
