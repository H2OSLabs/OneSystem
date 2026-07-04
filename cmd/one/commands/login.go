package commands

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/h2os/onesystem/pkg/auth"
	"github.com/h2os/onesystem/pkg/cli"
	"github.com/spf13/cobra"
)

// NewLoginCommand creates the login command
func NewLoginCommand() *cobra.Command {
	var (
		username     string
		password     string
		oneauthURL   string
		onesystemURL string
	)

	cmd := &cobra.Command{
		Use:   "login",
		Short: "Login to OneSystem via OneAuth",
		Long: `Authenticate with OneSystem via OneAuth.

Two authentication modes:
  - OAuth2 Browser Flow (default): Opens browser for authentication
  - Native Login: Direct username/password authentication

Examples:
  # OAuth2 browser flow (recommended)
  one login

  # Native login (for automation/CI)
  one login -u user@example.com -p password

  # Custom URLs
  one login --oneauth-url https://one-auth.h2os.cloud --server https://one-system.h2os.cloud`,
		RunE: func(cmd *cobra.Command, args []string) error {
			// Load existing config to get default URLs
			config, err := cli.LoadConfig()
			if err != nil {
				// If config doesn't exist, use hardcoded defaults
				config = &cli.Config{
					CurrentContext: "default",
					Contexts: map[string]cli.Context{
						"default": {
							Server:     "https://one-system.h2os.cloud",
							OneAuthURL: "https://one-auth.h2os.cloud",
						},
					},
				}
			}

			currentCtx, err := config.GetCurrentContext()
			if err != nil {
				// Use empty context if no current context
				currentCtx = &cli.Context{}
			}

			// Set default URLs from config or flags
			if oneauthURL == "" {
				oneauthURL = currentCtx.OneAuthURL
				if oneauthURL == "" {
					oneauthURL = "https://one-auth.h2os.cloud"
				}
			}
			if onesystemURL == "" {
				onesystemURL = currentCtx.Server
				if onesystemURL == "" {
					onesystemURL = "https://one-system.h2os.cloud"
				}
			}

			// Determine login mode
			if username != "" && password != "" {
				// Native login mode
				return performNativeLogin(username, password, oneauthURL, onesystemURL)
			} else if username == "" && password == "" {
				// OAuth2 browser flow
				return performOAuth2Login(oneauthURL, onesystemURL)
			} else {
				return fmt.Errorf("both username and password are required for native login, or omit both for OAuth2 flow")
			}
		},
	}

	cmd.Flags().StringVarP(&username, "username", "u", "", "Username (for native login)")
	cmd.Flags().StringVarP(&password, "password", "p", "", "Password (for native login)")
	cmd.Flags().StringVar(&oneauthURL, "oneauth-url", "", "OneAuth URL (default: from config or https://one-auth.h2os.cloud)")
	cmd.Flags().StringVar(&onesystemURL, "server", "", "OneSystem server URL (default: from config or https://one-system.h2os.cloud)")

	return cmd
}

// performNativeLogin performs native username/password login via OneAuth API
func performNativeLogin(username, password, oneauthURL, onesystemURL string) error {
	fmt.Printf("Authenticating with OneAuth at %s...\n", oneauthURL)

	// Initialize OneAuth client (all requests go through unified proxy)
	authClient := auth.NewClient(oneauthURL)

	// Call OneAuth native login directly
	loginResp, err := authClient.NativeLogin(username, password)
	if err != nil {
		return err
	}

	// Calculate token expiration time
	expiresAt := time.Now().Unix() + int64(loginResp.ExpiresIn)

	// Save context
	config, err := cli.LoadConfig()
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	// Use user_info from response if available, otherwise just use input username
	authUsername := username
	if loginResp.UserInfo != nil && loginResp.UserInfo.Username != "" {
		authUsername = loginResp.UserInfo.Username
	}

	contextName := config.CurrentContext
	if contextName == "" {
		contextName = "default"
	}
	config.SetContext(contextName, cli.Context{
		Server:       onesystemURL,
		OneAuthURL:   oneauthURL,
		AccessToken:  loginResp.AccessToken,
		RefreshToken: loginResp.RefreshToken,
		SessionToken: loginResp.SessionToken,
		ClientID:     "onesystem-cli",
		User:         authUsername,
		ExpiresAt:    expiresAt,
	})

	if err := cli.SaveConfig(config); err != nil {
		return fmt.Errorf("failed to save config: %w", err)
	}

	fmt.Printf("[OK] Logged in as %s\n", authUsername)
	fmt.Printf("[OK] OneAuth: %s\n", oneauthURL)
	fmt.Printf("[OK] OneSystem: %s\n", onesystemURL)
	fmt.Printf("[OK] Context: %s\n", contextName)

	return nil
}

// performOAuth2Login performs OAuth2 browser-based login with PKCE
func performOAuth2Login(oneauthURL, onesystemURL string) error {
	fmt.Println("Starting OAuth2 login flow...")

	// Generate PKCE parameters
	codeVerifier, codeChallenge, err := cli.GeneratePKCEPair()
	if err != nil {
		return fmt.Errorf("failed to generate PKCE parameters: %w", err)
	}

	state, err := cli.GenerateRandomString(32)
	if err != nil {
		return fmt.Errorf("failed to generate state: %w", err)
	}

	// Fetch OIDC Configuration from OneAuth (unified proxy rewrites URLs automatically)
	fmt.Printf("Discovering OIDC configuration from %s...\n", oneauthURL)
	authClient := auth.NewClient(oneauthURL)
	oidcConfig, err := authClient.GetOIDCConfiguration()
	if err != nil {
		return fmt.Errorf("failed to fetch OIDC configuration: %w", err)
	}

	// Construct OAuth2 authorization URL
	// Uses discovered AuthorizationEndpoint from OIDC config
	// prompt=login forces re-authentication (prevents silent session reuse)
	authParams := url.Values{
		"client_id":             []string{"onesystem-cli"},
		"redirect_uri":          []string{"http://localhost:8888/callback"},
		"response_type":         []string{"code"},
		"scope":                 []string{"openid profile offline"},
		"state":                 []string{state},
		"code_challenge":        []string{codeChallenge},
		"code_challenge_method": []string{"S256"},
		"prompt":                []string{"login"},
	}

	// Helper to handle query params in authorization_endpoint properly
	authEndpoint := oidcConfig.AuthorizationEndpoint
	var authURL string
	if bytes.Contains([]byte(authEndpoint), []byte("?")) {
		authURL = fmt.Sprintf("%s&%s", authEndpoint, authParams.Encode())
	} else {
		authURL = fmt.Sprintf("%s?%s", authEndpoint, authParams.Encode())
	}

	// Start local callback server
	codeChan := make(chan string)
	errChan := make(chan error)

	server := startCallbackServer(state, codeChan, errChan)
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		server.Shutdown(ctx)
	}()

	// Open browser
	fmt.Printf("Opening browser for login: %s\n", authURL)
	if err := openBrowser(authURL); err != nil {
		fmt.Printf("Failed to open browser automatically: %v\n", err)
		fmt.Printf("Please manually open this URL in your browser:\n%s\n", authURL)
	}

	fmt.Println("Waiting for authentication...")

	// Wait for callback or timeout
	select {
	case code := <-codeChan:
		fmt.Println("Authorization code received, exchanging for token...")
		// Pass oidcConfig.TokenEndpoint for token exchange
		return exchangeCodeForToken(code, codeVerifier, oidcConfig.TokenEndpoint, oneauthURL, onesystemURL)
	case err := <-errChan:
		return fmt.Errorf("callback server error: %w", err)
	case <-time.After(5 * time.Minute):
		return fmt.Errorf("login timeout after 5 minutes")
	}
}

// startCallbackServer starts a local HTTP server to receive OAuth2 callback
func startCallbackServer(expectedState string, codeChan chan string, errChan chan error) *http.Server {
	mux := http.NewServeMux()

	mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
		code := r.URL.Query().Get("code")
		state := r.URL.Query().Get("state")
		errorParam := r.URL.Query().Get("error")
		errorDesc := r.URL.Query().Get("error_description")

		// Check for errors
		if errorParam != "" {
			errMsg := fmt.Sprintf("OAuth error: %s - %s", errorParam, errorDesc)
			http.Error(w, errMsg, http.StatusBadRequest)
			errChan <- fmt.Errorf("%s", errMsg)
			return
		}

		// Verify state (CSRF protection)
		if state != expectedState {
			http.Error(w, "Invalid state parameter", http.StatusBadRequest)
			errChan <- fmt.Errorf("invalid state parameter (possible CSRF attack)")
			return
		}

		// Verify code
		if code == "" {
			http.Error(w, "Missing authorization code", http.StatusBadRequest)
			errChan <- fmt.Errorf("missing authorization code")
			return
		}

		// Send success response to browser
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`
<!DOCTYPE html>
<html>
<head>
    <title>Login Successful</title>
    <style>
        body { font-family: Arial, sans-serif; text-align: center; padding: 50px; }
        .success { color: #28a745; font-size: 24px; }
    </style>
</head>
<body>
    <div class="success">Login Successful</div>
    <p>You can close this window and return to the terminal.</p>
</body>
</html>
`))

		// Send code to channel
		codeChan <- code
	})

	server := &http.Server{
		Addr:    ":8888",
		Handler: mux,
	}

	go func() {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errChan <- fmt.Errorf("callback server error: %w", err)
		}
	}()

	return server
}

// exchangeCodeForToken exchanges authorization code for access token
func exchangeCodeForToken(code, codeVerifier, tokenEndpoint, oneauthURL, onesystemURL string) error {
	// Prepare token exchange request (uses discovered Token Endpoint)
	tokenParams := url.Values{
		"grant_type":    []string{"authorization_code"},
		"code":          []string{code},
		"client_id":     []string{"onesystem-cli"},
		"redirect_uri":  []string{"http://localhost:8888/callback"},
		"code_verifier": []string{codeVerifier}, // PKCE
	}

	resp, err := http.PostForm(tokenEndpoint, tokenParams)
	if err != nil {
		return fmt.Errorf("failed to exchange code for token: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("token exchange failed (HTTP %d): %s", resp.StatusCode, string(body))
	}

	var tokenResp struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		SessionToken string `json:"session_token"`
		ExpiresIn    int    `json:"expires_in"`
		TokenType    string `json:"token_type"`
		IDToken      string `json:"id_token"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&tokenResp); err != nil {
		return fmt.Errorf("failed to decode token response: %w", err)
	}

	// Calculate token expiration time
	expiresAt := time.Now().Unix() + int64(tokenResp.ExpiresIn)

	// Resolve username: prefer ID token claims (offline, just received over TLS),
	// fall back to /userinfo endpoint, then to a generic placeholder.
	username := parseIDTokenUser(tokenResp.IDToken)
	if username == "" {
		if info, err := auth.NewClient(oneauthURL).GetUserInfo(tokenResp.AccessToken); err == nil && info != nil {
			switch {
			case info.Username != "":
				username = info.Username
			case info.Email != "":
				username = info.Email
			case info.Sub != "":
				username = info.Sub
			}
		}
	}
	if username == "" {
		username = "oauth-user"
	}

	// Save context
	config, err := cli.LoadConfig()
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	contextName := config.CurrentContext
	if contextName == "" {
		contextName = "default"
	}
	config.SetContext(contextName, cli.Context{
		Server:       onesystemURL,
		OneAuthURL:   oneauthURL,
		AccessToken:  tokenResp.AccessToken,
		RefreshToken: tokenResp.RefreshToken,
		SessionToken: tokenResp.SessionToken,
		ClientID:     "onesystem-cli",
		User:         username,
		ExpiresAt:    expiresAt,
	})

	if err := cli.SaveConfig(config); err != nil {
		return fmt.Errorf("failed to save config: %w", err)
	}

	fmt.Println("[OK] Login successful!")
	fmt.Printf("[OK] OneAuth: %s\n", oneauthURL)
	fmt.Printf("[OK] OneSystem: %s\n", onesystemURL)
	fmt.Printf("[OK] Context: %s\n", contextName)
	fmt.Printf("[OK] Token stored in ~/.one/config\n")

	return nil
}

// parseIDTokenUser extracts a usable username from a JWT ID token's payload.
// Signature verification is intentionally skipped: the token was just received
// from the authorization server over TLS in the same HTTPS exchange.
// Returns "" if the token is malformed or contains no usable identity claim.
func parseIDTokenUser(idToken string) string {
	if idToken == "" {
		return ""
	}
	parts := strings.Split(idToken, ".")
	if len(parts) != 3 {
		return ""
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		// Some issuers include base64 padding; try the padded decoder.
		if payload, err = base64.URLEncoding.DecodeString(parts[1]); err != nil {
			return ""
		}
	}
	var claims struct {
		Username          string `json:"username"`
		PreferredUsername string `json:"preferred_username"`
		Email             string `json:"email"`
		Sub               string `json:"sub"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return ""
	}
	switch {
	case claims.Username != "":
		return claims.Username
	case claims.PreferredUsername != "":
		return claims.PreferredUsername
	case claims.Email != "":
		return claims.Email
	case claims.Sub != "":
		return claims.Sub
	}
	return ""
}

// openBrowser opens the default browser to the given URL
func openBrowser(url string) error {
	var cmd *exec.Cmd

	switch runtime.GOOS {
	case "linux":
		cmd = exec.Command("xdg-open", url)
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		return fmt.Errorf("unsupported platform: %s", runtime.GOOS)
	}

	return cmd.Start()
}
