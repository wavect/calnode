const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const crypto = require('node:crypto');
const source = fs.readFileSync(__dirname + '/booking-choice.js', 'utf8');
const offer = {lang:'de', notice_version:'example-v3', presentation_token:'a'.repeat(75),
  label:'Question', yes_label:'Yes', no_label:'No', details:'Notice', privacy_url:'https://example.invalid/', privacy_label:'Privacy'};
const element = {isConnected:true, getClientRects:()=>[{}]};
const field = {...element, querySelector:()=>element,
  querySelectorAll:()=>['yes','no'].map(value=>({...element,value,closest:()=>element}))};
const context = {getComputedStyle:()=>({visibility:'visible'}), crypto};
const {visibleChoice,bookingRequest,resetChoice,bindCheckbox} = vm.runInNewContext(source + '\n({visibleChoice,bookingRequest,resetChoice,bindCheckbox})',context);

test('yes, no and a visibly unanswered question are distinct from no question', () => {
  for (const [value,want] of [['yes',true],['no',false],[null,null]]) {
    const radios = field.querySelectorAll();
    for(const r of radios) r.checked = r.value === value;
    const shown = {...field,querySelectorAll:()=>radios};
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

test('a cleared choice or a partially hidden offer cannot become an inquiry', () => {
  const radios = field.querySelectorAll();
  const shown = {...field,querySelectorAll:()=>radios};
  radios[0].checked = true;
  resetChoice(shown);
  assert.equal(visibleChoice(shown,offer,''),undefined);
  radios[1].checked = true;
  assert.equal(visibleChoice(shown,offer,'').accepted,false);
  radios[0].hidden = true;
  assert.equal(visibleChoice(shown,offer,''),undefined);
  assert.equal(visibleChoice({...field,querySelector:()=>null},offer,''),undefined);
});

test('missing refresh keeps ordinary booking available with exact retries after 429', async () => {
  for (const response of [{ok:false,status:429},null,{ok:true,json:async()=>({
    price_cents:0,location_type:'google_meet',booking_consent:{...offer,presentation_token:[offer.presentation_token]}
  })}]) {
    const request=bookingRequest('',offer);
    const payload={event_type_slug:'demo',booking_consent:visibleChoice(field,offer,'')};
    let calls=0;
    context.fetch=async()=>{calls++;return response};
    const first=await request(payload,()=>true);
    assert.ok(first.headers['Idempotency-Key']);
    assert.equal('booking_consent' in JSON.parse(first.body),false);
    for(let i=0;i<2;i++) assert.equal(await request(payload,()=>true),first);
    assert.equal(calls,1);
  }
});

test('meeting checkbox is opt-in only, with an independently visible link', async () => {
  const o = {...offer, notice_version:'example-v4'};
  const label = {...element, contains:()=>false};
  const text = {...element, textContent:o.label};
  const link = {...element, textContent:o.privacy_label, getAttribute:()=>o.privacy_url};
  const box = {...element, type:'checkbox', checked:false, closest:()=>label};
  const nodes = {label,'label span':text,a:link,input:box};
  const events = {};
  const form = {...element,querySelector:k=>nodes[k],querySelectorAll:()=>[box],
    addEventListener:(k,fn)=>events[k]=fn};
  let name = 'Guest', email = 'guest@example.invalid';
  const read = ()=>visibleChoice(form,o,'');
  bindCheckbox(form,o,()=>[name,email]);
  const click = ()=>events.click({target:box,isTrusted:true});
  assert.equal(read().accepted,null);
  box.checked=true;
  assert.equal(read(),undefined,'restored state cannot opt in');
  events.click({target:link,isTrusted:true});
  assert.equal(read(),undefined,'privacy link is independent');
  events.click({target:box,isTrusted:false});
  assert.equal(read(),undefined,'script click');
  click();
  assert.equal(read().accepted,true);
  email='another@example.invalid';
  assert.equal(read(),undefined,'autofill without input event');
  email='guest@example.invalid';
  name='Someone else';
  assert.equal(read(),undefined,'silent name change');
  name='Guest';
  click();
  const request = bookingRequest('',o);
  const payload = {event_type_slug:'demo',booking_consent:read()};
  context.fetch=async()=>({ok:true,json:async()=>({booking_consent:o,price_cents:0,location_type:'google_meet'})});
  const first=await request(payload,()=>true);
  assert.equal(JSON.parse(first.body).booking_consent.accepted,true);
  assert.equal(await request(payload,()=>true),first);
  box.checked=false;
  assert.equal(read(),undefined,'lost check is not a blank response');
  click();
  assert.equal(read().accepted,null);
  box.checked=true;
  click();
  resetChoice(form);
  assert.equal(box.checked,false);
  assert.equal(read(),undefined);
  box.checked=true;
  assert.equal(read(),undefined,'reset invalidates the old click');
  click();
  assert.equal(read().accepted,true);
  assert.equal(visibleChoice(form,o,'123'),undefined);
  for (const [node,key,value] of [[box,'disabled',true],[box,'defaultChecked',true],[box,'indeterminate',true],
    [link,'hidden',true],[label,'contains',()=>true],[text,'textContent','changed'],[link,'getAttribute',()=>'/other'],
    [form,'querySelectorAll',()=>[box,box]],[o,'presentation_token','bad']]) {
    const old=node[key]; node[key]=value;
    assert.equal(read(),undefined,key);
    node[key]=old;
  }
});

test('inline and popup share a single optional meeting checkbox before submit', () => {
  const script=fs.readFileSync(__dirname+'/../embed.js','utf8');
  const select=(a,b)=>script.slice(script.indexOf(a),script.indexOf(b,script.indexOf(a)));
  const node=(tag,attrs={},children=[])=>({
    tag,...attrs,children,value:'',listeners:{},addEventListener(k,f){this.listeners[k]=f},
    appendChild(n){this.children.push(n)},
    querySelectorAll(k){return children.flatMap(n=>[...(n.tag===k?[n]:[]),...n.querySelectorAll(k)])},
  });
  const widget=vm.runInNewContext(source+'\n'+select('function validOffer(', 'function el(')+
    '\n({'+select('formView(slot) {','confirmView(slot) {')+'})',
    {el:node,URL,BASE:'',SVG_BACK:'',t:(_,k)=>k,shortDay:()=>'',timeLabel:()=>''});
  widget.questions=[];
  for(const lang of ['en','de','es','zh']) {
    widget.bookingLanguage=lang;
    const o={...offer,notice_version:'example-v4',lang};
    const show=(extra={})=>{
      widget.info={price_cents:0,location_type:'google_meet',booking_consent:o,...extra};
      return widget.formView({}).querySelectorAll('form')[0];
    };
    const f=show(), block=f.children.at(-3);
    assert.equal(f.children.at(-1).type,'submit');
    assert.equal(block.class,'recording-opt');
    assert.equal(typeof block.listeners.click,'function');
    assert.equal(block.children.length,2);
    assert.equal(block.children[0].tag,'label');
    assert.equal(block.children[1].href,o.privacy_url);
    assert.equal(block.children[1].text,o.privacy_label);
    const [box,label]=block.children[0].children;
    assert.equal(label.text,o.label);
    assert.equal(box.type,'checkbox');
    assert.equal(box.checked,false);
    assert.ok(!box.required && !box.name && !box.listeners.click);
    box.checked=true;
    f.querySelectorAll('input').find(n=>n.type==='email').listeners.input();
    assert.equal(box.checked,false);
    for(const override of [{price_cents:1},{location_type:'phone'},{booking_consent:null},
      {booking_consent:{...o,presentation_token:'bad'}},{booking_consent:{...o,lang:'it'}}]){
      assert.equal(show(override).querySelectorAll('input').filter(i=>i.type==='checkbox').length,0);
    }
  }
});
