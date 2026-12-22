# Package [cloudeng.io/path/cloudpath](https://pkg.go.dev/cloudeng.io/path/cloudpath?tab=doc)

```go
import cloudeng.io/path/cloudpath
```

Package cloudpath provides utility routines for working with paths across
both local and distributed storage systems. The set of schemes supported can
be extended by providing additional implementations of the Matcher function.
A cloudpath encodes two types of information:
 1. the path name itself which can be used to access the data it names.
 2. metadata about the where that filename is hosted.

For example, s3://my-bucket/a/b, contains the path '/my-bucket/a/b' as well
the indication that this path is hosted on S3. Most cloud storage systems
either use URI formats natively or support their use. Both AWS S3 and Google
Cloud Storage support URLs: eg. storage.cloud.google.com/bucket/obj.

cloudpath provides operations for extracting both metadata and the path
component, and operations for working with the extracted path directly.
A common usage is to determine the 'scheme' (eg. s3, windows, unix etc) of
a filename and to then operate on it appropriately. cloudpath represents
a 'path' as an immutable normalized string with an index of separator
byte offsets to simplify operations such as finding common prefixes and
suffixes that are aware of the structure of the path. For example it
should be possible to easily determine that s3://bucket/a/b is a prefix of
https://s3.us-west-2.amazonaws.com/bucket/a/b/c.

All of the metadata for a path is represented using the Match type.

For manipulation, the path is converted to a cloudpath.T.

## Constants
### AWSS3, GoogleCloudStorage, UnixFileSystem, WindowsFileSystem, HTTP, HTTPS
```go
const (
	// AWSS3 is the scheme for Amazon Web Service's S3 object store.
	AWSS3 = "s3"
	// GoogleCloudStorage is the scheme for Google's Cloud Storage object store.
	GoogleCloudStorage = "gs"
	// UnixFileSystem is the scheme for unix like systems such as linux, macos etc.
	UnixFileSystem = "unix"
	// WindowsFileSystem is the scheme for msdos and windows filesystems.
	WindowsFileSystem = "windows"
	// HTTP is the scheme for http.
	HTTP = "http"
	// HTTPS is the scheme for https.
	HTTPS = "https"
)
```



## Functions
### Func BaseRaw
```go
func BaseRaw(scheme string, separator byte, path string) string
```
BaseRaw is like path.Base but for cloud storage paths which may include a
scheme (eg. s3://). It does not support URI host names, parameters etc.
In particular:
  - the scheme parameter should include the trailing :// or be the empty
    string.
  - a trailing separator means that the path is a prefix with an empty base
    and hence BaseRaw returns "".
  - the returned basename never includes the supplied scheme.

### Func HasPrefix
```go
func HasPrefix(path, prefix T) bool
```
HasPrefix returns true if path has the specified prefix.

### Func Host
```go
func Host(path string) string
```
Host calls DefaultMatchers.Host(path).

### Func IsLocal
```go
func IsLocal(path string) bool
```
IsLocal calls DefaultMatchers.IsLocal(path).

### Func JoinRaw
```go
func JoinRaw(sep byte, components ...string) string
```
JoinRaw joins the supplied components using the supplied separator without
collapsing multiple contiguous separators, which is appropriate for cloud
storage paths where repeated separators may be significant. It behaves as
follows:
  - empty components are ignored.
  - trailing instances of sep are preserved.
  - separators are added only when not already present as a trailing
    character in the previous component and leading character in the next
    component.
  - a leading separator is ignored/removed if the previous component ended
    with a separator and the next component starts with a separator.

### Func Key
```go
func Key(path string) (string, rune)
```
Key calls DefaultMatchers.Key(path).

### Func Parameters
```go
func Parameters(path string) map[string][]string
```
Parameters calls DefaultMatchers.Parameters(path).

### Func Path
```go
func Path(path string) (string, rune)
```
Path calls DefaultMatchers.Path(path).

### Func PrefixRaw
```go
func PrefixRaw(scheme string, separator byte, path string) string
```
PrefixRaw is like path.Dir but for cloud storage paths which may include a
scheme (eg. s3:///). It does not support URI host names, parameters etc.
In particular:
  - the scheme parameter should include the trailing :// or be the empty
    string.
  - the returned prefix never includes the supplied scheme.
  - the returned prefix never includes a trailing separator.

### Func Region
```go
func Region(url string) string
```
Region calls DefaultMatchers.Region(path).

### Func Scheme
```go
func Scheme(path string) string
```
Scheme calls DefaultMatchers.Scheme(path).

### Func Volume
```go
func Volume(path string) string
```
Volume calls DefaultMatchers.Volume(path).



## Types
### Type Match
```go
type Match struct {
	// Original is the original string that was matched.
	Matched string
	// Scheme uniquely identifies the filesystem being used, eg. s3 or windows.
	Scheme string
	// Local is true for local filesystems.
	Local bool
	// Host will be 'localhost' for local filesystems, the host encoded
	// in a URL or otherwise empty if there is no notion of a host.
	Host string
	// Volume will be the bucket or file system share for systems that support
	// that concept, or an empty string otherwise.
	Volume string
	// Path is the filesystem path or filename to the data. It may be a prefix
	// on a cloud based system or a directory on a local one.
	Path string
	// Key is like Path except without the volume for systems where the volume
	// can appear in the path name.
	Key string
	// Region is the region for cloud based systems.
	Region string
	// Separator is the filesystem separator (e.g / or \ for windows).
	Separator rune
	// Parameters are any parameters encoded in a URL/URI based name.
	Parameters map[string][]string
}
```
Match is the result of a successful match.

### Functions

```go
func AWSS3Matcher(p string) Match
```
AWSS3Matcher implements Matcher for AWS S3 object names assuming '/' as the
separator. It returns AWSS3 for its scheme result.


```go
func AWSS3MatcherSep(p string, sep byte) Match
```


```go
func GoogleCloudStorageMatcher(p string) Match
```
GoogleCloudStorageMatcher implements Matcher for Google Cloud Storage object
names. It returns GoogleCloudStorage for its scheme result.


```go
func URLMatcher(p string) Match
```
URLMatcher implements Matcher for http and https paths.


```go
func UnixMatcher(p string) Match
```
UnixMatcher implements Matcher for unix filenames. It returns UnixFileSystem
for its scheme result. It will match on file://[HOST]/[PATH].


```go
func WindowsMatcher(p string) Match
```
WindowsMatcher implements Matcher for Windows filenames. It returns
WindowsFileSystem for its scheme result.




### Type Matcher
```go
type Matcher func(p string) Match
```
Matcher is the prototype for functions that parse the supplied path to
determine if it matches a specific scheme and then breaks out the metadata
encoded in the path. If Match.Matched is empty then no match has been found.
Matchers for local filesystems should return "" for the host.


### Type MatcherSpec
```go
type MatcherSpec []Matcher
```
MatcherSpec represents a set of Matchers that will be applied in order. The
ordering is important, the most specific matchers need to be applied first.
For example a matcher for Windows should precede that for a Unix filesystem
since the latter can accept filenames in Windows format.

### Variables
### DefaultMatchers
```go
DefaultMatchers MatcherSpec = []Matcher{
	AWSS3Matcher,
	GoogleCloudStorageMatcher,
	URLMatcher,
	WindowsMatcher,
	UnixMatcher,
}

```
DefaultMatchers represents the built in set of Matchers.



### Methods

```go
func (ms MatcherSpec) Host(path string) string
```
Host returns the host component of the path if there is one.


```go
func (ms MatcherSpec) IsLocal(path string) bool
```
IsLocal returns true if the path is for a local filesystem.


```go
func (ms MatcherSpec) Key(path string) (string, rune)
```
Key returns the key component of path and the separator to use for it.


```go
func (ms MatcherSpec) Match(p string) Match
```
Match applies all of the matchers in turn to match the supplied path.


```go
func (ms MatcherSpec) Parameters(path string) map[string][]string
```
Parameters returns the parameters in path, if any. If no parameters are
present an empty (rather than nil), map is returned.


```go
func (ms MatcherSpec) Path(path string) (string, rune)
```
Path returns the path component of path and the separator to use for it.


```go
func (ms MatcherSpec) Region(url string) string
```
Region returns the region component for cloud based systems.


```go
func (ms MatcherSpec) Scheme(path string) string
```
Scheme returns the portion of the path that precedes a leading '//' or ""
otherwise.


```go
func (ms MatcherSpec) Volume(path string) string
```
Volume returns the filesystem specific volume, if any, encoded in the path.




### Type T
```go
type T struct {
	// contains filtered or unexported fields
}
```
T represents a normalized cloudpath. Instances of T are created from
native storage system paths and/or URLs and retain whether the path was
absolute vs. relative and whether it was a prefix (trailing separator) vs.
a filepath. Multiple consecutive separators are collapsed to a single
separator. The zero value of T represents the empty path "".

### Functions

```go
func LongestCommonPrefix(paths []T) T
```
LongestCommonPrefix returns the longest prefix common to the specified
cloudpaths.


```go
func LongestCommonSuffix(paths []T) T
```
LongestCommonSuffix returns the longest suffix common to the specified
cloudpaths.


```go
func Split(path string, separator rune) T
```
Split slices path into an instance of T, collapsing consecutive instances of
separator.


```go
func SplitPath(path string) T
```
SplitPath calls Split with the results of Path(path).


```go
func TrimPrefix(path, prefix T) T
```
TrimPrefix removes the specified prefix from path. It returns the empty T{}
if path and prefix are identical.



### Methods

```go
func (t T) AsFilepath() T
```
AsFilepath returns t as a filepath if it is not already one, provided that
it is not root or empty.


```go
func (t T) AsPrefix() T
```
AsPrefix returns t as a path prefix if it is not already one.


```go
func (t T) At(i int) string
```
At returns the i-th named component of t without allocating. It panics if i
< 0 or i >= t.Len().


```go
func (t T) BackwardComponents() iter.Seq[string]
```
BackwardComponents returns an iterator over the named components of t in
reverse order.


```go
func (t T) Base() string
```
Base returns the 'base', or 'filename' component of t, ie. the last one.
If t is empty or a prefix, an empty string is returned.


```go
func (t T) Components() iter.Seq[string]
```
Components returns an iterator over the named components of t in order.


```go
func (t T) Equal(other T) bool
```
Equal reports whether t and other represent the same normalized path and
separator.


```go
func (t T) HasPrefix(prefix T) bool
```
HasPrefix returns true if t has the specified prefix.


```go
func (t T) HasSuffix(suffix T) bool
```
HasSuffix returns true if t has the specified suffix.


```go
func (t T) IsAbsolute() bool
```
IsAbsolute returns true if the path was derived from an absolute path.


```go
func (t T) IsEmpty() bool
```
IsEmpty returns true if t represents the empty path "".


```go
func (t T) IsFilepath() bool
```
IsFilepath returns true if the path was derived from a filepath.


```go
func (t T) IsRoot() bool
```
IsRoot returns true if the path was derived from the 'root', ie. a single
separator such as /.


```go
func (t T) Join(separator rune) string
```
Join creates a string path from t using separator. If separator matches the
separator t was split with, Join returns t.data with zero allocations.


```go
func (t T) Len() int
```
Len returns the number of named path components in t. Both "" and root "/"
have 0 components.


```go
func (t T) Pop() (T, string)
```
Pop returns a new T with the trailing component removed and returned. Pop on
a path for which IsRoot is true will return the root again. IsFilepath will
always be false for the returned T.


```go
func (t T) Prefix() T
```
Prefix returns the prefix component of t.


```go
func (t T) Push(comp string) T
```
Push returns a new T with the supplied component appended. IsFilepath
will always be true for the returned value unless comp is empty, or only
separators, in which case Push is equivalent to t.AsFilepath().

comp is treated as a relative path: leading and trailing separators are
dropped and consecutive separators collapsed, as Split would, so that
pushing "a/b" appends the two components "a" and "b".


```go
func (t T) String() string
```
String implements fmt.Stringer. It calls t.Join('/').


```go
func (t T) TrimPrefix(prefix T) T
```
TrimPrefix removes the specified prefix from t.


```go
func (t T) TrimSuffix(suffix T) T
```
TrimSuffix removes the specified suffix from t. It returns the empty T{} if
t and suffix are identical.






## Examples
### [ExampleScheme](https://pkg.go.dev/cloudeng.io/path/cloudpath?tab=doc#example-Scheme)




