const { launch } = require('./lib/page');
const PIXEL = 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aG1kAAAAASUVORK5CYII=';

(async () => {
  const t = await launch();
  try {
    const result = await t.page.evaluate(async pixel => {
      const win = document.createElement('section'); win.dataset.win = 'picture-fixture';
      win.style.cssText = 'position:fixed;left:20px;top:80px;width:200px;height:180px;overflow:auto;background:white;z-index:950';
      const visible = document.createElement('img'); visible.width = 40; visible.height = 40; visible.loading = 'lazy'; visible.src = 'data:image/png;base64,' + pixel;
      const broken = document.createElement('img'); broken.width = 40; broken.height = 40; broken.loading = 'lazy'; broken.src = 'data:image/png;base64,broken';
      const spacer = document.createElement('div'); spacer.style.height = '2000px';
      const offscreen = document.createElement('img'); offscreen.width = 40; offscreen.height = 40; offscreen.loading = 'lazy';
      let offscreenDecodes = 0;
      offscreen.decode = () => { offscreenDecodes++; return new Promise(() => {}); };
      win.append(visible, broken, spacer, offscreen); document.body.appendChild(win);
      const reports = [];
      await dinahStartupPictures.wait([win], pending => reports.push(pending));
      const observed = { visibleDecoded: visible.complete && visible.naturalWidth === 1, visibleLoading: visible.loading,
        brokenSettled: broken.complete && broken.naturalWidth === 0, offscreenLoading: offscreen.loading, offscreenDecodes, reports };
      win.remove(); return observed;
    }, PIXEL);
    t.ok('a visible lazy picture is started and decoded', result.visibleDecoded && result.visibleLoading === 'eager', JSON.stringify(result));
    t.ok('an offscreen picture stays lazy and is never awaited', result.offscreenLoading === 'lazy' && result.offscreenDecodes === 0, JSON.stringify(result));
    t.ok('a broken picture settles without a timeout report', result.brokenSettled && result.reports.length === 0, JSON.stringify(result));

    await t.page.clock.install();
    let releaseImage;
    await t.page.route('http://dinah.test/late-startup-image.png', route => new Promise(resolve => {
      releaseImage = async () => { await route.fulfill({ contentType: 'image/png', body: Buffer.from(PIXEL, 'base64') }); resolve(); };
    }));
    await t.page.evaluate(() => {
      const win = document.createElement('section'); win.dataset.win = 'late-picture-fixture';
      win.style.cssText = 'position:fixed;left:20px;top:80px;width:200px;height:180px;overflow:auto;background:white;z-index:950';
      const image = document.createElement('img'); image.width = 40; image.height = 40; image.loading = 'lazy'; image.src = '/late-startup-image.png';
      const after = document.createElement('p'); after.textContent = 'The next row must stay here.';
      win.append(image, after); document.body.appendChild(win);
      window.__pictureGeometry = () => ({ rowTop: after.getBoundingClientRect().top, height: image.getBoundingClientRect().height, scrollTop: win.scrollTop, scrollHeight: win.scrollHeight });
      window.__pictureBefore = __pictureGeometry(); window.__pictureWaitFinished = false; window.__pictureReports = [];
      window.__pictureWait = dinahStartupPictures.wait([win], pending => __pictureReports.push(pending)).then(() => { __pictureWaitFinished = true; });
    });
    await t.until(() => !!releaseImage, value => value);
    await t.page.clock.runFor(10001);
    const timed = await t.page.evaluate(() => ({ finished: __pictureWaitFinished, reports: __pictureReports, before: __pictureBefore, current: __pictureGeometry() }));
    t.ok('the complete picture wait is capped at ten seconds and reports its pending picture', timed.finished && timed.reports.length === 1 && timed.reports[0][0].window === 'late-picture-fixture' && timed.reports[0][0].image === 0, JSON.stringify(timed));
    await releaseImage();
    await t.page.evaluate(async () => { await document.querySelector('[data-win="late-picture-fixture"] img').decode(); });
    const arrived = await t.page.evaluate(() => __pictureGeometry());
    t.ok('a late picture with reserved dimensions preserves row geometry and scroll', JSON.stringify(arrived) === JSON.stringify(timed.before), JSON.stringify({ before: timed.before, arrived }));
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
