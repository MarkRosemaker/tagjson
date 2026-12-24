## Why this exists

`mapstructure` is decode-only: it reads a plain map (typically itself decoded
from YAML or JSON) into a Go struct tagged for it, but has no marshal
direction of its own. Handing such a struct to `encoding/json` directly
ignores the `mapstructure` tags entirely, falling back to raw Go field names
and writing every zero value out explicitly.

`Marshal` reads the `mapstructure` tag through reflection instead, so any
type already set up for `mapstructure` decoding marshals back out correctly
with no further annotation — including a type added after this package was
last touched, since there is no per-type registry to fall out of sync.

## Reading a different tag

`NewMarshaler` takes the tag to read. For any other tag — `yaml`, `toml`, a
project's own — pass its name instead, with the same semantics throughout:

```go
type Settings struct {
	TabLen int  `yaml:"tab-len"`
	Fast   bool `yaml:"fast"`
}

func main() {
	m := tagjson.NewMarshaler("yaml")

	b, err := m.Marshal(Settings{TabLen: 4, Fast: false})
	if err != nil {
		fmt.Println(err)
		return
	}

	fmt.Println(string(b))
	// Output: {"tab-len":4}
}
```

## Getting YAML

This package only produces JSON. A caller wanting YAML converts `Marshal`'s output
with whichever library they prefer, rather than this package choosing one and
every consumer paying for it:

```go
import (
	"encoding/json/jsontext"
	"log"
	"os"

	"github.com/MarkRosemaker/json2yaml"
	"github.com/MarkRosemaker/tagjson"
	"gopkg.in/yaml.v3"
)

type Settings struct {
	TabLen int  `yaml:"tab-len"`
	Fast   bool `yaml:"fast"`
}

func main() {
	b, err := tagjson.NewMarshaler("yaml").Marshal(Settings{TabLen: 4, Fast: false})
	if err != nil {
		log.Fatal(err)
	}

	node, err := json2yaml.Convert(jsontext.Value(b))
	if err != nil {
		log.Fatal(err)
	}

	if err := yaml.NewEncoder(os.Stdout).Encode(node); err != nil {
		log.Fatal(err)
	}
	// Output: tab-len: 4
}
```

## Semantics

The mapping follows `mapstructure`'s own rules, in reverse:

- A field tagged `"-"`, or carrying no `mapstructure` tag at all, is omitted.
  This is where it differs: `mapstructure` reads a field without a tag from a
  key of the field's own name, unless its `IgnoreUntaggedFields` is set.
- A field tagged `",squash"`, `",inline"` or `",embed"` is an embedded struct
  or a map whose own members are inlined into the enclosing object, rather than
  nested under a key of their own — `mapstructure`'s flattening, run the other
  direction. So is one tagged `",remain"`, which holds the keys no other field
  took.
- Every other tag names the field's key verbatim. One of options alone, such as
  `",omitempty"`, leaves it the field's own name.
- A field left at its zero value — an empty string, an unset bool, a nil or
  empty slice or map, a struct whose own fields are all likewise empty — is
  omitted, and so is a map entry with such a value. A pointer to anything but a
  struct is omitted only where it is nil, so a `*bool` can say `false`.
- A type that says itself how it is written, by a `MarshalJSON`,
  `MarshalJSONTo` or `MarshalText` method, as `time.Time` does, is written that
  way, and bytes as base64.
- Map keys are written as-is, sorted, since they're caller-chosen names
  (not fixed fields) and a Go map has no order of its own.
- `time.Duration` is written as its `String()` form (`"1h30m"`), not as a
  raw number of nanoseconds.

## What this package can't do

There is no way, from the `mapstructure` tag alone, to know whether a
particular type's zero value happens to *be* its meaningful default. A type
where that distinction matters — some field defaults to `true`, say, so an
explicit `false` must never be confused with "unset" — and that has no pointer
to tell the two apart needs a hand-written marshaler for that one type instead
of this package's generic, reflection-driven one, field by field, best so that
the build breaks where the type changes shape, instead of drifting silently.
golangci-lint's configuration is such a type.
