/* Logical transcript state survives a view. This module never constructs DOM. */
(function () {
  'use strict';
  var TOOL_TEXT_MAX = 32768, ROW_MAX = 600, ROW_KEEP = 450;
  var OMITTED = '\n\n[The rest of this output is in the chat\'s log.]';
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
  function create() {
    var records = [], tools = new Map(), items = new Map(), omitted = 0;
    var current = null, group = null, serial = 0, draft = null, usage = null;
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
          if (group === row.group) group = null;
        }
      }
    }
    function add(row) { row.id = 'row-' + (++serial); records.push(row); trim(); return row; }
    function message(role, text, update) {
      var key = update && update.turnId && update.itemId && (update.contentMode === 'append' || update.contentMode === 'snapshot')
        ? JSON.stringify([role, update.turnId, update.itemId]) : null;
      var entry = key && items.get(key);
      if (entry && (entry.retired || entry.complete && update.contentMode === 'append')) return;
      if (entry) current = entry.row;
      if (!entry && (key || !current || current.type !== 'message' || current.role !== role || current.itemKey)) {
        if (role === 'you') group = null;
        current = add({ type: 'message', role: role, text: '', images: [], itemKey: key,
          turnId: update && update.turnId || '', itemId: update && update.itemId || '' });
      }
      if (key && !entry) { entry = { row: current, complete: false }; items.set(key, entry); }
      if (key && update.contentMode === 'snapshot') { current.text = text; entry.complete = true; }
      else current.text += text;
    }
    function tool(update) {
      var text = contentText(update.content), row = tools.get(update.toolCallId);
      if (!row && !(update.title || update.kind || text || update.rawInput && update.rawInput.command || update.status === 'failed')) return;
      if (!row) {
        current = null;
        // The live renderer trims the new row before inserting its group.
        row = add({ type: 'tool', toolCallId: update.toolCallId, title: '', toolKind: '', status: 'pending', text: '', cut: false });
        if (!group) group = 'group-' + (++serial);
        row.group = group; tools.set(update.toolCallId, row);
      }
      if (update.title) row.title = update.title;
      if (update.kind) row.toolKind = update.kind;
      if (update.status) row.status = update.status;
      if (update.rawInput && typeof update.rawInput.command === 'string') row.command = update.rawInput.command;
      if (text && !row.cut) {
        row.text = row.text ? row.text + '\n' + text : text;
        if (row.text.length > TOOL_TEXT_MAX) { row.text = row.text.slice(0, TOOL_TEXT_MAX) + OMITTED; row.cut = true; }
      }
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
            current.images.push(update.content);
          }
          break;
        case 'dinah_status':
          if (update.text) add({ type: 'status', text: update.text, kind: update.kind || '' });
          break;
        case 'dinah_delivered': case 'dinah_team_sent':
          current = null;
          if (update.message) add({ type: update.sessionUpdate === 'dinah_delivered' ? 'delivered' : 'sent', message: update.message });
          break;
        case 'plan': {
          var plan = records.find(function (row) { return row.type === 'plan'; });
          if (!plan) plan = add({ type: 'plan' });
          plan.entries = update.entries || [];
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
      group = null;
      var row = separate({ type: 'message', role: 'you', text: text || '', label: label || '', images: [] });
      current = row;
      return row;
    }
    function event(name, value) {
      value = value || {};
      switch (name) {
        case 'agent:update': return apply(value.update || {});
        case 'agent:updates': {
          var supported = true;
          (value.updates || []).forEach(function (update) { if (!apply(update)) supported = false; });
          return supported;
        }
        case 'agent:file': separate({ type: 'file', path: value.path, bytes: value.bytes, subagent: value.subagent || null }); return true;
        case 'agent:turn': group = null; separate({ type: 'turn', stopReason: value.stopReason, error: value.error || '', seconds: value.seconds, usage: usage }); return true;
        case 'agent:teamsent':
          if (value.message) separate({ type: 'sent', message: { delivered: value.message, text: value.text || '' } });
          return true;
        case 'agent:sent':
          if (value.kind === 'bus' && value.delivered && value.delivered.length) {
            value.delivered.forEach(function (entry) { separate({ type: 'delivered', message: entry }); });
          } else if (value.kind === 'queued' || value.kind === 'asked' || value.kind === 'skill' || value.kind === 'bus') {
            sentMessage(value.text, value.label);
          }
          return true;
        default: return false;
      }
    }
    return { apply: apply, event: event, rows: function () { return records.slice(); }, omitted: function () { return omitted; },
      setDraft: function (value) { draft = value; }, draft: function () { return draft; }, usage: function () { return usage; } };
  }
  window.dinahChatViewModel = { create: create };
})();
