package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAppVersionTokenEqual(t *testing.T) {
	if appVersionTokenEqual("secret", "") {
		t.Fatal("empty token must not authorize")
	}
	if appVersionTokenEqual("secret", "secret-longer") {
		t.Fatal("different lengths must not authorize")
	}
	if appVersionTokenEqual("wrong!", "secret") {
		t.Fatal("wrong token must not authorize")
	}
	if !appVersionTokenEqual("secret", "secret") {
		t.Fatal("matching token must authorize")
	}
}

func TestAppVersionAuthEmptyTokenFallsBackToJWT(t *testing.T) {
	h := &AdminHandler{}
	nextCalled := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
		w.WriteHeader(http.StatusNoContent)
	})

	req := httptest.NewRequest(http.MethodPost, "/api/admin/app-version", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rr := httptest.NewRecorder()

	h.AppVersionAuth(nil, "")(next).ServeHTTP(rr, req)

	if nextCalled {
		t.Fatal("empty APP_VERSION_TOKEN must not open the token branch")
	}
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusUnauthorized)
	}
}

func TestAppVersionAuthMatchingToken(t *testing.T) {
	h := &AdminHandler{}
	nextCalled := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
		w.WriteHeader(http.StatusNoContent)
	})

	req := httptest.NewRequest(http.MethodPost, "/api/admin/app-version", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rr := httptest.NewRecorder()

	h.AppVersionAuth(nil, "secret")(next).ServeHTTP(rr, req)

	if !nextCalled {
		t.Fatal("matching token must authorize")
	}
	if rr.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusNoContent)
	}
}
