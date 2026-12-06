// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

// Package httpauth provides shared HTTP authentication and authorization
// interfaces and helpers for both HTTP servers (inbound request validation)
// and HTTP clients (outbound request authorization). It is named httpauth
// to avoid clashing with the standard library's net/http/httputil.
package httpauth

import (
	"bufio"
	"context"
	"errors"
	"net"
	"net/http"
)

var (
	// ErrNilFunc is returned by an AuthorizerFunc or AuthenticatorFunc that is
	// nil, so that a missing function denies rather than allows.
	ErrNilFunc = errors.New("httpauth: nil authorization function")

	// ErrWroteWithoutError is returned by AuthenticateRequest when an
	// Authenticator wrote a response but reported success.
	ErrWroteWithoutError = errors.New("httpauth: authenticator wrote a response but returned no error")
)

// Authorizer adds authorization credentials (such as Authorization headers,
// Proxy-Authorization headers, API keys, or OAuth tokens) to an outbound
// http.Request prior to dispatch.
type Authorizer interface {
	// WithAuthorization adds an authorization header or other required
	// authorization information to req, modifying it in place. Callers that
	// must not modify their request, such as an http.RoundTripper, should pass
	// a clone.
	WithAuthorization(ctx context.Context, req *http.Request) error
}

// AuthorizerFunc is a function adapter implementing Authorizer. A nil
// AuthorizerFunc returns ErrNilFunc.
type AuthorizerFunc func(ctx context.Context, req *http.Request) error

// WithAuthorization implements Authorizer.
func (f AuthorizerFunc) WithAuthorization(ctx context.Context, req *http.Request) error {
	if f == nil {
		return ErrNilFunc
	}
	return f(ctx, req)
}

// Authenticator authorizes an inbound HTTP request using any authentication
// scheme (for example Authorization or Proxy-Authorization Basic, Bearer,
// Digest, Negotiate/SPNEGO, or TLS peer certificates via r.TLS).
//
// If the request is authorized, Authenticate returns a nil error and either a
// nil context, which keeps r.Context(), or a context derived from r.Context()
// (an unrelated context loses the request's cancellation and values). If it
// returns a non-nil error, Authenticate may write an appropriate challenge or
// error response (such as 401 Unauthorized or 407 Proxy Authentication
// Required with WWW-Authenticate or Proxy-Authenticate headers) directly to w.
// It must not write to w when it returns a nil error.
//
// The w passed to Authenticate by AuthenticateRequest implements http.Flusher
// and http.Hijacker, which report an error if the underlying writer does not
// support them, and exposes the underlying writer to http.ResponseController
// via Unwrap. It does not implement http.Pusher.
type Authenticator interface {
	Authenticate(w http.ResponseWriter, r *http.Request) (context.Context, error)
}

// AuthenticatorFunc is a function adapter implementing Authenticator. A nil
// AuthenticatorFunc denies every request with ErrNilFunc.
type AuthenticatorFunc func(w http.ResponseWriter, r *http.Request) (context.Context, error)

// Authenticate implements Authenticator.
func (f AuthenticatorFunc) Authenticate(w http.ResponseWriter, r *http.Request) (context.Context, error) {
	if f == nil {
		return nil, ErrNilFunc
	}
	return f(w, r)
}

// authResponseWriter records whether a response has been committed. A
// response is committed by a final status code, a body write, a flush or a
// hijack; informational (1xx) status codes other than 101 do not commit it.
type authResponseWriter struct {
	http.ResponseWriter
	wroteHeader bool
}

func (a *authResponseWriter) WriteHeader(code int) {
	if code < 100 || code > 199 || code == http.StatusSwitchingProtocols {
		a.wroteHeader = true
	}
	a.ResponseWriter.WriteHeader(code)
}

func (a *authResponseWriter) Write(p []byte) (int, error) {
	a.wroteHeader = true
	return a.ResponseWriter.Write(p)
}

// FlushError implements the optional method used by http.ResponseController.
func (a *authResponseWriter) FlushError() error {
	a.wroteHeader = true
	return http.NewResponseController(a.ResponseWriter).Flush()
}

// Flush implements http.Flusher.
func (a *authResponseWriter) Flush() {
	_ = a.FlushError()
}

// Hijack implements http.Hijacker.
func (a *authResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	a.wroteHeader = true
	return http.NewResponseController(a.ResponseWriter).Hijack()
}

// Unwrap exposes the underlying http.ResponseWriter for http.ResponseController.
func (a *authResponseWriter) Unwrap() http.ResponseWriter {
	return a.ResponseWriter
}

// AuthenticateRequest invokes auth.Authenticate with a response wrapper that
// tracks whether auth already wrote a response to w. A nil auth authorizes
// every request.
//
// When err is nil, the returned *http.Request has its context updated if auth
// returned a non-nil context, and wrote is false. When err is non-nil and wrote
// is false, the caller should send its default authentication challenge
// response (for example 401 or 407). If auth wrote a response but returned a
// nil error the result is ErrWroteWithoutError with wrote true, so that the
// caller does not write a second response.
func AuthenticateRequest(w http.ResponseWriter, r *http.Request, auth Authenticator) (req *http.Request, wrote bool, err error) {
	if auth == nil {
		return r, false, nil
	}
	rw := &authResponseWriter{ResponseWriter: w}
	authCtx, err := auth.Authenticate(rw, r)
	switch {
	case err != nil:
		return r, rw.wroteHeader, err
	case rw.wroteHeader:
		return r, true, ErrWroteWithoutError
	}
	if authCtx != nil {
		r = r.WithContext(authCtx)
	}
	return r, false, nil
}
