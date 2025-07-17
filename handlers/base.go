package handlers

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"sync"
	"time"
)

const CLIENT_ID string = "01K08F9PENJTN2QH97EG1AJY3E"
const CLIENT_SECRET = "ac7effb36feb8b6b245c4cd9c1458f8c65f75d5329a9ef48c465c0ad80f77617"

type AppAccessTokenResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int    `json:"expires_in"`
}

type TokenInfo struct {
	AccessToken string
	Expiry      time.Time
	mu          sync.Mutex
}

var tokenStore = &TokenInfo{}

func fetchAppAccessToken() (string, time.Time, error) {
	resp, err := http.PostForm("https://api.kick.com/oauth/token", url.Values{"client_id": {CLIENT_ID}, "client_secret": {CLIENT_SECRET}, "grant_type": {"client_credentials"}})
	if err != nil {
		return "", time.Time{}, err
	}
	defer resp.Body.Close()

	var response AppAccessTokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return "", time.Time{}, err
	}

	expiry := time.Now().Add(time.Duration(response.ExpiresIn) * time.Millisecond)

	return response.AccessToken, expiry, nil
}

func getAccessToken() (string, error) {
	tokenStore.mu.Lock()
	defer tokenStore.mu.Unlock()

	if tokenStore.AccessToken != "" && time.Now().Before(tokenStore.Expiry) {
		return tokenStore.AccessToken, nil // valid token
	}

	log.Println("Access token missing or expired. Fetching new one")
	token, expiry, err := fetchAppAccessToken()
	if err != nil {
		return "", err
	}

	tokenStore.AccessToken = token
	tokenStore.Expiry = expiry
	return token, nil
}

type Livestream struct {
	BroadcasterUserID int `json:"broadcaster_user_id"`
	Category          struct {
		ID        int    `json:"id"`
		Name      string `json:"name"`
		Thumbnail string `json:"thumbnail"`
	} `json:"category"`
	ChannelID        int    `json:"channel_id"`
	HasMatureContent bool   `json:"has_mature_content"`
	Language         string `json:"language"`
	Slug             string `json:"slug"`
	StartedAt        string `json:"started_at"`
	StreamTitle      string `json:"stream_title"`
	Thumbnail        string `json:"thumbnail"`
	ViewerCount      int    `json:"viewer_count"`
}

type LivestreamResponse struct {
	Data    []Livestream `json:"data"`
	Message string       `json:"message"`
}

func streamHandler(w http.ResponseWriter, r *http.Request) error {
	log.Println("Getting latest stream")
	accessToken, err := getAccessToken()
	if err != nil {
		return err
	}

	client := &http.Client{}
	req, err := http.NewRequest(http.MethodGet, "https://api.kick.com/public/v1/livestreams", nil)
	if err != nil {
		return err
	}

	req.Header.Add("Authorization", fmt.Sprintf("Bearer %s", accessToken))

	q := req.URL.Query()
	q.Add("sort", "viewer_count")
	req.URL.RawQuery = q.Encode()

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	var response LivestreamResponse
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return err
	}

	w.Header().Set("Content-Type", "application/json")
	err = json.NewEncoder(w).Encode(response.Data[0])
	if err != nil {
		http.Error(w, "Failed to encode JSON", http.StatusInternalServerError)
	}
	return nil
}

func customHandler(f func(http.ResponseWriter, *http.Request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		err := f(w, r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	}
}

func New() http.Handler {
	mux := http.NewServeMux()
	// Root
	mux.Handle("/", http.FileServer(http.Dir("static/")))

	mux.HandleFunc("/api/stream", customHandler(streamHandler))

	return mux
}
