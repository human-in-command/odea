package machines

import (
	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type installationModelJSON = apiv3.InstallationModel
type modelDescriptionJSON = apiv3.ModelDescription
type overviewQuotaJSON = apiv3.OverviewQuota
type overviewAliasJSON = apiv3.OverviewAlias
type toolAccountMachineEntryJSON = apiv3.ToolAccountMachineEntry
type overviewToolAccountJSON = apiv3.OverviewToolAccount
type machinesOverviewResponseJSON = apiv3.MachinesOverviewResponse
type machineWakeupJSON = apiv3.MachineWakeup
type machineSessionItemJSON = apiv3.MachineSessionItem
type inventoryToolJSON = apiv3.InventoryTool
type inventoryRootJSON = apiv3.InventoryRoot
type inventoryAccountJSON = apiv3.InventoryAccount
type machineInventoryJSON = apiv3.MachineInventory
type machineConnectorJSON = apiv3.MachineConnector
type machineInstallationJSON = apiv3.MachineInstallation
type machineRepositoryJSON = apiv3.MachineRepository
type machineOverviewJSON = apiv3.MachineOverview

func setSessionItemSpaces(item *machineSessionItemJSON, set domain.SpaceSet) {
	spaces := httpx.NonNilStrings(set.Keys)
	item.Spaces = &spaces
	all := set.AllSpaces
	item.AllSpaces = &all
}

// keepContextSessions drops the sessions outside the selected space. The sets come from
// the space read, whose Unreadable flag never reaches the wire: a session whose project
// could not be read is hidden under a filter here.
func keepContextSessions(items []machineSessionItemJSON, mode string, spaces map[int64]domain.SpaceSet) []machineSessionItemJSON {
	if mode == "" || mode == domain.SpaceKeyAll {
		return items
	}
	kept := make([]machineSessionItemJSON, 0, len(items))
	for _, it := range items {
		set := domain.SpaceSet{AllSpaces: it.AllSpaces != nil && *it.AllSpaces}
		if it.Spaces != nil {
			set.Keys = *it.Spaces
		}
		if s, ok := spaces[it.SessionID]; ok {
			set = s
		}
		if domain.SpaceSetVisible(set, mode) {
			kept = append(kept, it)
		}
	}
	return kept
}
