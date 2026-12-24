package tagjson

import (
	"encoding"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strings"
	"time"
)

// durationType lets encodeValue recognise a time.Duration by its exact type,
// rather than by its underlying int64 kind, which every other integer type
// shares; encoding/json/v2 has no default representation for it.
var durationType = reflect.TypeFor[time.Duration]()

// marshalerTypes are the interfaces of a type that says itself how it is written.
var marshalerTypes = []reflect.Type{
	reflect.TypeFor[json.MarshalerTo](),
	reflect.TypeFor[json.Marshaler](),
	reflect.TypeFor[encoding.TextAppender](),
	reflect.TypeFor[encoding.TextMarshaler](),
}

// marshalsItself reports whether t says itself how it is written, as a [time.Time] does, whose fields say nothing.
func marshalsItself(t reflect.Type) bool {
	return slices.ContainsFunc(marshalerTypes, func(m reflect.Type) bool {
		return t.Implements(m) || reflect.PointerTo(t).Implements(m)
	})
}

// encodeValue writes v to enc.
//
// It is the callee's job to decide *how* to write a value once asked to;
// deciding *whether* to — whether v is empty and so left out entirely — is
// the caller's, made once against [Marshaler.isEmpty] before recursing here,
// since only the caller (holding the struct field or map entry v came from)
// can act on that answer by omitting the key altogether.
func (m Marshaler) encodeValue(enc *jsontext.Encoder, v reflect.Value, opts ...json.Options) error {
	if !v.IsValid() { // a nil passed to Marshal itself
		return enc.WriteToken(jsontext.Null)
	}

	// A loop, since an interface may hold a pointer, which must be unwrapped too.
	for v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface {
		if v.IsNil() {
			return enc.WriteToken(jsontext.Null)
		}

		v = v.Elem()
	}

	if v.Type() == durationType {
		return enc.WriteToken(jsontext.String(time.Duration(v.Int()).String()))
	}

	if marshalsItself(v.Type()) {
		return json.MarshalEncode(enc, v.Interface(), opts...)
	}

	switch v.Kind() {
	case reflect.Struct:
		return m.encodeStruct(enc, v, opts...)
	case reflect.Map:
		return m.encodeMap(enc, v, opts...)
	case reflect.Slice, reflect.Array:
		if v.Type().Elem().Kind() != reflect.Uint8 { // bytes are written as base64
			return m.encodeSlice(enc, v, opts...)
		}
	default:
	}

	return json.MarshalEncode(enc, v.Interface(), opts...)
}

// encodeStruct writes v as a JSON object, one member per field that carries a
// usable tag and is not empty.
func (m Marshaler) encodeStruct(enc *jsontext.Encoder, v reflect.Value, opts ...json.Options) error {
	if err := enc.WriteToken(jsontext.BeginObject); err != nil {
		return err
	}

	if err := m.writeStructFields(enc, v, opts...); err != nil {
		return err
	}

	return enc.WriteToken(jsontext.EndObject)
}

// writeStructFields writes v's fields as object members, without the
// enclosing braces. It is called both for a struct in its own right
// (encodeStruct wraps it in BeginObject/EndObject) and for one embedded with
// tag ",squash", whose fields belong to the *enclosing* object instead of one
// of their own — so this is also where squashing happens: a squashed field is
// expanded via a second call to writeStructFields, at the position it was
// declared, rather than written as a nested value.
func (m Marshaler) writeStructFields(enc *jsontext.Encoder, v reflect.Value, opts ...json.Options) error {
	t := v.Type()

	for i := range t.NumField() {
		field := t.Field(i)
		if !field.IsExported() {
			continue
		}

		tag, key, inline := m.fieldTag(field)
		if !tag {
			continue
		}

		fv := v.Field(i)

		if inline {
			if err := m.writeInlined(enc, fv, opts...); err != nil {
				return fmt.Errorf("%s: %w", field.Name, err)
			}

			continue
		}

		if m.isEmpty(fv) {
			continue
		}

		if err := enc.WriteToken(jsontext.String(key)); err != nil {
			return err
		}

		if err := m.encodeValue(enc, fv, opts...); err != nil {
			return fmt.Errorf("%s: %w", field.Name, err)
		}
	}

	return nil
}

// fieldTag reads field's m.tag tag, reporting whether the field is part of
// the schema at all (ok), the key to write it under, and whether it is an embed.
// A field with no such tag is treated the same as one tagged "-".
func (m Marshaler) fieldTag(field reflect.StructField) (bool, string, bool) {
	tag, present := field.Tag.Lookup(m.tag)
	if !present || tag == "-" {
		return false, "", false
	}

	key, opts, _ := strings.Cut(tag, ",")
	for opt := range strings.SplitSeq(opts, ",") {
		switch opt {
		case "squash", "inline", "embed", "remain":
			return true, "", true
		}
	}

	if key == "" { // only options, as ",omitempty"
		key = field.Name
	}

	return true, key, false
}

// writeInlined inlines an embedded struct's fields, or a map's entries, into
// the object currently being written. A nil embedded pointer contributes
// nothing, the same as any other empty value would.
func (m Marshaler) writeInlined(enc *jsontext.Encoder, v reflect.Value, opts ...json.Options) error {
	for v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface {
		if v.IsNil() {
			return nil
		}

		v = v.Elem()
	}

	switch v.Kind() {
	case reflect.Struct:
		return m.writeStructFields(enc, v, opts...)
	case reflect.Map:
		return m.writeMapEntries(enc, v, opts...)
	default:
		return fmt.Errorf("cannot inline a %s: only a struct or a map has members", v.Type())
	}
}

// encodeMap writes v as a JSON object, keyed by v's own map keys rather than
// any tag: a map here is a linter name, a module path, a value the caller
// chose, not part of the schema itself. Keys are sorted, since a Go map does
// not otherwise keep the order they went in.
func (m Marshaler) encodeMap(enc *jsontext.Encoder, v reflect.Value, opts ...json.Options) error {
	if err := enc.WriteToken(jsontext.BeginObject); err != nil {
		return err
	}

	if err := m.writeMapEntries(enc, v, opts...); err != nil {
		return err
	}

	return enc.WriteToken(jsontext.EndObject)
}

// writeMapEntries writes v's entries as object members, without the enclosing
// braces, as an inlined map's belong to the enclosing object.
func (m Marshaler) writeMapEntries(enc *jsontext.Encoder, v reflect.Value, opts ...json.Options) error {
	keys := v.MapKeys()
	sort.Slice(keys, func(i, j int) bool {
		return fmt.Sprint(keys[i].Interface()) < fmt.Sprint(keys[j].Interface())
	})

	for _, k := range keys {
		mv := v.MapIndex(k)
		if m.isEmpty(mv) {
			continue
		}

		key := fmt.Sprint(k.Interface())

		if err := enc.WriteToken(jsontext.String(key)); err != nil {
			return err
		}

		if err := m.encodeValue(enc, mv, opts...); err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
	}

	return nil
}

// encodeSlice writes v as a JSON array.
func (m Marshaler) encodeSlice(enc *jsontext.Encoder, v reflect.Value, opts ...json.Options) error {
	if err := enc.WriteToken(jsontext.BeginArray); err != nil {
		return err
	}

	for i := range v.Len() {
		if err := m.encodeValue(enc, v.Index(i), opts...); err != nil {
			return fmt.Errorf("[%d]: %w", i, err)
		}
	}

	return enc.WriteToken(jsontext.EndArray)
}

// isEmpty reports whether v is empty enough to leave out of the output
// altogether: the zero value for a scalar, nil for a pointer or interface, no
// elements for a map or slice, or — for a struct — every field it would
// otherwise write likewise empty. It uses the same field-selection rule as
// writeStructFields (skipping fields with no usable tag) so the two never
// disagree about what a struct actually contributes: a struct is empty
// exactly when nothing about it would be written.
//
// A pointer to anything but a struct is empty only where it is nil: that is
// how a type tells a false that was set from one that was not.
func (m Marshaler) isEmpty(v reflect.Value) bool {
	if v.Kind() != reflect.Pointer && v.Kind() != reflect.Interface && marshalsItself(v.Type()) {
		return v.IsZero()
	}

	switch v.Kind() {
	case reflect.Pointer:
		return v.IsNil() || v.Type().Elem().Kind() == reflect.Struct && m.isEmpty(v.Elem())
	case reflect.Interface:
		return v.IsNil() || m.isEmpty(v.Elem())
	case reflect.Map, reflect.Slice:
		return v.Len() == 0
	case reflect.Struct:
		t := v.Type()

		for i := range t.NumField() {
			field := t.Field(i)
			if !field.IsExported() {
				continue
			}

			if ok, _, _ := m.fieldTag(field); !ok {
				continue
			}

			if !m.isEmpty(v.Field(i)) {
				return false
			}
		}

		return true
	default:
		return v.IsZero()
	}
}
