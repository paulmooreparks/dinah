import { spawn, spawnSync } from 'node:child_process';
import { createWriteStream, copyFileSync, existsSync, lstatSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { join, resolve, sep } from 'node:path';
import { performance } from 'node:perf_hooks';
import { pathToFileURL } from 'node:url';

export function selectedChecks(filter, manifest) {
  const names = [...new Set(filter.split(',').map(s => s.trim()).filter(Boolean))];
  if (!names.length || names.some(n => !/^[a-z0-9-]+$/.test(n) || !manifest.gate.includes(n))) throw Error('Select named gate checks from hidden-checks.json.');
  return names;
}

// Only these files can leave the isolated scratch home. Copied programs and profiles stay there.
export function retainEvidence(source, target, name) {
  if (lstatSync(source).isSymbolicLink()) throw Error('Evidence source must not be a link.');
  mkdirSync(target, { recursive: true });
  for (const [from, to] of [['wrapper.log','wrapper.log'], [name+'.log',name+'.log'], ...['receipt.json','failure-page.txt','desktop.log'].map(f => [join(name,f),f])]) {
    const file = join(source,from);
    if (from.includes(sep) && existsSync(join(source,name)) && lstatSync(join(source,name)).isSymbolicLink()) throw Error('Evidence directory must not be a link.');
    if (existsSync(file)) {
      if (!lstatSync(file).isFile() || lstatSync(file).isSymbolicLink()) throw Error('Evidence must be a regular file.');
      copyFileSync(file,join(target,to));
    }
  }
}

function stop(child) {
  if (!child.pid || child.exitCode !== null || child.signalCode !== null) return;
  if (process.platform !== 'win32') throw Error('Hidden program supervision requires Windows.');
  const result = spawnSync('taskkill.exe', ['/PID',String(child.pid),'/T','/F'], { windowsHide:true,encoding:'utf8',timeout:10000 });
  if (result.status !== 0 && child.exitCode === null) throw Error('Could not stop the owned hidden-check process tree.');
}

async function worker(spec, folder, milliseconds) {
  const log = createWriteStream(join(folder,'wrapper.log'));
  const child = spawn(spec.command,spec.args,{cwd:spec.cwd,env:spec.env || process.env,windowsHide:true,stdio:['ignore','pipe','pipe']});
  child.stdout.pipe(log,{end:false}); child.stderr.pipe(log,{end:false});
  let cutoff=false, cleanupError;
  const cancel=()=>{cutoff=true;try{stop(child);}catch(e){cleanupError=e;}};
  const timer=setTimeout(cancel,Math.max(1,milliseconds));
  process.once('SIGINT',cancel); process.once('SIGTERM',cancel);
  try {
    const code=await new Promise((done,reject)=>{child.once('error',reject);child.once('close',done);});
    if(cleanupError) throw cleanupError;
    return {code,cutoff};
  } finally {
    clearTimeout(timer);process.removeListener('SIGINT',cancel);process.removeListener('SIGTERM',cancel);
    stop(child);
    await new Promise(done=>log.end(done));
  }
}

export function validateBudget(milliseconds) {
  if(!Number.isFinite(milliseconds)||milliseconds<=0||milliseconds>3600000) throw Error('Hidden stress budget must be positive and at most one hour.');
}

export async function hiddenStress({root,bin,out,filter,milliseconds,workerSpec,runWorker=worker}) {
  validateBudget(milliseconds);
  root=resolve(root);out=resolve(out);
  if(existsSync(out)) throw Error('The evidence folder must be fresh.');
  const manifest=JSON.parse(readFileSync(join(root,'cmd/dinah-desktop/frontend/e2e/hidden-checks.json')));
  const names=selectedChecks(filter,manifest);
  mkdirSync(out,{recursive:true});
  const scratch=mkdtempSync(join(resolve(out,'..'),'hidden-stress-scratch-'));
  const start=performance.now(), summary={filter:names,completedRounds:0,completedChecks:0,failed:false,interrupted:false,checks:[]};
  try {
    outer: while(performance.now()-start<milliseconds) {
      const round=summary.completedRounds+1;
      for(const name of names) {
        const remaining=milliseconds-(performance.now()-start);
        if(remaining<=0){summary.interrupted=true;break outer;}
        const folder=join(scratch,`round-${round}`,name);mkdirSync(folder,{recursive:true});
        const defaultSpec={command:'pwsh',args:['-NoProfile','-File',join(root,'cmd/dinah-desktop/frontend/e2e/run-hidden.ps1'),'-Bin',resolve(bin),'-Only',name,'-Out',folder],cwd:root};
        const result=await runWorker(workerSpec ? workerSpec({folder,name,round}) : defaultSpec,folder,remaining);
        let passed=false;
        try {passed=JSON.parse(readFileSync(join(folder,name,'receipt.json'))).passed===true;}catch{}
        summary.checks.push({round,name,exitCode:result.code,cutoff:result.cutoff});
        if(result.cutoff || result.code!==0 || !passed) {
          summary.interrupted=!!result.cutoff;summary.failed=!result.cutoff;
          retainEvidence(folder,join(out,`round-${round}`,name),name);
          break outer;
        }
        summary.completedChecks++;
        if(!resolve(folder).startsWith(scratch+sep)) throw Error('Invalid round boundary.');
        rmSync(folder,{recursive:true,force:true,maxRetries:5,retryDelay:100});
      }
      summary.completedRounds++;
    }
  } catch (error) {
    summary.failed=true;
    throw error;
  } finally {
    summary.elapsedSeconds=(performance.now()-start)/1000;
    writeFileSync(join(out,'summary.json'),JSON.stringify(summary,null,2)+'\n');
    // scratch is a fresh directory created by this invocation, adjacent to the evidence folder.
    if(!resolve(scratch).startsWith(resolve(out,'..')+sep)) throw Error('Invalid scratch boundary.');
    rmSync(scratch,{recursive:true,force:true,maxRetries:5,retryDelay:100});
  }
  return summary;
}

if(process.argv[1] && import.meta.url===pathToFileURL(process.argv[1]).href) {
  try {
    if (process.argv.includes('--validate')) {
      validateBudget(Number(process.env.STRESS_MINUTES)*60000);
      selectedChecks(process.env.STRESS_FILTER||'',JSON.parse(readFileSync('cmd/dinah-desktop/frontend/e2e/hidden-checks.json')));
      console.log('Hidden stress inputs validated.');
    } else {
    const summary=await hiddenStress({root:process.cwd(),bin:process.env.STRESS_BIN,out:process.env.STRESS_OUT,filter:process.env.STRESS_FILTER||'',milliseconds:Number(process.env.STRESS_MINUTES)*60000});
    const line=`Hidden stress: ${summary.completedRounds} complete rounds, ${summary.completedChecks} complete checks, failure=${summary.failed}, final round interrupted=${summary.interrupted}`;
    console.log(line);
    if(process.env.GITHUB_STEP_SUMMARY) { const {appendFileSync}=await import('node:fs');appendFileSync(process.env.GITHUB_STEP_SUMMARY,line+'\n'); }
    if(summary.failed||!summary.completedRounds) process.exitCode=1;
    }
  }catch(error){console.error(error.message);process.exitCode=1;}
}
