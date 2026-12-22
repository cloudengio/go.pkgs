# Package [cloudeng.io/path](https://pkg.go.dev/cloudeng.io/path?tab=doc)

```go
import cloudeng.io/path
```


## Types
### Type Sharder
```go
type Sharder interface {
	Assign(path string) (prefix, suffix string)
}
```
Sharder is the interface for assigning and managing pathnames to shards.

### Functions

```go
func NewSharder(opts ...ShardingOption) Sharder
```
NewSharder returns an instance of Sharder according to the specified
options. If no options are provided it will behave as if the option of
WithSHA1PrefixLength(1) was used.




### Type ShardingOption
```go
type ShardingOption func(o *shardingOptions)
```
ShardingOption represents an option to NewSharder.

### Functions

```go
func WithSHA1PrefixLength(v int) ShardingOption
```
WithSHA1PrefixLength requests that a SHA1 sharder with a prefix
length of v is used. Assigned filenames will be of the form:
sha1(path)[:v]/sha1(path)[v:]







## External Markdown Files Included Here

### `cloudeng.io/path` Redesign & Hardening Design Doc (DESIGN.md)

**Status:** Proposed  
**Module:** `cloudeng.io/path` (`go 1.26.0`)  
**Scope:** `cloudpath`, root `path` (`sharding.go`), and `gopkgpath`  
**Compatibility constraint:** None — breaking API changes are explicitly permitted to simplify the API, fix correctness bugs, and eliminate unnecessary allocations and GC pointer overhead.

---

#### 1. Motivation & Goals

A review of `cloudeng.io/path` identified three categories of issues:

1. **High memory and GC pointer overhead in `cloudpath.T`:**
   `type T []string` stores every path component as a separate `string` header (16 bytes each) inside a slice of pointers. `Split` builds components rune-by-rune with `component += string(r)`, allocating on every rune, and operations like `Prefix`, `Pop`, `Push`, `AsPrefix`, `AsFilepath`, `LongestCommonPrefix`, and `LongestCommonSuffix` repeatedly allocate and copy `[]string` slices.
2. **Panics and correctness bugs across `cloudpath`, `sharding.go`, and `gopkgpath`:**
   Several functions panic on valid inputs (`HasPrefix`, `HasSuffix`, `LongestCommonPrefix`, `s3Region` on `s3.amazonaws.com`, `gopkgpath.Type(nil)`, `WithSHA1PrefixLength(>40)`), and others have subtle contract bugs (Windows `\\?\` extended-length paths, `cloudpath.Base` leaking the scheme, mutable shared `emptyValues` map, `NewSharder` doc/default mismatch).
3. **Fragmented APIs:**
   `cloudpath.go` (`T` / `[]string`) and `cloud_join.go` (raw `string` helpers `Join`, `Base`, `Prefix`) evolved separately, with inconsistent naming (`T.Join` vs `cloudpath.Join`) and inconsistent `nil` vs empty slice semantics.

##### Goals
- Replace `cloudpath.T` (`[]string`) with a **single-backing-string + pointer-free offset index** representation (`[]uint32`), reducing GC pointer count to at most 1 per `T` and making most path operations zero-allocation.
- Provide zero-allocation Go `iter.Seq[string]` component iteration alongside `O(1)` `Base`, `Prefix`, `Pop`, `AsPrefix`, `AsFilepath`.
- Fix all identified panics, Windows/S3/GCS edge cases, and API inconsistencies.
- Preserve clear semantics for **absolute vs. relative**, **prefix (trailing separator) vs. filepath**, and **root** paths.

---

#### 2. Redesigned `cloudpath.T` Representation

##### 2.1 Data Structure

Instead of `type T []string`, represent `T` as an immutable normalized `string` plus a `noscan` slice of separator byte offsets:

```go
type pathFlags uint8

const (
	flagNonEmpty pathFlags = 1 << iota
	flagAbsolute           // started with separator
	flagPrefix             // ended with separator (or is root)
	flagRoot               // single separator only, e.g. "/"
)

// T represents a normalized path across local and cloud storage systems.
// The zero value of T represents the empty path "".
type T struct {
	data  string    // normalized path, consecutive separators collapsed to single sep
	seps  []uint32  // byte offsets of separators inside data (noscan: 0 GC pointers)
	sep   rune      // separator rune in data (0 defaults to '/' on zero value)
	flags pathFlags // structural flags (empty, absolute, prefix, root)
}
```

###### Why `data string` + `seps []uint32`?
1. **Zero GC pointers in `seps`:** `[]uint32` contains no pointers, so the Go garbage collector marks it `noscan`. `T` itself has at most 2 pointers (`data` and `seps` backing array), regardless of path depth.
2. **Zero synthetic `""` sentinel elements:** Absolute/prefix/root status lives in `flags` rather than empty string elements at index `0` and `len-1`.
3. **Zero-copy fast path in `Split`:** When the input string has no consecutive separators, `data = path` directly (0 string allocations). Only `seps` is allocated (and for shallow paths, small stack/inline or pre-counted sizing keeps it to 1 small `noscan` allocation).
4. **Immutability enables safe sub-slicing without cloning:** Because `data` is an immutable `string` and `seps` is never mutated in place (all derived slices cap capacity via `seps[:k:k]`), `Prefix`, `Pop`, `AsPrefix`, `AsFilepath`, `TrimPrefix`, and `TrimSuffix` can sub-slice `data` and `seps` with **zero heap allocations**.

##### 2.2 Canonical Examples

Assuming `sep = '/'`:

| Input | `data` | `seps` | `flags` | `IsEmpty` | `IsAbsolute` | `IsFilepath` | `IsRoot` |
|---|---|---|---|---|---|---|---|
| `""` | `""` | `nil` | `0` | `true` | `false` | `false` | `false` |
| `"/"` | `"/"` | `[0]` | `NonEmpty \| Absolute \| Prefix \| Root` | `false` | `true` | `false` | `true` |
| `"/abc"` | `"/abc"` | `[0]` | `NonEmpty \| Absolute` | `false` | `true` | `true` | `false` |
| `"abc"` | `"abc"` | `nil` | `NonEmpty` | `false` | `false` | `true` | `false` |
| `"/abc/"` | `"/abc/"` | `[0, 4]` | `NonEmpty \| Absolute \| Prefix` | `false` | `true` | `false` | `false` |
| `"abc/"` | `"abc/"` | `[3]` | `NonEmpty \| Prefix` | `false` | `false` | `false` | `false` |
| `"//a//b/"` | `"/a/b/"` | `[0, 2, 4]` | `NonEmpty \| Absolute \| Prefix` | `false` | `true` | `false` | `false` |

##### 2.3 Component Indexing Rules

For a non-empty `T` with `k` logical components:
- Component bounds in `data` are derived from `seps` without allocating strings:
  - Skip leading separator (`seps[0]` if `flagAbsolute`) and trailing separator (`seps[len(seps)-1]` if `flagPrefix && !flagRoot`).
  - The remaining internal separators divide `data` into the actual path components `c[0..k-1]`.
  - Root (`flagRoot`) has `0` components (`Base() == ""`, `Prefix()` returns root).
- **`Len() int`**: returns the number of named path components (e.g. `""` -> 0, `"/"` -> 0, `"/a/b"` -> 2, `"/a/b/"` -> 2).
- **`At(i int) string`**: returns the `i`-th component as a zero-alloc subslice of `data`.
- **`Components() iter.Seq[string]`** & **`BackwardComponents() iter.Seq[string]`**: iterate components forward/backward with zero allocations.

##### 2.4 Operation Semantics & Complexity

| Operation | Behavior & Allocation Profile |
|---|---|
| `Split(path string, sep rune) T` | Single pass using `strings.IndexRune` (or `IndexByte` when `sep < utf8.RuneSelf`). If no repeated separators, `data = path` (0 string allocs); otherwise single `strings.Builder` pre-sized to `len(path)`. Replaces rune-by-rune `component += string(r)`. |
| `(t T) String() string` | Calls `t.Join('/')`. |
| `(t T) Join(sep rune) string` | If `t.IsEmpty()` returns `""`. If `sep == t.sep` (fast path), returns `t.data` directly (**0 allocations**). Otherwise copies `t.data` into a `[]byte` / `strings.Builder` replacing at `t.seps` (**1 allocation**). |
| `(t T) Base() string` | If empty or `flagPrefix`, returns `""`. Otherwise returns `t.data[lastSep+sepLen:]` (or `t.data` if no separators) (**0 allocations**). |
| `(t T) Prefix() T` | Returns `t` if empty or already `flagPrefix`. Otherwise slices `data` up to and including the preceding separator (or empty `T{}` if single relative component `"abc"`). **0 allocations**. |
| `(t T) Pop() (T, string)` | Returns `(root, "")` if `IsRoot()`. Otherwise removes the last named component (whether `t` is a filepath or prefix) and returns `(parentAsPrefix, poppedComponent)` (or `(T{}, component)` for top-level relative). **0 allocations**. |
| `(t T) Push(comp string) T` | If `comp == ""`, returns `t.AsFilepath()`. Strips any leading/trailing `t.sep` from `comp` (or rejects/normalizes repeated seps), builds new `data` + `seps` in **1 string + 1 `[]uint32` alloc**. |
| `(t T) AsPrefix() T` | If empty or `flagPrefix`, returns `t`. Otherwise appends `t.sep` to `data` and `uint32(len(t.data))` to a cloned `seps`. |
| `(t T) AsFilepath() T` | If empty, `IsRoot()`, or already filepath, returns `t`. Otherwise drops trailing separator from `data` and `seps` (**0 allocations**). |
| `(t T) HasPrefix(prefix T) bool` | Compares `flagAbsolute`, component count, and exact component slices using `t.seps` and `prefix.seps`. Safe when `prefix.Len() > t.Len()`. If `prefix` is a prefix (`flagPrefix`), `t` must have strictly more components or also be `flagPrefix` with equal length (matching `/a/` as prefix of `/a/b`, and `/a/` of `/a/`, while `/a/` is not a prefix of `/a`? — explicitly specify and test!). |
| `(t T) TrimPrefix(prefix T) T` | Uses `HasPrefix`. Preserves relative/absolute semantics cleanly (no longer turns relative `"b"` into `"/b"` when trimming `"a"` from `"a/b"`). Slices `data` and shifts `seps` offsets (or rebuilds `seps` for the remainder only if `seps` exists). |
| `(t T) HasSuffix(suffix T) bool` | Checks `suffix.Len() <= t.Len()` first (eliminates panic), checks trailing separator compatibility, and compares components backward. |
| `(t T) TrimSuffix(suffix T) T` | Checks `HasSuffix`, slices `data` and `seps` cleanly. |
| `LongestCommonPrefix(paths []T) T` | Iterates `i = 0 .. minLen-1` across `paths` (bounded by `minLen` so shorter paths never panic), comparing `p.At(i)` slices without allocating. Builds result `T` once at the end. |
| `LongestCommonSuffix(paths []T) T` | Iterates from the end bounded by `minLen`, then slices `paths[0]` once (eliminates $O(k^2)$ prepend allocations). |

##### 2.5 Unifying `cloud_join.go`

`cloud_join.go` currently provides raw string helpers (`Join`, `Base`, `Prefix`) that do *not* collapse repeated separators (important for object stores where `s3://bucket/a//b` is a distinct key from `s3://bucket/a/b`).

- Keep the raw-string functions in `cloud_join.go`, renamed or clearly scoped so they don't collide with `T`:
  - `JoinRaw(sep byte, components ...string) string` (variadic instead of `[]string` slice where convenient, or `JoinComponents`).
  - `BaseRaw(scheme string, sep byte, path string) string` — **fix** the bug where `idx < 0` returned `path` (including `scheme`) instead of `p`.
  - `PrefixRaw(scheme string, sep byte, path string) string`.

---

#### 3. Matcher & Scheme Fixes (`cloudpath`)

1. **Consistent receivers on `MatcherSpec`** (`matchers.go`):
   Change `(ms *MatcherSpec) Parameters` and `(ms *MatcherSpec) IsLocal` to value receivers `(ms MatcherSpec)` to match `Match`, `Scheme`, `Host`, `Volume`, `Path`, `Key`, and `Region`.
2. **Eliminate mutable `emptyValues`** (`matchers.go`):
   Return `map[string][]string{}` (fresh empty map) or `nil` consistently instead of returning a shared mutable package-level map.
3. **AWS S3 (`s3.go`)**:
   - Fix `s3Region`: guard `if eidx < 3 { return "" }` so `"s3.amazonaws.com"` does not panic with `host[3:2]`.
   - When `s3idx > 0` (virtual-hosted-style URLs), require `u.Host[s3idx-1] == '.'` (match `".s3."`), preventing false matches on bucket names containing `"s3."` such as `"foos3.amazonaws.com"`.
4. **Windows (`windows.go`)**:
   - Fix extended-length prefix stripping: handle `\\?\UNC\server\share\...` (converting to `\\server\share\...` for UNC parsing) and `\\?\C:\...` (stripping `\\?\`, not `\\?`).
   - Remove the dead `strings.Index(p, `\`) < -1` check.
   - Detect forward-slash Windows drive paths (`C:/a/b`) and set `Separator: '/'` when `/` is used and `\` is absent.
   - Add tests for `\\?\c:\a\b`, `\\?\UNC\host\server\a\b`, and `c:/a/b` in `windows_test.go`.
5. **Google Cloud Storage (`google.go`)**:
   - Normalize `Key` in `/download/` (`m.Path[oidx+3:]` instead of `oidx+2`) so all GCS URL forms omit the leading `/` on `Key`.
   - In `/upload/`, match `strings.HasSuffix(m.Path, "/o")` (or `"/o?"`) instead of `strings.Index(m.Path, "/o")`, avoiding false matches on bucket names containing `/o`.

---

#### 4. Root `path` (`sharding.go`) & `gopkgpath` Fixes

1. **`sharding.go`**:
   - Align `NewSharder` default with its documentation: either use `WithSHA1PrefixLength(2)` as documented or update the doc to `1`.
   - Change `NewSharder(opts ...ShardingOption)` to return `(Sharder, error)` and validate `sha1PrefixLen` (`v <= 0 || v > sha1.Size*2`, i.e. 40 hex chars) at construction time rather than panicking inside `Assign` or silently clamping. Update callers in `file/crawl/crawlcmd` and `go.webapi`.
2. **`gopkgpath/pkg_path.go`**:
   - Guard `Type(v any)` against `v == nil` (`if v == nil { return "" }`).
   - Check the `ok` return value of `runtime.Caller` in `Caller` / `CallerDepth` and return an error if `!ok`, instead of passing `""` to `filepath.Dir`.
   - Replace `sync.Mutex` on `pathCache` with `sync.RWMutex` (or `sync.Map`) since `pkgPathCache` is read-heavy after warm-up.

---

#### 5. Implementation & Verification Plan

1. **Phase 1 — Bug & Compatibility Fixes (low risk):**
   Fix `s3.go`, `windows.go`, `google.go`, `matchers.go`, `cloud_join.go`, `sharding.go`, and `gopkgpath/pkg_path.go` with regression tests for every bug.
2. **Phase 2 — `cloudpath.T` Redesign:**
   Implement the `{data, seps, sep, flags}` representation, `Components()` / `BackwardComponents()` iterators, and rewrite `Split`, `Join`, `Prefix`, `Base`, `Pop`, `Push`, `AsPrefix`, `AsFilepath`, `HasPrefix`, `TrimPrefix`, `HasSuffix`, `TrimSuffix`, `LongestCommonPrefix`, `LongestCommonSuffix`.
3. **Phase 3 — Benchmarks & Verification:**
   Add `BenchmarkSplit`, `BenchmarkJoin`, `BenchmarkPrefixPop`, `BenchmarkHasPrefix`, and `BenchmarkLongestCommonPrefix` with `-benchmem` to verify:
   - `Split` on normalized paths: `1 alloc/op` (for `seps`, `0` when no separators) instead of `O(runes + components)` allocs.
   - `Join` (same sep), `Base`, `Prefix`, `Pop`, `AsFilepath`, `HasPrefix`, `HasSuffix`: `0 allocs/op`.
   - Run `go vet ./...` and `go test -race ./...` across `cloudeng.io/path/...` and downstream callers in `go.pkgs` / `go.webapp` / `core`.


