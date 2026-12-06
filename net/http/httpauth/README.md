# Package [cloudeng.io/net/http/httpauth](https://pkg.go.dev/cloudeng.io/net/http/httpauth?tab=doc)

```go
import cloudeng.io/net/http/httpauth
```

Package httpauth provides shared HTTP authentication and authorization
interfaces and helpers for both HTTP servers (inbound request validation)
and HTTP clients (outbound request authorization). It is named httpauth to
avoid clashing with the standard library's net/http/httputil.

## Variables
### ErrNilFunc, ErrWroteWithoutError
```go
// ErrNilFunc is returned by an AuthorizerFunc or AuthenticatorFunc that is
// nil, so that a missing function denies rather than allows.
ErrNilFunc = errors.New("httpauth: nil authorization function")
// ErrWroteWithoutError is returned by AuthenticateRequest when an
// Authenticator wrote a response but reported success.
ErrWroteWithoutError = errors.New("httpauth: authenticator wrote a response but returned no error")

```



## Functions
### Func AuthenticateRequest
```go
func AuthenticateRequest(w http.ResponseWriter, r *http.Request, auth Authenticator) (req *http.Request, wrote bool, err error)
```
AuthenticateRequest invokes auth.Authenticate with a response wrapper that
tracks whether auth already wrote a response to w. A nil auth authorizes
every request.

When err is nil, the returned *http.Request has its context updated if auth
returned a non-nil context, and wrote is false. When err is non-nil and
wrote is false, the caller should send its default authentication challenge
response (for example 401 or 407). If auth wrote a response but returned a
nil error the result is ErrWroteWithoutError with wrote true, so that the
caller does not write a second response.



## Types
### Type Authenticator
```go
type Authenticator interface {
	Authenticate(w http.ResponseWriter, r *http.Request) (context.Context, error)
}
```
Authenticator authorizes an inbound HTTP request using any authentication
scheme (for example Authorization or Proxy-Authorization Basic, Bearer,
Digest, Negotiate/SPNEGO, or TLS peer certificates via r.TLS).

If the request is authorized, Authenticate returns a nil error and either a
nil context, which keeps r.Context(), or a context derived from r.Context()
(an unrelated context loses the request's cancellation and values). If it
returns a non-nil error, Authenticate may write an appropriate challenge
or error response (such as 401 Unauthorized or 407 Proxy Authentication
Required with WWW-Authenticate or Proxy-Authenticate headers) directly to w.
It must not write to w when it returns a nil error.

The w passed to Authenticate by AuthenticateRequest implements http.Flusher
and http.Hijacker, which report an error if the underlying writer does not
support them, and exposes the underlying writer to http.ResponseController
via Unwrap. It does not implement http.Pusher.


### Type AuthenticatorFunc
```go
type AuthenticatorFunc func(w http.ResponseWriter, r *http.Request) (context.Context, error)
```
AuthenticatorFunc is a function adapter implementing Authenticator. A nil
AuthenticatorFunc denies every request with ErrNilFunc.

### Methods

```go
func (f AuthenticatorFunc) Authenticate(w http.ResponseWriter, r *http.Request) (context.Context, error)
```
Authenticate implements Authenticator.




### Type Authorizer
```go
type Authorizer interface {
	// WithAuthorization adds an authorization header or other required
	// authorization information to req, modifying it in place. Callers that
	// must not modify their request, such as an http.RoundTripper, should pass
	// a clone.
	WithAuthorization(ctx context.Context, req *http.Request) error
}
```
Authorizer adds authorization credentials (such as Authorization headers,
Proxy-Authorization headers, API keys, or OAuth tokens) to an outbound
http.Request prior to dispatch.


### Type AuthorizerFunc
```go
type AuthorizerFunc func(ctx context.Context, req *http.Request) error
```
AuthorizerFunc is a function adapter implementing Authorizer. A nil
AuthorizerFunc returns ErrNilFunc.

### Methods

```go
func (f AuthorizerFunc) WithAuthorization(ctx context.Context, req *http.Request) error
```
WithAuthorization implements Authorizer.







