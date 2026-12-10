// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package keys_test

import (
	"bytes"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"cloudeng.io/cmdutil/keys"
	"gopkg.in/yaml.v3"
)

type tokenBytesHolder struct {
	Name  string          `json:"name" yaml:"name"`
	Value keys.TokenBytes `json:"value,omitempty" yaml:"value,omitempty"`
}

func TestTokenBytesNewAndClear(t *testing.T) {
	in := []byte("s3cret")
	tb := keys.NewTokenBytes(in)
	if got, want := string(tb), "s3cret"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if !bytes.Equal(in, make([]byte, len(in))) {
		t.Errorf("input was not zeroed: %q", in)
	}
	tb.Clear()
	if !bytes.Equal(tb, make([]byte, len(tb))) {
		t.Errorf("token was not zeroed: %q", tb)
	}
	keys.TokenBytes(nil).Clear() // must not panic
}

func TestTokenBytesRedaction(t *testing.T) {
	tb := keys.TokenBytes("s3cret")
	holder := tokenBytesHolder{Name: "abc", Value: tb}
	for _, format := range []string{"%s", "%v", "%+v", "%#v", "%x", "%X", "%q"} {
		for _, v := range []any{tb, holder, &holder} {
			out := fmt.Sprintf(format, v)
			if strings.Contains(out, "s3cret") || strings.Contains(strings.ToLower(out), "733363726574") {
				t.Errorf("%s: %T: leaked value: %s", format, v, out)
			}
		}
	}
	if got, want := tb.String(), "****"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := keys.TokenBytes(nil).String(), ""; got != want {
		t.Errorf("got %q, want %q", got, want)
	}

	var buf bytes.Buffer
	slog.New(slog.NewTextHandler(&buf, nil)).Info("msg", "value", tb)
	if strings.Contains(buf.String(), "s3cret") || !strings.Contains(buf.String(), "value=****") {
		t.Errorf("unexpected log output: %s", buf.String())
	}
}

func TestTokenBytesJSON(t *testing.T) {
	in := tokenBytesHolder{Name: "abc", Value: keys.TokenBytes(`s3"cret`)}
	for _, tc := range []struct {
		name      string
		marshal   func(any) ([]byte, error)
		unmarshal func([]byte, any) error
	}{
		{"v1", json.Marshal, json.Unmarshal},
		{"v2", func(v any) ([]byte, error) { return jsonv2.Marshal(v) }, func(b []byte, v any) error { return jsonv2.Unmarshal(b, v) }},
	} {
		data, err := tc.marshal(in)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got, want := string(data), `{"name":"abc","value":"s3\"cret"}`; got != want {
			t.Errorf("%s: got %s, want %s", tc.name, got, want)
		}
		var out tokenBytesHolder
		if err := tc.unmarshal(data, &out); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got, want := string(out.Value), `s3"cret`; got != want {
			t.Errorf("%s: got %q, want %q", tc.name, got, want)
		}

		data, err = tc.marshal(tokenBytesHolder{Name: "abc"})
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got, want := string(data), `{"name":"abc"}`; got != want {
			t.Errorf("%s: omitempty: got %s, want %s", tc.name, got, want)
		}

		out = tokenBytesHolder{Value: keys.TokenBytes("x")}
		if err := tc.unmarshal([]byte(`{"value":null}`), &out); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if out.Value != nil {
			t.Errorf("%s: null: got %q, want nil", tc.name, out.Value)
		}
		if err := tc.unmarshal([]byte(`{"value":42}`), &out); err == nil {
			t.Errorf("%s: expected an error for a non-string secret", tc.name)
		}
	}
}

func TestTokenBytesYAML(t *testing.T) {
	in := tokenBytesHolder{Name: "abc", Value: keys.TokenBytes("s3cret")}
	data, err := yaml.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(data), "name: abc\nvalue: s3cret\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	var out tokenBytesHolder
	if err := yaml.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	if got, want := string(out.Value), "s3cret"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}

	data, err = yaml.Marshal(tokenBytesHolder{Name: "abc"})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(data), "name: abc\n"; got != want {
		t.Errorf("omitempty: got %q, want %q", got, want)
	}

	out = tokenBytesHolder{}
	if err := yaml.Unmarshal([]byte("value: 12345\n"), &out); err != nil {
		t.Fatal(err)
	}
	if got, want := string(out.Value), "12345"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if err := yaml.Unmarshal([]byte("value: [a, b]\n"), &out); err == nil {
		t.Error("expected an error for a non-scalar secret")
	}
}
