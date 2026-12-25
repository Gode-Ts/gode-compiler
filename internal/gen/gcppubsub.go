package gen

// The runtime of gode's @google-cloud/pubsub: Pub/Sub's REST API, which
// the Node library reaches through gRPC, with the Application Default
// Credentials Google's libraries read (GOOGLE_APPLICATION_CREDENTIALS's
// service account or gcloud's user, or else Google Cloud's metadata
// server), or the emulator PUBSUB_EMULATOR_HOST (or apiEndpoint) names,
// which needs none. Its errors are the library's: gRPC's code and status
// before Pub/Sub's message.

func init() {
	helperDefs["godePubSub"] = helperDef{deps: []string{"godeYield"}, imports: []string{"bytes", "context", "crypto", "crypto/rand", "crypto/rsa", "crypto/sha256", "crypto/x509", "encoding/base64", "encoding/json", "encoding/pem", "errors", "fmt", "io", "net/http", "net/url", "os", "path/filepath", "strings", "sync", "time"}, code: `
// godeGCPAuth is the access token of the credentials, until it expires,
// and the project they are of.
var godeGCPAuth struct {
	mu      sync.Mutex
	token   string
	expiry  time.Time
	project string
}

// godeGCPCredentials is the credentials file Google's libraries read:
// GOOGLE_APPLICATION_CREDENTIALS, or else gcloud's application default
// credentials; nil when there is none.
func godeGCPCredentials() (map[string]any, error) {
	path := os.Getenv("GOOGLE_APPLICATION_CREDENTIALS")
	if path == "" {
		dir := os.Getenv("CLOUDSDK_CONFIG")
		if dir == "" {
			if app := os.Getenv("APPDATA"); app != "" && filepath.Separator == '\\' {
				dir = filepath.Join(app, "gcloud")
			} else if home, err := os.UserHomeDir(); err == nil {
				dir = filepath.Join(home, ".config", "gcloud")
			}
		}
		if dir == "" {
			return nil, nil
		}
		path = filepath.Join(dir, "application_default_credentials.json")
		if _, err := os.Stat(path); err != nil {
			return nil, nil
		}
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.New("Unable to read the credential file specified by the GOOGLE_APPLICATION_CREDENTIALS environment variable.")
	}
	var creds map[string]any
	if err := json.Unmarshal(b, &creds); err != nil {
		return nil, fmt.Errorf("the credentials file %s is not JSON: %v", path, err)
	}
	return creds, nil
}

func godeGCPString(m map[string]any, k string) string {
	s, _ := m[k].(string)
	return s
}

// godeGCPMetadata is what Google Cloud's metadata server gives of path.
func godeGCPMetadata(ctx context.Context, path string) ([]byte, error) {
	host := os.Getenv("GCE_METADATA_HOST")
	if host == "" {
		host = "metadata.google.internal"
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", "http://"+host+"/computeMetadata/v1/"+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Metadata-Flavor", "Google")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the metadata server answered %d", resp.StatusCode)
	}
	return b, nil
}

// godeGCPAssertion is the JWT a service account signs to ask for a token.
func godeGCPAssertion(email, key, keyID, aud string) (string, error) {
	block, _ := pem.Decode([]byte(key))
	if block == nil {
		return "", errors.New("the service account's private_key is not a PEM key")
	}
	var priv *rsa.PrivateKey
	if k, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		rk, ok := k.(*rsa.PrivateKey)
		if !ok {
			return "", errors.New("the service account's private_key is not an RSA key")
		}
		priv = rk
	} else if k, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		priv = k
	} else {
		return "", fmt.Errorf("the service account's private_key: %v", err)
	}
	now := time.Now().Unix()
	header := map[string]any{"alg": "RS256", "typ": "JWT"}
	if keyID != "" {
		header["kid"] = keyID
	}
	claims := map[string]any{"iss": email, "scope": "https://www.googleapis.com/auth/cloud-platform https://www.googleapis.com/auth/pubsub", "aud": aud, "iat": now, "exp": now + 3600}
	enc := func(v any) string {
		b, _ := json.Marshal(v)
		return base64.RawURLEncoding.EncodeToString(b)
	}
	signing := enc(header) + "." + enc(claims)
	sum := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, sum[:])
	if err != nil {
		return "", err
	}
	return signing + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// godeGCPKeep keeps the token of an OAuth answer until a minute before
// it expires. godeGCPAuth is locked.
func godeGCPKeep(b []byte) (string, error) {
	var tok struct {
		AccessToken      string  ` + "`json:\"access_token\"`" + `
		ExpiresIn        float64 ` + "`json:\"expires_in\"`" + `
		Error            string  ` + "`json:\"error\"`" + `
		ErrorDescription string  ` + "`json:\"error_description\"`" + `
	}
	if err := json.Unmarshal(b, &tok); err != nil {
		return "", fmt.Errorf("the token answer is not JSON: %s", b)
	}
	if tok.AccessToken == "" {
		if tok.ErrorDescription != "" {
			return "", fmt.Errorf("%s: %s", tok.Error, tok.ErrorDescription)
		}
		return "", fmt.Errorf("no access token: %s", b)
	}
	godeGCPAuth.token = tok.AccessToken
	godeGCPAuth.expiry = time.Now().Add(time.Duration(tok.ExpiresIn)*time.Second - time.Minute)
	return tok.AccessToken, nil
}

// godeGCPToken is an access token of the Application Default Credentials.
func godeGCPToken(ctx context.Context) (string, error) {
	a := &godeGCPAuth
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.token != "" && time.Now().Before(a.expiry) {
		return a.token, nil
	}
	creds, err := godeGCPCredentials()
	if err != nil {
		return "", err
	}
	if creds == nil {
		b, err := godeGCPMetadata(ctx, "instance/service-accounts/default/token")
		if err != nil {
			return "", errors.New("Could not load the default credentials. Browse to https://cloud.google.com/docs/authentication/getting-started for more information.")
		}
		return godeGCPKeep(b)
	}
	var tokenURL string
	form := url.Values{}
	switch t := godeGCPString(creds, "type"); t {
	case "service_account":
		tokenURL = godeGCPString(creds, "token_uri")
		if tokenURL == "" {
			tokenURL = "https://oauth2.googleapis.com/token"
		}
		assertion, err := godeGCPAssertion(godeGCPString(creds, "client_email"), godeGCPString(creds, "private_key"), godeGCPString(creds, "private_key_id"), tokenURL)
		if err != nil {
			return "", err
		}
		form.Set("grant_type", "urn:ietf:params:oauth:grant-type:jwt-bearer")
		form.Set("assertion", assertion)
	case "authorized_user":
		tokenURL = godeGCPString(creds, "token_uri")
		if tokenURL == "" {
			tokenURL = "https://oauth2.googleapis.com/token"
		}
		form.Set("grant_type", "refresh_token")
		form.Set("client_id", godeGCPString(creds, "client_id"))
		form.Set("client_secret", godeGCPString(creds, "client_secret"))
		form.Set("refresh_token", godeGCPString(creds, "refresh_token"))
	default:
		return "", fmt.Errorf("credentials of type %q are not supported by gode's @google-cloud/pubsub", t)
	}
	req, err := http.NewRequestWithContext(ctx, "POST", tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	return godeGCPKeep(b)
}

// godePubSubProject is the project of a topic's name: the client's,
// PUBSUB_PROJECT_ID, GCLOUD_PROJECT or GOOGLE_CLOUD_PROJECT, the
// credentials', or the metadata server's; none, of the emulator.
func godePubSubProject(ctx context.Context, explicit string, emulator bool) (string, error) {
	if explicit != "" {
		return explicit, nil
	}
	for _, k := range []string{"PUBSUB_PROJECT_ID", "GCLOUD_PROJECT", "GOOGLE_CLOUD_PROJECT"} {
		if v := os.Getenv(k); v != "" {
			return v, nil
		}
	}
	a := &godeGCPAuth
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.project != "" {
		return a.project, nil
	}
	if creds, err := godeGCPCredentials(); err == nil && creds != nil {
		for _, k := range []string{"project_id", "quota_project_id"} {
			if p := godeGCPString(creds, k); p != "" {
				a.project = p
				return p, nil
			}
		}
	}
	if !emulator {
		if b, err := godeGCPMetadata(ctx, "project/project-id"); err == nil && len(b) > 0 {
			a.project = string(b)
			return a.project, nil
		}
		return "", errors.New("Unable to detect a Project Id in the current environment. \nTo learn more about authentication and Google APIs, visit: \nhttps://cloud.google.com/docs/authentication/getting-started")
	}
	return "", nil
}

// godePubSubEndpoint is the API's base URL, and whether it is an
// emulator's: apiEndpoint or PUBSUB_EMULATOR_HOST, if one is set, and
// not of googleapis.com.
func godePubSubEndpoint(apiEndpoint string) (string, bool) {
	host := apiEndpoint
	if host == "" {
		host = os.Getenv("PUBSUB_EMULATOR_HOST")
	}
	if host == "" {
		return "https://pubsub.googleapis.com", false
	}
	scheme := ""
	if i := strings.Index(host, "://"); i >= 0 {
		scheme, host = host[:i+3], host[i+3:]
	}
	host = strings.TrimRight(host, "/")
	name := host
	if i := strings.LastIndex(name, ":"); i >= 0 {
		name = name[:i]
	}
	if strings.HasSuffix(name, ".googleapis.com") {
		if scheme == "" {
			scheme = "https://"
		}
		return scheme + host, false
	}
	if scheme == "" {
		scheme = "http://"
	}
	return scheme + host, true
}

// godePubSubCodes are gRPC's codes by status, as the library's errors
// begin.
var godePubSubCodes = map[string]int{"CANCELLED": 1, "UNKNOWN": 2, "INVALID_ARGUMENT": 3, "DEADLINE_EXCEEDED": 4, "NOT_FOUND": 5, "ALREADY_EXISTS": 6, "PERMISSION_DENIED": 7, "RESOURCE_EXHAUSTED": 8, "FAILED_PRECONDITION": 9, "ABORTED": 10, "OUT_OF_RANGE": 11, "UNIMPLEMENTED": 12, "INTERNAL": 13, "UNAVAILABLE": 14, "DATA_LOSS": 15, "UNAUTHENTICATED": 16}

// godePubSubError is the error of an answer that is not a success, as
// the library's: "5 NOT_FOUND: Resource not found (resource=t)."
func godePubSubError(status int, b []byte) error {
	var answer struct {
		Error struct {
			Message string
			Status  string
		}
	}
	if json.Unmarshal(b, &answer) == nil && answer.Error.Status != "" {
		return fmt.Errorf("%d %s: %s", godePubSubCodes[answer.Error.Status], answer.Error.Status, answer.Error.Message)
	}
	return fmt.Errorf("2 UNKNOWN: Pub/Sub answered %d: %s", status, strings.TrimSpace(string(b)))
}

// godePubSubPublish publishes a message, its data in base64, with the
// attributes of the JSON object, to the topic, and gives its id.
func godePubSubPublish(ctx context.Context, project, apiEndpoint, topic, data, attributes, orderingKey string) (string, error) {
	// It waits on Pub/Sub without the lock, as an await does.
	defer godeYield(ctx)()
	base, emulator := godePubSubEndpoint(apiEndpoint)
	name := topic
	if !strings.HasPrefix(name, "projects/") {
		p, err := godePubSubProject(ctx, project, emulator)
		if err != nil {
			return "", err
		}
		name = "projects/" + p + "/topics/" + topic
	}
	msg := map[string]any{}
	if data != "" {
		msg["data"] = data
	}
	var attrs map[string]string
	if json.Unmarshal([]byte(attributes), &attrs) == nil && len(attrs) > 0 {
		msg["attributes"] = attrs
	}
	if orderingKey != "" {
		msg["orderingKey"] = orderingKey
	}
	body, err := json.Marshal(map[string]any{"messages": []any{msg}})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", base+"/v1/"+name+":publish", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if !emulator {
		token, err := godeGCPToken(ctx)
		if err != nil {
			return "", err
		}
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("14 UNAVAILABLE: %v", err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("14 UNAVAILABLE: %v", err)
	}
	if resp.StatusCode/100 != 2 {
		return "", godePubSubError(resp.StatusCode, b)
	}
	var out struct{ MessageIds []string }
	if err := json.Unmarshal(b, &out); err != nil || len(out.MessageIds) == 0 {
		return "", fmt.Errorf("2 UNKNOWN: Pub/Sub gave no message id: %s", strings.TrimSpace(string(b)))
	}
	return out.MessageIds[0], nil
}
`}
}
