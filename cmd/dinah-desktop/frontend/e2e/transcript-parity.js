const { launch } = require('./lib/page');
const { transcriptParity } = require('./lib/transcript-parity.cjs');

(async () => {
  const t = await launch();
  try {
    await t.page.evaluate(() => {
      for (const [label, prefix, target] of [['original', 'old-', '1'], ['renamed', 'new-', '1'], ['wrong', 'other-', '10'], ['missing', 'absent-', '99']]) {
        const root = document.createElement('section');
        root.dataset.parityCase = label;
        root.innerHTML = '<div class="activity-row"><button aria-controls="' + prefix + target + '" aria-labelledby="' + prefix + 'label">Read</button>' +
          '<span id="' + prefix + 'label">Invented heading</span><div id="' + prefix + '1">First result</div><div id="' + prefix + '10">Second result</div></div>';
        document.body.appendChild(root);
      }
      // Changing attribute insertion order must not change parity.
      const button = document.querySelector('[data-parity-case="renamed"] button');
      const target = button.getAttribute('aria-controls');
      button.removeAttribute('aria-controls'); button.setAttribute('aria-controls', target);
    });
    const original = await t.page.locator('[data-parity-case="original"]').evaluate(transcriptParity);
    const renamed = await t.page.locator('[data-parity-case="renamed"]').evaluate(transcriptParity);
    const wrong = await t.page.locator('[data-parity-case="wrong"]').evaluate(transcriptParity);
    t.ok('renaming IDs preserves parity without depending on attribute order', JSON.stringify(original) === JSON.stringify(renamed));
    t.ok('a reference to the wrong existing element fails parity', JSON.stringify(original) !== JSON.stringify(wrong));
    let missingRejected = false;
    try { await t.page.locator('[data-parity-case="missing"]').evaluate(transcriptParity); }
    catch (error) { missingRejected = String(error).includes('no target inside its owner'); }
    t.ok('a dangling transcript reference is rejected', missingRejected);
    await t.page.evaluate(() => {
      const root = document.querySelector('[data-parity-case="original"]');
      root.querySelector('.activity-row').insertAdjacentHTML('beforeend', '<a href="#" data-cmd="usage-page">Open My Usage Page</a>');
    });
    const empty = await t.page.locator('[data-parity-case="original"]').evaluate(transcriptParity);
    t.ok('an empty fragment remains literal rather than becoming an element reference', empty.rows[0].includes('href="#"'));
    await t.page.locator('[data-parity-case="original"] a').evaluate(anchor => anchor.setAttribute('href', '#missing-target'));
    let fragmentRejected = false;
    try { await t.page.locator('[data-parity-case="original"]').evaluate(transcriptParity); }
    catch (error) { fragmentRejected = String(error).includes('no target inside its owner'); }
    t.ok('a named fragment still requires its target', fragmentRejected);
    await t.page.evaluate(() => {
      for (const label of ['original', 'renamed']) {
        const root = document.querySelector('[data-parity-case="' + label + '"]');
        root.innerHTML = '<div class="activity-row"><img alt="Visible picture" loading="' + (label === 'original' ? 'lazy' : 'eager') + '"><img alt="Offscreen picture" loading="lazy"></div>';
      }
    });
    const policy = { startupVisibleImageIndexes: [0] };
    const lazyPicture = await t.page.locator('[data-parity-case="original"]').evaluate(transcriptParity, policy);
    const eagerPicture = await t.page.locator('[data-parity-case="renamed"]').evaluate(transcriptParity, policy);
    t.ok('only the identified startup picture accepts the intended loading policy change', JSON.stringify(lazyPicture) === JSON.stringify(eagerPicture));
    await t.page.locator('[data-parity-case="renamed"] img').nth(1).evaluate(image => { image.loading = 'eager'; });
    const wrongPolicy = await t.page.locator('[data-parity-case="renamed"]').evaluate(transcriptParity, policy);
    t.ok('changing an offscreen picture loading policy still fails parity', JSON.stringify(lazyPicture) !== JSON.stringify(wrongPolicy));
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
