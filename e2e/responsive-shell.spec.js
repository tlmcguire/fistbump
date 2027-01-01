const { test, expect } = require('./fixtures');

for (const width of [600, 400]) {
  test(`the narrow shell keeps toolbar controls reachable at ${width}px`, async ({ window }) => {
    await window.setViewportSize({ width, height: 800 });
    await window.evaluate(() => window.App.go('intelligence'));
    await window.waitForFunction(() => {
      const nav = document.querySelector('.bottombar-nav');
      const active = nav?.querySelector('.bar-item[aria-current="page"]');
      if (!nav || !active) return false;
      const n = nav.getBoundingClientRect(), a = active.getBoundingClientRect();
      return a.left >= n.left - 1 && a.right <= n.right + 1;
    });
    //Smooth scrolling can still be settling when the first visibility check passes.
    await window.waitForTimeout(400);
    const result = await window.evaluate(() => {
      const bar = document.querySelector('.bottombar');
      const end = bar.querySelector('.bottombar-end');
      const settings = document.querySelector('#tab-settings');
      const nav = bar.querySelector('.bottombar-nav');
      const active = nav.querySelector('[aria-current="page"]');
      const n = nav.getBoundingClientRect(), a = active.getBoundingClientRect();
      return {
        pageWidth: document.documentElement.scrollWidth,
        endRight: end.getBoundingClientRect().right,
        settingsRight: settings.getBoundingClientRect().right,
        activeVisible: a.left >= n.left - 1 && a.right <= n.right + 1,
        navScrolls: nav.scrollWidth > nav.clientWidth,
        searchInputWidth: document.querySelector('#omnibox-input').getBoundingClientRect().width,
        compactDisplay: getComputedStyle(document.querySelector('#nav-search-compact')).display,
        omniboxDisplay: getComputedStyle(document.querySelector('#omnibox')).display,
      };
    });
    expect(result.pageWidth).toBeLessThanOrEqual(width);
    expect(result.endRight).toBeLessThanOrEqual(width);
    expect(result.settingsRight).toBeLessThanOrEqual(width);
    expect(result.activeVisible).toBe(true);
    expect(result.navScrolls).toBe(true);
    if (width === 600) {
      expect(result.searchInputWidth).toBeGreaterThan(40);
      expect(result.compactDisplay).toBe('none');
    } else {
      expect(result.omniboxDisplay).toBe('none');
      expect(result.compactDisplay).not.toBe('none');
      await window.locator('#nav-search-compact').click();
      await expect(window.locator('#search-keywords')).toBeFocused();
      await expect(window.locator('#nav-search-compact')).toHaveAttribute('aria-current', 'page');
    }
  });
}
