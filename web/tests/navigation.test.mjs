import { readFileSync } from 'node:fs'
import vm from 'node:vm'
import assert from 'node:assert/strict'
import { test } from 'node:test'
import ts from 'typescript'

const app = readFileSync(new URL('../src/App.vue', import.meta.url), 'utf8')
const panels = readFileSync(new URL('../src/components/AccountPanels.vue', import.meta.url), 'utf8')
function setup(storage = { getItem: () => null, setItem() {} }) {
  const calls = []
  const location = { pathname: '/account', hash: '' }
  const focused = []
  const context = {
    ref: value => ({ value }), shallowRef: value => ({ value }), watch() {}, onMounted() {}, onUnmounted() {},
    nextTick: callback => Promise.resolve().then(callback),
    localStorage: storage, window: { location }, document: { documentElement: { dataset: {} }, querySelector: () => ({ focus: () => focused.push('main') }) },
    history: { pushState(_, __, path) { calls.push(path); location.pathname = path } },
    usePhotoMap: () => ({ select: (...args) => calls.push(args) }),
  }
  const source = app.match(/<script setup lang="ts">([\s\S]*?)<\/script>/)[1].replace(/^import .*$/gm, '')
  vm.runInNewContext(ts.transpile(source + '\nglobalThis.api = { theme, route, panel, viewer, picking, query, navigate, syncRoute, toggleTheme, startUpload, choosePoint, searchPhoto, openPhoto, followLink: typeof followLink === "function" ? followLink : undefined };'), context)
  return { ...context.api, calls, location, focused }
}

test('navigation focuses rendered main, modified clicks do not', async () => {
  const state = setup()
  state.navigate('/admin')
  assert.equal(state.focused.length, 0)
  await Promise.resolve()
  assert.equal(state.focused.length, 1)
  state.followLink({ button: 0, ctrlKey: true }, '/account')
  await Promise.resolve()
  assert.equal(state.focused.length, 1)
})

test('storage failures and invalid saved themes do not break startup or switching', () => {
  for (const saved of [null, 'garbage', 'light', 'dark']) {
    const state = setup({ getItem: () => saved, setItem() { throw Error('denied') } })
    assert.equal(state.theme.value, saved === 'dark' ? 'dark' : 'light')
    assert.doesNotThrow(() => state.toggleTheme())
  }
  assert.equal(setup({ getItem() { throw Error('denied') } }).theme.value, 'light')
})
test('upload and point selection return to map', () => {
  for (const action of ['startUpload', 'choosePoint']) {
    for (const path of ['/account', '/moderation']) {
      const state = setup()
      state.navigate(path)
      state.viewer.value = { id: 1 }
      state[action]()
      assert.equal(state.route.value, '/')
      assert.equal(state.picking.value, true)
    }
  }
})
test('photo search preserves selected ID and reveals map', () => {
  const state = setup()
  state.query.value = '#42'
  state.searchPhoto()
  assert.equal(state.route.value, '/')
  assert.doesNotMatch(app, /@click\.prevent="navigate/)
  assert.equal(state.calls.at(-1)[0], 42)
  state.navigate('/')
  assert.equal(state.calls.filter(value => value === '/').length, 1)
})
test('back navigation closes modal', () => {
  const state = setup()
  state.panel.value = 'auth'
  state.location.pathname = '/moderation'
  state.syncRoute()
  assert.equal(state.route.value, '/moderation')
  assert.equal(state.panel.value, null)
})
test('trailing slashes resolve known routes and unknown routes have a visible fallback', () => {
  for (const path of ['/account', '/moderation', '/admin', '']) {
    const state = setup()
    state.location.pathname = path + '/'
    state.syncRoute()
    assert.equal(state.route.value, path || '/')
  }
  assert.match(app, /Страница не найдена/)
})
test('modified link clicks stay native', () => {
  for (const modifier of ['ctrlKey', 'metaKey', 'shiftKey', 'altKey']) {
    const state = setup()
    state.followLink({ button: 0, [modifier]: true, preventDefault() { assert.fail('native click prevented') } }, '/')
    assert.equal(state.calls.length, 0)
  }
  const state = setup()
  let prevented = false
  state.followLink({ button: 0, preventDefault() { prevented = true } }, '/')
  assert.equal(prevented, true)
  assert.equal(state.route.value, '/')
})
test('page panel uses section, unique label and only emits photo ID once', () => {
  assert.match(panels, /:is="standalone \? 'section' : 'dialog'"/)
  assert.match(panels, /useId\(\)/)
  const events = []
  const body = panels.match(/function openPhoto\(id: number\) \{([\s\S]*?)\n\}/)[1]
  vm.runInNewContext(`function openPhoto(id) {${body}}; openPhoto(42)`, { busy: { value: false }, emit: (...args) => events.push(args), close: () => events.push(['close']) })
  assert.deepEqual(events, [['openPhoto', 42]])
  vm.runInNewContext(`function openPhoto(id) {${body}}; openPhoto(43)`, { busy: { value: true }, emit: () => assert.fail('busy panel must not navigate') })
  assert.equal((app.match(/@open-photo="openPhoto\(\$event, true\)"/g) || []).length, 2)
})
test('admin inherits moderator UI permissions', () => {
  const types = readFileSync(new URL('../src/api/types.ts', import.meta.url), 'utf8')
  assert.match(types, /role: 'user' \| 'moderator' \| 'admin'/)
  for (const source of [app, panels]) assert.match(source, /role === 'admin'/)
})
test('dark primary button meets AA in normal and hover states', () => {
  const css = readFileSync(new URL('../src/style.css', import.meta.url), 'utf8')
  const dark = css.match(/:root\[data-theme="dark"\] \{([^}]+)\}/)[1]
  const foreground = dark.match(/--on-accent: (#[\da-f]+)/)?.[1] || '#ffffff'
  function luminance(hex) {
    const rgb = hex.slice(1).match(/../g).map(value => parseInt(value, 16) / 255).map(value => value <= .04045 ? value / 12.92 : ((value + .055) / 1.055) ** 2.4)
    return rgb[0] * .2126 + rgb[1] * .7152 + rgb[2] * .0722
  }
  for (const token of ['accent', 'accent-hover']) {
    const background = dark.match(new RegExp(`--${token}: (#[\\da-f]+)`))[1]
    const values = [luminance(foreground), luminance(background)].sort((a, b) => b - a)
    assert.ok((values[0] + .05) / (values[1] + .05) >= 4.5)
  }
  assert.match(css, /color: var\(--on-accent\)/)
})
