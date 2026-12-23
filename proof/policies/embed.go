package policies

import "embed"

//go:embed *.star *.rego *.json
var Files embed.FS

func Text(name string) string {
	raw, err := Files.ReadFile(name)
	if err != nil {
		panic(err)
	}
	return string(raw)
}
