//go:build bridgebrowser

package bridge

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type hostEpochTarget struct {
	name    string
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (h *hostEpochTarget) Snapshot() map[string]string {
	return map[string]string{"host": h.name, "stateEpoch": "1"}
}

func (h *hostEpochTarget) Hold(ctx context.Context) string {
	h.once.Do(func() { close(h.started) })
	select {
	case <-h.release:
		return "old response"
	case <-ctx.Done():
		return "cancelled response"
	}
}

func closeEpochSubscribers(b *Bridge) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for ch := range b.subs {
		delete(b.subs, ch)
		close(ch)
	}
}

// The generated client is checked before navigation, then a real external
// browser survives host replacement. Old reducers must receive no replacement
// event, and pending RPCs must reject before old responses can be applied.
func TestBridgeSurvivingPageRejectsReplacementHost(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal("node is required for the external bridge regression:", err)
	}
	oldTarget := &hostEpochTarget{name: "old", started: make(chan struct{}), release: make(chan struct{})}
	old, next := New(oldTarget), New(&hostEpochTarget{name: "replacement"})
	var active atomic.Pointer[Bridge]
	active.Store(old)
	var release sync.Once
	defer release.Do(func() { close(oldTarget.release) })
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, `<!doctype html><html><body><script src="/bridge/app.js"></script><script>
window.seen=[];window.results=[];window.rejections=[];
window.previousAudit=JSON.parse(sessionStorage.getItem('hostAudit')||'null');
addEventListener('pagehide',()=>sessionStorage.setItem('hostAudit',JSON.stringify({seen,results,rejections})));
runtime.EventsOn('probe',value=>seen.push(value));
runtime.EventsOn('dinah:resync',()=>seen.push('resync'));
go.main.App.Snapshot().then(value=>window.snapshot=value);
</script></body></html>`)
		case "/control/same":
			closeEpochSubscribers(old)
			old.Emit("probe", "same-host")
		case "/control/ready":
			old.mu.Lock()
			fmt.Fprint(w, len(old.subs))
			old.mu.Unlock()
		case "/control/start":
			old.Emit("probe", "first-host")
		case "/control/resync":
			old.Emit(ResyncEvent, nil)
		case "/control/started":
			select {
			case <-oldTarget.started:
				fmt.Fprint(w, "started")
			default:
				fmt.Fprint(w, "waiting")
			}
		case "/control/replace":
			active.Store(next)
			closeEpochSubscribers(old)
			next.Emit("probe", "replacement-host")
		case "/control/release":
			release.Do(func() { close(oldTarget.release) })
		default:
			active.Load().Handler("/bridge").ServeHTTP(w, r)
		}
	}))
	defer server.Close()
	defer closeEpochSubscribers(next)
	defer closeEpochSubscribers(old)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, "-e", bridgeReplacementBrowser, server.URL)
	output, err := cmd.CombinedOutput()
	t.Log(string(output))
	if err != nil {
		t.Fatalf("external bridge replacement regression: %v", err)
	}
}

const bridgeReplacementBrowser = `
const assert=require('node:assert/strict');
const vm=require('node:vm');
const {chromium}=require('playwright-core');
(async()=>{
 const origin=process.argv[1];
 const script=await fetch(origin+'/bridge/app.js').then(r=>r.text());
 const epoch=JSON.parse(script.match(/serverEpoch = ("[^"]+")/)[1]);
 let source,releaseCall,reloads=0,closed=false;
 const sandbox={console,fetch:()=>new Promise(resolve=>{releaseCall=resolve;}),EventSource:class{constructor(){source=this;}close(){closed=true;}}};
 sandbox.window=sandbox;sandbox.location={reload(){reloads++;}};
 vm.runInNewContext(script,sandbox);
 const seen=[],results=[],rejections=[];
 sandbox.runtime.EventsOn('probe',value=>seen.push(value));
 source.onmessage({lastEventId:epoch+'.1',data:JSON.stringify({name:'probe',data:'same-host'})});
 const pending=sandbox.go.main.App.Snapshot().then(value=>results.push(value),error=>rejections.push(String(error)));
 source.onmessage({lastEventId:'replacement-host.1',data:JSON.stringify({name:'probe',data:'new-host'})});
 await pending;
 assert.equal(closed,true);assert.equal(reloads,1);assert.equal(rejections.length,1);assert.deepEqual(results,[]);assert.deepEqual(seen,['same-host']);
 releaseCall({ok:true,json:async()=>({result:'delayed old response'})});
 await new Promise(resolve=>setImmediate(resolve));
 sandbox.runtime.EventsEmit('probe','late local event');
 source.onmessage({lastEventId:'replacement-host.2',data:JSON.stringify({name:'probe',data:'later-host-event'})});
 await sandbox.go.main.App.Snapshot().then(value=>results.push(value),error=>rejections.push(String(error)));
 assert.deepEqual(results,[]);assert.deepEqual(seen,['same-host']);assert.equal(rejections.length,2);assert.equal(reloads,1);
 console.log('PASS actual generated client immediately excludes pending/late responses and all dispatch before reload');
 const browser=await chromium.launch({executablePath:'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe',headless:true});
 try {
  const page=await browser.newPage();
  page.setDefaultTimeout(10000);
  const errors=[];page.on('pageerror',e=>errors.push(String(e)));
  await page.goto(origin+'/');
  await page.waitForFunction(()=>window.snapshot?.host==='old');
  await page.waitForFunction(async()=>await fetch('/control/ready').then(r=>r.text())==='1');
  await fetch(origin+'/control/start');
  await page.waitForFunction(()=>seen.includes('first-host'));
  await fetch(origin+'/control/same');
  await page.waitForFunction(()=>seen.includes('same-host'));
  await fetch(origin+'/control/resync');
  await page.waitForFunction(()=>seen.includes('resync'));
  console.log('PASS same-host reconnect and resync preserve the document');
  await page.evaluate(()=>{go.main.App.Hold().then(v=>results.push(v),e=>rejections.push(String(e)));});
  await page.waitForFunction(async()=>await fetch('/control/started').then(r=>r.text())==='started');
  await fetch(origin+'/control/replace');
  await page.waitForFunction(()=>window.snapshot?.host==='replacement');
  const audit=await page.evaluate(()=>previousAudit);
  assert.deepEqual(audit.seen,['first-host','same-host','resync']);
  assert.deepEqual(audit.results,[]);assert.equal(audit.rejections.length,1);assert.match(audit.rejections[0],/host changed/);
  console.log('PASS surviving browser reloads before replacement events reach its old reducers');
  await fetch(origin+'/control/release');
  assert.equal(await page.evaluate(()=>snapshot.stateEpoch),'1');
  assert.deepEqual(await page.evaluate(()=>seen),[]);
  assert.deepEqual(errors,[]);
  console.log('PASS a fresh replacement document accepts reset owner epochs with no old reducer state');
 } finally {await browser.close();}
})().catch(error=>{console.error(error);process.exitCode=1;});
`
