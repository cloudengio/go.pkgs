// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package httpauth_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"cloudeng.io/net/http/httpauth"
)

type ctxKey struct{}

func TestAuthorizerFunc(t *testing.T) {
	var auth httpauth.Authorizer = httpauth.AuthorizerFunc(func(_ context.Context, req *http.Request) error {
		req.Header.Set("Authorization", "Bearer tok")
		return nil
	})
	req := httptest.NewRequest(http.MethodGet, "https://example.com/", nil)
	if err := auth.WithAuthorization(t.Context(), req); err != nil {
		t.Fatalf("WithAuthorization: %v", err)
	}
	if got := req.Header.Get("Authorization"); got != "Bearer tok" {
		t.Fatalf("Authorization = %q, want %q", got, "Bearer tok")
	}
}

func TestAuthenticateRequest(t *testing.T) {
	t.Run("nil-auth", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
		gotReq, wrote, err := httpauth.AuthenticateRequest(rec, req, nil)
		if err != nil || wrote || gotReq != req {
			t.Fatalf("unexpected result: req=%v wrote=%v err=%v", gotReq, wrote, err)
		}
	})

	t.Run("enriches-context", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
		auth := httpauth.AuthenticatorFunc(func(_ http.ResponseWriter, r *http.Request) (context.Context, error) {
			return context.WithValue(r.Context(), ctxKey{}, "alice"), nil
		})
		gotReq, wrote, err := httpauth.AuthenticateRequest(rec, req, auth)
		if err != nil || wrote {
			t.Fatalf("unexpected failure: wrote=%v err=%v", wrote, err)
		}
		if got, _ := gotReq.Context().Value(ctxKey{}).(string); got != "alice" {
			t.Fatalf("context value = %q, want alice", got)
		}
	})

	t.Run("error-without-writing", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
		auth := httpauth.AuthenticatorFunc(func(_ http.ResponseWriter, _ *http.Request) (context.Context, error) {
			return nil, errors.New("denied")
		})
		_, wrote, err := httpauth.AuthenticateRequest(rec, req, auth)
		if err == nil || wrote {
			t.Fatalf("expected error without wrote, got wrote=%v err=%v", wrote, err)
		}
	})
}

func TestAuthenticateRequestResponseControl(t *testing.T) {
	t.Run("error-with-challenge-written", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
		auth := httpauth.AuthenticatorFunc(func(w http.ResponseWriter, _ *http.Request) (context.Context, error) {
			w.Header().Set("WWW-Authenticate", "Bearer")
			w.WriteHeader(http.StatusUnauthorized)
			return nil, errors.New("denied")
		})
		_, wrote, err := httpauth.AuthenticateRequest(rec, req, auth)
		if err == nil || !wrote {
			t.Fatalf("expected error with wrote=true, got wrote=%v err=%v", wrote, err)
		}
		if rec.Code != http.StatusUnauthorized || rec.Header().Get("WWW-Authenticate") != "Bearer" {
			t.Fatalf("unexpected response: code=%d hdr=%v", rec.Code, rec.Header())
		}
	})

	t.Run("unwrap-response-controller", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
		var flushErr error
		auth := httpauth.AuthenticatorFunc(func(w http.ResponseWriter, _ *http.Request) (context.Context, error) {
			flushErr = http.NewResponseController(w).Flush()
			return nil, errors.New("denied")
		})
		_, wrote, err := httpauth.AuthenticateRequest(rec, req, auth)
		if flushErr != nil || err == nil || !wrote {
			t.Fatalf("flush through auth wrapper: flushErr=%v wrote=%v err=%v", flushErr, wrote, err)
		}
		if !rec.Flushed {
			t.Fatal("expected underlying recorder to be flushed")
		}
	})
}

func TestAuthenticateRequestWriteTracking(t *testing.T) {
	for _, tc := range []struct {
		name  string
		write func(w http.ResponseWriter)
		wrote bool
	}{
		{"nothing", func(http.ResponseWriter) {}, false},
		{"header", func(w http.ResponseWriter) { w.WriteHeader(http.StatusUnauthorized) }, true},
		{"body", func(w http.ResponseWriter) { _, _ = w.Write([]byte("x")) }, true},
		{"1xx", func(w http.ResponseWriter) { w.WriteHeader(http.StatusEarlyHints) }, false},
		{"101", func(w http.ResponseWriter) { w.WriteHeader(http.StatusSwitchingProtocols) }, true},
		{"flush", func(w http.ResponseWriter) { _ = http.NewResponseController(w).Flush() }, true},
		{"flusher", func(w http.ResponseWriter) { w.(http.Flusher).Flush() }, true},
		{"hijack", func(w http.ResponseWriter) { _, _, _ = w.(http.Hijacker).Hijack() }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
			deny := httpauth.AuthenticatorFunc(func(w http.ResponseWriter, _ *http.Request) (context.Context, error) {
				tc.write(w)
				return nil, errors.New("denied")
			})
			if _, wrote, err := httpauth.AuthenticateRequest(httptest.NewRecorder(), req, deny); err == nil || wrote != tc.wrote {
				t.Errorf("error case: wrote=%v err=%v, want wrote=%v", wrote, err, tc.wrote)
			}
			allow := httpauth.AuthenticatorFunc(func(w http.ResponseWriter, _ *http.Request) (context.Context, error) {
				tc.write(w)
				return nil, nil
			})
			_, wrote, err := httpauth.AuthenticateRequest(httptest.NewRecorder(), req, allow)
			if tc.wrote {
				if !errors.Is(err, httpauth.ErrWroteWithoutError) || !wrote {
					t.Errorf("success case: wrote=%v err=%v, want ErrWroteWithoutError", wrote, err)
				}
			} else if err != nil || wrote {
				t.Errorf("success case: wrote=%v err=%v", wrote, err)
			}
		})
	}
}

func TestNilFuncsDeny(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
	var authz httpauth.AuthorizerFunc
	if err := authz.WithAuthorization(t.Context(), req); !errors.Is(err, httpauth.ErrNilFunc) {
		t.Errorf("got %v", err)
	}
	var authn httpauth.AuthenticatorFunc
	_, _, err := httpauth.AuthenticateRequest(httptest.NewRecorder(), req, authn)
	if !errors.Is(err, httpauth.ErrNilFunc) {
		t.Errorf("got %v", err)
	}
}
