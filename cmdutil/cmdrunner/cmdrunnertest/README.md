# Package [cloudeng.io/cmdutil/cmdrunner/cmdrunnertest](https://pkg.go.dev/cloudeng.io/cmdutil/cmdrunner/cmdrunnertest?tab=doc)

```go
import cloudeng.io/cmdutil/cmdrunner/cmdrunnertest
```

Package cmdrunnertest provides a scripted fake cmdrunner.Executor for tests.

## Types
### Type Fake
```go
type Fake struct {
	// contains filtered or unexported fields
}
```
Fake is a thread-safe scripted cmdrunner.Executor for testing command chains
without spawning OS processes.

### Functions

```go
func NewFake(tb testing.TB) *Fake
```
NewFake creates a new Fake executor.



### Methods

```go
func (f *Fake) AssertNoUnexpected()
```
AssertNoUnexpected fails the test if any unscripted command was executed.


```go
func (f *Fake) Calls() []cmdrunner.Spec
```
Calls returns a copy of all recorded Specs in call order.


```go
func (f *Fake) DirFor(prefix string) string
```
DirFor returns the Dir of the first call matching prefix.


```go
func (f *Fake) EnvFor(prefix string) []string
```
EnvFor returns the Env of the first call matching prefix.


```go
func (f *Fake) Exec(_ context.Context, spec cmdrunner.Spec) (cmdrunner.Result, error)
```
Exec implements cmdrunner.Executor.


```go
func (f *Fake) Expect(cmdLine, stdout string, err error) *Fake
```
Expect scripts an exact command line (as rendered by
cmdrunner.FormatCommandLine).


```go
func (f *Fake) ExpectPrefix(prefix, stdout string, err error) *Fake
```
ExpectPrefix scripts any command line starting with prefix. If several
prefixes match a command line, the longest wins.


```go
func (f *Fake) ExpectPrefixResult(prefix string, result FakeResult) *Fake
```
ExpectPrefixResult is like ExpectPrefix but scripts stderr as well.


```go
func (f *Fake) ExpectResult(cmdLine string, result FakeResult) *Fake
```
ExpectResult is like Expect but scripts stderr as well.


```go
func (f *Fake) ExpectSeq(cmdLine string, results ...FakeResult) *Fake
```
ExpectSeq scripts successive responses for one command line, consumed in
FIFO order before falling back to Expect.


```go
func (f *Fake) Ran(cmdLine string) bool
```
Ran reports whether an exact command line was executed.


```go
func (f *Fake) RanPrefix(prefix string) bool
```
RanPrefix reports whether any executed command line starts with prefix.


```go
func (f *Fake) StdinFor(prefix string) []byte
```
StdinFor returns the Stdin of the first call matching prefix.




### Type FakeResult
```go
type FakeResult struct {
	Stdout string
	Stderr string
	Err    error
}
```
FakeResult is a scripted response for a command in Fake.





