const path = require('path');
const { pathToFileURL } = require('url');
const e2e = path.resolve(__dirname, '../../../cmd/dinah-desktop/frontend/e2e');
const { chromium } = require(path.join(e2e, 'node_modules/playwright-core'));
const { acquire } = require(path.join(e2e, 'lib/browser-lock'));
const fs = require('fs');
const out = path.join(require('os').tmpdir(), 'file-search-mockup'); fs.mkdirSync(out,{recursive:true});
(async()=>{
 const release=await acquire(); let browser;
 try {
 browser=await chromium.launch({executablePath:'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe',headless:true});
 const p=await browser.newPage({viewport:{width:1280,height:950}}); const errors=[];p.on('pageerror',e=>errors.push(String(e)));
 const results=[];function ok(name,pass){results.push({name,pass:!!pass});if(!pass)throw Error(name);}
 await p.goto(pathToFileURL(path.join(__dirname, 'index.html')).href);
 await p.locator('#go-to[open]').waitFor();
 ok('all workspaces shows clashing plan names',await p.locator('#go-to-list .result-title').filter({hasText:'plan.md'}).count()===3);
 ok('result rows do not expose absolute roots',!(await p.locator('#go-to-list').innerText()).includes('C:/Examples'));
 ok('source folders distinguish equal workspace names',(await p.locator('#go-to-list').innerText()).includes('Archive folder'));
 await p.screenshot({path:out+'/names-light.png',fullPage:true});
 await p.locator('#go-to-filter').fill('release/plan');
 ok('relative paths are searchable',await p.locator('#go-to-list tr').count()===1);
 await p.locator('#go-to-list button').filter({hasText:'Open in Workspace'}).click();
 ok('closed workspace opens with no chat request',(await p.locator('#preview-status').innerText()).includes('No chat was started'));
 await p.locator('#return').click();await p.locator('#go-to-filter').fill('');
 await p.locator('#scope').selectOption('current');ok('current workspace excludes other workspaces',await p.locator('#go-to-list tr').count()===2);
 await p.locator('#scope').selectOption('all');await p.locator('#scenario').selectOption('contents');await p.locator('#go-to-filter').fill('handover');
 ok('contents mode excludes unsupported PDF filter',await p.locator('#type option[value="pdf"]').evaluate(el=>el.hidden&&el.disabled));
 ok('inside files matches text',await p.locator('#go-to-list tr').count()===4);
 await p.locator('#workspace').selectOption('beacon');ok('workspace filter',await p.locator('#go-to-list tr').count()===1);
 await p.locator('#workspace').selectOption('');await p.locator('#type').selectOption('txt');ok('type filter',await p.locator('#go-to-list tr').count()===1);
 await p.locator('#type').selectOption('');await p.locator('#date').selectOption('week');ok('date filter',await p.locator('#go-to-list tr').count()===3);
 await p.locator('#coverage').selectOption('indexing');await p.locator('#theme').click();await p.screenshot({path:out+'/contents-dark.png',fullPage:true});
 await p.locator('#go-to-filter').fill('no-such-item');ok('incomplete empty results explain coverage',(await p.locator('#go-to-empty').innerText()).includes('incomplete'));
 await p.locator('#index-details').click();ok('coverage exposes rescan-only source',(await p.locator('#coverage-rows').innerText()).includes('Rescan only'));await p.locator('#index-dialog button').click();
 await p.locator('#scenario').selectOption('deliverables');
 ok('missing deliverable remains listed',await p.locator('[data-result="missing"]').count()===1);
 ok('missing has no open action',await p.locator('[data-result="missing"] a').count()===0 && await p.locator('[data-result="missing"] button').allTextContents().then(x=>x.join()==='Details'));
 ok('offline differs from missing',(await p.locator('[data-result="offline"]').innerText()).includes('Folder offline'));
 await p.screenshot({path:out+'/deliverables-dark.png',fullPage:true});
 await p.locator('[data-result="missing"] button').click();ok('missing retains originating chat',(await p.locator('#deliverable-detail').innerText()).includes('Prepare review pack'));
 await p.screenshot({path:out+'/missing-detail.png',fullPage:true});await p.locator('#deliverable-dialog form button').click();
 await p.setViewportSize({width:390,height:844});await p.locator('#scenario').selectOption('contents');await p.screenshot({path:out+'/narrow.png',fullPage:true});
 ok('narrow viewport has no page overflow',await p.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
 ok('no page errors',errors.length===0);
 fs.writeFileSync(out+'/results.json',JSON.stringify({results,errors},null,2));console.log(JSON.stringify(results));
 }finally{if(browser)await browser.close();await release();}
})().catch(e=>{console.error(e);process.exitCode=1});
