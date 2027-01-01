<script setup lang="ts">
import { computed, h, nextTick, onMounted, ref, watch } from 'vue'
import { VueDraggable } from 'vue-draggable-plus'
import type { DropdownOption } from 'naive-ui'
import { NDropdown, NEllipsis, useDialog, useMessage } from 'naive-ui'
import EditSelfAppModal from './EditSelfAppModal.vue'
import { SvgIcon } from '@/components/common'
import { deleteSelfApps, getSelfAppList, probeSelfApps, saveSelfAppSort } from '@/api/panel/selfApp'
import { useCloudBrowserStore } from '@/store'
import { isSafeNavigationUrl } from '@/utils/cmn'
import { t } from '@/locales'

const props = defineProps<{
  isLoggedIn: boolean
  isCleanMode: boolean
  searchKeyword: string
}>()

const emit = defineEmits<{
  (e: 'match-count', count: number): void
  (e: 'layout-change'): void
}>()

const ms = useMessage()
const dialog = useDialog()
const cloudBrowserStore = useCloudBrowserStore()

const cardMenuShow = ref(false)
const cardMenuX = ref(0)
const cardMenuY = ref(0)
const cardMenuApp = ref<Panel.SelfApp | null>(null)

const COLLAPSE_STORAGE_KEY = 'sp_home_self_apps_collapsed_v1'
const GROUPED_STORAGE_KEY = 'sp_home_self_apps_grouped_v1'
const LOCAL_LAUNCHER_BASE = 'http://127.0.0.1:19888'
type FilterStage = 'all' | 'online' | 'local'

interface LocalLauncherItem {
  id: string
  title: string
  port: number
  url: string
  autoStart: boolean
  running: boolean
  managed: boolean
  available: boolean
}

function loadCollapsedState(): boolean {
  try {
    return window.localStorage.getItem(COLLAPSE_STORAGE_KEY) === '1'
  }
  catch {
    return false
  }
}

function saveCollapsedState(val: boolean) {
  try {
    window.localStorage.setItem(COLLAPSE_STORAGE_KEY, val ? '1' : '0')
  }
  catch {
    // ignore storage errors
  }
}

function loadGroupedState(): boolean {
  try {
    const raw = window.localStorage.getItem(GROUPED_STORAGE_KEY)
    return raw === null ? true : raw === '1'
  }
  catch {
    return true
  }
}

function saveGroupedState(val: boolean) {
  try {
    window.localStorage.setItem(GROUPED_STORAGE_KEY, val ? '1' : '0')
  }
  catch {
    // ignore storage errors
  }
}

const loading = ref(false)
const probing = ref(false)
const collapsed = ref(loadCollapsedState())
const groupedView = ref(loadGroupedState())
const activeFilter = ref<FilterStage>('all')
const apps = ref<Panel.SelfApp[]>([])
const probeMap = ref<Record<number, Panel.SelfAppProbeItem>>({})
const localLauncherOnline = ref(false)
const localAppByPort = ref<Record<number, LocalLauncherItem>>({})
const localBusyByPort = ref<Record<number, 'starting' | 'stopping'>>({})
const editModalShow = ref(false)
const editingApp = ref<Panel.SelfApp | null>(null)
const isDragging = ref(false)

const normalizedKeyword = computed(() => props.searchKeyword.trim().toLowerCase())

const isOnlineDeployed = (app: Panel.SelfApp) =>
  Boolean((app.domainUrl && app.domainUrl.trim()) || app.deployStage === 'online' || app.deployStage === 'vps')

const onlineCount = computed(() => apps.value.filter(isOnlineDeployed).length)
const localOnlyCount = computed(() => apps.value.length - onlineCount.value)

const filteredApps = computed<Panel.SelfApp[]>(() => {
  const kw = normalizedKeyword.value
  return apps.value.filter((app) => {
    if (!kw) {
      if (activeFilter.value === 'online' && !isOnlineDeployed(app))
        return false
      if (activeFilter.value === 'local' && isOnlineDeployed(app))
        return false
    }
    if (!kw)
      return true
    const haystack = [
      app.title,
      app.subtitle,
      app.category,
      app.stack,
      app.domainUrl,
      app.vpsEndpoint,
      app.localPort,
      app.repoUrl,
      app.note,
    ]
      .filter(Boolean)
      .join(' ')
      .toLowerCase()
    return haystack.includes(kw)
  })
})

const canDrag = computed(() =>
  props.isLoggedIn && !normalizedKeyword.value && activeFilter.value === 'all' && !collapsed.value && !groupedView.value,
)

const draggableApps = computed<Panel.SelfApp[]>({
  get: () => filteredApps.value,
  set: (next) => {
    if (!canDrag.value)
      return
    apps.value = next
  },
})

type SceneKey = 'personal' | 'medical' | 'office' | 'other'

function resolveSceneKey(app: Panel.SelfApp): SceneKey {
  const cat = (app.category || '').trim()
  const title = (app.title || '').toLowerCase()
  if (cat === '本机办公' || cat === '办公助手' || title.includes('oa ') || title.includes('oa销售') || title.includes('报销'))
    return 'office'
  if (cat === '个人与家庭' || cat === '导航中枢' || cat === '个人应用' || cat === '家庭影音')
    return 'personal'
  if (cat === '医疗与商业' || cat === '医疗平台' || cat === '维瑞派')
    return 'medical'
  if (cat === '效率工具') {
    if (title.includes('chrome') || title.includes('veriday') || title.includes('派序') || title.includes('dlna') || title.includes('投屏'))
      return 'personal'
    return 'office'
  }
  return 'other'
}

interface SelfAppSceneGroup {
  key: SceneKey
  title: string
  icon: string
  items: Panel.SelfApp[]
}

const groupedAppSections = computed<SelfAppSceneGroup[]>(() => {
  const buckets: Record<SceneKey, Panel.SelfApp[]> = {
    personal: [],
    medical: [],
    office: [],
    other: [],
  }
  for (const app of filteredApps.value)
    buckets[resolveSceneKey(app)].push(app)

  const defs: Array<{ key: SceneKey; title: string; icon: string }> = [
    { key: 'personal', title: t('selfApps.groupPersonal'), icon: 'lucide:sparkles' },
    { key: 'medical', title: t('selfApps.groupMedical'), icon: 'lucide:activity' },
    { key: 'office', title: t('selfApps.groupOffice'), icon: 'lucide:laptop' },
    { key: 'other', title: t('selfApps.groupOther'), icon: 'lucide:box' },
  ]
  return defs
    .filter(d => buckets[d.key].length > 0)
    .map(d => ({ ...d, items: buckets[d.key] }))
})

const shouldRenderGrouped = computed(() =>
  groupedView.value && !normalizedKeyword.value && groupedAppSections.value.length > 1,
)

function extractAppLocalPort(app: Panel.SelfApp): number | null {
  const fromField = (app.localPort || '').match(/\d{2,5}/)?.[0]
  if (fromField)
    return Number(fromField)
  const fromUrl = (app.localUrl || '').match(/:(\d{2,5})\b/)?.[1]
  if (fromUrl)
    return Number(fromUrl)
  return null
}

function getLocalLauncherEntry(app: Panel.SelfApp): LocalLauncherItem | null {
  if (!localLauncherOnline.value)
    return null
  if (isOnlineDeployed(app) || (app.vpsEndpoint && app.vpsEndpoint.trim()))
    return null
  const port = extractAppLocalPort(app)
  if (!port)
    return null
  return localAppByPort.value[port] || null
}

async function fetchLocalLauncherStatus(silent = true) {
  try {
    const controller = new AbortController()
    const timer = window.setTimeout(() => controller.abort(), 1400)
    const res = await fetch(`${LOCAL_LAUNCHER_BASE}/api/status`, {
      method: 'GET',
      signal: controller.signal,
    })
    window.clearTimeout(timer)
    if (!res.ok) {
      localLauncherOnline.value = false
      localAppByPort.value = {}
      return
    }
    const json = await res.json()
    if (json?.ok && Array.isArray(json.apps)) {
      const next: Record<number, LocalLauncherItem> = {}
      for (const item of json.apps as LocalLauncherItem[]) {
        if (item.port)
          next[item.port] = item
      }
      localAppByPort.value = next
      localLauncherOnline.value = true
      return
    }
  }
  catch {
    if (!silent)
      ms.info(t('selfApps.localLauncherOffline'))
  }
  localLauncherOnline.value = false
  localAppByPort.value = {}
}

async function handleStartLocalApp(app: Panel.SelfApp, openAfterStart = true) {
  const entry = getLocalLauncherEntry(app)
  if (!entry)
    return
  if (localBusyByPort.value[entry.port])
    return
  localBusyByPort.value = { ...localBusyByPort.value, [entry.port]: 'starting' }
  try {
    const res = await fetch(`${LOCAL_LAUNCHER_BASE}/api/start`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        'X-Jeff-Launcher': '1',
      },
      body: JSON.stringify({ id: entry.id, port: entry.port }),
    })
    const json = await res.json().catch(() => null)
    if (res.ok && json?.ok) {
      localAppByPort.value = {
        ...localAppByPort.value,
        [entry.port]: { ...entry, running: true, managed: true },
      }
      ms.success(t('selfApps.localStarted', { name: app.title }))
      if (openAfterStart)
        openExternal(app.localUrl || entry.url)
    }
    else {
      ms.error(json?.error || t('selfApps.localStartFailed'))
    }
  }
  catch {
    ms.error(t('selfApps.localStartFailed'))
    fetchLocalLauncherStatus(true)
  }
  finally {
    const next = { ...localBusyByPort.value }
    delete next[entry.port]
    localBusyByPort.value = next
  }
}

async function handleStopLocalApp(app: Panel.SelfApp) {
  const entry = getLocalLauncherEntry(app)
  if (!entry)
    return
  if (localBusyByPort.value[entry.port])
    return
  localBusyByPort.value = { ...localBusyByPort.value, [entry.port]: 'stopping' }
  try {
    const res = await fetch(`${LOCAL_LAUNCHER_BASE}/api/stop`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        'X-Jeff-Launcher': '1',
      },
      body: JSON.stringify({ id: entry.id, port: entry.port }),
    })
    const json = await res.json().catch(() => null)
    if (res.ok && json?.ok) {
      localAppByPort.value = {
        ...localAppByPort.value,
        [entry.port]: { ...entry, running: false, managed: false },
      }
      ms.success(t('selfApps.localStopped', { name: app.title }))
    }
    else {
      ms.error(json?.error || t('selfApps.localStopFailed'))
    }
  }
  catch {
    ms.error(t('selfApps.localStopFailed'))
    fetchLocalLauncherStatus(true)
  }
  finally {
    const next = { ...localBusyByPort.value }
    delete next[entry.port]
    localBusyByPort.value = next
  }
}

function handleCardClick(app: Panel.SelfApp) {
  if (app.domainUrl && app.domainUrl.trim()) {
    openExternal(app.domainUrl)
    return
  }
  const entry = getLocalLauncherEntry(app)
  if (entry && !entry.running) {
    void handleStartLocalApp(app, true)
    return
  }
  openExternal(getPrimaryUrl(app))
}

const shouldHideWhenSearching = computed(() =>
  Boolean(normalizedKeyword.value) && filteredApps.value.length === 0,
)

watch(
  () => filteredApps.value.length,
  (count) => {
    emit('match-count', count)
    emit('layout-change')
  },
  { immediate: true },
)

watch(collapsed, (val) => {
  saveCollapsedState(val)
  emit('layout-change')
})

watch(groupedView, (val) => {
  saveGroupedState(val)
  emit('layout-change')
})

function extractHost(rawUrl?: string): string {
  const s = (rawUrl || '').trim()
  if (!s)
    return ''
  try {
    const u = new URL(s)
    return u.host
  }
  catch {
    return s.replace(/^https?:\/\//i, '').replace(/\/.*$/, '')
  }
}

function getPrimaryUrl(app: Panel.SelfApp): string {
  const candidates = [app.domainUrl, app.localUrl, app.repoUrl]
  for (const c of candidates) {
    const s = (c || '').trim()
    if (s && isSafeNavigationUrl(s))
      return s
  }
  return ''
}

function openExternal(rawUrl?: string) {
  const s = (rawUrl || '').trim()
  if (!s)
    return
  if (!isSafeNavigationUrl(s)) {
    ms.warning(t('common.unsafeUrlBlocked'))
    return
  }
  window.open(s, '_blank', 'noopener,noreferrer')
}

interface SelfAppMenuLink {
  label: string
  url: string
}

function getSelfAppOpenableLinks(app?: Panel.SelfApp | null): SelfAppMenuLink[] {
  if (!app)
    return []
  const list: SelfAppMenuLink[] = []
  const seen = new Set<string>()
  const push = (label: string, raw?: string) => {
    const s = (raw || '').trim()
    if (!s || !isSafeNavigationUrl(s) || seen.has(s))
      return
    seen.add(s)
    list.push({ label, url: s })
  }
  push(t('selfApps.badgeHttps'), app.domainUrl)
  push('GitHub', app.repoUrl)
  push(t('selfApps.badgeLocal'), app.localUrl)
  return list
}

async function openSelfAppInCloudBrowser(rawUrl?: string, instanceId?: number) {
  const s = (rawUrl || '').trim()
  if (!s)
    return
  if (!isSafeNavigationUrl(s)) {
    ms.warning(t('common.unsafeUrlBlocked'))
    return
  }
  const outcome = await cloudBrowserStore.launch(s, instanceId)
  if (outcome.ok) {
    if (outcome.reused)
      ms.success(t('cloudBrowser.singleTabReusedToast'))
  }
  else if (outcome.message) {
    ms.error(outcome.message)
  }
}

function handleCardContextMenu(e: MouseEvent, app: Panel.SelfApp) {
  if (!props.isLoggedIn)
    return
  const links = getSelfAppOpenableLinks(app)
  if (links.length === 0 && !props.isLoggedIn)
    return
  e.preventDefault()
  e.stopPropagation()
  cardMenuApp.value = app
  cardMenuShow.value = false
  nextTick().then(() => {
    cardMenuX.value = e.clientX
    cardMenuY.value = e.clientY
    cardMenuShow.value = true
  })
}

const cardMenuOptions = computed<DropdownOption[]>(() => {
  const app = cardMenuApp.value
  if (!app)
    return []
  const options: DropdownOption[] = []
  const links = getSelfAppOpenableLinks(app)
  const renderLabel = (label: string, iconName: string, danger = false) =>
    h('div', { class: 'flex items-center gap-2', style: danger ? { color: 'var(--sp-crimson)' } : undefined }, [
      h(SvgIcon, { icon: iconName, style: 'font-size: 14px; opacity: 0.85; flex-shrink: 0;' }),
      h('span', null, label),
    ])

  if (links.length > 0) {
    options.push({
      key: 'open-local',
      label: () => renderLabel(t('cloudBrowser.openInLocalBrowser'), 'lucide:external-link'),
    })
  }

  if (props.isLoggedIn && cloudBrowserStore.hasInstances && links.length > 0) {
    const cbInstances = cloudBrowserStore.instances
    if (links.length === 1 && cbInstances.length === 1) {
      options.push({
        key: `cloud:${cbInstances[0].id}:0`,
        label: () => renderLabel(t('cloudBrowser.openInCloudBrowser'), 'lucide:cloud'),
      })
    }
    else if (links.length === 1) {
      options.push({
        key: 'cloud-root',
        label: () => renderLabel(t('cloudBrowser.openInCloudBrowser'), 'lucide:cloud'),
        children: cbInstances.map(inst => ({
          key: `cloud:${inst.id}:0`,
          label: () => renderLabel(inst.regionTag ? `${inst.name} (${inst.regionTag})` : inst.name, 'lucide:globe'),
        })),
      })
    }
    else if (cbInstances.length === 1) {
      options.push({
        key: 'cloud-root',
        label: () => renderLabel(t('cloudBrowser.openInCloudBrowser'), 'lucide:cloud'),
        children: links.map((lk, idx) => ({
          key: `cloud:${cbInstances[0].id}:${idx}`,
          label: () => renderLabel(`${lk.label}: ${extractHost(lk.url)}`, 'lucide:cloud'),
        })),
      })
    }
    else {
      options.push({
        key: 'cloud-root',
        label: () => renderLabel(t('cloudBrowser.openInCloudBrowser'), 'lucide:cloud'),
        children: links.map((lk, idx) => ({
          key: `cloud-link:${idx}`,
          label: () => renderLabel(`${lk.label}: ${extractHost(lk.url)}`, 'lucide:link'),
          children: cbInstances.map(inst => ({
            key: `cloud:${inst.id}:${idx}`,
            label: () => renderLabel(inst.regionTag ? `${inst.name} (${inst.regionTag})` : inst.name, 'lucide:globe'),
          })),
        })),
      })
    }
  }

  if (props.isLoggedIn) {
    if (options.length > 0)
      options.push({ type: 'divider', key: 'div-edit' })
    options.push(
      { key: 'edit', label: () => renderLabel(t('common.edit'), 'lucide:pencil') },
      { key: 'delete', label: () => renderLabel(t('common.delete'), 'lucide:trash-2', true) },
    )
  }
  return options
})

function handleCardMenuSelect(key: string | number) {
  cardMenuShow.value = false
  const app = cardMenuApp.value
  if (!app)
    return
  const keyStr = String(key)
  if (keyStr === 'open-local') {
    openExternal(getPrimaryUrl(app))
    return
  }
  if (keyStr.startsWith('cloud:')) {
    const parts = keyStr.split(':')
    const instId = Number(parts[1]) || undefined
    const linkIdx = Number(parts[2] ?? 0)
    const links = getSelfAppOpenableLinks(app)
    const target = links[linkIdx] || links[0]
    if (target?.url)
      void openSelfAppInCloudBrowser(target.url, instId)
    return
  }
  if (keyStr === 'edit')
    handleOpenEdit(app)
  else if (keyStr === 'delete')
    handleDelete(app)
}

function getStatusBadge(app: Panel.SelfApp): {
  kind: 'online' | 'offline' | 'https' | 'vps' | 'mobile' | 'local'
  text: string
  title: string
} {
  const probe = app.id ? probeMap.value[app.id] : undefined
  if (app.domainUrl && app.domainUrl.trim()) {
    if (probe) {
      if (probe.online) {
        const msText = probe.latencyMs > 0 ? ` · ${probe.latencyMs}ms` : ''
        return {
          kind: 'online',
          text: `${t('selfApps.statusOnline')}${msText}`,
          title: `HTTP ${probe.statusCode || 200} (${probe.latencyMs}ms)`,
        }
      }
      return {
        kind: 'offline',
        text: probe.statusCode ? `HTTP ${probe.statusCode}` : t('selfApps.statusOffline'),
        title: probe.error || `HTTP ${probe.statusCode}`,
      }
    }
    return {
      kind: 'https',
      text: t('selfApps.badgeHttps'),
      title: app.domainUrl,
    }
  }
  if (app.deployStage === 'vps' || (app.vpsEndpoint && app.vpsEndpoint.trim())) {
    return {
      kind: 'vps',
      text: app.vpsEndpoint?.trim() || 'VPS',
      title: app.vpsEndpoint || 'VPS',
    }
  }
  if (app.deployStage === 'mobile') {
    return {
      kind: 'mobile',
      text: t('selfApps.badgeMobile'),
      title: t('selfApps.stageMobile'),
    }
  }
  const localEntry = getLocalLauncherEntry(app)
  if (localEntry?.running) {
    return {
      kind: 'online',
      text: `${t('selfApps.localRunning')} · :${localEntry.port}`,
      title: localEntry.url,
    }
  }
  return {
    kind: 'local',
    text: app.localPort ? `:${app.localPort}` : t('selfApps.badgeLocal'),
    title: app.localUrl || t('selfApps.stageLocal'),
  }
}

async function fetchApps(autoProbe = true) {
  loading.value = true
  try {
    const res = await getSelfAppList()
    if (res.code === 0 && Array.isArray(res.data?.list)) {
      apps.value = res.data.list
      emit('layout-change')
      if (autoProbe && apps.value.some(a => Boolean(a.domainUrl?.trim() || a.healthUrl?.trim())))
        runProbe(true)
    }
  }
  catch {
    // keep silent on initial load failure
  }
  finally {
    loading.value = false
  }
}

async function runProbe(silent = false) {
  if (probing.value)
    return
  void fetchLocalLauncherStatus(true)
  const targets = apps.value.filter(a => a.id && (a.domainUrl?.trim() || a.healthUrl?.trim()))
  if (targets.length === 0) {
    if (!silent)
      ms.info(t('selfApps.noProbeTarget'))
    return
  }
  probing.value = true
  try {
    const res = await probeSelfApps(targets.map(a => a.id as number))
    if (res.code === 0 && Array.isArray(res.data?.list)) {
      const next: Record<number, Panel.SelfAppProbeItem> = { ...probeMap.value }
      let okCount = 0
      for (const item of res.data.list) {
        next[item.id] = item
        if (item.online)
          okCount++
      }
      probeMap.value = next
      if (!silent)
        ms.success(t('selfApps.probeDone', { online: okCount, total: res.data.list.length }))
    }
    else if (!silent) {
      ms.error(res.msg || t('selfApps.probeFailed'))
    }
  }
  catch {
    if (!silent)
      ms.error(t('selfApps.probeFailed'))
  }
  finally {
    probing.value = false
  }
}

function handleOpenAdd() {
  if (!props.isLoggedIn)
    return
  editingApp.value = null
  editModalShow.value = true
}

function handleOpenEdit(app: Panel.SelfApp) {
  if (!props.isLoggedIn)
    return
  editingApp.value = { ...app }
  editModalShow.value = true
}

function handleSaved(saved: Panel.SelfApp) {
  const idx = apps.value.findIndex(a => a.id === saved.id)
  if (idx >= 0)
    apps.value.splice(idx, 1, saved)
  else
    apps.value.push(saved)

  if (saved.id && (saved.domainUrl?.trim() || saved.healthUrl?.trim())) {
    probeSelfApps([saved.id])
      .then((res) => {
        if (res.code === 0 && Array.isArray(res.data?.list) && res.data.list[0]) {
          probeMap.value = {
            ...probeMap.value,
            [saved.id as number]: res.data.list[0],
          }
        }
      })
      .catch(() => {})
  }
  emit('layout-change')
}

function handleDelete(app: Panel.SelfApp) {
  if (!props.isLoggedIn || !app.id)
    return
  const appId = app.id
  dialog.warning({
    title: t('common.warning'),
    content: t('common.deleteConfirmByName', { name: app.title }),
    positiveText: t('common.confirm'),
    negativeText: t('common.cancel'),
    onPositiveClick: async () => {
      try {
        const res = await deleteSelfApps([appId])
        if (res.code === 0) {
          apps.value = apps.value.filter(item => item.id !== appId)
          ms.success(t('common.deleteSuccess'))
          emit('layout-change')
        }
        else {
          ms.error(res.msg || t('common.deleteFail'))
        }
      }
      catch {
        ms.error(t('common.networkError'))
      }
    },
  })
}

async function handleDragEnd() {
  isDragging.value = false
  if (!canDrag.value)
    return
  const sortItems: Common.SortItemRequest[] = apps.value
    .filter(a => Boolean(a.id))
    .map((a, idx) => ({ id: a.id as number, sort: idx + 1 }))
  if (sortItems.length === 0)
    return
  try {
    await saveSelfAppSort(sortItems)
  }
  catch {
    ms.error(t('common.saveFail'))
    fetchApps(false)
  }
}

onMounted(() => {
  fetchApps(true)
  fetchLocalLauncherStatus(true)
})
</script>

<template>
  <section
    v-if="!shouldHideWhenSearching && (apps.length > 0 || isLoggedIn)"
    class="sp-selfapps-studio"
    :class="{
      'is-clean-canvas': isCleanMode,
      'is-collapsed': collapsed && !normalizedKeyword,
    }"
    :aria-label="$t('selfApps.sectionTitle')"
  >
    <!-- 顶部工作室抬头栏 -->
    <div class="sp-selfapps-header">
      <div class="sp-selfapps-header-left">
        <button
          type="button"
          class="sp-selfapps-title-trigger"
          :aria-expanded="!(collapsed && !normalizedKeyword)"
          @click="collapsed = !collapsed"
        >
          <span class="sp-selfapps-emblem" aria-hidden="true">
            <SvgIcon icon="lucide:layers-3" class="text-[15px]" />
          </span>
          <span class="sp-selfapps-title">{{ $t('selfApps.sectionTitle') }}</span>
          <span class="sp-selfapps-studio-badge">{{ $t('selfApps.studioTag') }}</span>
        </button>

        <span class="sp-selfapps-metrics font-mono-tabular">
          <span class="sp-selfapps-metric-online">
            <span class="sp-selfapps-dot is-online" />
            {{ $t('selfApps.onlineSummary', { count: onlineCount }) }}
          </span>
          <span class="sp-selfapps-metric-sep">/</span>
          <span>{{ $t('selfApps.totalSummary', { count: apps.length }) }}</span>
        </span>

        <button
          v-if="localLauncherOnline"
          type="button"
          class="sp-selfapps-companion-badge"
          :title="$t('selfApps.localLauncherTooltip')"
          @click="fetchLocalLauncherStatus(false)"
        >
          <span class="sp-selfapps-dot is-online" />
          <span>{{ $t('selfApps.localLauncherConnected') }}</span>
        </button>
      </div>

      <div class="sp-selfapps-header-right">
        <!-- 分组 / 平铺视图切换 -->
        <button
          v-if="!(collapsed && !normalizedKeyword) && !normalizedKeyword"
          type="button"
          class="sp-selfapps-action-btn"
          :title="groupedView ? $t('selfApps.switchFlatHint') : $t('selfApps.switchGroupedHint')"
          @click="groupedView = !groupedView"
        >
          <SvgIcon :icon="groupedView ? 'lucide:layout-grid' : 'lucide:folder-kanban'" class="text-[13px]" />
          <span class="sp-selfapps-btn-text">{{ groupedView ? $t('selfApps.viewGrouped') : $t('selfApps.viewFlat') }}</span>
        </button>

        <!-- 状态快速筛选 -->
        <div v-if="!(collapsed && !normalizedKeyword) && !normalizedKeyword" class="sp-selfapps-filters" role="group">
          <button
            type="button"
            class="sp-selfapps-filter-pill"
            :class="{ 'is-active': activeFilter === 'all' }"
            @click="activeFilter = 'all'"
          >
            {{ $t('selfApps.filterAll') }}
          </button>
          <button
            type="button"
            class="sp-selfapps-filter-pill"
            :class="{ 'is-active': activeFilter === 'online' }"
            @click="activeFilter = 'online'"
          >
            {{ $t('selfApps.filterOnline') }} ({{ onlineCount }})
          </button>
          <button
            type="button"
            class="sp-selfapps-filter-pill"
            :class="{ 'is-active': activeFilter === 'local' }"
            @click="activeFilter = 'local'"
          >
            {{ $t('selfApps.filterLocal') }} ({{ localOnlyCount }})
          </button>
        </div>

        <button
          v-if="onlineCount > 0"
          type="button"
          class="sp-selfapps-action-btn"
          :disabled="probing"
          :title="$t('selfApps.probeNow')"
          @click="runProbe(false)"
        >
          <SvgIcon icon="lucide:refresh-cw" class="text-[13px]" :class="{ 'sp-spin': probing }" />
          <span class="sp-selfapps-btn-text">{{ probing ? $t('selfApps.probing') : $t('selfApps.probeNow') }}</span>
        </button>

        <button
          v-if="isLoggedIn"
          type="button"
          class="sp-selfapps-action-btn is-primary"
          :title="$t('selfApps.addApp')"
          @click="handleOpenAdd"
        >
          <SvgIcon icon="lucide:plus" class="text-[14px]" />
          <span class="sp-selfapps-btn-text">{{ $t('selfApps.addBtn') }}</span>
        </button>

        <button
          type="button"
          class="sp-selfapps-collapse-btn"
          :class="{ 'is-collapsed': collapsed && !normalizedKeyword }"
          :title="collapsed ? $t('panelHome.expandGroup') : $t('panelHome.collapseGroup')"
          :aria-label="collapsed ? $t('panelHome.expandGroup') : $t('panelHome.collapseGroup')"
          @click="collapsed = !collapsed"
        >
          <SvgIcon icon="lucide:chevron-up" class="text-[15px]" />
        </button>
      </div>
    </div>

    <!-- 应用卡片网格 -->
    <div v-show="!(collapsed && !normalizedKeyword)" class="sp-selfapps-body">
      <div v-if="loading && apps.length === 0" class="sp-selfapps-empty">
        {{ $t('selfApps.loading') }}
      </div>

      <div v-else-if="filteredApps.length === 0" class="sp-selfapps-empty">
        <span>{{ $t('selfApps.emptyState') }}</span>
      </div>

      <!-- 按场景分组展示模式 -->
      <div v-else-if="shouldRenderGrouped" class="sp-selfapps-groups">
        <div
          v-for="section in groupedAppSections"
          :key="section.key"
          class="sp-selfapps-scene-group"
        >
          <div class="sp-selfapps-scene-head">
            <SvgIcon :icon="section.icon" class="text-[13px] opacity-80" />
            <span class="sp-selfapps-scene-title">{{ section.title }}</span>
            <span class="sp-selfapps-scene-count font-mono-tabular">{{ section.items.length }}</span>
          </div>
          <div class="sp-selfapps-grid">
            <article
              v-for="app in section.items"
              :key="app.id"
              class="sp-selfapp-card"
              :class="{
                'is-deployed': Boolean(app.domainUrl),
                'is-clickable': Boolean(getPrimaryUrl(app) || getLocalLauncherEntry(app)),
              }"
              :style="{ '--app-accent': app.accentColor || '#0E8B67' }"
              @click="handleCardClick(app)"
              @contextmenu="handleCardContextMenu($event, app)"
            >
              <div class="sp-selfapp-card-top">
                <div class="sp-selfapp-card-identity">
                  <div class="sp-selfapp-icon-box">
                    <SvgIcon :icon="app.icon || 'lucide:box'" class="text-[17px]" />
                  </div>
                  <div class="sp-selfapp-title-col">
                    <div class="sp-selfapp-name-row">
                      <NEllipsis class="sp-selfapp-name">
                        {{ app.title }}
                      </NEllipsis>
                    </div>
                    <div class="sp-selfapp-sub-row">
                      <span v-if="app.category" class="sp-selfapp-category">{{ app.category }}</span>
                      <span v-if="app.vpsEndpoint" class="sp-selfapp-vps-tag font-mono-tabular">{{ app.vpsEndpoint }}</span>
                    </div>
                  </div>
                </div>

                <div class="sp-selfapp-card-right">
                  <span
                    class="sp-selfapp-status-pill font-mono-tabular"
                    :class="`is-${getStatusBadge(app).kind}`"
                    :title="getStatusBadge(app).title"
                  >
                    <span class="sp-selfapps-dot" :class="`is-${getStatusBadge(app).kind}`" />
                    <span>{{ getStatusBadge(app).text }}</span>
                  </span>

                  <div v-if="isLoggedIn" class="sp-selfapp-card-actions" @click.stop>
                    <button
                      v-if="cloudBrowserStore.hasInstances && getPrimaryUrl(app)"
                      type="button"
                      class="sp-selfapp-mini-btn"
                      :title="$t('cloudBrowser.openInCloudBrowser')"
                      @click="openSelfAppInCloudBrowser(getPrimaryUrl(app))"
                    >
                      <SvgIcon icon="lucide:cloud" class="text-[12px]" />
                    </button>
                    <button
                      type="button"
                      class="sp-selfapp-mini-btn"
                      :title="$t('common.edit')"
                      @click="handleOpenEdit(app)"
                    >
                      <SvgIcon icon="lucide:pencil" class="text-[12px]" />
                    </button>
                    <button
                      type="button"
                      class="sp-selfapp-mini-btn is-danger"
                      :title="$t('common.delete')"
                      @click="handleDelete(app)"
                    >
                      <SvgIcon icon="lucide:trash-2" class="text-[12px]" />
                    </button>
                  </div>
                </div>
              </div>

              <div class="sp-selfapp-desc-area">
                <NEllipsis v-if="app.subtitle" class="sp-selfapp-subtitle" :tooltip="{ placement: 'bottom' }">
                  {{ app.subtitle }}
                </NEllipsis>
                <div v-if="app.stack" class="sp-selfapp-stack font-mono-tabular">
                  {{ app.stack }}
                </div>
              </div>

              <div class="sp-selfapp-footer" @click.stop>
                <a
                  v-if="app.domainUrl && isSafeNavigationUrl(app.domainUrl)"
                  :href="app.domainUrl"
                  target="_blank"
                  rel="noopener noreferrer"
                  class="sp-selfapp-link-pill is-domain"
                  :title="app.domainUrl"
                >
                  <SvgIcon icon="lucide:globe" class="text-[12px] shrink-0" />
                  <span class="sp-selfapp-link-text font-mono-tabular">{{ extractHost(app.domainUrl) }}</span>
                  <SvgIcon icon="lucide:arrow-up-right" class="text-[11px] shrink-0 opacity-70" />
                </a>

                <a
                  v-if="app.localUrl && isSafeNavigationUrl(app.localUrl)"
                  :href="app.localUrl"
                  target="_blank"
                  rel="noopener noreferrer"
                  class="sp-selfapp-link-pill is-local"
                  :class="{
                    'is-primary-fallback': !app.domainUrl,
                    'is-local-running': Boolean(getLocalLauncherEntry(app)?.running),
                  }"
                  :title="app.localUrl"
                >
                  <span v-if="getLocalLauncherEntry(app)?.running" class="sp-selfapps-dot is-online" />
                  <SvgIcon v-else icon="lucide:monitor" class="text-[12px] shrink-0" />
                  <span class="sp-selfapp-link-text font-mono-tabular">
                    {{ app.localPort ? `:${app.localPort}` : extractHost(app.localUrl) }}
                  </span>
                </a>

                <button
                  v-if="getLocalLauncherEntry(app) && !getLocalLauncherEntry(app)?.running"
                  type="button"
                  class="sp-selfapp-local-btn is-start"
                  :disabled="Boolean(localBusyByPort[getLocalLauncherEntry(app)!.port])"
                  :title="$t('selfApps.localStartHint')"
                  @click="handleStartLocalApp(app, true)"
                >
                  <SvgIcon
                    :icon="localBusyByPort[getLocalLauncherEntry(app)!.port] === 'starting' ? 'lucide:loader-2' : 'lucide:play'"
                    class="text-[11px] shrink-0"
                    :class="{ 'sp-spin': localBusyByPort[getLocalLauncherEntry(app)!.port] === 'starting' }"
                  />
                  <span>{{ localBusyByPort[getLocalLauncherEntry(app)!.port] === 'starting' ? $t('selfApps.localStarting') : $t('selfApps.localStart') }}</span>
                </button>

                <button
                  v-else-if="getLocalLauncherEntry(app)?.running"
                  type="button"
                  class="sp-selfapp-local-btn is-stop"
                  :disabled="Boolean(localBusyByPort[getLocalLauncherEntry(app)!.port])"
                  :title="$t('selfApps.localStopHint')"
                  @click="handleStopLocalApp(app)"
                >
                  <SvgIcon
                    :icon="localBusyByPort[getLocalLauncherEntry(app)!.port] === 'stopping' ? 'lucide:loader-2' : 'lucide:square'"
                    class="text-[10px] shrink-0"
                    :class="{ 'sp-spin': localBusyByPort[getLocalLauncherEntry(app)!.port] === 'stopping' }"
                  />
                  <span>{{ $t('selfApps.localStop') }}</span>
                </button>

                <a
                  v-if="app.repoUrl && isSafeNavigationUrl(app.repoUrl)"
                  :href="app.repoUrl"
                  target="_blank"
                  rel="noopener noreferrer"
                  class="sp-selfapp-link-pill is-repo"
                  :title="app.repoUrl"
                >
                  <SvgIcon icon="lucide:github" class="text-[12px] shrink-0" />
                  <SvgIcon
                    v-if="app.repoPrivate"
                    icon="lucide:lock"
                    class="text-[10px] shrink-0 opacity-75"
                  />
                  <span class="sp-selfapp-link-text">{{ app.repoPrivate ? 'Private' : 'GitHub' }}</span>
                </a>
              </div>
            </article>
          </div>
        </div>
      </div>

      <!-- 平铺 / 拖拽排序模式 -->
      <VueDraggable
        v-else
        v-model="draggableApps"
        tag="div"
        class="sp-selfapps-grid"
        :class="{ 'is-dragging': isDragging }"
        item-key="id"
        handle=".sp-selfapp-drag-handle"
        :animation="200"
        :disabled="!canDrag"
        @start="isDragging = true"
        @end="handleDragEnd"
      >
        <article
          v-for="app in draggableApps"
          :key="app.id"
          class="sp-selfapp-card"
          :class="{
            'is-deployed': Boolean(app.domainUrl),
            'is-clickable': Boolean(getPrimaryUrl(app) || getLocalLauncherEntry(app)),
          }"
          :style="{ '--app-accent': app.accentColor || '#0E8B67' }"
          @click="handleCardClick(app)"
          @contextmenu="handleCardContextMenu($event, app)"
        >
          <!-- 顶部行：图标 + 名称 + 状态徽章 + 编辑操作 -->
          <div class="sp-selfapp-card-top">
            <div class="sp-selfapp-card-identity">
              <span
                v-if="canDrag"
                class="sp-selfapp-drag-handle"
                :title="$t('selfApps.dragToSort')"
                @click.stop
              >
                <SvgIcon icon="lucide:grip-vertical" class="text-[13px]" />
              </span>
              <div class="sp-selfapp-icon-box">
                <SvgIcon :icon="app.icon || 'lucide:box'" class="text-[17px]" />
              </div>
              <div class="sp-selfapp-title-col">
                <div class="sp-selfapp-name-row">
                  <NEllipsis class="sp-selfapp-name">
                    {{ app.title }}
                  </NEllipsis>
                </div>
                <div class="sp-selfapp-sub-row">
                  <span v-if="app.category" class="sp-selfapp-category">{{ app.category }}</span>
                  <span v-if="app.vpsEndpoint" class="sp-selfapp-vps-tag font-mono-tabular">{{ app.vpsEndpoint }}</span>
                </div>
              </div>
            </div>

            <div class="sp-selfapp-card-right">
              <span
                class="sp-selfapp-status-pill font-mono-tabular"
                :class="`is-${getStatusBadge(app).kind}`"
                :title="getStatusBadge(app).title"
              >
                <span class="sp-selfapps-dot" :class="`is-${getStatusBadge(app).kind}`" />
                <span>{{ getStatusBadge(app).text }}</span>
              </span>

              <div v-if="isLoggedIn" class="sp-selfapp-card-actions" @click.stop>
                <button
                  v-if="cloudBrowserStore.hasInstances && getPrimaryUrl(app)"
                  type="button"
                  class="sp-selfapp-mini-btn"
                  :title="$t('cloudBrowser.openInCloudBrowser')"
                  @click="openSelfAppInCloudBrowser(getPrimaryUrl(app))"
                >
                  <SvgIcon icon="lucide:cloud" class="text-[12px]" />
                </button>
                <button
                  type="button"
                  class="sp-selfapp-mini-btn"
                  :title="$t('common.edit')"
                  @click="handleOpenEdit(app)"
                >
                  <SvgIcon icon="lucide:pencil" class="text-[12px]" />
                </button>
                <button
                  type="button"
                  class="sp-selfapp-mini-btn is-danger"
                  :title="$t('common.delete')"
                  @click="handleDelete(app)"
                >
                  <SvgIcon icon="lucide:trash-2" class="text-[12px]" />
                </button>
              </div>
            </div>
          </div>

          <!-- 描述与技术栈 -->
          <div class="sp-selfapp-desc-area">
            <NEllipsis v-if="app.subtitle" class="sp-selfapp-subtitle" :tooltip="{ placement: 'bottom' }">
              {{ app.subtitle }}
            </NEllipsis>
            <div v-if="app.stack" class="sp-selfapp-stack font-mono-tabular">
              {{ app.stack }}
            </div>
          </div>

          <!-- 底部快捷入口：域名 / 本机端口 / GitHub 仓库 -->
          <div class="sp-selfapp-footer" @click.stop>
            <a
              v-if="app.domainUrl && isSafeNavigationUrl(app.domainUrl)"
              :href="app.domainUrl"
              target="_blank"
              rel="noopener noreferrer"
              class="sp-selfapp-link-pill is-domain"
              :title="app.domainUrl"
            >
              <SvgIcon icon="lucide:globe" class="text-[12px] shrink-0" />
              <span class="sp-selfapp-link-text font-mono-tabular">{{ extractHost(app.domainUrl) }}</span>
              <SvgIcon icon="lucide:arrow-up-right" class="text-[11px] shrink-0 opacity-70" />
            </a>

            <a
              v-if="app.localUrl && isSafeNavigationUrl(app.localUrl)"
              :href="app.localUrl"
              target="_blank"
              rel="noopener noreferrer"
              class="sp-selfapp-link-pill is-local"
              :class="{
                'is-primary-fallback': !app.domainUrl,
                'is-local-running': Boolean(getLocalLauncherEntry(app)?.running),
              }"
              :title="app.localUrl"
            >
              <span v-if="getLocalLauncherEntry(app)?.running" class="sp-selfapps-dot is-online" />
              <SvgIcon v-else icon="lucide:monitor" class="text-[12px] shrink-0" />
              <span class="sp-selfapp-link-text font-mono-tabular">
                {{ app.localPort ? `:${app.localPort}` : extractHost(app.localUrl) }}
              </span>
            </a>

            <button
              v-if="getLocalLauncherEntry(app) && !getLocalLauncherEntry(app)?.running"
              type="button"
              class="sp-selfapp-local-btn is-start"
              :disabled="Boolean(localBusyByPort[getLocalLauncherEntry(app)!.port])"
              :title="$t('selfApps.localStartHint')"
              @click="handleStartLocalApp(app, true)"
            >
              <SvgIcon
                :icon="localBusyByPort[getLocalLauncherEntry(app)!.port] === 'starting' ? 'lucide:loader-2' : 'lucide:play'"
                class="text-[11px] shrink-0"
                :class="{ 'sp-spin': localBusyByPort[getLocalLauncherEntry(app)!.port] === 'starting' }"
              />
              <span>{{ localBusyByPort[getLocalLauncherEntry(app)!.port] === 'starting' ? $t('selfApps.localStarting') : $t('selfApps.localStart') }}</span>
            </button>

            <button
              v-else-if="getLocalLauncherEntry(app)?.running"
              type="button"
              class="sp-selfapp-local-btn is-stop"
              :disabled="Boolean(localBusyByPort[getLocalLauncherEntry(app)!.port])"
              :title="$t('selfApps.localStopHint')"
              @click="handleStopLocalApp(app)"
            >
              <SvgIcon
                :icon="localBusyByPort[getLocalLauncherEntry(app)!.port] === 'stopping' ? 'lucide:loader-2' : 'lucide:square'"
                class="text-[10px] shrink-0"
                :class="{ 'sp-spin': localBusyByPort[getLocalLauncherEntry(app)!.port] === 'stopping' }"
              />
              <span>{{ $t('selfApps.localStop') }}</span>
            </button>

            <a
              v-if="app.repoUrl && isSafeNavigationUrl(app.repoUrl)"
              :href="app.repoUrl"
              target="_blank"
              rel="noopener noreferrer"
              class="sp-selfapp-link-pill is-repo"
              :title="app.repoUrl"
            >
              <SvgIcon icon="lucide:github" class="text-[12px] shrink-0" />
              <SvgIcon
                v-if="app.repoPrivate"
                icon="lucide:lock"
                class="text-[10px] shrink-0 opacity-75"
              />
              <span class="sp-selfapp-link-text">{{ app.repoPrivate ? 'Private' : 'GitHub' }}</span>
            </a>
          </div>
        </article>
      </VueDraggable>
    </div>

    <!-- 新增 / 编辑自研应用弹窗 -->
    <EditSelfAppModal
      v-model:visible="editModalShow"
      :app-info="editingApp"
      @saved="handleSaved"
    />

    <!-- 自研应用卡片右键菜单（含云浏览器打开） -->
    <NDropdown
      placement="bottom-start"
      trigger="manual"
      :x="cardMenuX"
      :y="cardMenuY"
      :options="cardMenuOptions"
      :show="cardMenuShow"
      :on-clickoutside="() => { cardMenuShow = false }"
      @select="handleCardMenuSelect"
    />
  </section>
</template>

<style scoped>
.sp-selfapps-studio {
  position: relative;
  margin-top: 24px;
  padding: 16px 18px 18px;
  border-radius: var(--sp-ui-radius-lg, 20px);
  border: 1px solid rgba(14, 139, 103, 0.28);
  background: linear-gradient(
    180deg,
    rgba(14, 139, 103, 0.065) 0%,
    var(--sp-icon-surface-bg) 42%
  );
  backdrop-filter: var(--sp-control-blur);
  -webkit-backdrop-filter: var(--sp-control-blur);
  box-shadow: 0 6px 24px rgba(15, 23, 42, 0.05), inset 0 1px 0 rgba(255, 255, 255, 0.45);
  transition: border-color var(--sp-dur-fast) var(--sp-ease),
              box-shadow var(--sp-dur-fast) var(--sp-ease),
              padding var(--sp-dur-fast) var(--sp-ease);
}

:global(.dark) .sp-selfapps-studio {
  border-color: rgba(52, 211, 153, 0.26);
  background: linear-gradient(
    180deg,
    rgba(52, 211, 153, 0.085) 0%,
    var(--sp-icon-surface-bg) 48%
  );
  box-shadow: 0 10px 28px rgba(0, 0, 0, 0.34), inset 0 1px 0 rgba(255, 255, 255, 0.08);
}

.sp-selfapps-studio.is-collapsed {
  padding: 12px 18px;
}

.sp-selfapps-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 10px 14px;
}

.sp-selfapps-header-left {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
  min-width: 0;
}

.sp-selfapps-title-trigger {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 0;
  border: none;
  background: transparent;
  color: var(--sp-icon-surface-ink);
  cursor: pointer;
}

.sp-selfapps-emblem {
  width: 26px;
  height: 26px;
  border-radius: 8px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  background: var(--sp-accent);
  color: #FFFFFF;
  box-shadow: 0 2px 8px rgba(14, 139, 103, 0.32);
}

:global(.dark) .sp-selfapps-emblem {
  color: #06281E;
}

.sp-selfapps-title {
  font-size: 15px;
  font-weight: 700;
  letter-spacing: -0.01em;
}

.sp-selfapps-studio-badge {
  font-size: 11px;
  font-weight: 600;
  padding: 2px 8px;
  border-radius: 999px;
  background: var(--sp-accent-tint);
  color: var(--sp-accent);
  border: 1px solid rgba(14, 139, 103, 0.24);
}

.sp-selfapps-metrics {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
  color: var(--sp-icon-surface-ink-secondary);
}

.sp-selfapps-metric-online {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  color: var(--sp-accent);
  font-weight: 600;
}

.sp-selfapps-metric-sep {
  opacity: 0.45;
}

.sp-selfapps-header-right {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 7px;
}

.sp-selfapps-filters {
  display: inline-flex;
  align-items: center;
  padding: 2px;
  gap: 2px;
  border-radius: 10px;
  background: var(--sp-control-subtle);
}

.sp-selfapps-filter-pill {
  border: none;
  background: transparent;
  color: var(--sp-icon-surface-ink-secondary);
  font-size: 12px;
  font-weight: 500;
  padding: 4px 9px;
  border-radius: 8px;
  cursor: pointer;
  transition: all 140ms ease;
}

.sp-selfapps-filter-pill:hover {
  color: var(--sp-icon-surface-ink);
}

.sp-selfapps-filter-pill.is-active {
  background: var(--sp-surface);
  color: var(--sp-accent);
  font-weight: 600;
  box-shadow: 0 1px 3px rgba(15, 23, 42, 0.08);
}

.sp-selfapps-action-btn {
  height: 28px;
  padding: 0 10px;
  border-radius: 9px;
  border: 1px solid var(--sp-control-border);
  background: var(--sp-control-bg);
  color: var(--sp-icon-surface-ink);
  font-size: 12px;
  font-weight: 500;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  cursor: pointer;
  transition: all 140ms ease;
}

.sp-selfapps-action-btn:hover:not(:disabled) {
  border-color: var(--sp-accent);
  color: var(--sp-accent);
}

.sp-selfapps-action-btn:disabled {
  opacity: 0.6;
  cursor: not-allowed;
}

.sp-selfapps-action-btn.is-primary {
  background: var(--sp-accent);
  border-color: transparent;
  color: #FFFFFF;
}

:global(.dark) .sp-selfapps-action-btn.is-primary {
  color: #06281E;
}

.sp-selfapps-action-btn.is-primary:hover {
  background: var(--sp-accent-hover);
  color: #FFFFFF;
}

:global(.dark) .sp-selfapps-action-btn.is-primary:hover {
  color: #06281E;
}

.sp-selfapps-collapse-btn {
  width: 28px;
  height: 28px;
  border-radius: 9px;
  border: 1px solid transparent;
  background: transparent;
  color: var(--sp-icon-surface-ink-secondary);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  transition: transform 180ms ease, background-color 140ms ease, color 140ms ease;
}

.sp-selfapps-collapse-btn:hover {
  background: var(--sp-control-subtle);
  color: var(--sp-icon-surface-ink);
}

.sp-selfapps-collapse-btn.is-collapsed {
  transform: rotate(180deg);
}

.sp-selfapps-body {
  margin-top: 14px;
}

.sp-selfapps-empty {
  padding: 24px 12px;
  text-align: center;
  font-size: 13px;
  color: var(--sp-ink-muted);
}

.sp-selfapps-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(292px, 1fr));
  gap: 12px;
}

.sp-selfapp-card {
  position: relative;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  gap: 10px;
  padding: 13px 14px 12px;
  border-radius: var(--sp-ui-radius, 16px);
  border: 1px solid var(--sp-border);
  background: var(--sp-surface);
  color: var(--sp-ink);
  transition: transform 160ms var(--sp-ease),
              border-color 160ms var(--sp-ease),
              box-shadow 160ms var(--sp-ease),
              background-color 160ms var(--sp-ease);
}

:global(.dark) .sp-selfapp-card {
  background: rgba(30, 37, 48, 0.78);
  border-color: rgba(255, 255, 255, 0.11);
}

.sp-selfapp-card.is-deployed {
  border-color: rgba(14, 139, 103, 0.28);
}

:global(.dark) .sp-selfapp-card.is-deployed {
  border-color: rgba(52, 211, 153, 0.26);
}

.sp-selfapp-card.is-clickable {
  cursor: pointer;
}

.sp-selfapp-card:hover {
  transform: translateY(-2px);
  border-color: var(--sp-hover-border);
  box-shadow: var(--sp-control-hover-glow);
}

.sp-selfapp-card-top {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 8px;
}

.sp-selfapp-card-identity {
  display: flex;
  align-items: center;
  gap: 9px;
  min-width: 0;
  flex: 1;
}

.sp-selfapp-drag-handle {
  margin-left: -4px;
  margin-right: -4px;
  color: var(--sp-ink-muted);
  opacity: 0;
  cursor: grab;
  display: inline-flex;
  align-items: center;
  transition: opacity 140ms ease;
}

.sp-selfapp-card:hover .sp-selfapp-drag-handle {
  opacity: 0.7;
}

.sp-selfapp-icon-box {
  width: 36px;
  height: 36px;
  border-radius: 10px;
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: var(--app-accent);
  background: color-mix(in srgb, var(--app-accent) 13%, transparent);
  border: 1px solid color-mix(in srgb, var(--app-accent) 26%, transparent);
}

.sp-selfapp-title-col {
  min-width: 0;
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.sp-selfapp-name-row {
  display: flex;
  align-items: center;
  min-width: 0;
}

.sp-selfapp-name {
  font-size: 13.5px;
  font-weight: 650;
  color: var(--sp-ink);
  line-height: 1.3;
}

.sp-selfapp-sub-row {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.sp-selfapp-category {
  font-size: 11px;
  color: var(--sp-ink-muted);
}

.sp-selfapp-vps-tag {
  font-size: 10.5px;
  padding: 0 5px;
  border-radius: 4px;
  background: var(--sp-control-subtle);
  color: var(--sp-ink-secondary);
}

.sp-selfapp-card-right {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 4px;
  flex-shrink: 0;
}

.sp-selfapp-status-pill {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 11px;
  font-weight: 600;
  padding: 2px 8px;
  border-radius: 999px;
  white-space: nowrap;
}

.sp-selfapp-status-pill.is-online,
.sp-selfapp-status-pill.is-https {
  background: rgba(14, 139, 103, 0.12);
  color: var(--sp-accent);
}

.sp-selfapp-status-pill.is-offline {
  background: rgba(185, 28, 28, 0.12);
  color: var(--sp-crimson);
}

.sp-selfapp-status-pill.is-vps {
  background: rgba(2, 132, 199, 0.12);
  color: #0284C7;
}

.sp-selfapp-status-pill.is-mobile {
  background: rgba(124, 58, 237, 0.12);
  color: #7C3AED;
}

.sp-selfapp-status-pill.is-local {
  background: var(--sp-control-subtle);
  color: var(--sp-ink-secondary);
}

.sp-selfapps-dot {
  width: 6px;
  height: 6px;
  border-radius: 999px;
  display: inline-block;
  flex-shrink: 0;
  background: currentColor;
}

.sp-selfapps-dot.is-online {
  background: #10B981;
  box-shadow: 0 0 0 3px rgba(16, 185, 129, 0.22);
}

.sp-selfapp-card-actions {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  opacity: 0;
  transition: opacity 140ms ease;
}

.sp-selfapp-card:hover .sp-selfapp-card-actions,
.sp-selfapp-card:focus-within .sp-selfapp-card-actions {
  opacity: 1;
}

.sp-selfapp-mini-btn {
  width: 22px;
  height: 22px;
  border-radius: 6px;
  border: none;
  background: transparent;
  color: var(--sp-ink-muted);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  transition: background-color 120ms ease, color 120ms ease;
}

.sp-selfapp-mini-btn:hover {
  background: var(--sp-control-subtle);
  color: var(--sp-ink);
}

.sp-selfapp-mini-btn.is-danger:hover {
  background: rgba(185, 28, 28, 0.12);
  color: var(--sp-crimson);
}

.sp-selfapp-desc-area {
  display: flex;
  flex-direction: column;
  gap: 5px;
  min-width: 0;
}

.sp-selfapp-subtitle {
  font-size: 12px;
  color: var(--sp-ink-secondary);
  line-height: 1.45;
}

.sp-selfapp-stack {
  font-size: 11px;
  color: var(--sp-ink-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.sp-selfapp-footer {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  padding-top: 8px;
  border-top: 1px dashed var(--sp-border);
}

.sp-selfapp-link-pill {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 25px;
  padding: 0 9px;
  border-radius: 8px;
  font-size: 11.5px;
  font-weight: 500;
  text-decoration: none;
  max-width: 100%;
  transition: all 140ms ease;
}

.sp-selfapp-link-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.sp-selfapp-link-pill.is-domain {
  background: var(--sp-accent-tint);
  color: var(--sp-accent);
  border: 1px solid rgba(14, 139, 103, 0.28);
  font-weight: 600;
}

.sp-selfapp-link-pill.is-domain:hover {
  background: var(--sp-accent);
  color: #FFFFFF;
}

:global(.dark) .sp-selfapp-link-pill.is-domain:hover {
  color: #06281E;
}

.sp-selfapp-link-pill.is-local {
  background: var(--sp-control-subtle);
  color: var(--sp-ink-secondary);
  border: 1px solid transparent;
}

.sp-selfapp-link-pill.is-local.is-primary-fallback {
  color: var(--sp-ink);
  border-color: var(--sp-border);
}

.sp-selfapp-link-pill.is-local:hover,
.sp-selfapp-link-pill.is-repo:hover {
  border-color: var(--sp-accent);
  color: var(--sp-accent);
}

.sp-selfapp-link-pill.is-local.is-local-running {
  color: var(--sp-accent);
  border-color: rgba(14, 139, 103, 0.34);
  background: var(--sp-accent-tint);
  font-weight: 600;
}

.sp-selfapps-companion-badge {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 22px;
  padding: 0 8px;
  border-radius: 999px;
  border: 1px solid rgba(14, 139, 103, 0.28);
  background: var(--sp-accent-tint);
  color: var(--sp-accent);
  font-size: 11px;
  font-weight: 600;
  cursor: pointer;
  transition: opacity 140ms ease;
}

.sp-selfapps-companion-badge:hover {
  opacity: 0.85;
}

.sp-selfapps-groups {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.sp-selfapps-scene-group {
  display: flex;
  flex-direction: column;
  gap: 9px;
}

.sp-selfapps-scene-head {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  font-weight: 600;
  color: var(--sp-icon-surface-ink-secondary);
  padding-left: 2px;
}

.sp-selfapps-scene-count {
  font-size: 11px;
  padding: 1px 6px;
  border-radius: 999px;
  background: var(--sp-control-subtle);
  color: var(--sp-ink-muted);
}

.sp-selfapp-local-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 25px;
  padding: 0 9px;
  border-radius: 8px;
  font-size: 11.5px;
  font-weight: 600;
  cursor: pointer;
  border: 1px solid transparent;
  transition: all 140ms ease;
}

.sp-selfapp-local-btn:disabled {
  opacity: 0.6;
  cursor: wait;
}

.sp-selfapp-local-btn.is-start {
  background: var(--sp-accent);
  color: #FFFFFF;
}

:global(.dark) .sp-selfapp-local-btn.is-start {
  color: #06281E;
}

.sp-selfapp-local-btn.is-start:not(:disabled):hover {
  filter: brightness(1.06);
}

.sp-selfapp-local-btn.is-stop {
  background: rgba(185, 28, 28, 0.10);
  color: var(--sp-crimson);
  border-color: rgba(185, 28, 28, 0.22);
}

.sp-selfapp-local-btn.is-stop:not(:disabled):hover {
  background: rgba(185, 28, 28, 0.18);
}

.sp-selfapp-link-pill.is-repo {
  margin-left: auto;
  background: transparent;
  color: var(--sp-ink-secondary);
  border: 1px solid var(--sp-border);
}

.sp-spin {
  animation: sp-selfapp-spin 0.9s linear infinite;
}

@keyframes sp-selfapp-spin {
  from { transform: rotate(0deg); }
  to { transform: rotate(360deg); }
}

@media (max-width: 640px) {
  .sp-selfapps-studio {
    margin-top: 18px;
    padding: 13px 13px 14px;
  }

  .sp-selfapps-grid {
    grid-template-columns: 1fr;
  }

  .sp-selfapps-btn-text {
    display: none;
  }

  .sp-selfapp-card-actions {
    opacity: 1;
  }
}
</style>
