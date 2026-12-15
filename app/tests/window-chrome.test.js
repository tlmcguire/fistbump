// Behavioral tests for the window chrome the Tauri bridge wires for the frameless platforms:
// the win/linux window controls and the titlebar double-click that maximizes. macOS keeps its
// system chrome and must see neither.
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const bridgeSrc = fs.readFileSync(path.join(__dirname, '..', '..', 'app', 'renderer', 'js', 'tauri-bridge.js'), 'utf8');

// The smallest fake DOM the bridge touches while it loads.
function makeDom() {
  const findByClass = (node, cls) => {
    for (const child of node.children || []) {
      if (String(child.className || '').split(/\s+/).includes(cls)) return child;
      const found = findByClass(child, cls);
      if (found) return found;
    }
    return null;
  };
  const makeEl = tag => ({
    tagName: tag, className: '', innerHTML: '', textContent: '', type: '',
    children: [], listeners: {}, attrs: {}, style: {},
    setAttribute(k, v) { this.attrs[k] = v; },
    getAttribute(k) { return this.attrs[k]; },
    addEventListener(name, fn) { (this.listeners[name] = this.listeners[name] || []).push(fn); },
    appendChild(child) { this.children.push(child); return child; },
    querySelector(sel) { return sel.startsWith('.') ? findByClass(this, sel.slice(1)) : null; },
    remove() {},
    getBoundingClientRect() { return {width: 120, height: 40}; },
  });
  const body = {children: [], appendChild(child) { this.children.push(child); return child; }};
  const titlebar = {className: 'titlebar drag', listeners: {}, addEventListener(name, fn) { (this.listeners[name] = this.listeners[name] || []).push(fn); }};
  const document = {
    readyState: 'complete',
    body,
    documentElement: {classList: {classes: new Set(), toggle(name, on) { on ? this.classes.add(name) : this.classes.delete(name); }}},
    listeners: {},
    addEventListener(name, fn) { (this.listeners[name] = this.listeners[name] || []).push(fn); },
    createElement: makeEl,
    querySelector(sel) {
      if (sel === '.titlebar') return titlebar;
      if (sel === '.win-controls') return findByClass(body, 'win-controls');
      return null;
    },
  };
  return {document, titlebar, body};
}

// Loads the bridge as the given platform would see it and returns the window-call log.
function loadBridge(platform, dom) {
  const calls = {toggleMaximize: 0, minimize: 0, close: 0};
  const win = {
    minimize() { calls.minimize++; },
    toggleMaximize() { calls.toggleMaximize++; },
    close() { calls.close++; },
    isMaximized: async () => false,
    onResized() {},
  };
  const sandbox = {
    window: {
      __TAURI_INTERNALS__: {metadata: {currentPlatform: platform}},
      __TAURI__: {
        core: {invoke: async () => ({})},
        event: {listen: async () => () => {}},
        webview: {getCurrentWebview: () => ({})},
        window: {getCurrentWindow: () => win},
      },
      innerWidth: 1200,
      innerHeight: 800,
      addEventListener() {},
      dispatchEvent() {},
      getSelection: () => ({toString: () => ''}),
    },
    document: dom.document,
    navigator: {userAgent: 'test', clipboard: {writeText: async () => {}}},
  };
  vm.createContext(sandbox);
  vm.runInContext(bridgeSrc, sandbox);
  return {calls, win, sandbox};
}

const fire = (el, name) => (el.listeners[name] || []).forEach(fn => fn({}));

test('Windows gets the window controls and a titlebar double-click that maximizes', () => {
  const dom = makeDom();
  const {calls} = loadBridge('windows', dom);
  const controls = dom.document.querySelector('.win-controls');
  assert.ok(controls, 'window controls are mounted');
  assert.deepEqual(controls.children.map(b => b.getAttribute('aria-label')), ['Minimize', 'Maximize', 'Close']);

  const maxBtn = controls.children.find(b => String(b.className).includes('win-max'));
  fire(maxBtn, 'click');
  assert.equal(calls.toggleMaximize, 1, 'the maximize button toggles the window');

  assert.ok(dom.titlebar.listeners.dblclick?.length, 'the titlebar has a double-click handler');
  fire(dom.titlebar, 'dblclick');
  assert.equal(calls.toggleMaximize, 2, 'a double-click on the titlebar maximizes or restores');
});

test('Linux gets the same chrome', () => {
  const dom = makeDom();
  const {calls} = loadBridge('linux', dom);
  assert.ok(dom.document.querySelector('.win-controls'), 'window controls are mounted on Linux');
  fire(dom.titlebar, 'dblclick');
  assert.equal(calls.toggleMaximize, 1);
});

test('macOS keeps its system chrome: no controls and no double-click handler', () => {
  const dom = makeDom();
  loadBridge('macos', dom);
  assert.equal(dom.document.querySelector('.win-controls'), null, 'macOS mounts no injected controls');
  assert.ok(!dom.titlebar.listeners.dblclick?.length, 'macOS keeps its own titlebar behavior');
});
