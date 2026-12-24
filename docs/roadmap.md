# Roadmap

Work not yet done. An entry is deleted once it is.

## Fields without a tag

A field without the tag is left out, although `mapstructure` reads it from a
key of the field's own name, and `yaml` from that name in lower case. An
option could write such fields, so that all a type reads is written back.

## Types only an option can write

A struct whose fields have no tag, such as a `url.URL`, is empty to this
package and left out, even where the options given to `Marshal` have a
marshaler for it, as `json.WithMarshalers` does. It is asked only for what
`encoding/json` writes: scalars, bytes, and types that marshal themselves.
