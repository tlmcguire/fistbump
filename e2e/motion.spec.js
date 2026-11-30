const { test, expect } = require('./fixtures');

// Windows and Linux report prefers-reduced-motion whenever the OS animation switch is off; the app must still
// animate there. These run the renderer with that OS flag forced on.
test('animations still play when the OS asks for reduced motion on a desktop OS', async ({ window }) => {
  await window.emulateMedia({ reducedMotion: 'reduce' });
  const state = await window.evaluate(() => {
    const desktop = /Win|Linux/i.test(navigator.platform || navigator.userAgent);
    window.Prefs.set('reduceMotion', 'system');
    const root = document.documentElement;
    const probe = document.createElement('div');
    probe.className = 'enter';
    document.body.append(probe);
    const name = getComputedStyle(probe).animationName;
    probe.remove();
    return { desktop, reduce: root.classList.contains('reduce-motion'), gentle: root.classList.contains('motion-gentle'), name };
  });
  expect(state.name).not.toBe('none');
  if (state.desktop) expect(state.reduce).toBe(false);
});

test('Full motion plays the entrance and Motion: None turns it off', async ({ window }) => {
  const names = await window.evaluate(() => {
    const root = document.documentElement;
    const probe = document.createElement('div');
    probe.className = 'enter';
    document.body.append(probe);
    root.classList.remove('reduce-motion', 'motion-gentle');
    const full = getComputedStyle(probe).animationName;
    root.classList.add('motion-gentle');
    const gentle = getComputedStyle(probe).animationName;
    root.classList.remove('motion-gentle');
    root.classList.add('reduce-motion');
    const none = getComputedStyle(probe).animationName;
    probe.remove();
    return { full, gentle, none };
  });
  expect(names.full).toBe('arrive-up');
  expect(names.gentle).toBe('fade-in');
  expect(names.none).toBe('fade-in'); // reduced keeps a short fade, never movement
});
