const { test, expect } = require('./fixtures');

test('Match system responds to changes in the OS motion preference', async ({ window }) => {
  await window.emulateMedia({ reducedMotion: 'no-preference' });
  const expected = await window.evaluate(() => {
    window.Prefs.set('reduceMotion', 'system');
    return /Win|Linux/i.test(navigator.platform || navigator.userAgent) ? 'motion-gentle' : 'reduce-motion';
  });
  const root = window.locator('html');
  const motionClass = /\b(reduce-motion|motion-gentle)\b/;
  await expect(root).not.toHaveClass(motionClass);
  await window.emulateMedia({ reducedMotion: 'reduce' });
  await expect(root).toHaveClass(new RegExp(`\\b${expected}\\b`));
  await window.emulateMedia({ reducedMotion: 'no-preference' });
  await expect(root).not.toHaveClass(motionClass);
});

test('Full plays the entrance, Gentle fades, and None disables animations', async ({ window }) => {
  const names = await window.evaluate(() => {
    const probe = document.createElement('div');
    probe.className = 'enter';
    document.body.append(probe);
    window.Prefs.set('reduceMotion', 'off');
    const full = getComputedStyle(probe).animationName;
    window.Prefs.set('reduceMotion', 'gentle');
    const gentle = getComputedStyle(probe).animationName;
    window.Prefs.set('reduceMotion', 'on');
    const none = getComputedStyle(probe).animationName;
    probe.remove();
    return { full, gentle, none };
  });
  expect(names.full).toBe('arrive-up');
  expect(names.gentle).toBe('fade-in');
  expect(names.none).toBe('none');
});
