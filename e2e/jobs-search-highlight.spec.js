const { test, expect } = require('./fixtures');

test('Jobs search uses one rounded focus highlight', async ({ window }) => {
  await window.evaluate(() => { location.hash = '#/list'; });
  const input = window.locator('.jl3-filter');
  await input.waitFor();
  await input.focus();
  await window.keyboard.press('ArrowLeft');
  await expect(input).toBeFocused();
  const styles = await input.evaluate(el => ({
    focusVisible: el.matches(':focus-visible'),
    outlineStyle: getComputedStyle(el).outlineStyle,
    containerShadow: getComputedStyle(el.parentElement).boxShadow,
    containerRadius: getComputedStyle(el.parentElement).borderRadius,
  }));
  expect(styles.focusVisible).toBe(true);
  expect(styles.outlineStyle).toBe('none');
  expect(styles.containerShadow).not.toBe('none');
  expect(styles.containerRadius).not.toBe('0px');
});
