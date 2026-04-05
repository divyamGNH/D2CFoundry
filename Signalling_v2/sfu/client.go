package sfu

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Client is an HTTP client for communicating with the SFU server.
type Client struct {
	baseURL    string
	httpClient *http.Client
}

// NewClient creates a new SFU Client.
// baseURL is the SFU server root, e.g. "http://localhost:8081".
func NewClient(baseURL string) *Client {
	return &Client{
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: 5 * time.Second,
			Transport: &http.Transport{
				MaxIdleConns:    100,
				IdleConnTimeout: 90 * time.Second,
			},
		},
	}
}

// JoinResponse is returned by the SFU join endpoint.
type JoinResponse struct {
	RoomID   string `json:"roomId"`
	ClientID string `json:"clientId"`
	SFUUrl   string `json:"sfuUrl"`
}

// SDPPayload wraps an SDP object (type + sdp string).
type SDPPayload struct {
	Type string `json:"type"`
	SDP  string `json:"sdp"`
}

// OfferResponse is returned by the SFU offer endpoint.
type OfferResponse struct {
	SDP SDPPayload `json:"sdp"`
}

// ICECandidate wraps a single ICE candidate.
type ICECandidate struct {
	Candidate     string `json:"candidate"`
	SDPMid        string `json:"sdpMid"`
	SDPMLineIndex int    `json:"sdpMLineIndex"`
}

// SubscribeResponse is returned by subscribe/unsubscribe endpoints.
type SubscribeResponse struct {
	Status string `json:"status"`
}

// Join calls POST /room/{roomId}/{clientId}/sfu/join on the SFU.
func (c *Client) Join(roomID, clientID string) (*JoinResponse, error) {
	url := fmt.Sprintf("%s/room/%s/%s/sfu/join", c.baseURL, roomID, clientID)
	resp, err := c.doJSON(http.MethodPost, url, struct{}{})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		return nil, sfuError(resp)
	}

	var result JoinResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("sfu join: decode response: %w", err)
	}
	return &result, nil
}

// Offer calls POST /room/{roomId}/{clientId}/sfu/offer and returns the SFU answer SDP.
func (c *Client) Offer(roomID, clientID string, sdp SDPPayload) (*OfferResponse, error) {
	url := fmt.Sprintf("%s/room/%s/%s/sfu/offer", c.baseURL, roomID, clientID)
	body := map[string]interface{}{"sdp": sdp}
	resp, err := c.doJSON(http.MethodPost, url, body)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, sfuError(resp)
	}

	var result OfferResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("sfu offer: decode response: %w", err)
	}
	return &result, nil
}

// Answer calls POST /room/{roomId}/{clientId}/sfu/answer (204 expected).
func (c *Client) Answer(roomID, clientID string, sdp SDPPayload) error {
	url := fmt.Sprintf("%s/room/%s/%s/sfu/answer", c.baseURL, roomID, clientID)
	body := map[string]interface{}{"sdp": sdp}
	resp, err := c.doJSON(http.MethodPost, url, body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		return sfuError(resp)
	}
	return nil
}

// ICE calls POST /room/{roomId}/{clientId}/sfu/ice (204 expected).
func (c *Client) ICE(roomID, clientID string, candidate ICECandidate) error {
	url := fmt.Sprintf("%s/room/%s/%s/sfu/ice", c.baseURL, roomID, clientID)
	body := map[string]interface{}{"candidate": candidate}
	resp, err := c.doJSON(http.MethodPost, url, body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		return sfuError(resp)
	}
	return nil
}

// Subscribe calls POST /room/{roomId}/{clientId}/sfu/subscribe/{targetClientId}.
func (c *Client) Subscribe(roomID, clientID, targetClientID string) (*SubscribeResponse, error) {
	url := fmt.Sprintf("%s/room/%s/%s/sfu/subscribe/%s", c.baseURL, roomID, clientID, targetClientID)
	resp, err := c.doJSON(http.MethodPost, url, struct{}{})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, sfuError(resp)
	}

	var result SubscribeResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("sfu subscribe: decode response: %w", err)
	}
	return &result, nil
}

// Unsubscribe calls DELETE /room/{roomId}/{clientId}/sfu/unsubscribe/{targetClientId}.
func (c *Client) Unsubscribe(roomID, clientID, targetClientID string) (*SubscribeResponse, error) {
	url := fmt.Sprintf("%s/room/%s/%s/sfu/unsubscribe/%s", c.baseURL, roomID, clientID, targetClientID)
	resp, err := c.doJSON(http.MethodDelete, url, struct{}{})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, sfuError(resp)
	}

	var result SubscribeResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("sfu unsubscribe: decode response: %w", err)
	}
	return &result, nil
}

// PendingOfferResult is returned by PendingOffer.
// HasOffer is false when the SFU returned 204 (no pending offer).
type PendingOfferResult struct {
	HasOffer bool
	SDP      SDPPayload
}

// PendingOffer calls GET /room/{roomId}/{clientId}/sfu/pending-offer.
// Returns HasOffer=false when the SFU responds with 204 No Content.
// Returns HasOffer=true and the SDP when the SFU responds with 200.
func (c *Client) PendingOffer(roomID, clientID string) (*PendingOfferResult, error) {
	url := fmt.Sprintf("%s/room/%s/%s/sfu/pending-offer", c.baseURL, roomID, clientID)

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("sfu pending-offer: create request: %w", err)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("sfu pending-offer: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNoContent {
		return &PendingOfferResult{HasOffer: false}, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, sfuError(resp)
	}

	var result OfferResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("sfu pending-offer: decode response: %w", err)
	}
	return &PendingOfferResult{HasOffer: true, SDP: result.SDP}, nil
}

// Leave calls DELETE /room/{roomId}/{clientId}/sfu/leave.
// Treated as idempotent — a 404 from the SFU is silently ignored.
func (c *Client) Leave(roomID, clientID string) error {
	url := fmt.Sprintf("%s/room/%s/%s/sfu/leave", c.baseURL, roomID, clientID)
	resp, err := c.doJSON(http.MethodDelete, url, struct{}{})
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	// 204 No Content or 404 (already gone) are both acceptable.
	if resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusNotFound {
		return nil
	}
	return sfuError(resp)
}

// doJSON performs an HTTP request with a JSON body and returns the response.
func (c *Client) doJSON(method, url string, body interface{}) (*http.Response, error) {
	encoded, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("sfu: marshal request body: %w", err)
	}

	req, err := http.NewRequest(method, url, bytes.NewReader(encoded))
	if err != nil {
		return nil, fmt.Errorf("sfu: create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	return c.httpClient.Do(req)
}

// sfuError builds an error from a non-2xx SFU response.
func sfuError(resp *http.Response) error {
	body, _ := io.ReadAll(resp.Body)
	return fmt.Errorf("sfu returned %d: %s", resp.StatusCode, string(body))
}
