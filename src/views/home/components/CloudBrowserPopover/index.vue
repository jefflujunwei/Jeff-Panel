<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { NButton, NInput, NPopover, NTag, useDialog, useMessage } from 'naive-ui'
import { SvgIcon } from '@/components/common'
import { useCloudBrowserStore } from '@/store'
import { isSafeNavigationUrl } from '@/utils/cmn'
import { t } from '@/locales'

const props = withDefaults(defineProps<{
  compact?: boolean
}>(), {
  compact: false,
})

const ms = useMessage()
const dialog = useDialog()
const cloudBrowserStore = useCloudBrowserStore()

const showPopover = ref(false)
const quickUrl = ref('')
const selectedInstanceId = ref<number | undefined>(undefined)
const actionBusyId = ref<number | null>(null)

const instances = computed(() => cloudBrowserStore.instances)

const activeInstance = computed<CloudBrowser.RuntimeInstance | null>(() => {
  if (selectedInstanceId.value) {
    const found = instances.value.find(i => i.id === selectedInstanceId.value)
    if (found)
      return found
  }
  return cloudBrowserStore.defaultInstance
})

const aggregateDotState = computed<'ready' | 'waking' | 'sleeping'>(() => {
  const states = instances.value.map(i => cloudBrowserStore.statusMap[i.id]?.state || '')
  if (states.some(s => s === 'READY'))
    return 'ready'
  if (states.some(s => s === 'WAKING' || s === 'DRAINING'))
    return 'waking'
  return 'sleeping'
})

watch(showPopover, (visible) => {
  if (visible && cloudBrowserStore.hasInstances)
    void cloudBrowserStore.refreshAllStatuses()
})

function normalizeQuickUrl(raw: string): string {
  const s = raw.trim()
  if (!s)
    return ''
  if (/^https?:\/\//i.test(s))
    return s
  return `https://${s}`
}

async function handleQuickOpen() {
  const inst = activeInstance.value
  if (!inst)
    return
  const normalized = normalizeQuickUrl(quickUrl.value)
  if (normalized && !isSafeNavigationUrl(normalized)) {
    ms.error(t('common.unsafeUrlBlocked'))
    return
  }
  const outcome = await cloudBrowserStore.launch(normalized, inst.id)
  if (outcome.ok) {
    quickUrl.value = ''
    showPopover.value = false
    if (outcome.reused)
      ms.success(t('cloudBrowser.singleTabReusedToast'))
  }
  else if (outcome.message) {
    ms.error(outcome.message)
  }
}

async function handleOpenDesktop(inst: CloudBrowser.RuntimeInstance) {
  const outcome = await cloudBrowserStore.launch('', inst.id)
  if (outcome.ok)
    showPopover.value = false
  else if (outcome.message)
    ms.error(outcome.message)
}

async function handleKeepAlive(inst: CloudBrowser.RuntimeInstance, minutes: number) {
  actionBusyId.value = inst.id
  try {
    const res = await cloudBrowserStore.keepAlive(inst.id, minutes)
    if (res.ok)
      ms.success(minutes > 0 ? t('cloudBrowser.keepAliveExtended', { minutes }) : t('cloudBrowser.keepAliveCleared'))
    else
      ms.error(res.message || t('common.failed'))
  }
  finally {
    actionBusyId.value = null
  }
}

function handleSleep(inst: CloudBrowser.RuntimeInstance) {
  dialog.warning({
    title: t('common.warning'),
    content: t('cloudBrowser.sleepConfirm', { name: inst.name }),
    positiveText: t('common.confirm'),
    negativeText: t('common.cancel'),
    transformOrigin: 'center',
    onPositiveClick: async () => {
      actionBusyId.value = inst.id
      try {
        const res = await cloudBrowserStore.sleep(inst.id)
        if (res.ok)
          ms.success(t('cloudBrowser.sleepSuccess'))
        else
          ms.error(res.message || t('common.failed'))
      }
      finally {
        actionBusyId.value = null
      }
    },
  })
}

function getStateTagType(state?: string): 'success' | 'warning' | 'error' | 'default' {
  switch (state) {
    case 'READY':
      return 'success'
    case 'WAKING':
    case 'DRAINING':
      return 'warning'
    case 'ERROR':
      return 'error'
    default:
      return 'default'
  }
}

function getStateText(state?: string): string {
  switch (state) {
    case 'READY':
      return t('cloudBrowser.stateReady')
    case 'WAKING':
      return t('cloudBrowser.stateWaking')
    case 'DRAINING':
      return t('cloudBrowser.stateDraining')
    case 'ERROR':
      return t('cloudBrowser.stateError')
    case 'SLEEPING':
      return t('cloudBrowser.stateSleeping')
    default:
      return t('cloudBrowser.stateUnknown')
  }
}

function formatStatusDetail(st?: CloudBrowser.RuntimeStatus): string {
  if (!st)
    return ''
  if (st.state !== 'READY')
    return ''
  const parts: string[] = []
  if (st.activeWs > 0)
    parts.push(t('cloudBrowser.activeConnections', { count: st.activeWs }))
  if (st.keepAliveUntil && st.keepAliveUntil * 1000 > Date.now()) {
    const mins = Math.max(1, Math.round((st.keepAliveUntil * 1000 - Date.now()) / 60000))
    parts.push(t('cloudBrowser.keepAliveRemaining', { minutes: mins }))
  }
  else if (typeof st.sleepInSec === 'number' && st.sleepInSec > 0) {
    const mins = Math.max(1, Math.ceil(st.sleepInSec / 60))
    parts.push(t('cloudBrowser.sleepCountdown', { minutes: mins }))
  }
  return parts.join(' · ')
}
</script>

<template>
  <NPopover
    v-if="cloudBrowserStore.hasInstances"
    v-model:show="showPopover"
    trigger="click"
    placement="bottom-end"
    :width="336"
    style="padding: 12px 14px;"
  >
    <template #trigger>
      <button
        type="button"
        class="sp-tool-btn cb-topbar-trigger"
        :class="{ 'is-compact': props.compact }"
        :title="$t('cloudBrowser.topbarTitle')"
        :aria-label="$t('cloudBrowser.topbarTitle')"
      >
        <span class="cb-trigger-icon-wrap">
          <SvgIcon icon="lucide:cloud" class="text-[17px]" />
          <span class="cb-status-dot" :class="`is-${aggregateDotState}`" />
        </span>
      </button>
    </template>

    <div class="cb-pop-body">
      <div class="cb-pop-head">
        <span class="cb-pop-title">{{ $t('cloudBrowser.topbarTitle') }}</span>
        <NButton
          size="tiny"
          quaternary
          @click="cloudBrowserStore.refreshAllStatuses()"
        >
          <template #icon>
            <SvgIcon icon="lucide:refresh-cw" class="text-[13px]" />
          </template>
        </NButton>
      </div>

      <!-- Quick URL launch bar -->
      <div class="cb-quick-bar">
        <NInput
          v-model:value="quickUrl"
          size="small"
          clearable
          :placeholder="$t('cloudBrowser.quickUrlPlaceholder')"
          @keydown.enter="handleQuickOpen"
        />
        <NButton
          type="primary"
          size="small"
          :loading="cloudBrowserStore.launching"
          @click="handleQuickOpen"
        >
          {{ $t('cloudBrowser.goBtn') }}
        </NButton>
      </div>

      <!-- Instance list -->
      <div class="cb-pop-list">
        <div
          v-for="inst in instances"
          :key="inst.id"
          class="cb-pop-item"
          :class="{ 'is-selected': activeInstance?.id === inst.id }"
          @click="selectedInstanceId = inst.id"
        >
          <div class="cb-pop-item-top">
            <div class="cb-pop-item-name-wrap">
              <span class="cb-pop-item-name">{{ inst.name }}</span>
              <NTag v-if="inst.regionTag" size="tiny" type="info" :bordered="false">
                {{ inst.regionTag }}
              </NTag>
            </div>
            <NTag
              size="tiny"
              :type="getStateTagType(cloudBrowserStore.statusMap[inst.id]?.state)"
              :bordered="false"
            >
              {{ getStateText(cloudBrowserStore.statusMap[inst.id]?.state) }}
            </NTag>
          </div>

          <div v-if="formatStatusDetail(cloudBrowserStore.statusMap[inst.id])" class="cb-pop-item-sub">
            {{ formatStatusDetail(cloudBrowserStore.statusMap[inst.id]) }}
          </div>

          <div class="cb-pop-item-actions" @click.stop>
            <NButton
              size="tiny"
              secondary
              :loading="cloudBrowserStore.launching"
              @click="handleOpenDesktop(inst)"
            >
              {{ $t('cloudBrowser.openDesktopBtn') }}
            </NButton>
            <NButton
              size="tiny"
              quaternary
              :loading="actionBusyId === inst.id"
              @click="handleKeepAlive(inst, 60)"
            >
              {{ $t('cloudBrowser.keepAlive1hBtn') }}
            </NButton>
            <NButton
              v-if="cloudBrowserStore.statusMap[inst.id]?.state === 'READY' || cloudBrowserStore.statusMap[inst.id]?.state === 'WAKING'"
              size="tiny"
              quaternary
              type="warning"
              :loading="actionBusyId === inst.id"
              @click="handleSleep(inst)"
            >
              {{ $t('cloudBrowser.sleepNowBtn') }}
            </NButton>
          </div>
        </div>
      </div>
    </div>
  </NPopover>
</template>

<style scoped>
.cb-trigger-icon-wrap {
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: center;
}

.cb-status-dot {
  position: absolute;
  right: -2px;
  bottom: -1px;
  width: 6.5px;
  height: 6.5px;
  border-radius: 999px;
  border: 1.5px solid var(--sp-surface, #ffffff);
  background: #94a3b8;
}

.cb-status-dot.is-ready {
  background: #10b981;
}

.cb-status-dot.is-waking {
  background: #f59e0b;
}

.cb-pop-body {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.cb-pop-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.cb-pop-title {
  font-size: 13.5px;
  font-weight: 600;
  color: var(--sp-ink);
}

.cb-quick-bar {
  display: flex;
  align-items: center;
  gap: 6px;
}

.cb-pop-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
  max-height: 280px;
  overflow-y: auto;
}

.cb-pop-item {
  border: 1px solid var(--sp-border);
  border-radius: 10px;
  padding: 9px 10px;
  display: flex;
  flex-direction: column;
  gap: 6px;
  cursor: pointer;
  transition: border-color 140ms ease;
}

.cb-pop-item.is-selected {
  border-color: var(--sp-accent, #0f766e);
}

.cb-pop-item-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.cb-pop-item-name-wrap {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}

.cb-pop-item-name {
  font-size: 13px;
  font-weight: 600;
  color: var(--sp-ink);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.cb-pop-item-sub {
  font-size: 11.5px;
  color: var(--sp-ink-muted);
}

.cb-pop-item-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}
</style>
