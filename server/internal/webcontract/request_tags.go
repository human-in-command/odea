package webcontract

import (
	"fmt"
	"reflect"
	"strings"
)

// requestTag is what a request struct says about a field, or about the whole
// body on a `_ struct{}` marker, that its Go type does not: the `api` tag, or
// `apiui` where the /ui/ routes document it differently.
type requestTag struct {
	values map[string]string
}

// requestTagWords lists the words of the tag grammar: true when the word takes
// a value. pattern comes last and takes the rest of the tag.
var requestTagWords = map[string]bool{
	// About a field.
	"required": false, "null": false, "nonnull": false, "writeonly": false, "unread": false, "hidden": false,
	"max": true, "min": true, "exclmin": true, "itemmax": true, "itemmin": true, "items": true, "type": true,
	"enum": true, "default": true, "const": true, "format": true, "pattern": true, "title": true, "name": true,
	// About a body or a nested object; name and title apply too.
	"inline": false, "plain": false, "open": false, "optional": false, "nullable": false,
}

func parseRequestTag(raw string, ui bool) (requestTag, error) {
	tags := reflect.StructTag(raw)
	text, found := tags.Lookup("apiui")
	if !ui || !found {
		text = tags.Get("api")
	}
	out := requestTag{values: map[string]string{}}
	for text != "" {
		var word string
		if strings.HasPrefix(text, "pattern=") {
			word, text = text, ""
		} else {
			word, text, _ = strings.Cut(text, ",")
		}
		key, value, hasValue := strings.Cut(word, "=")
		takesValue, known := requestTagWords[key]
		if !known || takesValue != hasValue {
			return out, fmt.Errorf("unknown word %q in the api tag", word)
		}
		out.values[key] = value
	}
	return out, nil
}

func (t requestTag) has(word string) bool {
	_, ok := t.values[word]
	return ok
}

// fieldTitle is the title of a property: "as_current_user" is "As Current User".
func fieldTitle(name string) string {
	words := strings.Split(name, "_")
	for i, w := range words {
		words[i] = upperFirst(w)
	}
	return strings.Join(words, " ")
}
