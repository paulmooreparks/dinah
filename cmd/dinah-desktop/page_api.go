package main

import (
	"fmt"
	"strings"

	"studio/internal/bridge"
)

// pageMethodClass says what a call of an App method from the page means for
// the exit guard, and whether the page is meant to call it at all.
type pageMethodClass int

const (
	// pageQuery is a query, a presentation change or the close handshake
	// itself, which exiting may interrupt.
	pageQuery pageMethodClass = iota
	// pageWork changes something, so a call still running counts as
	// unfinished work when the window is asked to close.
	pageWork
	// notForPage records a callable method that the page must not access.
	notForPage
)

// pageMethods is every App method the bridge offers the page, with its
// class. TestEveryPageMethodIsListed fails when an App method is added
// without a row here or a row names a method the App no longer has, so
// that nothing reaches the page, or is counted as unfinished work, by
// accident. A method that only reads or reports, or that is the way out of
// the program (RestartToUpdate closes the window from inside the call), is a
// query: counted while it ran, it would make a restart or a quit warn about
// the call that asked for it, or a chat whose history is still being read look
// like unfinished work. ExtensionCall is a query because the extension manager counts
// the calls that change something itself (Executing) and leaves out reads.
// BeginChatOpen is a query because it returns at once, and the open it starts
// counts itself as unfinished work until it ends (chat_opens.go).
var pageMethods = func() map[string]pageMethodClass {
	result := map[string]pageMethodClass{}
	list := func(class pageMethodClass, names string) {
		for _, name := range strings.Fields(names) {
			result[name] = class
		}
	}
	list(pageQuery, `
 OllamaMemory
 ListSetAsidePrograms ListChatCleanup OrgChart OrgChartActions
 Decisions DecisionByID DecisionEntries DecisionOperation PreviewDecisionBroadcast TaskQuestionStatus NotificationRequest RequestOperation RequestState
 SetResponsivenessRecording GetResponsivenessTimingSnapshot BackgroundChatLimit
 FileAccessPolicy CheckFileAccessPath FileAccessLog
 AckUIStateFlush AnswerExitConfirmation BeginExitWork EndExitWork ExitStatus
 ShellState CompleteShellStartup ReportNativeStartup ReadChatDirectory ReadChatDisplay ReadChatDisplayBefore ReadChatDisplayText ReadChatDisplayPrompts FoundationChat FoundationChats ListDeletingChats SaveChatHistory
 NativeWindowState NativeWindowAction State Sessions SessionsAt SavedChats StartupChatWork DeclaredProviders RefreshProviderSessions History SavedConversation
 AgentProviders ProviderAccounts ProviderModelPreferences ProviderUsage CanSteer SessionOptionNeedsReopen
 AppletArtifactAt AppletAttention AppletCatalog AppletGrants AppletInvocationAt AppletInvocationsAt
 AppletRequests AppletResults BusOverview BusInboxPage BusInboxMessage BusGroup BusResolveGroup BusGroupMessages BusGroupMessagesFrom BusGroupMessageContext BusThread BusGroupReach BusGroupAttentionSettings
 ChatLogPath CheckSkillDraft ClipboardImage ClipboardRead CompareDraft DocumentRefAt DraftStamp
 ExtensionWorkspace Extensions GetDraft HomeMountPath ListDrafts ListWorkspaceMounts
 ListWorkspaceMountsExpected ListWorkspaceResources WorkspaceSourceKinds Connections TestConnection DraftThreads
 PreviewDraft PreviewExtension PreviewSessionContinuation PreviewSessionWorkspaceMove
 PreviewSessionRecovery PreviewSessionRecoveryModel PreviewWorkspaceResource ReadAppearance ReadFile ReadSkill ReadUIState
 ReadWorkspaceMount ReadWorkspaceMountExpected ReadWorkspaceMountText ReadWorkspaceResource RecentDocuments
 ReadLinkedImage RenderD2 ReportWindowFocus ResolveDocumentLink ResolveDocumentLinks
 ResolveSessionContinuation ChatRemoved ResolveWorkspaceResourceMount DocumentFilesMount SessionContinuation SessionOptions SessionOptionState SessionPendingOptions
 SessionTimes SkillCatalog ChatSkillCatalog SkillFields Skills SkillsAt SkillsForProviderAt StatWorkspaceMount
 SubagentUpdates StatWorkspaceMountExpected Templates TerminalProfiles TerminalResize
 TerminalShells UpdateState UploadConflicts UploadNameConflicts WatchFolders RefreshWorkspaceResource
 WorkspaceLocalPath WorkspaceSkills Log SaveUIState SaveUIStateChanges ExtensionCall ProductServices ShortcodeCatalog RenderShortcode ShortcodeForm BuildShortcode
 SuggestDocumentName SuggestReply AskAssistant AssistantTasks SetupOffer SetupShown SetupAsking ReadSetupWords JudgementCalibration JudgementState JudgementSummary JudgementRecords JudgementKinds JudgementSettings JudgementModels JudgementModelPrices JudgementProviders NewestClaudeAdapter Team ChatLead SetTeamLead ClearTeamLead MakeGroupATeam SetTeamBudget TeamInstructions SetTeamInstructions RoleInstructions SetRoleInstructions
 PendingPermissions PendingTaskPermissions PendingExitConfirmation PendingPageAsks PendingExtensionReviews ProviderStates
 ChatEvents ChatStates BeginChatOpen OpenShow PostShow CloseShow StandaloneApplications OpenStandalone
 ChatHistory ChatImageInput ChatWindows HostLocale ModelPrices Notifications
 InstalledPackages OldAttachments PlanPackages PlanPersonalPackages PlanRemovePackages PlanWorkspaceExport PlanWorkspaceImport RestartToUpdate PauseAndRestart`)
	list(pageQuery, `PlanWorkspaceOperation ReadWorkspaceOperation ListWorkspaceOperations ValidateWorkspaceTemplate`)
	list(pageQuery, `InventoryWorkspaceTemplate BeginWorkspaceTemplateFileRead ReadWorkspaceTemplateFiles`)
	list(pageWork, `ConfirmWorkspaceTemplateFileRead`)
	list(pageWork, `BeginWorkspaceOperation StopWorkspaceOperation ResumeWorkspaceOperation SettleOperationItem
 AcknowledgeMention
 ApplyOrgChartAction RemoveChats RestoreRemovedChat DeleteRemovedChat EmptyChatRecycleBin
 RemoveSetAsidePrograms
 AnswerDecision DismissDecision DismissRequest ConfirmDecisionBroadcast
 AddFileAccessEntry RemoveFileAccessEntry SetFileAccessDefault AcknowledgeFileAccessLog
 SetAssistantTasks RestoreAssistantTasks NoteSetupShown ApplySetup UndoSetup OpenInstallPage OpenConnectionSite LogQueueDefault DismissJudgementWarning DismissJudgementWarnings SetJudgementSettings RunJudgementCalibration CorrectJudgement ReplySuggestionOutcome ResolveHold ForgetContextChoice AcceptSuggestion AddDraftFile AddTerminalProfile AgentCheck AgentConnect AgentRestart
 AgentSignIn AgentStop Answer AnswerTaskQuestion AnswerAppletRequest AnswerExtensionCommand AnswerPage
 AttachLocalWorkspaceSource AttachWorkspaceSource CallService SetConnection RemoveConnection OpenDraftThread ReplyDraftThread ResolveDraftThread BringInDocumentComments RetitleDraft RedrawDraftPictures BusAddToGroup BusDeleteGroup BusMarkGroupRead BusRemoveFromGroup
 BusMarkInboxRead BusDismissInbox BusMarkInboxReadThrough BusDismissInboxThrough
 BusGroupBudget BusRenameGroup BusReplyInThread BusSend BusSendToGroup BusStartGroup SetBusGroupAttentionSettings Cancel
 CancelAppletInvocationAt CancelExtensionCall CancelRestart CancelSubagent 
 ChooseAgentExecutable ChooseComputerSavePath ChooseDocumentFile
 ChooseExtensionSource ChooseImportFolder ChoosePackageBundle ChooseUploadFiles
 ChooseWorkspace ChooseWorkspaceImport ChooseWorkspaceSource ClearHistory ClearNotifications
 Connect ContinueMovedChat ContinueSessionWithProvider ContinueSessionInWorkspace DismissSwitchFailure CopySkillToMine CopyWorkspaceMount CreateWorkspace
 CreateNamedChat CreateWorkspaceFolder CreateWorkspaceFolders DeleteSession DeleteTemplate
 DetachWorkspaceSource DiscardDraft DraftKeptText DismissAppletResultAt DismissNotification DismissSteering
 EnableExtension ExportThemeFile ExportWorkspace FindPackageUpdates ForgetAppletGrant
 ForgetWorkspace HideSession ImportThemeFile ImportWorkspace InstallClaudeAdapter
 InstallExtension InstallPackages InstallPersonalPackages InvokeAppletAt
 AcceptJudgementSetup DeferJudgementSetup NoteJudgementSetupShown
 LoadFullHistory ReopenSessionWith MakeWorkspaceDirectory MarkBusInboxRead MergeIntoDraft MoveWorkspaceMount
 MoveWorkspacePin NewEmptyDraft NewSession NewSessionAt NewSessionWithProviderAt 
 OpenComputerDocument OpenComputerFile OpenDraft OpenPath OpenProviderUsage
 OpenSession OpenSessionAt OpenSessionWith OpenWaitingSession RetryWaitingSession ReloadWaitingChatState OpenSkillDraft OpenUsage OpenWorkspaceMount
 OpenWorkspaceResource ShowWorkspaceResource PickAttachments PickDraftFiles PinWorkspaceItem
 PrepareSkill PrepareChatSkill Queue RecoverSession RecoverSessionModel
 RecoverSteering RejectSuggestion RelocateWorkspaceSource RemoveChat RetryDeletingChat RemoveExtension RemoveOldAttachments
 RemoveOptionSubstitution RemovePackages RemoveTerminalProfile RemoveWorkspace
 RemoveWorkspaceMount RenameDocumentFile RenameSession RenameSkill RenameWorkspace
 RenameWorkspaceSource ResetProviderFileLimit Restart ReviseSuggestion
 SaveAppearance SaveAppletArtifactAt SaveDraft SaveDraftAs SaveDraftToComputer SaveFileToComputer SaveHistory
 SaveNotification SaveRun SaveTemplate SelectWorkspace Send SetAgentExecutable SetApprovals
 SetClaudeAPIKey SetCodexAppletApprovals SetCodexApprovals SetCodexArchiveClosed SetDefault SetDefaultForProvider
 SetDefaultProvider SetDocumentView SetExtensionCommandReview SetExtensionSpendNotice SetLogLevel SetNewWindowMode
 SetNotifyWhenNeeded SetOllamaApprovals SetOllamaFileScope SetOllamaRoundLimit SetOllamaContextCap SetPersonName SetPinned SetPinnedForProvider
 SetPromptSendKey SetInstructionsForEveryChat SetInstructionsForEveryTeamLead SetBackgroundChatLimit SetProviderFileLimit SetSessionOption SetShowThinking SetSkillField
 SetTerminalShell SetUsagePage SetWindowKindMode SetWorkspace ShowChatLog ShowSavedChatHistory ShowLogFolder SignIn
 UseClaudeAdapter UseTestedClaudeAdapter
 StartPreparedExtensionTerminal StartSkill Steer Stop StopAndSteer StopBackgroundTask
 TerminalClose TerminalStart TerminalWrite UnhideSessions UnpinWorkspaceItem Unqueue
 UpdateDraft UploadToWorkspaceFolder WriteWorkspaceMount`)
	return result
}()

// newPageBridge validates the inventory before creating any page bindings.
func newPageBridge(target any, table map[string]pageMethodClass) (*bridge.Bridge, error) {
	policy := make(map[string]bool, len(table))
	for name, class := range table {
		switch class {
		case pageQuery, pageWork:
			policy[name] = true
		case notForPage:
			policy[name] = false
		default:
			return nil, fmt.Errorf("page method %q has invalid class %d", name, class)
		}
	}
	if app, ok := target.(*App); ok && app.startupProbe() == nil {
		policy["ReportNativeStartup"] = false
	}
	if app, ok := target.(*App); ok && app.foundation == nil {
		policy["ShellState"] = false
		policy["CompleteShellStartup"] = false
	}
	if app, ok := target.(*App); ok && app.foundation != nil {
		for _, name := range strings.Fields("PreviewSessionContinuationModel ContinueSessionInWorkspace RecoverSession RecoverSessionModel PreviewSessionRecovery PreviewSessionRecoveryModel LoadFullHistory SavedConversation ShowSavedChatHistory ClearHistory") {
			if _, exists := policy[name]; exists {
				policy[name] = false
			}
		}
	}
	return bridge.NewRestricted(target, policy)
}
