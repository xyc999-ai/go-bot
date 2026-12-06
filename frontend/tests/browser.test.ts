import assert from 'node:assert/strict'
import { test } from 'node:test'
import { BrowserEvents, SessionBrowserState, isBrowserActivity } from '../src/browser/store.ts'
import { groupDisplaySections, groupAssistantReplies, textMessage, type Message } from '../src/chat/transcript.ts'
const packet = (message: unknown) => ({plugin:'agent-browser',instanceId:'browser',channel:'browser',message})
const event = (event: unknown, agentSessionId='a') => packet({type:'session.event',agentSessionId,browserSession:'default',event})
const added = (agentSessionId='a') => packet({type:'session.added',agentSessionId,browserSession:'default'})
const state = (id='a') => new SessionBrowserState(id, async () => null)

test('each chat only receives its own browser; metadata and frames never create activity', () => {
 const a=state(), b=state('b'), seen: unknown[]=[]
 const events=new BrowserEvents(async()=>null)
 events.subscribe(input=>a.receive(input));events.subscribe(input=>b.receive(input))
 a.onOperation(activity=>seen.push(activity))
 events.receive(event({type:'frame',data:'aGVsbG8='}))
 assert.equal(a.get('browser/default'),undefined)
 events.receive(added()); events.receive(added('b'))
 const original=a.get('browser/default');events.receive(added());assert.equal(a.get('browser/default'),original)
 events.receive(event({type:'status',connected:true}));events.receive(event({type:'frame',data:'aGVsbG8='}))
 assert.equal(seen.length,0);assert.ok(a.get('browser/default')?.frame);assert.equal(b.get('browser/default')?.frame,undefined)
 for(const action of ['stream_status','session_info','credentials_list','unknown']) events.receive(event({type:'command',action,id:action}))
 assert.equal(seen.length,0)
 events.receive(event({type:'command',id:'one',action:'navigate',timestamp:1}))
 events.receive(event({type:'result',id:'one',action:'navigate',timestamp:2}))
 assert.equal(seen.length,2);assert.equal(a.get('browser/default')?.latestOperation?.endedAt,2)
 assert.equal(b.get('browser/default')?.latestOperation,undefined)
})
test('real command/result create records without added or initial sessions, keeping only the latest operation',()=>{
 const a=state(), seen: unknown[]=[];a.onOperation(x=>seen.push(x))
 a.receive(event({type:'result',id:'first',action:'snapshot',timestamp:1}))
 assert.equal(a.get('browser/default')?.latestOperation?.id,'first')
 a.receive(event({type:'command',id:'second',action:'click',timestamp:2}))
 a.receive(event({type:'result',id:'first',action:'snapshot',timestamp:3}))
 assert.equal(a.get('browser/default')?.latestOperation?.id,'second');assert.equal(a.get('browser/default')?.latestOperation?.endedAt,undefined)
 assert.equal(seen.length,2)
 a.receive(event({type:'result',id:'second',action:'click',timestamp:4}))
 assert.equal(a.get('browser/default')?.latestOperation?.endedAt,4)
 assert.equal('operations' in a.get('browser/default')!,false)
 a.receive(packet({type:'session.removed',agentSessionId:'a',browserSession:'default'}));assert.equal(a.get('browser/default'),undefined)
})
test('tab selection uses the owning chat and browser, and disposal removes local state',async()=>{
 const sent:unknown[]=[];const a=new SessionBrowserState('a',async input=>{sent.push(input)})
 a.receive(added());a.receive(event({type:'tabs',tabs:[{tabId:'t1',title:'First',url:'https://example.com',active:true},{tabId:'t2',title:'Other',url:'https://example.org',active:false}]}))
 await a.selectTab('browser/default','t2')
 assert.deepEqual(sent,[{instanceId:'browser',channel:'browser',message:{action:'select-tab',agentSessionId:'a',browserSession:'default',tabId:'t2'}}])
 a.receive(packet({type:'stream.closed'}));assert.equal(a.get('browser/default'),undefined)
})
test('inline browser boundaries keep one Assistant reply and preserve later content order',()=>{
 const first:Message={...textMessage('first','Before'),role:'assistant',turn:1}
 const later:Message={...textMessage('later','After'),role:'assistant',turn:1}
 const barrier=first.blocks[0].id
 const replies=groupAssistantReplies([first,later])
 assert.equal(replies.length,1)
 const sections=groupDisplaySections(replies[0].blocks,{},new Set([barrier]))
 assert.equal(sections.length,2);assert.equal(sections[0].after,barrier)
 assert.equal(sections[1].blocks[0].id,later.blocks[0].id)
 assert.equal(groupDisplaySections(replies[0].blocks,{}).length,1)
})
test('activity is classified from structured events',()=>{
 assert.ok(isBrowserActivity({type:'command',id:'x',action:'launch'}))
 assert.equal(isBrowserActivity({type:'frame',id:'x',action:'navigate'}),false)
 assert.equal(isBrowserActivity({type:'command',id:'x',action:'shellexecute',command:'agent-browser open example.com'}),false)
})

test('switching tabs or navigating clears the old page image until a new frame arrives',()=>{
 const a=state();a.receive(added());
 const tabs=(active:string)=>event({type:'tabs',tabs:[{tabId:'t1',title:'First',url:'https://example.com',active:active==='t1'},{tabId:'t2',title:'Second',url:'https://example.org',active:active==='t2'}]})
 a.receive(tabs('t1'));a.receive(event({type:'frame',data:'aGVsbG8='}));assert.ok(a.get('browser/default')?.frame)
 a.receive(tabs('t2'));assert.equal(a.get('browser/default')?.frame,undefined)
 a.receive(event({type:'frame',data:'aGVsbG8='}));a.receive(event({type:'url',url:'https://example.org/next'}));assert.equal(a.get('browser/default')?.frame,undefined)
})
