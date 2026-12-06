import { readFileSync } from 'node:fs'
import vm from 'node:vm'
import assert from 'node:assert/strict'
import { test } from 'node:test'
import ts from 'typescript'
import { existsSync } from 'node:fs'

test('admin actions require confirmation and stop on access errors', async () => {
  const file = new URL('../src/components/AdminPanel.vue', import.meta.url)
  assert.ok(existsSync(file), 'admin page must exist')
  const source = readFileSync(file, 'utf8').match(/<script setup lang="ts">([\s\S]*?)<\/script>/)[1].replace(/^import .*$/gm, '')
  const calls = []
  let confirmed = false
  let emailFocused = false
  const context = {
    ref: value => ({ value }), onMounted() {}, onUnmounted() {},
    nextTick: callback => Promise.resolve().then(callback),
    defineProps: () => ({ viewer: { id: '1', role: 'admin' } }), defineEmits: () => (...args) => calls.push(args),
    window: { confirm: () => confirmed }, AbortController,
    photoMapApi: { changeAccountState: async (...args) => calls.push(args), listAccounts: async () => [], listAudit: async () => [] },
    isApiError: (error, status) => error.status === status, errorMessage: error => error.message,
    fieldErrors: () => ({}),
  }
  vm.runInNewContext(ts.transpile(source + '\nglobalThis.api = { changeState, handleError, denied, accounts, audit, save, draft, edited, errors, error, offsets, tab, query, search, changePage, auditTarget, emailInput: typeof emailInput === "undefined" ? null : emailInput };', { target: ts.ScriptTarget.ES2022 }), context)
  const api = context.api
  if (api.emailInput) api.emailInput.value = { focus() { emailFocused = true } }
  context.photoMapApi.listAccounts = async (q, signal, limit, offset) => {
    assert.equal(limit, 50)
    assert.equal(offset, api.offsets.value.users)
    return Array.from({ length: 50 }, (_, id) => ({ id: String(id) }))
  }
  api.accounts.value = Array(50).fill({})
  for (let page = 0; page < 11; page++) await api.changePage(1)
  assert.equal(api.offsets.value.users, 550)
  api.query.value = ' new search '
  await api.search()
  assert.equal(api.offsets.value.users, 0)
  api.tab.value = 'audit'
  api.audit.value = Array(50).fill({})
  await api.changePage(1)
  assert.equal(api.offsets.value.audit, 50)
  await api.changePage(1)
  assert.equal(api.offsets.value.audit, 50, 'short page is the end')
  await api.changePage(-1)
  assert.equal(api.offsets.value.audit, 0)
  assert.equal(api.auditTarget({ action: 'photo.edit', targetId: '42' }), 'Фото №42')
  assert.equal(api.auditTarget({ action: 'update', targetId: '42' }), 'Пользователь №42')
  api.tab.value = 'users'
  await context.api.changeState({ id: '2', name: 'Test' }, 'delete')
  assert.equal(calls.length, 0)
  confirmed = true
  await context.api.changeState({ id: '2', name: 'Test' }, 'delete')
  assert.ok(calls.some(call => call[0] === '2' && call[1] === 'delete'))
  context.api.edited.value = { id: '1', name: 'Admin', email: 'a@b.test', role: 'admin' }
  context.api.draft.value = { name: 'Admin', email: 'new@b.test', role: 'admin' }
  confirmed = false
  context.photoMapApi.updateAccount = async () => { assert.fail('cancelled update must not send a request') }
  await context.api.save()
  confirmed = true
  for (const code of ['protected_admin', 'email_exists']) {
    context.photoMapApi.updateAccount = async () => { throw { status: 409, code, message: code } }
    await context.api.save()
    assert.equal(context.api.edited.value.id, '1')
    assert.equal(context.api.draft.value.email, 'new@b.test')
    assert.equal(context.api.denied.value, false)
    if (code === 'email_exists') {
      assert.ok(context.api.errors.value.email)
      assert.equal(emailFocused, true)
    }
  }
  context.photoMapApi.updateAccount = async (_, body) => ({ id: '1', ...body })
  await context.api.save()
  assert.ok(calls.some(call => call[0] === 'sessionExpired'))
  const count = calls.length
  await context.api.changeState({ id: '2', name: 'Test' }, 'ban')
  assert.equal(calls.length, count, 'revoked access cannot mutate accounts')
  context.api.accounts.value = [{ id: '2' }]
  context.api.handleError({ status: 403, message: 'Forbidden' })
  assert.equal(context.api.denied.value, true)
  assert.equal(context.api.accounts.value.length, 0)
  context.api.handleError({ status: 401 })
  assert.ok(calls.some(call => call[0] === 'sessionExpired'))
})

test('admin requests match backend methods, paths and encoded searches', async () => {
  const source = readFileSync(new URL('../src/api/photomap.ts', import.meta.url), 'utf8').replace(/import[\s\S]*?from ['"][^'"]+['"]/g, '').replace(/export /g, '')
  const calls = []
  const context = { URLSearchParams, apiBase: '/api', request: (...args) => { calls.push(args); return Promise.resolve(args[1]?.method === 'PATCH' ? { id: '12', name: 'Admin', email: 'a@b.test', role: 'admin', banned: false } : []) } }
  vm.runInNewContext(ts.transpile(source + '\nglobalThis.api = photoMapApi'), context)
  const api = context.api
  assert.equal(typeof api.listAccounts, 'function')
  await api.listAccounts('a+b@site.test', undefined, 50, 550)
  assert.equal(new URL(calls.at(-1)[0], 'http://local').searchParams.get('q'), 'a+b@site.test')
  assert.equal(new URL(calls.at(-1)[0], 'http://local').searchParams.get('offset'), '550')
  assert.equal(new URL(calls.at(-1)[0], 'http://local').searchParams.get('limit'), '50')
  await api.updateAccount('12', { role: 'admin' })
  assert.equal(calls.at(-1)[0], '/admin/users/12')
  assert.equal(calls.at(-1)[1].method, 'PATCH')
  for (const action of ['ban', 'unban', 'delete']) {
    await api.changeAccountState('12', action)
    assert.equal(calls.at(-1)[0], `/admin/users/12${action === 'delete' ? '' : '/' + action}`)
    assert.equal(calls.at(-1)[1].method, action === 'delete' ? 'DELETE' : 'POST')
  }
  await api.listAudit(undefined, 50, 600)
  assert.equal(calls.at(-1)[0], '/admin/audit?limit=50&offset=600')
  await api.listModerationPhotos('published', undefined, '42 & tower')
  const url = new URL(calls.at(-1)[0], 'http://local')
  assert.equal(url.searchParams.get('status'), 'published')
  assert.equal(url.searchParams.get('query'), '42 & tower')
})

test('admin wrappers reject malformed successful responses before rendering', async () => {
  const source = readFileSync(new URL('../src/api/photomap.ts', import.meta.url), 'utf8').replace(/import[\s\S]*?from ['"][^'"]+['"]/g, '').replace(/export /g, '')
  let response
  const context = { URLSearchParams, apiBase: '/api', request: async () => response }
  vm.runInNewContext(ts.transpile(source + '\nglobalThis.api = photoMapApi'), context)
  const account = { id: '12', name: 'Name', email: 'a@b.test', role: 'admin', banned: false }
  const entry = { id: '1', actorId: '2', targetId: '3', action: 'photo.edit', createdAt: 1700000000 }
  for (const row of [null, [], {}, { ...account, id: 12 }, { ...account, name: null }, { ...account, email: 2 }, { ...account, role: 'root' }, { ...account, banned: 'false' }]) {
    response = row
    await assert.rejects(() => context.api.updateAccount('12', account), /неожиданном формате/)
    response = [row]
    await assert.rejects(() => context.api.listAccounts(), /неожиданном формате/)
  }
  for (const list of [null, {}, 'bad']) {
    response = list
    await assert.rejects(() => context.api.listAccounts(), /неожиданном формате/)
    await assert.rejects(() => context.api.listAudit(), /неожиданном формате/)
  }
  for (const row of [null, {}, { ...entry, actorId: 2 }, { ...entry, targetId: null }, { ...entry, id: 1 }, { ...entry, action: null }, ...[null, 'today', NaN, Infinity, 1.5, Number.MAX_SAFE_INTEGER, 8640000000001].map(createdAt => ({ ...entry, createdAt }))]) {
    response = [row]
    await assert.rejects(() => context.api.listAudit(), /неожиданном формате/)
  }
  response = [account]
  assert.deepEqual(await context.api.listAccounts(), response)
  response = [entry]
  assert.deepEqual(await context.api.listAudit(), response)
  response = account
  assert.deepEqual(await context.api.updateAccount('12', account), response)
})
