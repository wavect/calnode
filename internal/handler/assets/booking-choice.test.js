const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const crypto = require('node:crypto');
const source = fs.readFileSync(__dirname + '/booking-choice.js', 'utf8');
const offer = {lang:'de', notice_version:'example-v3', presentation_token:'a'.repeat(75),
  label:'Question', yes_label:'Yes', no_label:'No', details:'Notice', privacy_url:'https://example.invalid/', privacy_label:'Privacy'};
const field = {isConnected:true, getClientRects:()=>[{}], querySelector:()=>null};
const context = {getComputedStyle:()=>({visibility:'visible'}), crypto};
const {visibleChoice,bookingRequest} = vm.runInNewContext(source + '\n({visibleChoice,bookingRequest})',context);

test('yes, no and a visibly unanswered question are distinct from no question', () => {
  for (const [value,want] of [['yes',true],['no',false],[null,null]]) {
    const shown = {...field, querySelector:()=>value && {value}};
    const choice = visibleChoice(shown,offer,'');
    assert.equal(choice.accepted,want);
    assert.equal(choice.presentation_token,offer.presentation_token);
    for(const override of [{hidden:true},{disabled:true},{isConnected:false},
      {getClientRects:()=>[]},{checkVisibility:()=>false}]) {
      assert.equal(visibleChoice({...shown,...override},offer,''),undefined);
    }
    assert.equal(visibleChoice(shown,offer,'123'),undefined);
  }
  assert.equal(visibleChoice(field,null,''),undefined);
  assert.equal(visibleChoice(field,{notice_version:'example-v2'},''),undefined);
});

test('refetch compares meaning, preserves exact retry and rejects stale binding', async () => {
  const request = bookingRequest('',offer);
  const payload = ()=>({event_type_slug:'demo', booking_consent:visibleChoice(field,offer,'')});
  let refreshed = {...offer,presentation_token:'b'.repeat(75)};
  let calls = 0;
  context.fetch = async () => {
    calls++;
    return {ok:true,json:async()=>({booking_consent:refreshed,price_cents:0,location_type:'google_meet'})};
  };
  const initial = await request(payload(),()=>true);
  assert.equal(JSON.parse(initial.body).booking_consent.presentation_token,refreshed.presentation_token);
  assert.equal(JSON.parse(initial.body).booking_consent.accepted,null);
  assert.ok(initial.headers['Idempotency-Key']);
  assert.equal(await request(payload(),()=>true),initial);
  assert.equal(calls,1);
  const second=bookingRequest('',offer);
  await assert.rejects(second(payload(),()=>false));
  refreshed.details = 'Other notice';
  const stale = await second(payload(),()=>true);
  assert.equal('booking_consent' in JSON.parse(stale.body),false);
});
