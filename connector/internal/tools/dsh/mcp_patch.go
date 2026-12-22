package dsh

// The reading of the MCP servers a dsh patch file declares. A patch is a list
// of operations on rows: a row is one server (`config.serverName`) or the
// manager's table of them (`config.servers.<name>`). Rows are found by these
// keys wherever they sit, so a server is never missed for its operation; a row
// another file switches off is still counted.

import (
	"bytes"
	"errors"
	"io"

	"go.yaml.in/yaml/v3"
)

var errPatch = errors.New("unreadable dsh patch")

// maxPatchDepth bounds the walk, aliases included.
const maxPatchDepth = 64

// patchServers returns the names of the servers not switched off. Pure.
func patchServers(b []byte) ([]string, error) {
	var names []string
	dec := yaml.NewDecoder(bytes.NewReader(b))
	for {
		var doc yaml.Node
		if err := dec.Decode(&doc); err != nil {
			if errors.Is(err, io.EOF) {
				return names, nil
			}
			return nil, errPatch
		}
		budget := len(b) + 1
		if err := walkPatch(&doc, 0, &budget, &names); err != nil {
			return nil, err
		}
	}
}

// walkPatch visits n; budget bounds the nodes visited (nested aliases).
func walkPatch(n *yaml.Node, depth int, budget *int, names *[]string) error {
	*budget--
	if depth > maxPatchDepth || *budget < 0 {
		return errPatch
	}
	if n.Kind == yaml.AliasNode {
		return walkPatch(n.Alias, depth+1, budget, names)
	}
	if n.Kind == yaml.MappingNode {
		if err := rowServers(n, names); err != nil {
			return err
		}
	}
	for _, child := range n.Content {
		if err := walkPatch(child, depth+1, budget, names); err != nil {
			return err
		}
	}
	return nil
}

// rowServers adds the servers the row n declares, if it declares any.
func rowServers(n *yaml.Node, names *[]string) error {
	config := yamlValue(n, "config")
	if yamlValue(n, "<<") != nil || (config != nil && yamlValue(config, "<<") != nil) {
		return errPatch // merged keys could hide a server
	}
	if config == nil || yamlLiteral(yamlValue(n, "disabled"), "true") {
		return nil
	}
	if name := yamlValue(config, "serverName"); name != nil {
		if name.Kind != yaml.ScalarNode || name.Tag != "!!str" {
			return errPatch // an expression: the name cannot be known
		}
		*names = append(*names, name.Value)
	}
	servers := yamlValue(config, "servers")
	if servers == nil {
		return nil
	}
	if servers.Kind != yaml.MappingNode {
		return errPatch
	}
	for i := 0; i+1 < len(servers.Content); i += 2 {
		key, server := servers.Content[i], resolved(servers.Content[i+1])
		if key.Kind != yaml.ScalarNode || key.Value == "<<" {
			return errPatch
		}
		if !yamlLiteral(yamlValue(server, "enabled"), "false") {
			*names = append(*names, key.Value)
		}
	}
	return nil
}

// yamlLiteral reports whether v is the literal boolean `literal`; an
// expression is not, so its server counts.
func yamlLiteral(v *yaml.Node, literal string) bool {
	if v == nil || v.Kind != yaml.ScalarNode || v.Tag != "!!bool" {
		return false
	}
	var got bool
	if v.Decode(&got) != nil {
		return false
	}
	return got == (literal == "true")
}

func resolved(n *yaml.Node) *yaml.Node {
	if n != nil && n.Kind == yaml.AliasNode {
		return n.Alias
	}
	return n
}

// yamlValue returns the value of key in the mapping n, nil when absent.
func yamlValue(n *yaml.Node, key string) *yaml.Node {
	n = resolved(n)
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return resolved(n.Content[i+1])
		}
	}
	return nil
}
