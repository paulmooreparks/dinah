// Every card of a chart wider than its window can be reached by scrolling. A team
// whose members lead teams of their own lays them out in a row, and the centred
// teams around it pushed the part wider than the window past the left edge of
// the scroll area, where no scroll bar reaches (Paul, 7 December 2026).
const { launch } = require('./lib/page');
function model() {
  const chats = [], teams = [];
  const chat = (id, workspace) => chats.push({ chatId: id, head: id, title: id[0].toUpperCase() + id.slice(1), workspace: 'C:/' + workspace, workspaceName: workspace,
    provider: 'codex', providerName: 'Codex', state: { life: 'open', exec: { state: 'idle', why: '' } }, resolution: 'resolved', reason: '' });
  chat('director', 'Studio');
  const leads = [];
  for (let i = 0; i < 8; i++) {
    const lead = 'lead' + i; chat(lead, 'Studio'); leads.push(lead);
    const members = ['a', 'b', 'c'].map(x => lead + x); members.forEach(m => chat(m, 'Studio'));
    teams.push({ id: 'team' + i, title: 'Team ' + i, leadId: lead, memberIds: members, resolution: 'resolved', reason: '' });
  }
  teams.unshift({ id: 'directors', title: 'Directors', leadId: 'director', memberIds: leads, resolution: 'resolved', reason: '' });
  for (let i = 0; i < 6; i++) chat('solo' + i, 'Studio');
  return { generation: 'reach:1', generatedAt: '2026-12-07T06:00:00Z', chats, teams, groups: [] };
}
(async () => {
  const t = await launch({ viewport: { width: 1440, height: 1000 }, args: model(), ready: 'workbench', app: value => {
    window.__orgModel = value;
    return { SavedChats: async () => ({ generation: __orgModel.generation, chats: __orgModel.chats.map(row => ({ ...row, sessionId: row.head, cwd: row.workspace, chatState: row.state })) }),
      OrgChart: async () => JSON.parse(JSON.stringify(window.__orgModel)),
      OrgChartActions: async chatId => ({ chatId, title: 'Chat', actions: [], unavailable: [] }) };
  } });
  const p = t.page;
  try {
    const key = await p.evaluate(() => dinahWorkbench.open('org-chart'));
    await p.waitForFunction(() => document.querySelectorAll('[data-org-chat]').length >= 39);
    await p.evaluate(() => document.fonts.ready);
    const reach = await p.evaluate(key => {
      const scroll = document.querySelector('[data-win="' + key + '"] .org-chart-scroll'), box = scroll.getBoundingClientRect();
      const cards = Array.from(scroll.querySelectorAll('[data-org-chat]')).map(card => {
        const r = card.getBoundingClientRect();
        return { id: card.dataset.orgChat, left: Math.round(r.left - box.left + scroll.scrollLeft), right: Math.round(r.right - box.left + scroll.scrollLeft) };
      });
      return { wide: scroll.scrollWidth > scroll.clientWidth, scrollWidth: scroll.scrollWidth, cards };
    }, key);
    const unreachable = reach.cards.filter(c => c.left < 0 || c.right > reach.scrollWidth);
    t.ok('the fixture chart is wider than its window', reach.wide, JSON.stringify({ scrollWidth: reach.scrollWidth }));
    t.ok('every card can be reached by scrolling (' + unreachable.length + ' cannot)', unreachable.length === 0, JSON.stringify(unreachable.slice(0, 5)));
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
