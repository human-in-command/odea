package turnspine

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"

	"github.com/BurntSushi/toml"
)

type ConfigTable map[string]json.RawMessage

func ReadTOML(path string) (ConfigTable, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var document any
	if _, err := toml.Decode(string(raw), &document); err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(document)
	if err != nil {
		return nil, err
	}
	var table ConfigTable
	return table, json.Unmarshal(encoded, &table)
}

func (t ConfigTable) Table(keys ...string) ConfigTable {
	for _, key := range keys {
		var inner ConfigTable
		if json.Unmarshal(t[key], &inner) != nil {
			return nil
		}
		t = inner
	}
	return t
}

func (t ConfigTable) Text(key string) string {
	var text string
	if json.Unmarshal(t[key], &text) != nil {
		return ""
	}
	return text
}

func (t ConfigTable) Sets(key string) bool {
	value := string(t[key])
	return value != "" && value != "null" && value != `""`
}
