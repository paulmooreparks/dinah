const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs'), path = require('node:path'), vm = require('node:vm');

function fixture() {
  const reads = [];
  class Reader {
    constructor() { reads.push(this); }
    readAsDataURL() {}
  }
  const window = {};
  vm.runInNewContext(fs.readFileSync(path.join(__dirname, '../cmd/dinah-desktop/frontend/composer.js'), 'utf8'), {
    window, CSS: { supports: () => true }, document: { addEventListener() {} }, FileReader: Reader,
    setTimeout, clearTimeout
  });
  return { attachments: window.dinahComposer.attachments, reads };
}

test('a pending attachment completes into the retained owner after the view is released', () => {
  const f = fixture(), files = [];
  let oldWrites = 0, modelChanges = 0;
  const chips = f.attachments({ get: () => files, host: {}, alive: () => true,
    changed: () => oldWrites++, toast: () => oldWrites++ });
  chips.add([{ name: 'unsent.txt', type: 'text/plain', size: 8 }]);
  chips.retain({ get: () => files, alive: () => true, changed: () => modelChanges++, toast: () => {} });
  f.reads[0].result = 'data:text/plain;base64,aW52ZW50ZWQ=';
  f.reads[0].onload(); f.reads[0].onloadend();
  assert.equal(files.length, 1);
  assert.equal(files[0].name, 'unsent.txt');
  assert.equal(files[0].data, 'aW52ZW50ZWQ=');
  assert.equal(oldWrites, 0);
  assert.equal(modelChanges, 1);
});

test('ending the retained owner still prevents a late file read from reappearing', () => {
  const f = fixture(), files = [];
  const chips = f.attachments({ get: () => files, host: {}, alive: () => true, toast() {} });
  chips.add([{ name: 'ended.txt', type: 'text/plain', size: 8 }]);
  chips.retain({ get: () => files, alive: () => false, toast() {} });
  f.reads[0].result = 'data:text/plain;base64,aW52ZW50ZWQ=';
  f.reads[0].onload();
  assert.equal(files.length, 0);
});
