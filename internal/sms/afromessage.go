package sms

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
)

const (
	BaseURL    = "https://api.afromessage.com/api/send"
	MaxRetries = 3
	BackoffMin = 500 * time.Millisecond // Base retry latency wait delay window
)

type AfroMessageResponse struct {
	Acknowledge string `json:"acknowledge"`
	Response    struct {
		Status    string   `json:"status"`
		MessageID string   `json:"message_id,omitempty"`
		Errors    []string `json:"errors,omitempty"`
	} `json:"response"`
}

type afroMessageClient struct {
	token      string
	identifier string
	httpClient *http.Client
}

func NewAfroMessageClient(token, identifier string) (Client, error) {
	if token == "" || identifier == "" {
		return nil, errors.New("afromessage credentials cannot be empty strings")
	}

	return &afroMessageClient{
		token:      token,
		identifier: identifier,
		httpClient: &http.Client{
			Timeout: 10 * time.Second, // Clear network boundaries
		},
	}, nil
}

func (c *afroMessageClient) Send(ctx context.Context, toPhoneNumber, message string) error {
	payload := map[string]string{
		"from":    c.identifier,
		"to":      toPhoneNumber,
		"message": message,
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed serialization payload constraints: %w", err)
	}

	var resp *http.Response
	var executionErr error

	for attempt := 0; attempt < MaxRetries; attempt++ {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("request cancelled prior to dispatch: %w", err)
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, BaseURL, bytes.NewBuffer(jsonData))
		if err != nil {
			return fmt.Errorf("failed preparing outbox request sequence: %w", err)
		}

		req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", c.token))
		req.Header.Set("Content-Type", "application/json")

		resp, executionErr = c.httpClient.Do(req)

		//  Fix 1: If the request worked but status is bad, turn it into an explicit error
		if executionErr == nil && resp.StatusCode != http.StatusOK {
			executionErr = fmt.Errorf("bad http status response: %d", resp.StatusCode)
		}

		// If everything is completely clean, break early
		if executionErr == nil {
			break
		}

		// Calculate backoff delay: 500ms, 1000ms, 2000ms...
		backoffDuration := BackoffMin * (1 << attempt)

		if resp != nil {
			resp.Body.Close()
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("network execution context expired during retry backoff: %w", ctx.Err())
		case <-time.After(backoffDuration):
		}
	}

	//  Fix 2: Safety Check. If resp is nil, we can't read its body or close it. Exit right away.
	if executionErr != nil {
		return fmt.Errorf("gateway communication failure across available routes: %w", executionErr)
	}

	// This is now 100% safe from nil-pointer panics
	defer resp.Body.Close()

	var result AfroMessageResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return fmt.Errorf("malformed json returned from external service channel: %w", err)
	}

	if result.Acknowledge != "success" {
		return fmt.Errorf("sms tracking channel validation rejected code: %s", result.Response.Status)
	}

	return nil
}
