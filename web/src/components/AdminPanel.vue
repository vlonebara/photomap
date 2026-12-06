<script setup lang="ts">
import { nextTick, onMounted, onUnmounted, ref } from 'vue'
import { errorMessage, fieldErrors, isApiError } from '../api/client'
import { photoMapApi } from '../api/photomap'
import type { Account, AccountAction, AccountPatch, AuditEntry, Viewer } from '../api/types'
import FieldError from './FieldError.vue'

const props = defineProps<{ viewer: Viewer }>()
const emit = defineEmits<{ sessionExpired: []; session: [viewer: Viewer]; changed: [] }>()
const accounts = ref<Account[]>([])
const audit = ref<AuditEntry[]>([])
const query = ref('')
const appliedQuery = ref('')
const offsets = ref({ users: 0, audit: 0 })
const pageSize = 50
const tab = ref<'users' | 'audit'>('users')
const loading = ref(false)
const busy = ref(false)
const denied = ref(false)
const error = ref('')
const notice = ref('')
const errors = ref<Record<string, string>>({})
const edited = ref<Account | null>(null)
const emailInput = ref<HTMLInputElement | null>(null)
const draft = ref<AccountPatch>({ name: '', email: '', role: 'user' })
let request: AbortController | null = null
const actions: Record<string, string> = { update: 'Изменение профиля', ban: 'Блокировка', unban: 'Разблокировка', delete: 'Удаление', 'photo.edit': 'Изменение фото', 'photo.approve': 'Одобрение фото', 'photo.reject': 'Отклонение фото', 'photo.restore': 'Восстановление фото', 'photo.unpublish': 'Снятие фото с карты' }

function auditTarget(entry: AuditEntry) {
  return `${entry.action.startsWith('photo.') ? 'Фото' : 'Пользователь'} №${entry.targetId}`
}

function search() {
  appliedQuery.value = query.value.trim()
  offsets.value.users = 0
  return reload()
}

function changePage(direction: -1 | 1) {
  if (busy.value || loading.value) return
  const rows = tab.value === 'users' ? accounts.value : audit.value
  if (direction === 1 && rows.length < pageSize) return
  offsets.value[tab.value] = Math.max(0, Math.min(100000, offsets.value[tab.value] + direction * pageSize))
  return reload()
}

function handleError(cause: unknown) {
  if (isApiError(cause, 401) || isApiError(cause, 403)) {
    denied.value = true
    accounts.value = []
    audit.value = []
    edited.value = null
    request?.abort()
    if (isApiError(cause, 401)) emit('sessionExpired')
    error.value = 'Доступ к администрированию закрыт. Войдите с правами администратора.'
  } else {
    error.value = errorMessage(cause)
    errors.value = fieldErrors(cause)
    if (isApiError(cause, 409) && typeof cause === 'object' && cause !== null && 'code' in cause) {
      if (cause.code === 'email_exists') {
        errors.value.email = 'Этот email уже зарегистрирован.'
        void nextTick(() => emailInput.value?.focus())
      }
      if (cause.code === 'protected_admin') error.value = 'Главного администратора нельзя блокировать, удалять или понижать в роли.'
    }
  }
}

async function reload() {
  if (denied.value || props.viewer.role !== 'admin') return
  request?.abort()
  const current = new AbortController()
  request = current
  loading.value = true
  error.value = ''
  try {
    if (tab.value === 'users') {
      const rows = await photoMapApi.listAccounts(appliedQuery.value, current.signal, pageSize, offsets.value.users)
      if (!current.signal.aborted) accounts.value = rows
    } else {
      const rows = await photoMapApi.listAudit(current.signal, pageSize, offsets.value.audit)
      if (!current.signal.aborted) audit.value = rows
    }
  } catch (cause) {
    if (!current.signal.aborted) handleError(cause)
  } finally {
    if (request === current) loading.value = false
  }
}

function selectTab(value: 'users' | 'audit') {
  tab.value = value
  edited.value = null
  notice.value = ''
  void reload()
}

function edit(account: Account) {
  edited.value = account
  draft.value = { name: account.name, email: account.email, role: account.role }
  error.value = ''
  errors.value = {}
  notice.value = ''
}

async function perform(action: () => Promise<void>) {
  if (busy.value || denied.value || props.viewer.role !== 'admin') return
  busy.value = true
  error.value = ''
  errors.value = {}
  notice.value = ''
  try {
    await action()
    emit('changed')
    await reload()
  } catch (cause) {
    handleError(cause)
  } finally {
    busy.value = false
  }
}

function save() {
  const account = edited.value
  if (!account) return
  const body = { ...draft.value, name: draft.value.name.trim(), email: draft.value.email.trim() }
  const changesAccess = body.role !== account.role || body.email !== account.email
  if (changesAccess && !window.confirm(`Изменить email или роль пользователя «${account.name}»? Его активные сессии будут завершены.`)) return
  return perform(async () => {
    const result = await photoMapApi.updateAccount(account.id, body)
    edited.value = null
    notice.value = 'Профиль сохранён.'
    if (account.id === props.viewer.id) {
      if (changesAccess) {
        denied.value = true
        emit('sessionExpired')
      } else emit('session', result)
    }
  })
}

function changeState(account: Account, action: AccountAction) {
  const description = action === 'delete'
    ? 'Удаление необратимо: профиль будет обезличен, фотографии останутся у системного аккаунта.'
    : action === 'ban'
      ? 'Вход будет запрещён, сессии завершены, фотографии переданы системному аккаунту до разблокировки.'
      : 'Вход будет разрешён, переданные при блокировке фотографии вернутся пользователю.'
  if (!window.confirm(`${actions[action]}: ${account.name} (ID ${account.id}). ${description} Продолжить?`)) return
  return perform(async () => {
    await photoMapApi.changeAccountState(account.id, action)
    notice.value = 'Действие выполнено.'
    if (account.id === props.viewer.id && action !== 'unban') {
      denied.value = true
      emit('sessionExpired')
    }
  })
}

onMounted(reload)
onUnmounted(() => request?.abort())
</script>

<template>
  <section class="account-panel account-panel-standalone admin-panel" aria-label="Управление пользователями">
    <div class="panel-content">
      <p v-if="denied || viewer.role !== 'admin'" class="panel-error" role="alert">Доступ разрешён только администраторам.</p>
      <template v-else>
        <nav class="panel-filters" aria-label="Разделы администрирования">
          <button type="button" class="button" :aria-pressed="tab === 'users'" :disabled="busy" @click="selectTab('users')">Пользователи</button>
          <button type="button" class="button" :aria-pressed="tab === 'audit'" :disabled="busy" @click="selectTab('audit')">Аудит</button>
        </nav>
        <p v-if="notice" role="status">{{ notice }}</p>
        <div v-if="error" class="panel-list-error"><p class="panel-error" role="alert">{{ error }}</p><button class="button" type="button" :disabled="busy || loading" @click="reload">Повторить</button></div>
        <form v-if="edited" class="panel-auth-form" @submit.prevent="save">
          <fieldset class="panel-form" :disabled="busy">
            <h2>Пользователь №{{ edited.id }}</h2>
            <label>Имя<input v-model="draft.name" class="field" required :aria-invalid="Boolean(errors.name)" /><FieldError :message="errors.name" /></label>
            <label>Email<input ref="emailInput" v-model="draft.email" class="field" type="email" required :aria-invalid="Boolean(errors.email)" /><FieldError :message="errors.email" /></label>
            <label>Роль<select v-model="draft.role" class="field" :aria-invalid="Boolean(errors.role)"><option value="user">Пользователь</option><option value="moderator">Модератор</option><option value="admin">Администратор</option></select><FieldError :message="errors.role" /></label>
            <p class="panel-hint">Смена email или роли завершит сессии пользователя. Последнего активного администратора нельзя лишить доступа.</p>
            <div class="panel-actions"><button class="button" type="button" @click="edited = null">Отмена</button><button class="button button-primary" type="submit">{{ busy ? 'Сохраняем…' : 'Сохранить' }}</button></div>
          </fieldset>
        </form>
        <template v-else>
          <form v-if="tab === 'users'" class="panel-form panel-auth-form" role="search" @submit.prevent="search">
            <label>Поиск пользователей<input v-model="query" class="field" type="search" placeholder="ID, имя или email" :disabled="busy" /></label>
            <div class="panel-actions"><button class="button" :disabled="busy || loading" type="submit">Найти</button></div>
          </form>
          <p v-if="loading" class="panel-empty" role="status">Загружаем…</p>
          <template v-else-if="!error">
            <template v-if="tab === 'users'">
              <p v-if="!accounts.length" class="panel-empty">Пользователи не найдены.</p>
              <ul v-else class="panel-list">
                <li v-for="account in accounts" :key="account.id" class="admin-user">
                  <strong>{{ account.name }}</strong><p class="panel-hint">№{{ account.id }} · {{ account.email }}</p><p class="panel-status">{{ account.role }} · {{ account.banned ? 'Заблокирован' : 'Активен' }}</p>
                  <div class="panel-actions"><button class="button" type="button" :disabled="busy" @click="edit(account)">Изменить</button><button class="button" type="button" :disabled="busy" @click="changeState(account, account.banned ? 'unban' : 'ban')">{{ account.banned ? 'Разблокировать' : 'Заблокировать' }}</button><button class="button" type="button" :disabled="busy" @click="changeState(account, 'delete')">Удалить</button></div>
                </li>
              </ul>
            </template>
            <template v-else>
              <p class="panel-hint">Действия от новых к старым. Исполнитель и объект действия указаны по ID.</p>
              <p v-if="!audit.length" class="panel-empty">Действий пока нет.</p>
              <ol v-else class="panel-list"><li v-for="entry in audit" :key="entry.id" class="admin-user"><strong>{{ actions[entry.action] || entry.action }}</strong><p class="panel-hint">Исполнитель №{{ entry.actorId }} · {{ auditTarget(entry) }}</p><time :datetime="new Date(entry.createdAt * 1000).toISOString()">{{ new Date(entry.createdAt * 1000).toLocaleString('ru-RU') }}</time></li></ol>
            </template>
          </template>
          <nav class="panel-actions" aria-label="Страницы списка">
            <button class="button" type="button" :disabled="busy || loading || offsets[tab] === 0" @click="changePage(-1)">Назад</button>
            <span class="panel-hint" aria-live="polite">Страница {{ offsets[tab] / pageSize + 1 }}</span>
            <button class="button" type="button" :disabled="busy || loading || Boolean(error) || offsets[tab] >= 100000 || (tab === 'users' ? accounts.length : audit.length) < pageSize" @click="changePage(1)">Далее</button>
          </nav>
        </template>
      </template>
    </div>
  </section>
</template>

<style>
.admin-panel .admin-user { padding: 16px 0; border-top: 1px solid var(--line); overflow-wrap: anywhere; }
.admin-panel .admin-user .panel-actions { margin-top: 12px; justify-content: flex-start; }
.admin-panel time { color: var(--muted); font-size: .85rem; }
</style>
