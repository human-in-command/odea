package connector

import (
	"fmt"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

var permissionNotices = map[apiv3.PermissionEffect]string{
	apiv3.PermissionWritesLimited: "is not followed: this tool never asks, it only limits what it writes",
	apiv3.PermissionIgnored:       "has no effect: this tool does not follow it",
	apiv3.PermissionRefused:       "is unknown to this tool: its launches are refused",
}

func (c *Connector) permissionEffect(name string) apiv3.PermissionEffect {
	set := c.toolConf(name).Permission
	reader, ok := c.tool(name).(contract.ReadsPermission)
	if set == "" || !ok {
		return ""
	}
	return reader.PermissionEffect(set).Unfollowed()
}

func (c *Connector) PermissionNotices() []string {
	var lines []string
	for _, tool := range c.Tools {
		name := tool.Name()
		if said := permissionNotices[c.permissionEffect(name)]; said != "" {
			lines = append(lines, fmt.Sprintf("tools.%s.permission %q %s", name, c.toolConf(name).Permission, said))
		}
	}
	return lines
}
