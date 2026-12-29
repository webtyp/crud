# Tests

> The branch «encoding the answer fails» (the last `ctx.Encode` of each handler) cannot be reached through the loopback; it remains uncovered.

| Test | Rule |
|---|---|
| [TestCrudImportsNoUI](../tests/no_ui_test.go) | crud package never imports webtyp/dom or webtyp/view |
| [TestCap](../tests/read_test.go) | Cap bounds input limit to 1..MaxPage |
| [TestReadArgs_RoundTrip](../tests/read_test.go) | ReadArgs travels wire both ways unchanged |
| [TestReadArgs_EncodesOnlySetFields](../tests/read_test.go) | ReadArgs encodes only fields explicitly set |
| [TestRead_FilterDecodedAndValidated](../tests/filter_test.go) | Typed read filter decoded and validated against schema |
| [TestRead_FilterInvalidIs400](../tests/filter_test.go) | Invalid typed read filter returns 400 ErrInvalid |
| [TestMount_FilterWithTenantFails](../tests/client_tenant_test.go) | A read filter with tenant_id fails to mount: the tenant is never the caller's (audit A6) |
| [TestRead_NilFilter](../tests/filter_test.go) | Module with nil newFilter receives nil filter in read callback |
| [TestRead_NilListIsRefused](../tests/filter_test.go) | A read that answers nil instead of a list is refused (ErrNoList), an unwritten rule never looks like an empty list |
| [TestStoredEntity_NothingAllowedFailsMount](../tests/stored_entity_test.go) | model with `Allow() == 0` → `crud.Mount` returns `ErrNothingAllowed` |
| [TestStoredEntity_NotAllowedActionDoesNotExist](../tests/stored_entity_test.go) | `Allow: Create|Read` → unmounted action cannot be reached |
| [TestStoredEntity_HookWithoutActionFailsMount](../tests/stored_entity_test.go) | hook provided for action not declared in Allow fails mount |
| [TestStoredEntity_CreateSetsIDAndStamps](../tests/stored_entity_test.go) | create without id → stored row has id, `created_at == updated_at > 0` |
| [TestStoredEntity_BatchOnNonTransactionalStoreRejected](../tests/stored_entity_test.go) | a Store without `Atomic`; create 2 records → `ErrBatchNotAtomic`; 1 record → stored |
| [TestStoredEntity_CreateBatchIsAtomic](../tests/stored_entity_test.go) | 2 records, hook fails on the 2nd → 0 rows stored |
| [TestStoredEntity_UpdateOnlyListedFields](../tests/stored_entity_test.go) | update fields `["name"]` → stored updated fields |
| [TestStoredEntity_UpdateMissingIsNotFound](../tests/stored_entity_test.go) | update id "nope" → error kind `model.ErrorNotFound` |
| [TestStoredEntity_UpdateHookSeesOldAndNext](../tests/stored_entity_test.go) | hook rejects when `old.name == "locked"` → row unchanged |
| [TestStoredEntity_SearchDefaultUsesTextSearch](../tests/stored_entity_test.go) | the default search reads the row's text_search |
| [TestStoredEntity_SearchReceivesTheFilterAsAnEntityRecord](../tests/stored_entity_test.go) | the `Search` rule gets a record of the entity with only the fields the caller sent (the entity is its own filter) |
| [TestStoredEntity_FilterNeedsNoRequiredField](../tests/stored_entity_test.go) | an empty or partial filter is valid even when the entity has a required key or a NotNull field |
| [TestStoredEntity_SearchRunsWithoutText](../tests/stored_entity_test.go) | the `Search` rule runs on every read, with `text == ""` when none was sent |
| [TestStoredEntity_ReadByIDFollowsTheReadRule](../tests/stored_entity_test.go) | reading by id answers only a record the Read rule would list; the rule gets the stored record as its filter |
| [TestStoredEntity_SearchHookOrIsRejected](../tests/stored_entity_test.go) | `Search` returns `storage.Or(storage.Eq(...))` → `ErrOrCondition` |
| [TestStoredEntity_CompositeKeyRoundTrip](../tests/stored_entity_test.go) | composite key round trips properly |
| [TestStoredEntity_CompositeKeyPartRequired](../tests/stored_entity_test.go) | composite key parts are required |
| [TestStoredEntity_KeyWithSeparatorRejected](../tests/stored_entity_test.go) | key with separator is rejected |
| [TestStoredEntity_CompositeKeyWithInt](../tests/stored_entity_test.go) | composite key with integer value |
| [TestStoredEntity_PublicCreateWithoutSession](../tests/stored_entity_test.go) | mount operation handles public creation |
| [TestStoredEntity_ServerOnlyRejected](../tests/stored_entity_test.go) | a server-only field sent by the caller is rejected, naming that field |
| [TestMemStore](../tests/conformance_test.go) | in-memory store conforms to crud.Store and crud.Transactional contracts |
| [TestMount_DomainWithoutHookIsOutOfDate](../tests/mount_check_test.go) | AddMyBusinessRule without hook declared returns out of date error |
| [TestMount_HookWithoutDomainIsOutOfDate](../tests/mount_check_test.go) | HaveNoBusinessRule with hook declared returns out of date error |
| [TestMount_SearchHookFollowsReadRule](../tests/mount_check_test.go) | Search hook must match Read rule declaration |
| [TestMount_AllowedActionWithoutRuleIsRefused](../tests/mount_check_test.go) | allowed action without explicit rule mode is refused |
| [TestMount_HandlerListedButNotMounted](../tests/mount_check_test.go) | entity declared in Definition but unmounted is refused |
| [TestMount_MountedButNotListed](../tests/mount_check_test.go) | mounted entity missing from Definition is refused |
| [TestMount_DefinitionNameMustMatchModelName](../tests/mount_check_test.go) | module definition name must match ModelName |
| [TestMount_InternalHandlerIsNotMounted](../tests/mount_check_test.go) | internal entity with Allow == 0 does not require mounting |
| [TestMount_ConsistentModuleMounts](../tests/mount_check_test.go) | consistent module mounts operations successfully |
| [TestOperation_StoredEntityMountsOneOperationPerAllowedAction](../tests/op_test.go) | mounts exactly one operation per allowed action |
| [TestOperation_WireReadMountsItsOwnOperation](../tests/op_test.go) | wire read mounts qualified router.Operation |
| [TestOperation_ModuleIsPartOfTheIdentity](../tests/op_test.go) | module name isolates entities across modules |
| [TestOperation_UnknownOperationIsAnError](../tests/op_test.go) | unmounted operation invocation returns error |
| [TestWrite_AnnounceIsPublishedAfterCommit](../tests/write_flow_test.go) | event published only after transaction commit |
| [TestWrite_SilentStoresWithoutPublishing](../tests/write_flow_test.go) | ApplyWithoutPublishing stores row without publishing |
| [TestWrite_StandardAlwaysAnnounces](../tests/write_flow_test.go) | HaveNoBusinessRule action always announces event |
| [TestWrite_RuleErrorPublishesNothing](../tests/write_flow_test.go) | rule error rolls back transaction and publishes nothing |
| [TestWrite_ZeroResultIsRefused](../tests/write_flow_test.go) | zero RuleAnswer is rejected with ErrNoAnswer |
| [TestWrite_BatchRollbackPublishesNothing](../tests/write_flow_test.go) | failed batch rolls back and publishes nothing |
| [TestWrite_UpdateEventCarriesFieldsAndEachID](../tests/write_flow_test.go) | update event carries distinct record copy and touched fields |
| [TestWrite_UpdateSilentForOneID](../tests/write_flow_test.go) | individual record can suppress publishing in batch update |
| [TestWrite_DeleteEventCarriesStoredRow](../tests/write_flow_test.go) | delete event carries copy of stored record before deletion |
| [TestWrite_NoPublisherIsFine](../tests/write_flow_test.go) | write succeeds when events.Publisher is nil |
| [TestWrite_ReadNeverPublishes](../tests/write_flow_test.go) | read operations never publish events |
| [TestTopic_Shape](../tests/write_flow_test.go) | Topic formats module.entity.created/updated/deleted |
| [TestChange_EncodesRecordAndFields](../tests/write_flow_test.go) | Change encodes record object and fields array |
| [TestConcurrent_MixedRequestsShareNoState](../tests/concurrency_test.go) | Concurrent MixedRequestsShareNoState |
| [TestWrite_UnreadableBodyIsRefused](../tests/write_edges_test.go) | Write UnreadableBodyIsRefused |
| [TestWrite_CreateTwiceWithTheSameIDDoesNotDuplicate](../tests/write_edges_test.go) | Write CreateTwiceWithTheSameIDDoesNotDuplicate |
| [TestWrite_CompositeKeyEmptyIsRequired](../tests/write_edges_test.go) | Write CompositeKeyEmptyIsRequired |
| [TestWrite_StoreFailureRollsBackAndPublishesNothing](../tests/write_edges_test.go) | Write StoreFailureRollsBackAndPublishesNothing |
| [TestWrite_UpdateIDsAreValidated](../tests/write_edges_test.go) | Write UpdateIDsAreValidated |
| [TestWrite_DeleteIDsAreValidated](../tests/write_edges_test.go) | Write DeleteIDsAreValidated |
| [TestWrite_UpdateFieldsAreValidated](../tests/write_edges_test.go) | Write UpdateFieldsAreValidated |
| [TestWrite_BatchOnNonTransactionalStoreRejectedForUpdateAndDelete](../tests/write_edges_test.go) | Write BatchOnNonTransactionalStoreRejectedForUpdateAndDelete |
| [TestWrite_IDWithSeparatorIsRejectedOnUpdateAndDelete](../tests/write_edges_test.go) | Write IDWithSeparatorIsRejectedOnUpdateAndDelete |
| [TestWrite_ZeroAnswerIsRefusedOnUpdateAndDelete](../tests/write_edges_test.go) | Write ZeroAnswerIsRefusedOnUpdateAndDelete |
| [TestWrite_DeleteMissingIsNotFound](../tests/write_edges_test.go) | Write DeleteMissingIsNotFound |
| [TestWrite_OneRecordWithoutRuleOpensNoTransaction](../tests/write_edges_test.go) | Write OneRecordWithoutRuleOpensNoTransaction |
| [TestWrite_OneRecordWithRuleOpensOneTransaction](../tests/write_edges_test.go) | Write OneRecordWithRuleOpensOneTransaction |
| [TestWrite_BatchOpensOneTransaction](../tests/write_edges_test.go) | Write BatchOpensOneTransaction |
| [TestWrite_SimpleWriteFailureLeavesNothing](../tests/write_edges_test.go) | Write SimpleWriteFailureLeavesNothing |
| [TestRevision_CreateStartsAtOne](../tests/revision_test.go) | Revision CreateStartsAtOne |
| [TestRevision_UpdateBumpsTheRevision](../tests/revision_test.go) | Revision UpdateBumpsTheRevision |
| [TestRevision_StaleUpdateIsAConflict](../tests/revision_test.go) | Revision StaleUpdateIsAConflict |
| [TestRevision_UpdateWithoutRevisionIsRefused](../tests/revision_test.go) | Revision UpdateWithoutRevisionIsRefused |
| [TestRevision_ClientCannotWriteTheRevision](../tests/revision_test.go) | Revision ClientCannotWriteTheRevision |
| [TestRevision_StoreWithoutConditionalUpdateFailsMount](../tests/revision_test.go) | Revision StoreWithoutConditionalUpdateFailsMount |
| [TestWrite_DuplicateKeyIsAlreadyExists](../tests/revision_test.go) | Write DuplicateKeyIsAlreadyExists |
| [TestExternalCalls_AtomicWithTransaction](../tests/external_calls_test.go) | row and queued call written in single transaction, rollback clears both |
| [TestExternalCalls_RetryInBackground](../tests/external_calls_test.go) | RetryInBackground retries with backoff and finishes done or failed |
| [TestExternalCalls_WaitForReply](../tests/external_calls_test.go) | WaitForReply answered in time updates fields; an error or timeout fails without retry, keeps the write and answers the caller the error (its kind, ErrCallTimedOut 503, or a generic 500) |
| [TestExternalCalls_WaitForReplyErrorReachesTheUpdateCaller](../tests/external_calls_test.go) | an update whose WaitForReply call fails answers the error instead of 204 and keeps the update |
| [TestExternalCalls_WaitForConfirmation](../tests/external_calls_test.go) | WaitForConfirmation stays queued until ConfirmCall or RejectCall |
| [TestExternalCalls_IdempotencyKey](../tests/external_calls_test.go) | idempotency key is stable queued call ID across attempts |
| [TestExternalCalls_DefaultQueue](../tests/external_calls_test.go) | SetDefaultQueue configures the queue used by Mount and Loopback |
| [TestTextSearch_IgnoresAccentsAndCase](../tests/text_search_test.go) | «LUCIA» finds «Lucía Pérez». |
| [TestTextSearch_EveryWordMustAppear](../tests/text_search_test.go) | Every typed word must appear in the row. |
| [TestTextSearch_RuleAddsConditionsNeverReplacesText](../tests/text_search_test.go) | A Search rule adds conditions; the text search still applies. |
| [TestTextSearch_ListsOnlyAfterSearchReturnsNothingWithoutText](../tests/text_search_test.go) | A ListsOnlyAfterSearch entity lists nothing without text. |
| [TestTextSearch_ListsOnlyAfterSearchNeedsATextField](../tests/text_search_test.go) | Mounting such an entity without a text-search field fails. |
| [TestCreate_ATableWithOneRecordPerTenantRefusesASecond](../tests/one_record_test.go) | A table declared OneRecordPerTenant takes its first record and refuses a second (ErrOneRecordOnly). |
| [TestRecordOwner_HiddenFieldsOmittedForSeesOwnRecords](../tests/record_owner_test.go) | HiddenFromRecordOwner fields are omitted on read and rejected on write for SeesOwnRecords. |
| [TestRecordOwner_LoopbackActingAsUsePassesUseAndOwnedIDs](../tests/record_owner_test.go) | LoopbackActingAsUse passes UserID, Use and OwnedRecordIDs to operations. |
| [TestRecordOwner_DefaultUseResolverFillsCurrentUserPerModule](../tests/record_owner_test.go) | SetDefaultUseResolver fills CurrentUser.Use per module when the context does not already carry one, and UseOf answers the same outside an operation. |
| [TestWrite_RejectedInputIsASecurityEvent](../tests/rejected_write_test.go) | a write that breaks the declared shape is refused and reported as input_validation_fail with who and the entity |
| [TestFile_CreateStoresKeyTypeAndSize](../tests/file_upload_test.go) | a PNG body with `?name=Clinic` stores the record with a server key ending `.png`, `logo_type` = `image/png`, `logo_size` = 100, and the bytes in the files store |
| [TestFile_LoopbackSendFileStoresTheFile](../tests/file_upload_test.go) | the loopback uploads as rpc does: fields in the query, file in the body |
| [TestFile_LoopbackFetchFileReturnsTheBytes](../tests/file_upload_test.go) | the loopback downloads, through the file operation, the bytes and type it uploaded |
| [TestFile_ServerGivesTheIdWhenNoneIsSent](../tests/file_upload_test.go) | a file sent without an id is stored under an id the server mints, returned in the answer |
| [TestFile_ClientCannotChooseTheKey](../tests/file_upload_test.go) | a `logo=../other.png` in the query is overwritten by the key the server mints |
| [TestFile_RejectsWrongType](../tests/file_upload_test.go) | PDF bytes to an image field → 400 `ErrFileRejected`, nothing stored |
| [TestFile_RejectsTooLarge](../tests/file_upload_test.go) | 2000 bytes to a 1024-byte field → 400 `ErrFileTooLarge` |
| [TestFile_NoOrphanWhenRuleFails](../tests/file_upload_test.go) | the Create rule refuses → the file written for it is removed |
| [TestFile_RetriedCreateKeepsTheFirstFile](../tests/file_upload_test.go) | a second Create with the same id answers the stored record (a retry, like any Create); the first file stays, no second file is written |
| [TestFile_DownloadReturnsBytesWithNosniff](../tests/file_upload_test.go) | download answers the same bytes with `Content-Type: image/png`, `X-Content-Type-Options: nosniff`, `Content-Disposition: inline` |
| [TestFile_DownloadUnknownRecordIsNotFound](../tests/file_upload_test.go) | download of an id that does not exist → 404 |
| [TestFile_DownloadFollowsTheReadRule](../tests/file_upload_test.go) | a file whose record the Read rule hides answers 404; one it lists is served |
| [TestFile_DeleteRemovesBytes](../tests/file_upload_test.go) | deleting the record removes its file after the commit |
| [TestMount_FileEntityNeedsStore](../tests/file_upload_test.go) | an entity with a file field and no `Files` fails to mount with `ErrNoFileStore` |
| [TestMount_TwoFileFieldsRefused](../tests/file_upload_test.go) | a second file field fails to mount with `ErrTwoFileFields` |
| [TestVersionsKeepEveryChange](../tests/versions_test.go) | consecutive unkeyed updates fold into one version (D18) |
| [TestLaterWrittenWinsPerField](../tests/versions_test.go) | later written wins per field; older edit is kept in history as late (D23) |
| [TestDifferentFieldsBothApply](../tests/versions_test.go) | concurrent updates to different fields both apply regardless of arrival order (D23) |
| [TestFutureKeyIsAdjusted](../tests/versions_test.go) | future Idempotency-Key is clamped to received_at with adjusted=true (D25) |
| [TestVersionsRefuseRevision](../tests/versions_test.go) | versioned table with a revision field is refused at mount (D23) |
| [TestVersionsNeedKeep](../tests/versions_test.go) | versioned table with KeepVersions <= 0 is refused at mount (D24) |
| [TestPurgeKeepsTheRow](../tests/versions_test.go) | PurgeVersions deletes expired versions and keeps the current row (D24) |
| [TestMigrate_CreatesRecordVersion](../tests/migrate_test.go) | Migrate creates record_version |
