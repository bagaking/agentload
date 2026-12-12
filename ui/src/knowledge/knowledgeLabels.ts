import { formatCopy } from "../lib/format";

const labels: Record<string, string> = {
  observation: "knowledgeObservation", candidate: "knowledgeCandidate", verification: "knowledgeVerificationRecord", counterexample: "knowledgeCounterexample",
  active: "knowledgeActive", withdrawn: "knowledgeWithdrawn", valid: "knowledgeValid", stale: "knowledgeStale", missing: "knowledgeMissing", unavailable: "knowledgeUnavailable",
  unknown: "knowledgeUnknown", partial: "knowledgePartial", complete: "knowledgeComplete", recorded: "knowledgeRecorded", resolved: "knowledgeResolved", ambiguous: "knowledgeAmbiguous", coverage_incomplete: "knowledgePartial", missing_evidence: "knowledgeMissingEvidence", unsupported: "knowledgeUnsupported",
  archive: "knowledgeArchive", actual_input: "knowledgeActualInput", workspace: "knowledgeWorkspace", query_window: "knowledgeQueryWindow",
  archive_record: "knowledgeArchive", input_included: "knowledgeInputIncluded", workspace_reference: "knowledgeWorkspace", retrieval_window: "knowledgeQueryWindow",
  summary: "knowledgeSummary", compaction: "knowledgeCompaction", text: "knowledgeText", reasoning: "knowledgeReasoning", tool_call: "knowledgeToolCall", tool_result: "knowledgeToolResult", session: "knowledgeKindSession", context: "knowledgeContext",
  user: "knowledgeRoleUser", assistant: "knowledgeRoleAssistant", tool: "knowledgeKindTool", system: "knowledgeRoleSystem", human: "knowledgeActorHuman", agent: "knowledgeActorAgent",
  mention: "knowledgeMention", called: "knowledgeCalled", requested_read: "knowledgeRequestedRead", read: "knowledgeRead", requested_load: "knowledgeRequestedLoad", loaded: "knowledgeLoaded",
  skill: "knowledgeKindSkill", path: "knowledgePath", term: "knowledgeTerm", version: "knowledgeVersion", source: "knowledgeSource",
  waiting_permission: "knowledgeWaitingPermission", waiting_input: "knowledgeWaitingInput", stuck_candidate: "knowledgeStuckCandidate", question_hint: "knowledgeQuestionHint", open_observed: "knowledgeOpenObserved", closed_observed: "knowledgeClosedObserved", aborted_observed: "knowledgeAbortedObserved", observed: "knowledgeObserved", hint: "knowledgeHint",
  parent: "knowledgeParent", reply: "knowledgeReply", delegation: "knowledgeDelegation", handoff: "knowledgeHandoff", sent: "knowledgeSent", delivered: "knowledgeDelivered", input_inclusion: "knowledgeInputIncluded", branch_parent: "knowledgeBranchParent", resume: "knowledgeResume",
  error: "wbOutcomeError", not_error: "wbOutcomeOk",
  verification_of: "knowledgeVerificationOf", counterexample_to: "knowledgeCounterexampleTo", annotation: "knowledgeAuthored", deterministic: "knowledgeDerived", unproven: "knowledgeUnproven", unprovided: "knowledgeUnprovided",
};

export function evidenceLabel(value: string, t: (key: string) => string): string {
  return labels[value] ? t(labels[value]) : value;
}

const omissions: Record<string, string> = {
  text_truncated: "wbOmitTextTruncated", arguments_omitted: "wbOmitArguments", pair_not_observed: "wbOmitPair",
  content_omitted_for_budget: "wbOmitBudget", raw_record_size_limit: "wbOmitRawSize",
  usage_models_omitted: "wbOmitUsageModels", usage_models_omitted_for_budget: "wbOmitUsageModels", usage_omitted_for_size: "wbOmitUsage",
  entities_in_entity_view: "wbOmitEntities", context_in_context_view: "wbOmitContext", workspace_in_context_view: "wbOmitContext",
  attention_in_attention_view: "wbOmitAttention", native_evidence_in_raw_view: "wbOmitNativeEvidence", additional_omissions: "wbOmitMore",
  cursor_timestamp_unavailable: "wbOmitStepTime", grok_timestamp_unavailable: "wbOmitStepTime", cursor_timestamp_minute_precision: "wbOmitMinuteTime",
  cursor_call_id_unavailable: "wbOmitCallId", grok_call_id_unavailable: "wbOmitCallId",
};
const fieldTooLong = "_omitted_for_size";

export function omissionLabel(value: string, t: (key: string) => string): string {
  if (omissions[value]) return t(omissions[value]);
  if (value.endsWith(fieldTooLong)) return formatCopy(t("wbOmitFieldSize"), { field: value.slice(0, -fieldTooLong.length) });
  return value;
}
