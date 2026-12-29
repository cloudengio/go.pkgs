# Package [cloudeng.io/algo/ratecontrol](https://pkg.go.dev/cloudeng.io/algo/ratecontrol?tab=doc)

```go
import cloudeng.io/algo/ratecontrol
```

Package ratecontrol provides mechanisms for controlling the rate at which
requests are made and for backing off when the remote service is unwilling
to process requests.

## Constants
### DefaultTickInterval, DefaultRequestsPerTick, DefaultBytesPerTick, DefaultBackoffInterval, DefaultBackoffSteps
```go
const (
	DefaultTickInterval    = time.Second
	DefaultRequestsPerTick = 1
	DefaultBytesPerTick    = 1024 * 1024
	DefaultBackoffInterval = time.Second
	DefaultBackoffSteps    = 10
)
```



## Variables
### ErrBackoffExhausted
```go
ErrBackoffExhausted = errors.New("ratecontrol: backoff exhausted")

```
ErrBackoffExhausted is returned, wrapped, by WaitForBackoff when the backoff
reaches its limit before the check is done.



## Functions
### Func WaitFor
```go
func WaitFor(ctx context.Context, interval time.Duration, check func(ctx context.Context) (done bool, err error)) error
```
WaitFor repeatedly calls the provided check function until it returns
done=true, or the context is done. It waits for the specified interval
between calls. If check returns an error, it is ignored unless done=true,
in which case it is returned immediately.

### Func WaitForBackoff
```go
func WaitForBackoff(ctx context.Context, backoff Backoff, check func(ctx context.Context) (done bool, err error)) error
```
WaitForBackoff repeatedly calls the provided check function until it returns
done=true, or the context is done. It waits for the next backoff delay
between calls. If check returns an error, it is ignored unless done=true,
in which case it is returned immediately. If the backoff is exhausted first,
the error returned wraps ErrBackoffExhausted.



## Types
### Type Backoff
```go
type Backoff interface {
	// Wait implements a backoff algorithm. It returns true if the backoff
	// should be terminated, i.e. no more requests should be attempted.
	// The error returned is nil when the backoff algorithm has reached
	// its limit and will generally only be non-nil for an internal error
	// such as the context being canceled.
	// The second argument is a placeholder for any additional data that
	// the backoff algorithm may need to process, such as an HTTP response
	// or a retry response. It can be nil if no such data is needed.
	Wait(context.Context, any) (bool, error)

	// Next returns a channel, as per time.Timer.C, that is ready when the
	// next backoff delay has expired. Once the backoff algorithm has
	// reached its limit, Next returns a closed channel and Done will
	// return true. Note that this differs from a time.Timer.C, which is
	// never closed: receiving from the closed channel yields a zero
	// time.Time immediately (and repeatedly), so completion can be
	// detected either by calling Done or by testing the received value:
	//
	//  if _, ok := <-backoff.Next(); !ok {
	//    // backoff has reached its limit
	//  }
	//
	// Next records a retry and arms a new timer on each invocation. It is
	// intended to be called when a retry is needed, for example in a select
	// statement:
	//
	//  for {
	//    if err := doOperation(); err != nil {
	//      select {
	//      case <-ctx.Done():
	//        return ctx.Err()
	//      case _, ok := <-backoff.Next():
	//        if !ok { // equivalently: backoff.Done()
	//          return err
	//        }
	//      }
	//      continue
	//    }
	//    return nil
	//  }
	//
	// The caller cannot stop the timer underlying the returned channel;
	// abandoned timers are garbage collected.
	Next() <-chan time.Time
	// Done returns true if the backoff algorithm has reached its limit and
	// no more requests should be attempted. The limit is reached when Wait
	// returns true or when Next is called after all retries have been used.
	Done() bool

	// Retries returns the number of retries that the backoff algorithm
	// has recorded, ie. the number of times that Backoff was called and
	// returned false.
	Retries() int
}
```
Backoff represents the interface to a backoff algorithm.


### Type BackoffOnSpin
```go
type BackoffOnSpin struct {
	SpinDetector *SpinDetector
	Backoff      Backoff
}
```
BackoffOnSpin is a backoff strategy that is invoked when a caller is
detected to be spinning. It is intended to be used as a safeguard in
situations where a caller expects to be able to make a call without a need
for a backoff strategy, but that in rare cases a spin may occur due to
unexpected conditions. In such cases, this strategy will apply a backoff to
prevent excessive spinning. Note the backoff is stateful across detections
of a spin.

### Functions

```go
func NewBackoffOnSpin(maxIterations int64, period time.Duration, backoff Backoff, opts ...SpinDetectorOption) *BackoffOnSpin
```



### Methods

```go
func (b *BackoffOnSpin) Done() bool
```
Done implements Backoff by delegating to the underlying Backoff.


```go
func (b *BackoffOnSpin) Next() <-chan time.Time
```
Next implements Backoff. The returned channel is immediately ready unless
a spin is detected, in which case the underlying Backoff's Next channel is
returned.


```go
func (b *BackoffOnSpin) Retries() int
```


```go
func (b *BackoffOnSpin) Wait(ctx context.Context, val any) (bool, error)
```




### Type Controller
```go
type Controller struct {
	// contains filtered or unexported fields
}
```
Controller implements Limiter and is used to control the rate at which
requests are made and to implement backoff when the remote server is
unwilling to process a request. Controller is safe to use concurrently.
Call Stop to free up resources when the Controller is no longer needed.
The controller attempts to implement a smooth rate of requests and bytes
over the specified tick intervals.

A single Controller paces every goroutine that shares it: the limits set
by WithRequestsPerTick and WithBytesPerTick are aggregate limits and do not
scale with the number of callers.

Requests are paced by a token bucket, so the configured number is available
as an immediate burst, is replenished over the tick interval, and is taken
by callers in whatever order they happen to arrive.

The bytes budget is refreshed once per tick interval. A caller proceeds
immediately while that budget is unspent, but once it is exhausted callers
queue and each tick admits whichever of them has been waiting longest, one
per tick. No caller can therefore claim the budget again while another is
still waiting: with n callers saturating the limiter, each is admitted every
n ticks. Note that the budget gates admission only -- a caller reports what
it transferred via BytesTransferred once it is through -- so an admitted
request can still overshoot by however much it goes on to transfer.

Note that the tickers that pace requests and bytes are started lazily,
on first use, rather than when New returns.

### Functions

```go
func New(opts ...Option) *Controller
```
New returns a new Controller configured using the specified options.



### Methods

```go
func (c *Controller) Backoff() Backoff
```
Backoff returns an instance of the configured backoff algorithm. If no
backoff algorithm is configured NoBackoff is returned.


```go
func (c *Controller) BytesTransferred(nBytes int)
```
BytesTransferred notifies the controller that the specified number of bytes
have been transferred and is used when byte based rate control is configured
via WithBytesPerTick.


```go
func (c *Controller) Stop()
```
Stop stops the Controller's tickers. It should be called when the Controller
is no longer needed to release resources.


```go
func (c *Controller) Wait(ctx context.Context) error
```
Wait returns when a request can be made. Rate limiting of requests takes
priority over rate limiting of bytes. That is, bytes are only considered
when a new request can be made.




### Type ControllerConfig
```go
type ControllerConfig struct {
	Rate               RateConfig               `yaml:"rate_control" doc:"the rate control parameters"`
	ExponentialBackoff ExponentialBackoffConfig `yaml:"exponential_backoff" doc:"the exponential backoff parameters"`
}
```
ControllerConfig combines a rate with an exponential backoff.

### Methods

```go
func (rc ControllerConfig) NewController() *Controller
```
NewController creates a new Controller based on the configuration.




### Type ExponentialBackoff
```go
type ExponentialBackoff struct {
	// contains filtered or unexported fields
}
```
ExponentialBackoff implements an exponential backoff algorithm. It starts
with the specified initial delay and doubles the delay for each retry
up to the specified number of steps, ie. the largest delay it uses is
initial * 2^(steps-1). See WithRandomizedOffset, WithRandomizedDelays and
WithUnlimitedRetries for the available variations on that behaviour.

### Functions

```go
func NewExponentialBackoff(initial time.Duration, steps int, opts ...ExponentialBackoffOption) *ExponentialBackoff
```
NewExponentialBackoff returns a instance of ExponentialBackoff, configured
by the supplied options (see WithRandomizedOffset and WithUnlimitedRetries).
If initial is less than or equal to zero, DefaultBackoffInterval is used.
If steps is less than or equal to zero, DefaultBackoffSteps is used.



### Methods

```go
func (eb *ExponentialBackoff) Done() bool
```
Done implements Backoff.


```go
func (eb *ExponentialBackoff) Next() <-chan time.Time
```
Next implements Backoff. The retry is recorded when the timer is armed,
not when it fires, so a caller that abandons the returned channel (eg.
because its context was canceled) will still have consumed that retry.


```go
func (eb *ExponentialBackoff) Retries() int
```
Retries implements Backoff.


```go
func (eb *ExponentialBackoff) Wait(ctx context.Context, _ any) (bool, error)
```
Wait implements Backoff.




### Type ExponentialBackoffConfig
```go
type ExponentialBackoffConfig struct {
	InitialDelay   time.Duration `yaml:"initial_delay" doc:"the initial delay between retries for exponential backoff"`
	Steps          int           `yaml:"steps" doc:"the number of steps of exponential backoff before giving up"`
	RandomizeStart bool          `yaml:"randomize_start" doc:"if true, a random offset of up to initial_delay will be used to randomize the start of the backoff period to avoid thundering herd issues when many retries are attempted at the same time."`
}
```
ExponentialBackoffConfig represents a configuration struct that can be used
to create a Backoff instance that implements an exponential backoff.

### Methods

```go
func (ebc ExponentialBackoffConfig) BackoffOption() Option
```
BackoffOption returns an Option representing the backoff configuration that
can be used when creating a Controller.


```go
func (ebc ExponentialBackoffConfig) NewBackoff() Backoff
```
NewBackoff creates a ExponentialBackoffOffset if RandomizeStart is set,
and ExponentialBackoff otherwise. If either InitialDelay or Steps are less
than or equal to zero then NoBackoff is returned.


```go
func (ebc ExponentialBackoffConfig) String() string
```
String returns a compact representation of the backoff configuration and the
total time it can spend waiting, eg. "initial=100ms steps=10 total=1m42.3s"
with " randomized" appended if RandomizeStart is set. A configuration that
yields NoBackoff is represented as "no backoff".


```go
func (ebc ExponentialBackoffConfig) TotalTimeout() time.Duration
```
TotalTimeout returns the total time that a backoff created from this
configuration can spend waiting across all of its steps, ie. InitialDelay *
(2^Steps - 1). It does not account for any randomization of the start of the
backoff period (RandomizeStart). Zero is returned for a configuration that
yields NoBackoff.




### Type ExponentialBackoffJitter
```go
type ExponentialBackoffJitter struct {
	*ExponentialBackoff
}
```
ExponentialBackoffJitter implements an exponential backoff algorithm
in which every delay is rerandomized: the nth delay is a new random
value between 0 and initial * 2^n. It is an ExponentialBackoff with
WithRandomizedDelays applied.

### Functions

```go
func NewExponentialBackoffJitter(initial time.Duration, steps int, opts ...ExponentialBackoffOption) *ExponentialBackoffJitter
```
NewExponentialBackoffJitter returns an instance of ExponentialBackoffJitter,
ie. NewExponentialBackoff with WithRandomizedDelays(true) applied ahead
of any options supplied here; since later options win, an explicit
WithRandomizedDelays(false) overrides it. If initial is less than or equal
to zero, DefaultBackoffInterval is used. If steps is less than or equal to
zero, DefaultBackoffSteps is used.




### Type ExponentialBackoffOffset
```go
type ExponentialBackoffOffset struct {
	*ExponentialBackoff
}
```
ExponentialBackoffOffset implements an exponential backoff algorithm with a
random offset used for the first delay, all subsequent delays are calculated
as in ExponentialBackoff. The first delay is a random value between 0 and
the initial delay. It is an ExponentialBackoff with WithRandomizedOffset
applied.

### Functions

```go
func NewExponentialBackoffOffset(initial time.Duration, steps int, opts ...ExponentialBackoffOption) *ExponentialBackoffOffset
```
NewExponentialBackoffOffset returns a instance of ExponentialBackoffOffset,
ie. NewExponentialBackoff with WithRandomizedOffset(true) applied ahead
of any options supplied here; since later options win, an explicit
WithRandomizedOffset(false) overrides it. If initial is less than or equal
to zero, DefaultBackoffInterval is used. If steps is less than or equal to
zero, DefaultBackoffSteps is used.




### Type ExponentialBackoffOption
```go
type ExponentialBackoffOption func(*exponentialBackoffOptions)
```
ExponentialBackoffOption represents an option to NewExponentialBackoff and
NewExponentialBackoffOffset.

### Functions

```go
func WithRandomizedDelays(v bool) ExponentialBackoffOption
```
WithRandomizedDelays controls whether every delay, not just the first,
is a random duration in (0, d) where d is the delay that would otherwise
be used, ie. initial * 2^n for the nth retry, a new value being drawn
each time that Wait or Next is called. Rerandomizing each round keeps
clients that started backing off together from retrying in lock step,
whereas randomizing only the first delay (WithRandomizedOffset) leaves them
separated by a fixed offset. The expected total delay is half that of the
non-random algorithm and it takes precedence over WithRandomizedOffset.
It is disabled by default, so passing false is only useful to override an
option applied earlier, such as that applied by NewExponentialBackoffJitter.


```go
func WithRandomizedOffset(v bool) ExponentialBackoffOption
```
WithRandomizedOffset controls whether a random duration in (0, initial)
is used for the first delay; all subsequent delays are calculated as usual
either way. Randomizing it spreads the first retry of many clients that
start backing off at the same time over the initial interval, so as to
avoid a thundering herd, and is what NewExponentialBackoffOffset applies.
It is disabled by default, so passing false is only useful to override an
option applied earlier, such as that one.


```go
func WithUnlimitedRetries(v bool) ExponentialBackoffOption
```
WithUnlimitedRetries controls whether the backoff continues indefinitely.
When it does, once steps retries have been recorded the delay stops
doubling and every retry from then on uses that maximum delay, ie. initial *
2^(steps-1), and Wait and Done never return true, so terminating the backoff
is left entirely to the caller, eg. by canceling the context passed to Wait.
It is disabled by default, ie. the backoff is done once steps retries have
been recorded, so passing false is only useful to override an option applied
earlier.




### Type Limiter
```go
type Limiter interface {
	Wait(context.Context) error
	BytesTransferred(int)
	Backoff() Backoff
}
```
Limiter is an interface that defines a generic rate limiter.


### Type NoBackoff
```go
type NoBackoff struct{}
```
NoBackoff implements a Backoff that does not perform any backoff and always
returns false for Wait and Done, an immediately ready channel for Next and 0
for Retries.

### Methods

```go
func (nb NoBackoff) Done() bool
```


```go
func (nb NoBackoff) Next() <-chan time.Time
```


```go
func (nb NoBackoff) Retries() int
```


```go
func (nb NoBackoff) Wait(_ context.Context, _ any) (bool, error)
```




### Type Option
```go
type Option func(c *options)
```
Option represents an option for configuring a ratecontrol Controller.

### Functions

```go
func WithBackoff(backoff func() Backoff) Option
```
WithBackoff allows the use of a custom backoff function.


```go
func WithBytesPerTick(tickInterval time.Duration, bpt int) Option
```
WithBytesPerTick sets the approximate rate in bytes per tick The algorithm
used is very simple and will simply stop sending data wait for a single tick
if the limit is reached without taking into account how long the tick is,
nor how much excess data was sent over the previous tick (ie. no attempt is
made to smooth out the rate and for now it's a simple start/stop model).
The bytes to be accounted for are reported to the Controller via its
BytesTransferred method. Concurrent callers of Wait share this single
budget rather than each being allowed bpt per tick, so the aggregate rate
does not scale with the number of callers. Once the budget is exhausted
they are admitted one per tick, in the order they arrived, so no caller can
monopolize the budget while another waits: with n callers saturating the
limiter each is admitted every n ticks. Since the budget gates admission and
the bytes are only accounted for afterwards, a caller that is admitted can
still overshoot by whatever it goes on to transfer. If tickInterval is less
than or equal to zero, DefaultTickInterval is used. If bpt is less than or
equal to zero, DefaultBytesPerTick is used.


```go
func WithExponentialBackoff(first time.Duration, steps int, randomizedOffset bool) Option
```
WithExponentialBackoff enables an exponential backoff algorithm.
If randomizedOffset is false NewExponentialBackoff is used, otherwise
NewExponentialBackoffOffset is used. If first is less than or equal to zero,
DefaultBackoffInterval is used. If steps is less than or equal to zero,
DefaultBackoffSteps is used.


```go
func WithNoRateControl() Option
```
WithNoRateControl creates a Controller that returns immediately and offers
no backoff. It can be used as a default when no rate control is desired.


```go
func WithRequestsPerTick(tickInterval time.Duration, rpt int) Option
```
WithRequestsPerTick sets the rate for requests in requests per tick.
If tickInterval is less than or equal to zero, DefaultTickInterval is used.
If rpt is less than or equal to zero, DefaultRequestsPerTick is used.




### Type RateConfig
```go
type RateConfig struct {
	Tick            time.Duration `yaml:"tick" doc:"the duration of a tick"`
	RequestsPerTick int           `yaml:"requests_per_tick" doc:"the number of requests per tick"`
	BytesPerTick    int           `yaml:"bytes_per_tick" doc:"the number of bytes per tick"`
}
```
RateConfig represents the configuration for a rate controller.

### Methods

```go
func (rc RateConfig) String() string
```
String returns a compact representation of the rate configuration, eg.
"10 requests/1s, 1000 bytes/1s". Limits that are not configured are omitted
and "no rate limits" is returned when neither is configured.




### Type SpinDetector
```go
type SpinDetector struct {
	// contains filtered or unexported fields
}
```
SpinDetector can be used to detect when a caller is spinning. A spin is
defined as an excess of some number of calls within a time period. Tick
should be called on each iteration, and the detector will reset the count
and expiration when a spin is detected.

### Functions

```go
func NewSpinDetector(maxIterations int64, period time.Duration, opts ...SpinDetectorOption) *SpinDetector
```



### Methods

```go
func (s *SpinDetector) Tick() bool
```
Tick should be called on each iteration. It returns true if a spin is
detected, i.e. the number of calls has exceeded the threshold within the
period. The spin detector resets on returning true, so the next call will be
the first in a new period.




### Type SpinDetectorOption
```go
type SpinDetectorOption func(*SpinDetector)
```
SpinDetectorOption configures a SpinDetector.

### Functions

```go
func WithClock(f func() time.Time) SpinDetectorOption
```
WithClock overrides the clock used by SpinDetector. Intended for testing.







