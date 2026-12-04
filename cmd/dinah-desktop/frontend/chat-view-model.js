/* Logical transcript state survives a view. This module never constructs DOM. */
(function () {
  'use strict';
  var steerLabels = { rejected: 'You, steering (not sent)', pending: 'You, steering (waiting for the agent\'s next step)', delivered: 'You, steering (delivered)', accepted: 'You, steering (accepted by the agent)', failed: 'You, steering (delivery unconfirmed)', queued: 'You, steering (queued for the next turn)', sent: 'You, steering (sent after the turn ended)' };
  var TOOL_TEXT_MAX = 32768, ROW_MAX = 600, ROW_KEEP = 450;
  var OMITTED = '\n\n[The rest of this output is in the chat\'s log.]';
  function emptyFoundationMessage(entry) {
    return entry.foundation && ['you', 'agent', 'thought'].includes(entry.role) && !entry.text && !entry.textSource && !(entry.images && entry.images.length);
  }
  function foundationTurnKey(entry) {
    return typeof entry.providerSessionId === 'string' && entry.providerSessionId && entry.providerSessionId.length <= 8192 &&
      typeof entry.hostTurn === 'string' && /^(0|[1-9][0-9]*)$/.test(entry.hostTurn) && entry.hostTurn.length <= 20 && BigInt(entry.hostTurn) <= 18446744073709551615n
      ? JSON.stringify([entry.providerSessionId, entry.hostTurn]) : null;
  }
  function foundationToolUpdate(entry) {
    var turn = foundationTurnKey(entry), id = turn && !entry.isolatedItem && entry.toolCallId ? JSON.stringify([turn, entry.toolCallId]) : 'foundation-row-' + entry.seq;
    var text = entry.text || '', split = text.indexOf('\n\n'), output = entry.toolOutput ? text : split < 0 ? '' : text.slice(split + 2);
    return { sessionUpdate: 'tool_call_update', toolCallId: id, foundationTurnKey: turn, foundationItemSeq: entry.seq, title: entry.toolTitle || '', status: entry.toolStatus,
      foundationTextSource: entry.textSource, foundationImages: entry.images, rawInput: entry.toolCommand ? { command: entry.toolCommand } : undefined,
      content: output ? [{ type: 'content', content: { type: 'text', text: output } }] : undefined };
  }
  function contentText(content) {
    var parts = [];
    (content || []).forEach(function (part) {
      if (part.type === 'diff') parts.push('Changed ' + part.path);
      else if (part.type === 'content' && part.content) {
        if (part.content.type === 'text') parts.push(part.content.text);
        else if (part.content.type === 'resource' && part.content.resource && part.content.resource.text) parts.push(part.content.resource.text);
      } else if (part.type === 'terminal') parts.push('Terminal ' + part.terminalId);
    });
    return parts.join('\n');
  }
  function create(seed) {
    seed = seed || {};
    var records = (seed.rows || []).slice(), tools = new Map(), items = new Map(), omitted = seed.omitted || 0;
    var current = null, group = seed.group || null, serial = seed.serial || records.length, draft = seed.draft || null, usage = seed.usage || null;
    var lastYou = seed.lastYou || null, foundationTurn = null;
    var groupInfo = Object.assign({}, seed.groups), working = !!seed.working, loading = !!seed.loading;
    function finish(seconds) { if (group && groupInfo[group]) { groupInfo[group].complete = true; if (Number.isFinite(seconds)) groupInfo[group].seconds = seconds; } group = null; }
    records.forEach(function (row) {
      if (row.type === 'tool') tools.set(row.toolCallId, row);
      if (row.id === seed.current) current = row;
      if (row.itemKey) items.set(row.itemKey, { row: row, complete: !!row.complete });
    });
    (seed.retiredItems || []).forEach(function (key) { items.set(key, { retired: true }); });
    function trim() {
      var groups = new Set(records.filter(function (row) { return row.group; }).map(function (row) { return row.group; }));
      var count = records.length + groups.size + (omitted ? 1 : 0);
      if (count <= ROW_MAX) return;
      var drop = count - ROW_KEEP;
      while (drop > 0 && records.length) {
        var row = records.shift(); omitted++; drop--;
        if (row.type === 'tool') tools.delete(row.toolCallId);
        if (row.itemKey) items.set(row.itemKey, { retired: true });
        if (current === row) current = null;
        if (row.group && !records.some(function (next) { return next.group === row.group; })) {
          groups.delete(row.group); drop--;
          delete groupInfo[row.group];
          if (group === row.group) group = null;
        }
      }
    }
    function add(row, untrimmed) { row.id = 'row-' + (++serial); if (!loading) row.at = new Date().toISOString(); records.push(row); if (!untrimmed) trim(); return row; }
    function message(role, text, update) {
      var key = update && update.turnId && update.itemId && (update.contentMode === 'append' || update.contentMode === 'snapshot')
        ? JSON.stringify([role, update.turnId, update.itemId]) : null;
      var entry = key && items.get(key);
      if (entry && (entry.retired || entry.complete && update.contentMode === 'append')) return;
      if (entry) current = entry.row;
      if (!entry && (key || !current || current.type !== 'message' || current.role !== role || current.itemKey)) {
        if (role === 'you') finish();
        if (role === 'agent' && loading) finish();
        current = add({ type: 'message', role: role, text: '', images: [], itemKey: key,
          turnId: update && update.turnId || '', itemId: update && update.itemId || '' });
        if (role === 'you') lastYou = current.id;
      }
      if (key && !entry) { entry = { row: current, complete: false }; items.set(key, entry); }
      if (key && update.contentMode === 'snapshot') { current.text = text; entry.complete = true; }
      else current.text += text;
      if (entry) current.complete = entry.complete;
      current.presentation = null;
    }
    function tool(update) {
      var text = contentText(update.content), row = tools.get(update.toolCallId);
      if (!row && !(update.title || update.kind || text || update.rawInput && update.rawInput.command || update.status === 'failed')) return;
      if (!row) {
        current = null;
        // The live renderer trims the new row before inserting its group.
        row = add({ type: 'tool', toolCallId: update.toolCallId, title: '', toolKind: '', status: 'pending', text: '', cut: false });
        if (!group) { group = 'group-' + (++serial); groupInfo[group] = { complete: !working }; }
        row.group = group; tools.set(update.toolCallId, row);
        if (update.foundationTurnKey) {
          groupInfo[group].foundationTurnKey = update.foundationTurnKey;
          groupInfo[group].foundationGroupKey = JSON.stringify([update.foundationTurnKey, update.foundationItemSeq || update.toolCallId]);
        }
      }
      if (update.title) row.title = update.title;
      if (update.kind) row.toolKind = update.kind;
      if (update.status) row.status = update.status;
      if (update.foundationTextSource) row.textSource = update.foundationTextSource;
      if (update.foundationImages) row.images = update.foundationImages;
      if (update.foundationItemSeq) row.foundationSeq = update.foundationItemSeq;
      if (update.rawInput && typeof update.rawInput.command === 'string') row.command = update.rawInput.command;
      if (text && !row.cut) {
        row.text = row.text ? row.text + '\n' + text : text;
        if (row.text.length > TOOL_TEXT_MAX) { row.text = row.text.slice(0, TOOL_TEXT_MAX) + OMITTED; row.cut = true; }
      }
      row.presentation = null;
    }
    function delivered(entry, type) {
      current = null;
      var id = entry.delivered && entry.delivered.id;
      var at = records.findIndex(function (row) { return row.type === 'arriving' && String(row.messageId) === String(id); });
      if (at < 0) return add({ type: type, message: entry });
      var row = records[at]; records[at] = { id: row.id, type: type, message: entry };
      if (!records.some(function (row) { return row.type === 'arriving'; })) records = records.filter(function (row) { return row.type !== 'arriving-more'; });
      return records[at];
    }
    function apply(update) {
      switch (update.sessionUpdate) {
        case 'tool_call': case 'tool_call_update': tool(update); break;
        case 'agent_message_chunk': case 'agent_thought_chunk':
          if (update.content && update.content.type === 'text') message(update.sessionUpdate === 'agent_message_chunk' ? 'agent' : 'thought', update.content.text, update);
          break;
        case 'user_message_chunk':
          if (update.content && update.content.type === 'text') message('you', update.content.text);
          else if (update.content && update.content.type === 'image') {
            if (!current || current.type !== 'message' || current.role !== 'you') message('you', '');
            (current.images || (current.images = [])).push(update.content);
            current.presentation = null;
          }
          break;
        case 'dinah_status':
          if (update.text) add({ type: 'status', text: update.text, kind: update.kind || '' });
          break;
        case 'dinah_delivered': case 'dinah_team_sent':
          if (update.message) delivered(update.message, update.sessionUpdate === 'dinah_delivered' ? 'delivered' : 'sent');
          break;
        case 'plan': {
          var plan = records.find(function (row) { return row.type === 'plan'; });
          if (!plan) plan = add({ type: 'plan' });
          plan.entries = update.entries || [];
          plan.presentation = null;
          break;
        }
        case 'subagent_spawned':
          if (update.subagentSessionId) { current = null; add({ type: 'subagent', update: update }); }
          break;
        case 'usage_update': usage = { used: update.used, size: update.size, sizeKind: update.sizeKind || '', windowKnown: update.windowKnown, cost: update.cost || null }; break;
        default: return false;
      }
      return true;
    }
    function separate(row) { current = null; return add(row); }
    function sentMessage(text, label) {
      finish();
      var row = separate({ type: 'message', role: 'you', text: text || '', label: label || '', images: [] });
      current = row;
      lastYou = row.id;
      return row;
    }
    function event(name, value) {
      value = value || {};
      switch (name) {
        case 'opening-note': add({ type: 'opening-note', text: value.text || '' }); return true;
        case 'history-end': loading = false; finish(); return true;
        case 'agent:update': return apply(value.update || {});
        case 'agent:updates': {
          var supported = true;
          (value.updates || []).forEach(function (update) { if (!apply(update)) supported = false; });
          return supported;
        }
        case 'agent:file': separate({ type: 'file', path: value.path, bytes: value.bytes, subagent: value.subagent || null }); return true;
        case 'agent:turn': {
          var key = foundationTurnKey(value);
          if (key && Number.isFinite(value.seconds)) Object.keys(groupInfo).forEach(function (id) { if (groupInfo[id].foundationTurnKey === key) groupInfo[id].seconds = value.seconds; });
          finish(group && groupInfo[group].foundationTurnKey && groupInfo[group].foundationTurnKey !== key ? undefined : value.seconds);
          separate({ type: 'turn', stopReason: value.stopReason, error: value.error || '', seconds: value.seconds, usage: usage }); return true;
        }
        case 'agent:session': if (typeof value.working === 'boolean') { working = value.working; if (!working) finish(); } return true;
        case 'agent:arriving': {
          (value.messages || []).forEach(function (message) { if (!records.some(function (row) { return row.type === 'arriving' && String(row.messageId) === String(message.id); })) add({ type: 'arriving', messageId: message.id, message: message }, true); });
          var more = records.find(function (row) { return row.type === 'arriving-more'; });
          if (value.more) { if (!more) more = add({ type: 'arriving-more' }, true); more.count = value.more; more.presentation = null; }
          else if (more) records.splice(records.indexOf(more), 1);
          return true;
        }
        case 'arriving-clear': records = records.filter(function (row) { return row.type !== 'arriving' && row.type !== 'arriving-more'; }); return true;
        case 'agent:teamsent':
          if (value.message) delivered({ delivered: value.message, text: value.text || '' }, 'sent');
          return true;
        case 'agent:sent':
          if (value.kind === 'bus' && value.delivered && value.delivered.length) {
            value.delivered.forEach(function (entry) { delivered(entry, 'delivered'); });
          } else if (value.kind === 'queued' || value.kind === 'asked' || value.kind === 'skill' || value.kind === 'bus') {
            sentMessage(value.text, value.label);
          }
          return true;
        default: return false;
      }
    }
    function appendSaved(messages, from, unfinishedTool) {
      var openTool = unfinishedTool || null;
      messages.forEach(function (entry, index) {
        index += from || 0;
        if (emptyFoundationMessage(entry)) return;
        if (entry.foundation) {
          var turn = foundationTurnKey(entry);
          if (turn && turn !== foundationTurn) { finish(); current = null; foundationTurn = turn; }
        }
        if (entry.foundation && entry.role === 'status') {
          current = null;
          if (entry.kind || !/^Turn ended: /.test(entry.text || '')) apply({ sessionUpdate: 'dinah_status', text: entry.text, kind: entry.kind });
          return;
        }
        var update = null;
        if (entry.role === 'you') update = { sessionUpdate: 'user_message_chunk', content: { type: 'text', text: entry.text } };
        else if (entry.foundation && entry.role === 'thought') {
          if (entry.isolatedItem || entry.textSource || current && current.textSource) current = null;
          update = { sessionUpdate: 'agent_thought_chunk', turnId: entry.turnId, itemId: entry.itemId, contentMode: entry.contentMode, content: { type: 'text', text: entry.text } };
        }
        else if (entry.role === 'agent') { current = null; update = { sessionUpdate: 'agent_message_chunk', turnId: entry.turnId, itemId: entry.itemId, contentMode: entry.contentMode || (entry.messageComplete ? 'snapshot' : 'append'), content: { type: 'text', text: entry.text } }; }
        else if (entry.role === 'delivered' || entry.role === 'sent') update = { sessionUpdate: entry.role === 'sent' ? 'dinah_team_sent' : 'dinah_delivered', message: entry };
        else if (entry.role === 'status' && entry.kind) update = { sessionUpdate: 'dinah_status', text: entry.text, kind: entry.kind };
        else if (entry.foundation && entry.role === 'tool') update = foundationToolUpdate(entry);
        else if (entry.role === 'tool') {
          var text = (entry.text || '').slice(0, 4096), ending = text.match(/^Status: (\w+)(?:\n|$)/);
          if (ending) { var output = text.slice(ending[0].length); update = { sessionUpdate: 'tool_call_update', toolCallId: openTool || 'saved-' + index, status: ending[1], content: output ? [{ type: 'content', content: { type: 'text', text: output } }] : undefined }; openTool = null; }
          else { var lines = text.split('\n', 2), status = (lines[1] || '').match(/^Status: (\w+)/); update = { sessionUpdate: 'tool_call', toolCallId: 'saved-' + index, title: lines[0], status: status ? status[1] : undefined }; openTool = status && (status[1] === 'completed' || status[1] === 'failed') ? null : 'saved-' + index; }
        }
        if (entry.role !== 'tool') openTool = null;
        if (update) { apply(update); if (current && entry.contentMode === 'snapshot') current.textSource = null; if (entry.images && current) current.images = entry.images; if (entry.textSource && current) current.textSource = entry.textSource; if (entry.foundation && current) { current.foundationSeq = entry.seq; current.foundationPicturePart = !!entry.picturePart; current.provider = entry.provider; if (entry.steerId) { current.steerId = entry.steerId; current.steerState = entry.steerState; current.label = steerLabels[entry.steerState]; } if (entry.time) current.at = entry.time; } }
        else if (entry.text && !(entry.role === 'provider_switch' && entry.kind === 'moved')) {
          if (entry.role === 'user' || entry.role === 'assistant') { current = null; message(entry.role === 'user' ? 'you' : 'agent', entry.text); current = null; }
          else { finish(); separate({ type: 'provider-note', text: entry.text }); }
        }
      });
    }
    function stampTimes(entries) {
      var times = new Map();
      ['you', 'agent'].forEach(function (role) {
        var rows = records.filter(function (row) { return row.type === 'message' && row.role === role; });
        var saved = entries.filter(function (entry) { return entry.kind === role; });
        var skip = Math.max(0, rows.length - saved.length), from = Math.max(0, saved.length - rows.length);
        rows.forEach(function (row, index) { if (index >= skip) times.set(row.id, saved[from + index - skip].at); });
      });
      var last = null;
      records.forEach(function (row) {
        if (row.type === 'delivered' || row.type === 'sent') return;
        var at = times.get(row.id);
        if (at) last = at;
        else if (row.type !== 'message' || row.role === 'thought') at = last;
        row.at = at || ''; row.stamped = true;
      });
    }
    trim();
    return { apply: apply, event: event, rows: function () { return records.slice(); }, omitted: function () { return omitted; },
      appendSaved: appendSaved, stampTimes: stampTimes, remove: function (id) {
        var row = records.find(function (entry) { return entry.id === id; });
        if (!row) return;
        records.splice(records.indexOf(row), 1);
        if (row.type === 'tool') tools.delete(row.toolCallId);
        if (row.itemKey) items.set(row.itemKey, { retired: true });
        if (current === row) current = null;
        if (lastYou === id) lastYou = null;
        if (row.group && !records.some(function (entry) { return entry.group === row.group; })) { delete groupInfo[row.group]; if (group === row.group) group = null; }
      }, boundary: function () { current = null; }, images: function (value) { if (current) current.images = value; },
      setDraft: function (value) { draft = value; }, draft: function () { return draft; }, usage: function () { return usage; },
      snapshot: function () { return { rows: records.slice(), omitted: omitted, current: current && current.id, lastYou: lastYou, group: group, serial: serial,
        draft: draft, usage: usage, groups: groupInfo, working: working, loading: loading, retiredItems: Array.from(items).filter(function (entry) { return entry[1].retired; }).map(function (entry) { return entry[0]; }) }; } };
  }
  window.dinahChatViewModel = { emptyFoundationMessage: emptyFoundationMessage, steerLabels: steerLabels, foundationTurnKey: foundationTurnKey, foundationToolUpdate: foundationToolUpdate, create: create, fromSaved: function (messages) {
    var from = Math.max(0, messages.length - 400), model = create({ loading: true, omitted: from });
    model.appendSaved(messages.slice(from), from); model.event('history-end'); return model;
  } };
})();
