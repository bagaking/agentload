import assert from 'node:assert/strict';
import { verifyCoverage, pageIdentity } from './verify_trajectory_source_store.mjs';
import { matchedRawFocus, verifyAdjacentTransportPair, sameStoreLineage, observationInputDigest } from './verify_trajectory_block_upgrade.mjs';
import { sourceStorageInputDigest, sourceStorageInputFiles } from './verify_trajectory_source_store.mjs';
import { candidateInputDigest } from './trajectory_acceptance_inputs.mjs';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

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

const run = {pid:123, endpoint:'http://127.0.0.1:8642', started_at:'2026-10-08T00:00:00.000Z',
 listener_at:'2026-10-08T00:00:01.000Z', binary_sha256:'b'.repeat(64), input_sha256:'c'.repeat(64), database_path:'/actual/store'};
const page = {coverage, revision:'revision-1', sessions:Array.from({length:20},(_,i)=>{
 const id=(i+1).toString(16).padStart(16,'0');
 return {id:`s.${id}.${'a'.repeat(16)}`,matched_count:null,matched_ids:[`e.${id}.${'a'.repeat(16)}.a.0.${'b'.repeat(16)}`]};
})};
const query = (transport,at,finished_at) => ({...run,at,finished_at,text:'research',state:'parity',transport,
 limit:20,count:false,selector:{collection:'sessions',text:'research',limit:20,count:false},result:structuredClone(page)});
const adjacent = [query('cli','2026-10-08T00:00:02.000Z','2026-10-08T00:00:02.500Z'),
 query('rpc','2026-10-08T00:00:02.501Z','2026-10-08T00:00:03.000Z')];
const identities = pair => pair.map(q=>[pageIdentity(q.result,{allowAuditPending:true}),
 matchedRawFocus({...q,raw_focus_id:q.result.sessions[0].matched_ids[0]},{liveAudit:true}),'d'.repeat(64)]);
const check = (pair,values=identities(pair)) => verifyAdjacentTransportPair(pair,run,'research',values);
check(adjacent);
assert.throws(()=>verifyAdjacentTransportPair([],run,'research',[]),/missing/);
for (const mutate of [pair=>pair[1].pid++, pair=>pair[1].state='cold',
 pair=>pair[1].selector.limit=1, pair=>pair[1].result.sessions.pop(),
 pair=>pair[1].result.revision=undefined, pair=>pair[1].finished_at='invalid',
 pair=>pair[1].at='2026-10-08T00:00:01.999Z',
 pair=>pair[1].at='2026-10-08T00:00:05.000Z']) {
 const pair=structuredClone(adjacent);mutate(pair);
 assert.throws(()=>check(pair),/instance|window|adjacently/, 'Reject incoherent observational input.');
}
const different = structuredClone(adjacent);
different[1].result.sessions[0].matched_ids[0]=different[1].result.sessions[0].matched_ids[0].replace('.a.0.','.c.0.');
assert.throws(()=>check(different),/identities or raw/);
const rawMismatch=identities(adjacent);rawMismatch[1][2]='e'.repeat(64);
assert.throws(()=>check(adjacent,rawMismatch),/identities or raw/);
console.log('Adjacent parity requires one instance, exact selectors, all 20 members/references and raw, with sealed ordered timestamps.');

const volume='53ab9af8eaa24c7d9aab8d73aba7b5a9';
assert.equal(sameStoreLineage({dev:29,ino:123},{dev:34,ino:'123'},volume,volume),true);
assert.equal(sameStoreLineage({ino:123},{ino:124},volume,volume),false);
assert.equal(sameStoreLineage({ino:123},{ino:123},volume,'a'.repeat(32)),false);
assert.equal(sameStoreLineage({ino:123},{ino:123},undefined,undefined),false);
assert.equal(sameStoreLineage({ino:123},{ino:123},'0'.repeat(32),'0'.repeat(32)),false);
assert.equal(sameStoreLineage({ino:0},{ino:0},volume,volume),false);
console.log('Cross-boot identity requires the exact nonzero volume UUID and target inode.');

const root=process.cwd(),manifest={candidate_input_sha256:candidateInputDigest(root),source_input_sha256:sourceStorageInputDigest(root),
 files:sourceStorageInputFiles.map(path=>({path,receipt:path}))};
const read=path=>readFileSync(join(root,path),'utf8');
assert.equal(observationInputDigest(root,manifest,read),manifest.source_input_sha256);
for(const mutate of [m=>m.files.pop(),m=>m.files.push(m.files[0]),m=>m.files.reverse(),
 m=>m.files[1]=m.files[0],m=>m.candidate_input_sha256='f'.repeat(64),m=>m.source_input_sha256='f'.repeat(64)]){
 const changed=structuredClone(manifest);mutate(changed);assert.throws(()=>observationInputDigest(root,changed,read),/manifest|digest/);
}
assert.throws(()=>observationInputDigest(root,manifest,path=>read(path)+(path.startsWith('docs/')?'changed':'')),/requirements/);
assert.throws(()=>observationInputDigest(root,manifest,path=>read(path)+(path.endsWith('verify_trajectory_block_upgrade.mjs')?'changed':'')),/digest/);
console.log('Observation reuse rejects changed product inputs, missing/duplicate files and unreproducible verifier baselines.');
