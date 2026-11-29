import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { test } from 'node:test';
const {selectSkins}=createRequire(import.meta.url)('../cmd/dinah-desktop/frontend/e2e/lib/appearance-scope.js');
test('normal CI samples Standard and Bevel; full keeps every skin',()=>{
 assert.deepEqual(selectSkins(['standard','bevel','glaze'],'sample'),['standard','bevel']);
 assert.deepEqual(selectSkins([{id:'standard'},{id:'bevel'},{id:'glaze'}],'sample'),[{id:'standard'},{id:'bevel'}]);
 assert.deepEqual(selectSkins(['standard','bevel','glaze'],'full'),['standard','bevel','glaze']);
 assert.throws(()=>selectSkins(['standard'],'sample'));
 assert.throws(()=>selectSkins(['standard','bevel'],'other'));
});
