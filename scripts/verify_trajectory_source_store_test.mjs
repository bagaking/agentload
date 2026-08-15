import assert from 'node:assert/strict';
import { verifyCoverage, pageIdentity } from './verify_trajectory_source_store.mjs';
import { matchedRawFocus } from './verify_trajectory_block_upgrade.mjs';

const coverage = { complete: false, gaps: ['protocol_role_unavailable'], index: {
  known_sources: 2, decoded_sources: 2, searchable_sources: 2,
  decoded_events: 8, searchable_events: 8,
}};
const before = structuredClone(coverage);
verifyCoverage(coverage);
assert.deepEqual(coverage, before, 'Native uncertainty must remain visible.');
for (const gap of ['index_pending', 'index_unavailable', 'search_index_unavailable',
  'source_unreadable:a', 'source_changed_during_query', 'storage_low',
  'discovery_incomplete', 'query_cancelled', 'source_audit_pending']) {
  assert.throws(() => verifyCoverage({ ...coverage, gaps: [...coverage.gaps, gap] }),
    /incomplete/, `Accepted operational failure ${gap}`);
}
verifyCoverage({ ...coverage, gaps: ['protocol_role_unavailable', 'source_audit_pending'] },
  { allowAuditPending: true });
assert.throws(() => verifyCoverage({ ...coverage,
  index: { ...coverage.index, decoded_sources: 1 } }), /incomplete/);
assert.throws(() => verifyCoverage({ ...coverage,
  index: { ...coverage.index, searchable_events: 7 } }), /incomplete/);
console.log('Coverage preserves native role uncertainty and rejects operational gaps.');

const session = digit => ({ id: `s.${digit.repeat(16)}.${'a'.repeat(16)}`, matched_count: null,
  matched_ids: [`e.${digit.repeat(16)}.${'a'.repeat(16)}.a.0.${'b'.repeat(16)}`] });
const a = { sessions: [session('1'), session('2')], coverage };
const b = { ...a, sessions: [...a.sessions].reverse() };
assert.deepEqual(pageIdentity(a, { allowAuditPending: true }),
  pageIdentity(b, { allowAuditPending: true }), 'Live recency order does not change members.');
assert.notDeepEqual(pageIdentity(a), pageIdentity(b), 'Static order remains exact.');
assert.deepEqual(b.sessions.map(s => s.id), [session('2').id, session('1').id], 'Do not reorder the public page.');
assert.notDeepEqual(pageIdentity(a, { allowAuditPending: true }),
  pageIdentity({ ...a, sessions: [session('1'), session('3')] }, { allowAuditPending: true }));
const changed = structuredClone(a);
changed.sessions[0].matched_ids[0] = changed.sessions[0].matched_ids[0].replace('.a.0.', '.c.0.');
assert.notDeepEqual(pageIdentity(a, { allowAuditPending: true }),
  pageIdentity(changed, { allowAuditPending: true }), 'Per-session references remain exact.');
assert.throws(() => pageIdentity({ ...a, sessions: [session('1'), session('1')] },
  { allowAuditPending: true }), /duplicated/);
console.log('Live transport identity comparison tolerates recency only, not member/reference changes.');

const focus = a.sessions[0].matched_ids[0];
assert.equal(matchedRawFocus({ result: b, raw_focus_id: focus }, { liveAudit: true }), focus);
assert.throws(() => matchedRawFocus({ result: b, raw_focus_id: b.sessions[0].matched_ids[0] },
  { liveAudit: true }), /canonical/, 'Reject an arbitrary in-page raw focus.');
assert.throws(() => matchedRawFocus({ result: b, raw_focus_id: session('3').matched_ids[0] },
  { liveAudit: true }), /canonical/, 'Reject an out-of-page raw focus.');
assert.throws(() => matchedRawFocus({ result: b }, { liveAudit: true }), /canonical/);
assert.equal(matchedRawFocus({ result: b }), b.sessions[0].matched_ids[0]);
assert.throws(() => matchedRawFocus({ result: b, raw_focus_id: focus }), /canonical/);
assert.deepEqual(b.sessions.map(s => s.id), [session('2').id, session('1').id]);
console.log('Raw verification derives its own canonical focus and preserves legacy page order.');
