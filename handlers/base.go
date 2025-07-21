package handlers

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"sync"
	"time"

	"golang.org/x/oauth2"
)

const CLIENT_ID string = "01K08F9PENJTN2QH97EG1AJY3E"
const CLIENT_SECRET string = "4ad85171400636c005a9e853183013e304a767969ffc1930b072ad15eb989106"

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

type UserTokenInfo struct {
	token *oauth2.Token
	mu    sync.Mutex
}

var userTokenStore = &UserTokenInfo{}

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
	log.Println(accessToken)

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

var oauthConfig = &oauth2.Config{
	RedirectURL:  "http://localhost:8000/auth/callback",
	ClientID:     CLIENT_ID,
	ClientSecret: CLIENT_SECRET,
	Scopes:       []string{"user:read"},
	Endpoint: oauth2.Endpoint{
		AuthURL:  "https://id.easygo-drop-kick.com/oauth/authorize",
		TokenURL: "https://id.easygo-drop-kick.com/oauth/token",
	},
}

func loginHandler(w http.ResponseWriter, r *http.Request) error {
	state := generateState()
	verifier := oauth2.GenerateVerifier()

	setOauthCookies(w, state, verifier)
	url := oauthConfig.AuthCodeURL(state, oauth2.AccessTypeOffline, oauth2.S256ChallengeOption(verifier))

	http.Redirect(w, r, url, http.StatusTemporaryRedirect)
	return nil
}

func generateState() string {
	b := make([]byte, 16)
	rand.Read(b)
	return base64.URLEncoding.EncodeToString(b)
}

func setOauthCookies(w http.ResponseWriter, state string, verifer string) {
	expiration := time.Now().Add(15 * time.Minute)

	stateCookie := http.Cookie{Name: "oauthstate", Value: state, Expires: expiration}
	http.SetCookie(w, &stateCookie)
	verifierCookie := http.Cookie{Name: "oauthverifier", Value: verifer, Expires: expiration}
	http.SetCookie(w, &verifierCookie)
}

func setUserToken(token *oauth2.Token) {
	userTokenStore.mu.Lock()
	defer userTokenStore.mu.Unlock()

	userTokenStore.token = token
}

func callbackHandler(w http.ResponseWriter, r *http.Request) error {
	queryParams := r.URL.Query()
	fmt.Println(queryParams)

	oauthState, _ := r.Cookie("oauthstate")

	state := queryParams.Get("state")
	if state != oauthState.Value {
		log.Println("invalid oauth state")
		http.Redirect(w, r, "/", http.StatusTemporaryRedirect)
		return nil
	}

	code := queryParams.Get("code")
	oauthVerifier, _ := r.Cookie("oauthverifier")

	token, err := oauthConfig.Exchange(context.Background(), code, oauth2.VerifierOption(oauthVerifier.Value))
	if err != nil {
		return err
	}

	setUserToken(token)

	expiration := time.Now().Add(time.Duration(token.ExpiresIn) * time.Second)
	loggedInCookie := http.Cookie{Name: "loggedIn", Value: "true", Expires: expiration, Path: "/"}
	http.SetCookie(w, &loggedInCookie)

	http.Redirect(w, r, "/", http.StatusTemporaryRedirect)
	return nil
}

type User struct {
	Email          string `json:"email"`
	Name           string `json:"name"`
	ProfilePicture string `json:"profile_picture"`
	UserID         int    `json:"user_id"`
}

type UserResponse struct {
	Data    []User `json:"data"`
	Message string `json:"message"`
}

func userHandler(w http.ResponseWriter, r *http.Request) error {
	log.Println("Getting user")
	if userTokenStore.token == nil {
		return errors.New("no user token")
	}

	client := &http.Client{}
	req, err := http.NewRequest(http.MethodGet, "https://api.easygo-drop-kick.com/public/v1/users", nil)
	if err != nil {
		return err
	}

	req.Header.Add("Authorization", fmt.Sprintf("Bearer %s", userTokenStore.token.AccessToken))

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	var response UserResponse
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
	mux.HandleFunc("/api/user", customHandler(userHandler))
	mux.HandleFunc("/auth/callback", customHandler(callbackHandler))
	mux.HandleFunc("/auth/login", customHandler(loginHandler))

	return mux
}
