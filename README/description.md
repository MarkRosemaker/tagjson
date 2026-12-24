`tagjson` writes a Go value as JSON by whatever struct tags it already has, such as those of
[mapstructure](https://github.com/go-viper/mapstructure), `yaml` or `toml`.

It is for writing a value whose type belongs to somebody else, above all the configuration of another tool: its fields
say how they are read, but not how they are written as JSON, and you cannot add `json` tags to them.

```go
type Settings struct {
	TabLen int  `mapstructure:"tab-len"`
	Fast   bool `mapstructure:"fast"`
}

func main() {
	m := tagjson.NewMarshaler("mapstructure")

	b, err := m.Marshal(Settings{TabLen: 4, Fast: false})
	if err != nil {
		fmt.Println(err)
		return
	}

	fmt.Println(string(b))
	// Output: {"tab-len":4}
}
```
