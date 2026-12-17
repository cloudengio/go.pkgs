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
type Option func(*rawOptions)

// rawOptions holds the options before they are bound to a state type.
type rawOptions struct {
	initial    any
	hasInitial bool
	codec      Codec
	perm       fs.FileMode
	updateOpts []objstore.UpdateOption
}

type options[T any] struct {
	initial    T
	hasInitial bool
	codec      Codec
	perm       fs.FileMode
	updateOpts []objstore.UpdateOption
}

// resolveOptions applies opts and binds the result to T, returning an error if
// the value given to WithInitial is not a T.
func resolveOptions[T any](opts []Option) (options[T], error) {
	r := rawOptions{
		codec: JSONCodec{},
		perm:  objstore.DefaultPerm,
	}
	for _, fn := range opts {
		fn(&r)
	}
	o := options[T]{
		hasInitial: r.hasInitial,
		codec:      r.codec,
		perm:       r.perm,
		updateOpts: r.updateOpts,
	}
	if o.codec == nil {
		o.codec = JSONCodec{}
	}
	if o.perm == 0 {
		o.perm = objstore.DefaultPerm
	}
	if r.hasInitial {
		v, ok := r.initial.(T)
		if !ok {
			var zero T
			return o, fmt.Errorf("cmdstate: WithInitial value is a %T, not a %T", r.initial, zero)
		}
		o.initial = v
	}
	return o, nil
}

// WithInitial sets the initial state used when a key does not yet exist in
// the underlying store (or after Store.Reset). v must be of the type of the
// Store or Collection that it is used with, or Open or NewCollection fail.
func WithInitial[T any](v T) Option {
	return func(o *rawOptions) {
		o.initial = v
		o.hasInitial = true
	}
}

// WithCodec sets the Codec used to serialize and deserialize state values.
// Defaults to JSONCodec.
func WithCodec(c Codec) Option {
	return func(o *rawOptions) {
		o.codec = c
	}
}

// WithPerm sets the file permissions passed to objstore.PutOptions. Defaults to
// objstore.DefaultPerm (0600).
func WithPerm(perm fs.FileMode) Option {
	return func(o *rawOptions) {
		o.perm = perm
	}
}

// WithUpdateOptions appends objstore.UpdateOption values passed to
// objstore.Update.
func WithUpdateOptions(opts ...objstore.UpdateOption) Option {
	return func(o *rawOptions) {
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

// decodeValidated is decodeOrInitial for state read from the store, which is
// also validated, since it may predate the current Validate method or have
// been edited by hand.
func decodeValidated[T any](o options[T], key string, raw []byte, exists bool) (T, error) {
	val, err := decodeOrInitial(o, key, raw, exists)
	if err != nil {
		return val, err
	}
	if err := validateValue(&val); err != nil {
		return val, fmt.Errorf("cmdstate: stored state %q is invalid: %w", key, err)
	}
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
