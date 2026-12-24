package compiler_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/Gode-Ts/gode-compiler/internal/compiler"
	"github.com/Gode-Ts/gode-compiler/internal/config"
)

// TestGonextAuth serves an app of next-auth's credentials provider and
// signs in as next-auth/react does: the CSRF token, the credentials
// posted with it, the session its cookie holds (with the role the
// callbacks add and declare module "next-auth" types), a server action's
// signIn, and signing out.
func TestGonextAuth(t *testing.T) {
	result := compiler.CompileDir("testdata/gonext-auth/src", config.Default().WithPackage("main").WithFramework("gonext"))
	if result.Diagnostics.HasErrors() {
		t.Fatalf("diagnostics:\n%s", result.Diagnostics.String())
	}
	base := serveGonext(t, result, nil, t.TempDir())
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	jar := map[string]string{}
	do := func(method, path string, form url.Values, hdr ...string) (*http.Response, string) {
		t.Helper()
		var body io.Reader
		if form != nil {
			body = strings.NewReader(form.Encode())
		}
		req, _ := http.NewRequest(method, base+path, body)
		if form != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		for i := 0; i+1 < len(hdr); i += 2 {
			req.Header.Set(hdr[i], hdr[i+1])
		}
		for k, v := range jar {
			req.AddCookie(&http.Cookie{Name: k, Value: v})
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		for _, c := range resp.Cookies() {
			if c.MaxAge < 0 || c.Value == "" {
				delete(jar, c.Name)
			} else {
				jar[c.Name] = c.Value
			}
		}
		return resp, string(b)
	}
	var csrf struct {
		CsrfToken string `json:"csrfToken"`
	}
	resp, body := do("GET", "/api/auth/csrf", nil)
	if json.Unmarshal([]byte(body), &csrf); resp.StatusCode != 200 || len(csrf.CsrfToken) != 64 || jar["authjs.csrf-token"] == "" {
		t.Fatalf("csrf: %d %s %v", resp.StatusCode, body, jar)
	}
	if _, again := do("GET", "/api/auth/csrf", nil); !strings.Contains(again, csrf.CsrfToken) {
		t.Errorf("the csrf cookie's token is kept: %s", again)
	}
	_, providers := do("GET", "/api/auth/providers", nil)
	if !strings.Contains(providers, `"credentials":{"id":"credentials","name":"Credentials","type":"credentials","signinUrl":"`+base+`/api/auth/signin/credentials"`) {
		t.Errorf("providers: %s", providers)
	}
	login := func(password string) string {
		t.Helper()
		form := url.Values{"csrfToken": {csrf.CsrfToken}, "email": {"ana@example.com"}, "password": {password}, "callbackUrl": {"/"}}
		resp, body := do("POST", "/api/auth/callback/credentials", form, "X-Auth-Return-Redirect", "1")
		if resp.StatusCode != 200 {
			t.Fatalf("callback: %d %s", resp.StatusCode, body)
		}
		return body
	}
	if got := login("mal"); got != `{"url":"`+base+`/api/auth/signin?error=CredentialsSignin&code=credentials"}` || jar["demo.session-token"] != "" {
		t.Errorf("wrong password: %s %v", got, jar)
	}
	if got := login("secreto"); got != `{"url":"`+base+`/"}` || strings.Count(jar["demo.session-token"], ".") != 4 {
		t.Fatalf("sign in: %s %v", got, jar)
	}
	if _, page := do("GET", "/", nil); !strings.Contains(page, "Hola Ana (ana@example.com, owner, u1)") {
		t.Errorf("auth() in a page: %s", page)
	}
	resp, session := do("GET", "/api/auth/session", nil)
	if !strings.HasPrefix(session, `{"user":{"id":"u1","email":"ana@example.com","name":"Ana","role":"owner"},"expires":"`) || resp.Header.Get("Cache-Control") != "private, no-cache, no-store" {
		t.Errorf("session: %s %v", session, resp.Header)
	}
	form := url.Values{"csrfToken": {csrf.CsrfToken}, "callbackUrl": {"/"}}
	resp, body = do("POST", "/api/auth/signout", form)
	if resp.StatusCode != 302 || resp.Header.Get("Location") != base+"/" || jar["demo.session-token"] != "" {
		t.Errorf("sign out: %d %s %v %v", resp.StatusCode, body, resp.Header, jar)
	}
	if _, page := do("GET", "/", nil); !strings.Contains(page, `<input name="email"/>`) {
		t.Errorf("signed out: %s", page)
	}
	if resp, body := do("POST", "/api/auth/signout", url.Values{"csrfToken": {"otro"}}); resp.StatusCode != 302 || !strings.HasSuffix(resp.Header.Get("Location"), "/api/auth/error?error=MissingCSRF") {
		t.Errorf("sign out without the CSRF token: %d %s %v", resp.StatusCode, body, resp.Header)
	}
	// A server action's signIn, of the form's fields.
	form = url.Values{"email": {"ana@example.com"}, "password": {"secreto"}, "redirectTo": {"/"}}
	resp, body = do("POST", "/_gonext/action/login", form, "Referer", base+"/")
	if resp.StatusCode != 303 || jar["demo.session-token"] == "" {
		t.Fatalf("signIn in an action: %d %s %v %v", resp.StatusCode, body, resp.Header, jar)
	}
	if _, page := do("GET", "/", nil); !strings.Contains(page, "Hola Ana") {
		t.Errorf("after the action's signIn: %s", page)
	}
	resp, _ = do("POST", "/_gonext/action/logout", url.Values{}, "Referer", base+"/")
	if resp.StatusCode != 303 || jar["demo.session-token"] != "" {
		t.Errorf("signOut in an action: %d %v %v", resp.StatusCode, resp.Header, jar)
	}
	// A session cookie Auth.js 5 (@auth/core 0.41) wrote, of this secret
	// and cookie name, valid for a hundred years: gode reads it.
	jar["demo.session-token"] = authJSToken
	if _, session := do("GET", "/api/auth/session", nil); !strings.HasPrefix(session, `{"user":{"id":"u1","email":"ana@example.com","name":"Ana","role":"owner"},"expires":"`) {
		t.Errorf("the session of Auth.js's cookie: %s", session)
	}
	// getToken of next-auth/jwt reads the claims of Auth.js's token, of
	// the cookie or a Bearer header, with the second of two secrets.
	const claims = `{"sub":"u1","email":"ana@example.com","role":"owner"}`
	if _, token := do("GET", "/api/token", nil); token != claims {
		t.Errorf("getToken of Auth.js's cookie: %s", token)
	}
	jar["demo.session-token"] = authJSToken[:len(authJSToken)-2] + "xx"
	if _, token := do("GET", "/api/token", nil); token != "null" {
		t.Errorf("getToken of a cookie that is not one: %s", token)
	}
	if _, session := do("GET", "/api/auth/session", nil); session != "null" || jar["demo.session-token"] != "" {
		t.Errorf("a cookie that is not one: %s %v", session, jar)
	}
	if _, token := do("GET", "/api/token", nil, "Authorization", "Bearer "+url.QueryEscape(authJSToken)); token != claims {
		t.Errorf("getToken of a Bearer header: %s", token)
	}
	if _, token := do("GET", "/api/token", nil); token != "null" {
		t.Errorf("getToken with no token: %s", token)
	}
}

const authJSToken = "eyJhbGciOiJkaXIiLCJlbmMiOiJBMjU2Q0JDLUhTNTEyIiwia2lkIjoid1l4ZlQ0bU1UMEdPMWM4WUxWWlhsVnpfQ3ZYaElkdk16QmhMZU5FRFBDeG5XOGlrX2JjS014MXlRbFo3ZzlhNWZQc1M3XzV6b19RN1BYQldQNi1LcGcifQ..Xq03hZ7EIhYBjzVzxbGeVQ.i_L2ZMDPDqIoZJZwRN0Lgd5vc7OGy2GNa_aTX2kinNSeRx-ovStdvKNv7GelmnnalnIquaQqM19eH0px1e1Qw6-JIL7-8Po4OdynmbHdgPbjsOpjW8O-wdonBG4GimcNSaKTmvNzfucjwJiGfd0Bi8unKYOHeccEohvsg-cE4PTwxjfiQ5XKXanHfKxDoBM0NMANmO8_MFoln35mWsaqeH2KAaSO1eCjciXzB2OXlEc.UZwBN2UdLH5W1v0wgClaS4ThLomqvy13zJ7zBRzpRpM"
