package main

import (
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/ports"
)

func newContentService(clk ports.Clock, repos repositories, st stores) *contentapp.Service {
	contentSvc := contentapp.NewService(repos.txMgr, contentapp.Stores{
		Threads:            repos.content,
		ThreadAgents:       repos.content,
		ThreadMessages:     repos.content,
		Documents:          repos.content,
		Attachments:        repos.content,
		AttachmentArchive:  repos.content,
		AttachmentShare:    repos.content,
		Decks:              repos.content,
		CrewPins:           repos.content,
		ThreadItems:        repos.content,
		DeckBulk:           repos.content,
		DeckLifecycle:      repos.content,
		DeckMetadata:       repos.content,
		DeckReads:          repos.content,
		Blocks:             repos.content,
		BlockFeedback:      repos.content,
		BlockReads:         repos.content,
		BlockMoves:         repos.content,
		BlockPanels:        repos.content,
		PanelClaims:        repos.content,
		BlockArchives:      repos.content,
		ProposalAccepts:    repos.content,
		BlockEditReads:     repos.content,
		BlockEditWrites:    repos.content,
		DeckFileMessages:   repos.content,
		DeckSectionInserts: repos.content,
		DeckFileInserts:    repos.content,
		DeckReviews:        repos.content,
		DeckCorrections:    repos.content,
		RoundAnswers:       repos.content,
		DeckFavorites:      repos.content,
		DeckThreadPolicies: repos.content,
		DeckThreadLinks:    repos.content,
		DeckThreadWrites:   repos.content,
		Breadcrumbs:        repos.content,
		GatewayRuntime:     repos.content,
		GatewayManage:      repos.content,
		GatewayProposals:   repos.content,
		GatewayMessages:    repos.content,
		Proposals:          repos.content,
		RemarkReads:        repos.content,
		RemarkWrites:       repos.content,
		RemarkResolves:     repos.content,
		Secrets:            repos.content,
		HumanSecrets:       repos.content,
		SecretShares:       repos.content,
		SecretApprovals:    repos.content,
		Support:            repos.content,
		Warnings:           repos.content,
		UIDocActions:       repos.content,
		UIDocVisits:        repos.content,
		UIDocReads:         repos.content,
	}, st.objStore, clk, st.secretKeys)
	contentSvc.SetContentEncryption(st.contentEncryption)
	contentSvc.SetEventBus(st.eventBus)
	return contentSvc
}
