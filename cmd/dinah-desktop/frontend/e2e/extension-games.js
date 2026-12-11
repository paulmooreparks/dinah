// An extension's view may say which category the launcher lists it under,
// such as Games, and a category with nothing in it is not listed. The first
// time in a run that an extension spends the person's model usage, a toast
// says so until it is dismissed, and Don't show this again is kept for that
// extension (the Games mockup Paul approved on 9 December 2026).
const { launch } = require('./lib/page');
(async () => {
  const t = await launch({
    viewport: { width: 1440, height: 900 },
    app: () => {
      window.__quiet = []; window.__withGames = true; window.__spendAnswers = [];
      const tool = { id: 'invented.tool', version: '0.1.0', title: 'Invented Tool', description: 'Fixture', publisher: { name: 'Test' }, permissions: [], actions: [], views: [{ id: 'main', title: 'Invented Tool', page: 'index.html' }] };
      const game = { id: 'invented.cards', version: '0.1.0', title: 'Invented Cards', description: 'Fixture', publisher: { name: 'Test' }, permissions: ['models.ask'], actions: [], views: [{ id: 'table', title: 'Invented Cards', page: 'index.html', glyph: 'diamond', category: 'games' }] };
      return {
        Extensions: async () => [{ manifest: tool, enabled: true }].concat(window.__withGames ? [{ manifest: game, enabled: true }] : []),
        SetExtensionSpendNotice: async (id, show) => { window.__quiet.push([id, show]); },
        AnswerPage: async (id, result, error) => { window.__spendAnswers.push({ id, result, error, mounted: !!document.querySelector('.toast .extension-spend') }); }
      };
    }
  });
  const { page: p, ok } = t;
  try {
    await p.waitForFunction(() => document.querySelector('[data-launcher-action="tool:extension-invented.cards-table"]'));
    await p.evaluate(() => pudlMenubar.launcherButton().click());
    const games = p.locator('#dinah-launcher [data-start-category-key="games"]');
    ok('the launcher lists Games when an extension\'s view is a game', await games.isVisible());
    await games.click();
    const shown = await p.locator('#dinah-launcher [data-start-item]:visible .start-name').allTextContents();
    ok('Games holds the game and nothing else', shown.length === 1 && shown[0] === 'Invented Cards', JSON.stringify(shown));
    await p.locator('#dinah-launcher [data-start-category-key="tools"]').click();
    ok('a view that declares no category is under Tools', (await p.locator('#dinah-launcher [data-start-item]:visible .start-name').allTextContents()).includes('Invented Tool'));
    await p.keyboard.press('Escape');
    await p.evaluate(() => { window.__withGames = false; window.__emit('extensions:changed', {}); });
    await p.waitForFunction(() => !document.querySelector('[data-launcher-action="tool:extension-invented.cards-table"]'));
    await p.evaluate(() => pudlMenubar.launcherButton().click());
    await p.waitForFunction(() => document.querySelector('#dinah-launcher [data-start-category-key="games"]').closest('li').hidden);
    ok('Games is not listed while no game is installed', await p.evaluate(() => document.querySelector('#dinah-launcher [data-start-category-key="games"]').closest('li').hidden));
    await p.keyboard.press('Escape');

    await p.evaluate(() => {
      const original = dinahExtensions.firstSpend;
      dinahExtensions.firstSpend = detail => {
        dinahExtensions.firstSpend = original;
        const raf = window.requestAnimationFrame;
        window.requestAnimationFrame = callback => {
          window.__releaseSpendFrame = () => raf.call(window, callback);
          return 0;
        };
        try { return original(detail); }
        finally { window.requestAnimationFrame = raf; }
      };
      window.__emit('page:ask', { id: 'spend1', op: 'extension-first-spend', args: { id: 'invented.cards', name: 'Invented Cards', provider: 'Codex' } });
    });
    const toast = p.locator('.toast').filter({ hasText: 'Invented Cards is using your models' });
    await toast.waitFor();
    ok('mounting alone does not acknowledge before the rendering opportunity', await p.evaluate(() => !!__releaseSpendFrame && !__spendAnswers.some(a => a.id === 'spend1')));
    await p.evaluate(() => __releaseSpendFrame());
    await p.waitForFunction(() => window.__spendAnswers.some(a => a.id === 'spend1'));
    ok('the page acknowledges the mounted notice', await p.evaluate(() => __spendAnswers.some(a => a.id === 'spend1' && a.mounted && !a.error && JSON.parse(a.result).ready === true)));
    await p.evaluate(() => window.__emit('page:ask', { id: 'spend1', op: 'extension-first-spend', args: { id: 'invented.cards', name: 'Invented Cards', provider: 'Codex' } }));
    ok('duplicate question does not create a duplicate toast', await toast.count() === 1);
    await p.evaluate(() => window.__emit('page:ask', { id: 'retry1', op: 'extension-first-spend', args: { id: 'invented.cards', name: 'Invented Cards', provider: 'Codex' } }));
    await p.waitForFunction(() => __spendAnswers.some(a => a.id === 'retry1' && !a.error));
    ok('a new question after a lost acknowledgement reuses the sticky toast', await toast.count() === 1);
    ok('the toast says which extension and which provider', (await toast.textContent()).includes('Its requests count toward your Codex usage.'));
    await p.waitForTimeout(6000);
    ok('the toast stays until it is dismissed', await toast.isVisible());
    await toast.getByRole('checkbox').check();
    await toast.locator('.toast-close').click();
    await p.waitForFunction(() => window.__quiet.length === 1);
    ok('Don\'t show this again is kept for that extension', await p.evaluate(() => JSON.stringify(window.__quiet) === '[["invented.cards",false]]'));
    await toast.waitFor({ state: 'detached' });
    await p.evaluate(() => window.__emit('page:ask', { id: 'spend2', op: 'extension-first-spend', args: { id: 'invented.dice', name: 'Invented Dice', provider: 'Claude' } }));
    const second = p.locator('.toast').filter({ hasText: 'Invented Dice is using your models' });
    await second.waitFor();
    await p.waitForFunction(() => window.__spendAnswers.some(a => a.id === 'spend2' && !a.error));
    await second.locator('.toast-close').click();
    await p.waitForTimeout(200);
    ok('dismissing without the box keeps the toast for next time', await p.evaluate(() => window.__quiet.length === 1));
  } finally { await t.close(); }
})();
