package polar_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bowerbird-si/laravel-go-polar"
)

const (
	testCheckoutPath = "/v1/checkouts/"
	testCustomerPath = "/v1/customer-sessions/"
	testToken        = "example-test-access-token"
	testCheckoutJSON = `{"id":"checkout-example","url":"https://example.test/checkout","status":"open"}`
)

func newMockClient(t *testing.T, serverURL string, extra ...polar.ClientOption) *polar.Client {
	t.Helper()
	opts := append([]polar.ClientOption{
		polar.WithInsecureLoopbackBaseURL(serverURL),
		polar.WithAPIVersion("2026-01-01"),
	}, extra...)
	client, err := polar.NewClient(testToken, opts...)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	return client
}

func TestCreatesCheckoutWithHeadersAndAllRequestFields(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != testCheckoutPath {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer "+testToken {
			t.Errorf("Authorization = %q, want Bearer %s", got, testToken)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("Content-Type = %q, want application/json", got)
		}
		if got := r.Header.Get("Accept"); got != "application/json" {
			t.Errorf("Accept = %q, want application/json", got)
		}
		if got := r.Header.Get("Polar-Version"); got != "2026-01-01" {
			t.Errorf("Polar-Version = %q, want 2026-01-01", got)
		}

		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("ReadAll: %v", err)
		}
		var got map[string]any
		if err := json.Unmarshal(body, &got); err != nil {
			t.Fatalf("Unmarshal body: %v", err)
		}
		wantJSON := `{
			"products": ["product-example", "product-other"],
			"external_customer_id": "customer-example",
			"customer_email": "customer@example.test",
			"customer_name": "Jane Van Placeholder",
			"success_url": "https://example.test/success?checkout_id={CHECKOUT_ID}",
			"return_url": "http://example.test/account",
			"allow_discount_codes": false,
			"discount_id": "discount-example",
			"metadata": {"text": "example", "number": -2, "flag": true}
		}`
		var want map[string]any
		if err := json.Unmarshal([]byte(wantJSON), &want); err != nil {
			t.Fatalf("Unmarshal want: %v", err)
		}
		gotCanon, _ := json.Marshal(got)
		wantCanon, _ := json.Marshal(want)
		if !bytes.Equal(gotCanon, wantCanon) {
			t.Errorf("request body = %s, want %s", gotCanon, wantCanon)
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{
			"id": "checkout-example",
			"url": "https://example.test/checkout",
			"client_secret": "example-checkout-secret",
			"status": "open",
			"customer_id": "customer-polar",
			"external_customer_id": "customer-example",
			"success_url": "https://example.test/success",
			"expires_at": "2026-01-01T00:00:00Z",
			"amount": 2000,
			"currency": "usd",
			"future_field": true
		}`))
	}))
	defer srv.Close()

	req := polar.NewCheckoutRequest("product-example", "product-other").
		WithExternalCustomerID("customer-example").
		WithCustomerEmail("customer@example.test").
		WithCustomerName("Jane Van Placeholder").
		WithSuccessURL("https://example.test/success?checkout_id={CHECKOUT_ID}").
		WithReturnURL("http://example.test/account").
		WithAllowDiscountCodes(false).
		WithDiscountID("discount-example").
		WithMetadata("text", polar.MetadataString("example")).
		WithMetadata("number", polar.MetadataInt(-2)).
		WithMetadata("flag", polar.MetadataBool(true))

	checkout, err := newMockClient(t, srv.URL).CreateCheckoutSession(context.Background(), req)
	if err != nil {
		t.Fatalf("CreateCheckoutSession: %v", err)
	}
	if checkout.URL() != "https://example.test/checkout" {
		t.Errorf("URL() = %q, want https://example.test/checkout", checkout.URL())
	}
	if checkout.Amount == nil || *checkout.Amount != 2000 {
		t.Errorf("Amount = %v, want 2000", checkout.Amount)
	}
	if secret, ok := checkout.ClientSecret(); !ok || secret != "example-checkout-secret" {
		t.Errorf("ClientSecret() = (%q, %v), want (example-checkout-secret, true)", secret, ok)
	}
	if checkout.Currency == nil || *checkout.Currency != "usd" {
		t.Errorf("Currency = %v, want usd", checkout.Currency)
	}
}

func TestCreatesCustomerSessionWithEitherIdentifier(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != testCustomerPath {
			t.Errorf("path = %q, want %q", r.URL.Path, testCustomerPath)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("ReadAll: %v", err)
		}
		var got map[string]any
		if err := json.Unmarshal(body, &got); err != nil {
			t.Fatalf("Unmarshal: %v", err)
		}
		var wantJSON string
		if _, ok := got["customer_id"]; ok {
			wantJSON = `{"customer_id":"customer-example"}`
		} else {
			wantJSON = `{"external_customer_id":"customer-example","return_url":"https://example.test/account"}`
		}
		var want map[string]any
		_ = json.Unmarshal([]byte(wantJSON), &want)
		gotCanon, _ := json.Marshal(got)
		wantCanon, _ := json.Marshal(want)
		if !bytes.Equal(gotCanon, wantCanon) {
			t.Errorf("body = %s, want %s", gotCanon, wantCanon)
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id": "session-example",
			"token": "example-session-token",
			"customer_id": "customer-example",
			"customer_portal_url": "https://example.test/portal"
		}`))
	}))
	defer srv.Close()

	client := newMockClient(t, srv.URL)
	requests := []*polar.CreateCustomerSessionRequest{
		polar.NewCustomerSessionRequestForCustomerID("customer-example"),
		polar.NewCustomerSessionRequestForExternalCustomerID("customer-example").
			WithReturnURL("https://example.test/account"),
	}
	for _, req := range requests {
		session, err := client.CreateCustomerSession(context.Background(), req)
		if err != nil {
			t.Fatalf("CreateCustomerSession: %v", err)
		}
		if session.CustomerID != "customer-example" {
			t.Errorf("CustomerID = %q, want customer-example", session.CustomerID)
		}
		if session.Token() != "example-session-token" {
			t.Errorf("Token() = %q, want example-session-token", session.Token())
		}
		if session.CustomerPortalURL() != "https://example.test/portal" {
			t.Errorf("CustomerPortalURL() = %q, want https://example.test/portal", session.CustomerPortalURL())
		}
		if session.ExpiresAt != nil {
			t.Errorf("ExpiresAt = %v, want nil", session.ExpiresAt)
		}
	}
}

func TestRejectsInvalidRequestsBeforeConnecting(t *testing.T) {
	client, err := polar.NewClient(testToken)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	checkouts := []*polar.CreateCheckoutRequest{
		nil,
		polar.NewCheckoutRequest(),
		polar.NewCheckoutRequest("product-example", " \t"),
		polar.NewSingleProductCheckoutRequest("product-example").WithSuccessURL("https:/relative"),
		polar.NewSingleProductCheckoutRequest("product-example").WithSuccessURL("https://example.test/\n"),
		polar.NewSingleProductCheckoutRequest("product-example").WithReturnURL("//example.test/"),
		polar.NewSingleProductCheckoutRequest("product-example").WithMetadata("bad", polar.MetadataValue{}),
	}
	for i, req := range checkouts {
		_, err := client.CreateCheckoutSession(context.Background(), req)
		if !errors.Is(err, polar.ErrInvalidRequest) && !errors.Is(err, polar.ErrInvalidURL) {
			t.Errorf("checkout[%d]: err = %v, want ErrInvalidRequest or ErrInvalidURL", i, err)
		}
	}

	customers := []*polar.CreateCustomerSessionRequest{
		nil,
		&polar.CreateCustomerSessionRequest{},
		polar.NewCustomerSessionRequestForCustomerID(" "),
		polar.NewCustomerSessionRequestForExternalCustomerID(""),
		polar.NewCustomerSessionRequestForCustomerID("customer-example").WithReturnURL("file:///example"),
	}
	for i, req := range customers {
		_, err := client.CreateCustomerSession(context.Background(), req)
		if !errors.Is(err, polar.ErrInvalidRequest) && !errors.Is(err, polar.ErrInvalidURL) {
			t.Errorf("customer[%d]: err = %v, want ErrInvalidRequest or ErrInvalidURL", i, err)
		}
	}

	// Nil and zero-value client fail closed with ErrClientSetup.
	var nilClient *polar.Client
	if _, err := nilClient.CreateCheckoutSession(context.Background(), polar.NewSingleProductCheckoutRequest("p")); !errors.Is(err, polar.ErrClientSetup) {
		t.Errorf("nil client err = %v, want ErrClientSetup", err)
	}
	var zeroClient polar.Client
	if _, err := zeroClient.CreateCustomerSession(context.Background(), polar.NewCustomerSessionRequestForCustomerID("c")); !errors.Is(err, polar.ErrClientSetup) {
		t.Errorf("zero client err = %v, want ErrClientSetup", err)
	}
}

func TestRedirectDoesNotContactSecondOriginAndPreservesMalformedRedirectStatus(t *testing.T) {
	var hits atomic.Int64
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer receiver.Close()

	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == testCustomerPath {
			// Malformed Location header must still report *APIStatusError, never ErrTransport.
			w.Header().Set("Location", "http://[::1]:badport")
			w.WriteHeader(http.StatusFound)
			return
		}
		w.Header().Set("Location", receiver.URL+"/receive")
		w.WriteHeader(http.StatusTemporaryRedirect)
	}))
	defer redirect.Close()

	client := newMockClient(t, redirect.URL)
	_, err := client.CreateCheckoutSession(
		context.Background(),
		polar.NewSingleProductCheckoutRequest("product-example"),
	)
	var statusErr *polar.APIStatusError
	if !errors.As(err, &statusErr) || statusErr.Status != http.StatusTemporaryRedirect {
		t.Fatalf("err = %v, want APIStatusError{Status: 307}", err)
	}
	if !errors.Is(err, polar.ErrAPIStatus) {
		t.Errorf("errors.Is(err, ErrAPIStatus) = false")
	}
	if hits.Load() != 0 {
		t.Errorf("redirect target hits = %d, want 0", hits.Load())
	}

	_, err = client.CreateCustomerSession(
		context.Background(),
		polar.NewCustomerSessionRequestForCustomerID("customer-example"),
	)
	if !errors.As(err, &statusErr) || statusErr.Status != http.StatusFound {
		t.Fatalf("malformed Location redirect err = %v, want APIStatusError{Status: 302}", err)
	}
}

func TestContextCancellationAndTimeoutReturnTransportError(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-block:
		case <-r.Context().Done():
		}
	}))
	defer func() {
		close(block)
		srv.Close()
	}()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := newMockClient(t, srv.URL).CreateCheckoutSession(ctx, polar.NewSingleProductCheckoutRequest("p"))
	if !errors.Is(err, polar.ErrTransport) {
		t.Errorf("canceled ctx err = %v, want ErrTransport", err)
	}

	shortClient := newMockClient(t, srv.URL, polar.WithTimeout(50*time.Millisecond))
	_, err = shortClient.CreateCheckoutSession(context.Background(), polar.NewSingleProductCheckoutRequest("p"))
	if !errors.Is(err, polar.ErrTransport) {
		t.Errorf("timeout err = %v, want ErrTransport", err)
	}
}

func TestResponseCapAcceptsExactSizeAndRejectsLargerBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Polar-Version") != "" {
			t.Errorf("unexpected Polar-Version header %q", r.Header.Get("Polar-Version"))
		}
		body, _ := io.ReadAll(r.Body)
		if string(body) != `{"products":["product-example"]}` {
			t.Errorf("body = %s, want minimal products object", body)
		}
		_, _ = w.Write([]byte(testCheckoutJSON))
	}))
	defer srv.Close()

	_, port, err := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	if err != nil {
		t.Fatalf("SplitHostPort: %v", err)
	}
	localhostURL := "http://localhost:" + port
	req := polar.NewSingleProductCheckoutRequest("product-example")

	exactClient, err := polar.NewClient(
		testToken,
		polar.WithInsecureLoopbackBaseURL(localhostURL),
		polar.WithMaxResponseBytes(int64(len(testCheckoutJSON))),
	)
	if err != nil {
		t.Fatalf("NewClient exact: %v", err)
	}
	session, err := exactClient.CreateCheckoutSession(context.Background(), req)
	if err != nil {
		t.Fatalf("exact cap failed: %v", err)
	}
	if session.ID != "checkout-example" {
		t.Errorf("ID = %q, want checkout-example", session.ID)
	}

	limit := int64(len(testCheckoutJSON) - 1)
	smallClient, err := polar.NewClient(
		testToken,
		polar.WithInsecureLoopbackBaseURL(localhostURL),
		polar.WithMaxResponseBytes(limit),
	)
	if err != nil {
		t.Fatalf("NewClient small: %v", err)
	}
	_, err = smallClient.CreateCheckoutSession(context.Background(), req)
	var sizeErr *polar.ResponseTooLargeError
	if !errors.As(err, &sizeErr) || sizeErr.MaxBytes != limit {
		t.Fatalf("err = %v, want ResponseTooLargeError{MaxBytes: %d}", err, limit)
	}
	if !errors.Is(err, polar.ErrResponseTooLarge) {
		t.Errorf("errors.Is(err, ErrResponseTooLarge) = false")
	}
}

func TestOversizedChunkedResponseReturnsBeforeEndOfStream(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	done := make(chan struct{})
	defer func() {
		close(done)
		_ = ln.Close()
	}()

	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		var buf [4096]byte
		var req []byte
		for !bytes.Contains(req, []byte("\r\n\r\n")) {
			n, err := conn.Read(buf[:])
			if n > 0 {
				req = append(req, buf[:n]...)
			}
			if err != nil {
				return
			}
		}
		_, _ = conn.Write([]byte("HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n4\r\n1234\r\n4\r\n5678\r\n"))
		<-done
	}()

	client, err := polar.NewClient(
		testToken,
		polar.WithInsecureLoopbackBaseURL("http://"+ln.Addr().String()),
		polar.WithMaxResponseBytes(7),
		polar.WithTimeout(3*time.Second),
	)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	start := time.Now()
	_, err = client.CreateCheckoutSession(context.Background(), polar.NewSingleProductCheckoutRequest("product-example"))
	elapsed := time.Since(start)
	var sizeErr *polar.ResponseTooLargeError
	if !errors.As(err, &sizeErr) || sizeErr.MaxBytes != 7 {
		t.Fatalf("err = %v, want ResponseTooLargeError{MaxBytes: 7}", err)
	}
	if elapsed >= 2*time.Second {
		t.Errorf("took %v; should abort before timeout", elapsed)
	}
}

func TestDistinguishesHTTPErrorsAndMalformedJSONWithoutExposingBodies(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case testCheckoutPath:
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(testToken))
		case testCustomerPath:
			_, _ = w.Write([]byte("{invalid"))
		}
	}))
	defer srv.Close()

	client := newMockClient(t, srv.URL)
	_, err := client.CreateCheckoutSession(context.Background(), polar.NewSingleProductCheckoutRequest("product-example"))
	var statusErr *polar.APIStatusError
	if !errors.As(err, &statusErr) || statusErr.Status != http.StatusUnauthorized {
		t.Fatalf("err = %v, want APIStatusError{Status: 401}", err)
	}
	if strings.Contains(fmt.Sprintf("%s %v %#v", err.Error(), err, err), testToken) {
		t.Errorf("error exposed response body token: %v", err)
	}

	_, err = client.CreateCustomerSession(context.Background(), polar.NewCustomerSessionRequestForCustomerID("customer-example"))
	if !errors.Is(err, polar.ErrInvalidJSON) {
		t.Errorf("malformed JSON err = %v, want ErrInvalidJSON", err)
	}
}

func TestRejectsBlankTokensSpacesControlsInvalidVersionsAndNonPositiveCaps(t *testing.T) {
	for _, token := range []string{
		"", " \u2003", " token", "token ", "tok en",
		"token\x00", "token\r", "token\n", "token\x7f", "tokén",
	} {
		if _, err := polar.NewClient(token); !errors.Is(err, polar.ErrInvalidAccessToken) {
			t.Errorf("token %q: err = %v, want ErrInvalidAccessToken", token, err)
		}
	}
	for _, version := range []string{"", " ", "v 1", "v\n1", "v\t1", "é"} {
		if _, err := polar.NewClient(testToken, polar.WithAPIVersion(version)); !errors.Is(err, polar.ErrInvalidAPIVersion) {
			t.Errorf("version %q: err = %v, want ErrInvalidAPIVersion", version, err)
		}
	}
	for _, capBytes := range []int64{0, -1} {
		if _, err := polar.NewClient(testToken, polar.WithMaxResponseBytes(capBytes)); !errors.Is(err, polar.ErrInvalidResponseLimit) {
			t.Errorf("cap %d: err = %v, want ErrInvalidResponseLimit", capBytes, err)
		}
	}
	if _, err := polar.NewClient(testToken, polar.WithTimeout(0)); !errors.Is(err, polar.ErrClientSetup) {
		t.Errorf("zero timeout: err = %v, want ErrClientSetup", err)
	}
	if _, err := polar.NewClient(testToken, polar.WithConnectTimeout(-time.Second)); !errors.Is(err, polar.ErrClientSetup) {
		t.Errorf("negative connect timeout: err = %v, want ErrClientSetup", err)
	}
	if _, err := polar.NewSandboxClient(testToken); err != nil {
		t.Errorf("NewSandboxClient: %v", err)
	}
}

func TestValidatesRawBaseURLAndLoopbackHosts(t *testing.T) {
	invalidHTTPS := []string{
		"http://127.0.0.1",
		"https:///example.test",
		"https://",
		"https://user:pass@example.test",
		"https://@example.test",
		"https://example.test?",
		"https://example.test#",
		"https://example.test\n",
		"https://example.test:99999",
	}
	for _, raw := range invalidHTTPS {
		_, err := polar.NewClient(testToken, polar.WithBaseURL(raw))
		var fieldErr *polar.FieldError
		if !errors.As(err, &fieldErr) || !errors.Is(err, polar.ErrInvalidURL) || fieldErr.Field != "base_url" {
			t.Errorf("WithBaseURL(%q): err = %v, want FieldError{Field: base_url, Err: ErrInvalidURL}", raw, err)
		}
	}

	invalidLoopback := []string{
		"http://127.0.0.2",
		"http://127.1",
		"http://2130706433",
		"http://%6cocalhost",
		"http://localhost.",
		"http://localhost.example.test",
		"http://localhost@example.test",
		"http://[::ffff:127.0.0.1]",
		"http://127.0.0.1/?q=test",
		"http://localhost/#fragment",
	}
	for _, raw := range invalidLoopback {
		_, err := polar.NewClient(testToken, polar.WithInsecureLoopbackBaseURL(raw))
		var fieldErr *polar.FieldError
		if !errors.As(err, &fieldErr) || !errors.Is(err, polar.ErrInvalidURL) || fieldErr.Field != "base_url" {
			t.Errorf("WithInsecureLoopbackBaseURL(%q): err = %v, want FieldError{Field: base_url}", raw, err)
		}
	}

	for _, raw := range []string{"http://[::1]:8080", "http://127.0.0.1:8080", "http://localhost"} {
		if _, err := polar.NewClient(testToken, polar.WithInsecureLoopbackBaseURL(raw)); err != nil {
			t.Errorf("WithInsecureLoopbackBaseURL(%q) unexpected error: %v", raw, err)
		}
	}
	if _, err := polar.NewClient(testToken, polar.WithBaseURL("https://api.example.test")); err != nil {
		t.Errorf("WithBaseURL valid HTTPS unexpected error: %v", err)
	}
}

func TestCredentialFieldsAreOmittedFromDirectNestedDiagnosticAndJSONLogs(t *testing.T) {
	client, err := polar.NewClient(testToken)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	assertRedacted(t, "Client pointer", client, testToken)
	assertRedacted(t, "Client value", *client, testToken)
	assertRedacted(t, "Client nested unexported", struct{ inner polar.Client }{inner: *client}, testToken)
	assertRedacted(t, "Client nested exported", struct{ Client *polar.Client }{Client: client}, testToken)

	const (
		checkoutURLMarker    = "example-checkout-url-marker"
		checkoutSecretMarker = "example-checkout-secret-marker"
		portalTokenMarker    = "example-portal-token-marker"
		portalURLMarker      = "example-portal-url-marker"
	)

	var checkout polar.CheckoutSession
	if err := json.Unmarshal([]byte(`{
		"id":"checkout-example",
		"url":"https://example.test/`+checkoutURLMarker+`",
		"status":"open",
		"client_secret":"`+checkoutSecretMarker+`"
	}`), &checkout); err != nil {
		t.Fatalf("Unmarshal CheckoutSession: %v", err)
	}
	assertRedacted(t, "CheckoutSession pointer", &checkout, checkoutURLMarker, checkoutSecretMarker)
	assertRedacted(t, "CheckoutSession value", checkout, checkoutURLMarker, checkoutSecretMarker)
	assertRedacted(t, "CheckoutSession nested unexported", struct{ inner polar.CheckoutSession }{inner: checkout}, checkoutURLMarker, checkoutSecretMarker)
	assertRedacted(t, "CheckoutSession nested exported", struct{ Session polar.CheckoutSession }{Session: checkout}, checkoutURLMarker, checkoutSecretMarker)
	assertRedacted(t, "CheckoutSession slice", []polar.CheckoutSession{checkout}, checkoutURLMarker, checkoutSecretMarker)
	assertRedacted(t, "CheckoutSession map", map[string]any{"session": checkout}, checkoutURLMarker, checkoutSecretMarker)

	var customer polar.CustomerSession
	if err := json.Unmarshal([]byte(`{
		"id":"session-example",
		"token":"`+portalTokenMarker+`",
		"customer_id":"customer-example",
		"customer_portal_url":"https://example.test/`+portalURLMarker+`"
	}`), &customer); err != nil {
		t.Fatalf("Unmarshal CustomerSession: %v", err)
	}
	assertRedacted(t, "CustomerSession pointer", &customer, portalTokenMarker, portalURLMarker)
	assertRedacted(t, "CustomerSession value", customer, portalTokenMarker, portalURLMarker)
	assertRedacted(t, "CustomerSession nested unexported", struct{ inner polar.CustomerSession }{inner: customer}, portalTokenMarker, portalURLMarker)
	assertRedacted(t, "CustomerSession nested exported", struct{ Session polar.CustomerSession }{Session: customer}, portalTokenMarker, portalURLMarker)
	assertRedacted(t, "CustomerSession slice", []polar.CustomerSession{customer}, portalTokenMarker, portalURLMarker)
	assertRedacted(t, "CustomerSession map", map[string]any{"session": customer}, portalTokenMarker, portalURLMarker)
}

func assertRedacted(t *testing.T, label string, v any, secrets ...string) {
	t.Helper()
	var jsonBuf bytes.Buffer
	slog.New(slog.NewJSONHandler(&jsonBuf, nil)).Info("check", "value", v)
	var textBuf bytes.Buffer
	slog.New(slog.NewTextHandler(&textBuf, nil)).Info("check", "value", v)

	marshaled, _ := json.Marshal(v)
	outputs := []string{
		fmt.Sprintf("%v", v),
		fmt.Sprintf("%+v", v),
		fmt.Sprintf("%#v", v),
		fmt.Sprintf("%s", v),
		fmt.Sprintf("%q", v),
		fmt.Sprintf("%x", v),
		fmt.Sprintf("%p", v),
		string(marshaled),
		jsonBuf.String(),
		textBuf.String(),
	}
	for _, secret := range secrets {
		for _, out := range outputs {
			if strings.Contains(out, secret) {
				t.Errorf("%s leaked secret %q in %q", label, secret, out)
			}
		}
	}
}

func TestRedirectURLValidation(t *testing.T) {
	validURL := "https://example.test/checkout?session=example"
	checkout := polar.NewCheckoutSession("checkout-example", "open", validURL)
	customer := polar.NewCustomerSession("session-example", "c", "t", validURL)

	if got, err := checkout.RedirectURL(); err != nil || got != validURL {
		t.Errorf("CheckoutSession.RedirectURL() = (%q, %v), want (%q, nil)", got, err, validURL)
	}
	if got, err := customer.RedirectURL(); err != nil || got != validURL {
		t.Errorf("CustomerSession.RedirectURL() = (%q, %v), want (%q, nil)", got, err, validURL)
	}

	unsafeURLs := []string{
		"//example.test/",
		"http://example.test/",
		"javascript:alert(1)",
		"https:///example.test/",
		"https://user@example.test/",
		"https://example.test/\r\n",
	}
	for _, raw := range unsafeURLs {
		c := polar.NewCheckoutSession("c", "open", raw)
		_, err := c.RedirectURL()
		var fieldErr *polar.FieldError
		if !errors.As(err, &fieldErr) || !errors.Is(err, polar.ErrInvalidURL) || fieldErr.Field != "url" {
			t.Errorf("checkout RedirectURL(%q) = %v, want FieldError{url}", raw, err)
		}
		p := polar.NewCustomerSession("p", "c", "t", raw)
		_, err = p.RedirectURL()
		if !errors.As(err, &fieldErr) || !errors.Is(err, polar.ErrInvalidURL) || fieldErr.Field != "customer_portal_url" {
			t.Errorf("customer RedirectURL(%q) = %v, want FieldError{customer_portal_url}", raw, err)
		}
	}
}
