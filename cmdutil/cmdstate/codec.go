// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cmdstate

import (
	"encoding/json"
	"fmt"
	"io/fs"

	"cloudeng.io/file/objstore"
)

// Codec encodes and decodes state values stored in objstore.Store.
type Codec interface {
	Marshal(v any) ([]byte, error)
	Unmarshal(data []byte, v any) error
}

// JSONCodec is the default Codec, encoding state as indented JSON.
type JSONCodec struct{}

// Marshal implements Codec.
func (JSONCodec) Marshal(v any) ([]byte, error) {
	return json.MarshalIndent(v, "", "  ")
}

// Unmarshal implements Codec.
func (JSONCodec) Unmarshal(data []byte, v any) error {
	return json.Unmarshal(data, v)
}

// Option configures a Store or Collection.
type Option[T any] func(*options[T])

type options[T any] struct {
	initial    T
	hasInitial bool
	codec      Codec
	perm       fs.FileMode
	updateOpts []objstore.UpdateOption
}

func resolveOptions[T any](opts []Option[T]) options[T] {
	o := options[T]{
		codec: JSONCodec{},
		perm:  objstore.DefaultPerm,
	}
	for _, fn := range opts {
		fn(&o)
	}
	if o.codec == nil {
		o.codec = JSONCodec{}
	}
	if o.perm == 0 {
		o.perm = objstore.DefaultPerm
	}
	return o
}

// WithInitial sets the initial state used when a key does not yet exist in
// the underlying store (or after Store.Reset).
func WithInitial[T any](v T) Option[T] {
	return func(o *options[T]) {
		o.initial = v
		o.hasInitial = true
	}
}

// WithCodec sets the Codec used to serialize and deserialize state values.
// Defaults to JSONCodec.
func WithCodec[T any](c Codec) Option[T] {
	return func(o *options[T]) {
		o.codec = c
	}
}

// WithPerm sets the file permissions passed to objstore.PutOptions. Defaults to
// objstore.DefaultPerm (0600).
func WithPerm[T any](perm fs.FileMode) Option[T] {
	return func(o *options[T]) {
		o.perm = perm
	}
}

// WithUpdateOptions appends objstore.UpdateOption values passed to
// objstore.Update.
func WithUpdateOptions[T any](opts ...objstore.UpdateOption) Option[T] {
	return func(o *options[T]) {
		o.updateOpts = append(o.updateOpts, opts...)
	}
}

func applyDefaults[T any](v *T) {
	if d, ok := any(v).(interface{ SetDefaults() }); ok {
		d.SetDefaults()
	}
}

func validateValue[T any](v *T) error {
	if val, ok := any(v).(interface{ Validate() error }); ok {
		return val.Validate()
	}
	return nil
}

func cloneViaCodec[T any](c Codec, v T) (T, error) {
	var out T
	data, err := c.Marshal(v)
	if err != nil {
		return out, err
	}
	if err := c.Unmarshal(data, &out); err != nil {
		return out, err
	}
	return out, nil
}

func initialValue[T any](o options[T], key string) (T, error) {
	var val T
	if o.hasInitial {
		var err error
		val, err = cloneViaCodec(o.codec, o.initial)
		if err != nil {
			return val, fmt.Errorf("cmdstate: clone initial %q: %w", key, err)
		}
	}
	applyDefaults(&val)
	return val, nil
}

func decodeOrInitial[T any](o options[T], key string, raw []byte, exists bool) (T, error) {
	if !exists || len(raw) == 0 {
		return initialValue(o, key)
	}
	var val T
	if err := o.codec.Unmarshal(raw, &val); err != nil {
		return val, fmt.Errorf("cmdstate: unmarshal %q: %w", key, err)
	}
	applyDefaults(&val)
	return val, nil
}
