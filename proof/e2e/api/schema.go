package api

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

type object = map[string]any

var (
	checked = []string{
		"$ref", "additionalProperties", "allOf", "anyOf", "enum", "format", "items", "maxItems", "maxLength", "maxProperties",
		"maximum", "minItems", "minLength", "minimum", "not", "nullable", "oneOf", "pattern", "properties", "required", "type",
	}
	words = []string{"default", "description", "example", "title"}
)

func (f *File) resolve(schema object) object {
	for {
		name, linked := schema["$ref"].(string)
		if !linked {
			return schema
		}
		schema = f.schemas[strings.TrimPrefix(name, "#/components/schemas/")].(object)
	}
}

func (f *File) unknownWords(place string, schema object) []string {
	var problems []string
	for word, value := range schema {
		if !slices.Contains(checked, word) && !slices.Contains(words, word) {
			problems = append(problems, place+": this test does not know the word "+word)
		}
		switch word {
		case "properties":
			for name, field := range value.(object) {
				problems = append(problems, f.unknownWords(place+"."+name, field.(object))...)
			}
		case "items", "additionalProperties", "not":
			if inner, ok := value.(object); ok {
				problems = append(problems, f.unknownWords(place+"."+word, inner)...)
			}
		case "allOf", "anyOf", "oneOf":
			for _, inner := range value.([]any) {
				problems = append(problems, f.unknownWords(place+"."+word, inner.(object))...)
			}
		}
	}
	return problems
}

func (f *File) fits(schema object, value any) bool {
	return len(f.check("", schema, value)) == 0
}

func (f *File) check(place string, schema object, value any) []string {
	schema = f.resolve(schema)
	if value == nil && schema["nullable"] == true {
		return nil
	}
	var problems []string
	wrong := func(format string, values ...any) {
		problems = append(problems, place+": "+fmt.Sprintf(format, values...))
	}
	if kind, set := schema["type"].(string); set && !isKind(kind, value) {
		wrong("%v is no %s", value, kind)
		return problems
	}
	if allowed, set := schema["enum"].([]any); set && !slices.Contains(allowed, value) {
		wrong("%v is not one of %v", value, allowed)
	}
	problems = append(problems, f.checkJoined(place, schema, value)...)
	switch value := value.(type) {
	case string:
		checkText(schema, value, wrong)
	case json.Number:
		checkNumber(schema, value, wrong)
	case []any:
		checkLength(schema, "minItems", "maxItems", len(value), wrong)
		if items, set := schema["items"].(object); set {
			for i, item := range value {
				problems = append(problems, f.check(fmt.Sprintf("%s[%d]", place, i), items, item)...)
			}
		}
	case object:
		checkLength(schema, "minProperties", "maxProperties", len(value), wrong)
		problems = append(problems, f.checkFields(place, schema, value)...)
	}
	return problems
}

func (f *File) checkJoined(place string, schema object, value any) []string {
	var problems []string
	for _, part := range list(schema["allOf"]) {
		problems = append(problems, f.check(place, part.(object), value)...)
	}
	fitting := func(word string) (fits, all int) {
		parts := list(schema[word])
		for _, part := range parts {
			if f.fits(part.(object), value) {
				fits++
			}
		}
		return fits, len(parts)
	}
	if fits, all := fitting("anyOf"); all > 0 && fits == 0 {
		problems = append(problems, place+": it fits no part of anyOf")
	}
	if fits, all := fitting("oneOf"); all > 0 && fits != 1 {
		problems = append(problems, fmt.Sprintf("%s: it fits %d parts of oneOf", place, fits))
	}
	if inner, set := schema["not"].(object); set && f.fits(inner, value) {
		problems = append(problems, place+": it fits what it must not fit")
	}
	return problems
}

func (f *File) checkFields(place string, schema, value object) []string {
	var problems []string
	for _, name := range list(schema["required"]) {
		if _, there := value[name.(string)]; !there {
			problems = append(problems, fmt.Sprintf("%s: the field %s is missing", place, name))
		}
	}
	fields, _ := schema["properties"].(object)
	for name, content := range value {
		if field, known := fields[name].(object); known {
			problems = append(problems, f.check(place+"."+name, field, content)...)
			continue
		}
		switch more := schema["additionalProperties"].(type) {
		case bool:
			if !more {
				problems = append(problems, fmt.Sprintf("%s: the field %s is unknown", place, name))
			}
		case object:
			problems = append(problems, f.check(place+"."+name, more, content)...)
		}
	}
	return problems
}

func isKind(kind string, value any) bool {
	switch value := value.(type) {
	case string:
		return kind == "string"
	case bool:
		return kind == "boolean"
	case []any:
		return kind == "array"
	case object:
		return kind == "object"
	case json.Number:
		return kind == "number" || kind == "integer" && !strings.ContainsAny(string(value), ".eE")
	}
	return false
}

func checkText(schema object, text string, wrong func(string, ...any)) {
	checkLength(schema, "minLength", "maxLength", utf8.RuneCountInString(text), wrong)
	if pattern, set := schema["pattern"].(string); set && !regexp.MustCompile(pattern).MatchString(text) {
		wrong("%q does not fit %s", text, pattern)
	}
	if schema["format"] == "date-time" {
		if _, err := time.Parse("2006-01-02T15:04:05Z", text); err != nil {
			wrong("%q is no time in whole seconds of UTC", text)
		}
	}
}

func checkNumber(schema object, number json.Number, wrong func(string, ...any)) {
	value, err := number.Float64()
	if err != nil || value < limit(schema["minimum"], math.Inf(-1)) || value > limit(schema["maximum"], math.Inf(1)) {
		wrong("the number %s is outside of its limits", number)
	}
}

func checkLength(schema object, least, most string, length int, wrong func(string, ...any)) {
	if float64(length) < limit(schema[least], 0) || float64(length) > limit(schema[most], math.Inf(1)) {
		wrong("the length %d is outside of its limits", length)
	}
}

func limit(value any, otherwise float64) float64 {
	switch value := value.(type) {
	case int:
		return float64(value)
	case int64:
		return float64(value)
	case uint64:
		return float64(value)
	case float64:
		return value
	}
	return otherwise
}

func list(value any) []any {
	values, _ := value.([]any)
	return values
}
