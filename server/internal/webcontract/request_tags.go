package webcontract

import (
	"fmt"
	"reflect"
	"strings"
)

type requestTag struct {
	values map[string]string
}

// requestTagWords lists the words of the tag grammar: true when the word takes
// a value. pattern comes last and takes the rest of the tag.
var requestTagWords = map[string]bool{
	"required": false, "null": false, "nonnull": false, "writeonly": false, "unread": false, "hidden": false,
	"max": true, "min": true, "exclmin": true, "itemmax": true, "itemmin": true, "items": true, "type": true,
	"enum": true, "default": true, "const": true, "format": true, "pattern": true, "title": true, "name": true,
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

func fieldTitle(name string) string {
	words := strings.Split(name, "_")
	for i, w := range words {
		words[i] = upperFirst(w)
	}
	return strings.Join(words, " ")
}
