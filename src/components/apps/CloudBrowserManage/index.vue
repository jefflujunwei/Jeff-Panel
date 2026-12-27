<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { NButton, NEmpty, NForm, NFormItem, NInput, NSpin, NSwitch, NTag, useDialog, useMessage } from 'naive-ui'
import {
  createCloudBrowserInstance,
  deleteCloudBrowserInstance,
  listCloudBrowserAdminInstances,
  revealCloudBrowserSecret,
  testCloudBrowserDraft,
  testCloudBrowserInstance,
  updateCloudBrowserInstance,
} from '@/api/chrome'
import { RoundCardModal, SvgIcon } from '@/components/common'
import { useCloudBrowserStore } from '@/store'
import { copyToClipboard } from '@/utils/cmn'
import { t } from '@/locales'

const ms = useMessage()
const dialog = useDialog()
const cloudBrowserStore = useCloudBrowserStore()

const MAX_INSTANCES = 8
const REVEAL_AUTO_HIDE_MS = 30_000
const REPO_URL = 'https://github.com/jefflujunwei/Jeff-Chrome'

const loading = ref(false)
const instances = ref<CloudBrowser.AdminInstance[]>([])
const testingId = ref<number | null>(null)
const saving = ref(false)
const testingDraft = ref(false)

// Per-instance revealed plaintext secrets (auto-cleared after 30s or unmount)
const revealedSecrets = ref<Record<number, string>>({})
const revealingId = ref<number | null>(null)
const revealTimers = new Map<number, ReturnType<typeof setTimeout>>()

// Modal state
const modalShow = ref(false)
const editingId = ref<number | null>(null)
const originalSnapshot = ref<{ controlUrl: string; allowLoopback: boolean; insecureSkipVerify: boolean } | null>(null)
const modalRevealedSecret = ref('')
const modalShowPlain = ref(false)
let modalRevealTimer: ReturnType<typeof setTimeout> | null = null

const form = reactive({
  name: '',
  regionTag: '',
  publicUrl: '',
  internalUrl: '',
  apiSecret: '',
  enabled: true,
  isDefault: false,
  allowUserUse: false,
  allowLoopback: false,
  insecureSkipVerify: false,
})

const canAddMore = computed(() => instances.value.length < MAX_INSTANCES)

function resolveControlUrl(pub: string, intr: string): string {
  const s = intr.trim()
  return (s || pub.trim()).replace(/\/+$/, '')
}

const requiresReseedSecret = computed(() => {
  if (!editingId.value || !originalSnapshot.value)
    return false
  const nextControl = resolveControlUrl(form.publicUrl, form.internalUrl)
  const endpointChanged = nextControl !== originalSnapshot.value.controlUrl
  const relaxedLoopback = !originalSnapshot.value.allowLoopback && form.allowLoopback
  const relaxedTLS = !originalSnapshot.value.insecureSkipVerify && form.insecureSkipVerify
  return endpointChanged || relaxedLoopback || relaxedTLS
})

function clearRevealTimer(id: number) {
  const timer = revealTimers.get(id)
  if (timer) {
    clearTimeout(timer)
    revealTimers.delete(id)
  }
}

function hideRevealedSecret(id: number) {
  clearRevealTimer(id)
  if (id in revealedSecrets.value) {
    const next = { ...revealedSecrets.value }
    delete next[id]
    revealedSecrets.value = next
  }
}

function clearModalRevealTimer() {
  if (modalRevealTimer) {
    clearTimeout(modalRevealTimer)
    modalRevealTimer = null
  }
}

function resetModalSecretPreview() {
  clearModalRevealTimer()
  modalRevealedSecret.value = ''
  modalShowPlain.value = false
}

async function fetchList() {
  loading.value = true
  try {
    const res = await listCloudBrowserAdminInstances()
    if (res.code === 0 && Array.isArray(res.data?.list)) {
      instances.value = res.data.list
    }
    else {
      ms.error(res.msg || t('common.failed'))
    }
  }
  catch {
    // request layer handles network error toast
  }
  finally {
    loading.value = false
  }
}

function openCreateModal() {
  if (!canAddMore.value) {
    ms.warning(t('cloudBrowser.maxLimitReached', { max: MAX_INSTANCES }))
    return
  }
  editingId.value = null
  originalSnapshot.value = null
  resetModalSecretPreview()
  form.name = ''
  form.regionTag = ''
  form.publicUrl = ''
  form.internalUrl = ''
  form.apiSecret = ''
  form.enabled = true
  form.isDefault = instances.value.length === 0
  form.allowUserUse = false
  form.allowLoopback = false
  form.insecureSkipVerify = false
  modalShow.value = true
}

function openEditModal(inst: CloudBrowser.AdminInstance) {
  editingId.value = inst.id
  originalSnapshot.value = {
    controlUrl: resolveControlUrl(inst.publicUrl, inst.internalUrl),
    allowLoopback: inst.allowLoopback,
    insecureSkipVerify: inst.insecureSkipVerify,
  }
  resetModalSecretPreview()
  form.name = inst.name
  form.regionTag = inst.regionTag || ''
  form.publicUrl = inst.publicUrl
  form.internalUrl = inst.internalUrl || ''
  form.apiSecret = ''
  form.enabled = inst.enabled
  form.isDefault = inst.isDefault
  form.allowUserUse = inst.allowUserUse
  form.allowLoopback = inst.allowLoopback
  form.insecureSkipVerify = inst.insecureSkipVerify
  modalShow.value = true
}

async function handleToggleCardReveal(inst: CloudBrowser.AdminInstance) {
  if (revealedSecrets.value[inst.id]) {
    hideRevealedSecret(inst.id)
    return
  }
  revealingId.value = inst.id
  try {
    const res = await revealCloudBrowserSecret(inst.id)
    if (res.code === 0 && res.data?.apiSecret) {
      revealedSecrets.value = { ...revealedSecrets.value, [inst.id]: res.data.apiSecret }
      clearRevealTimer(inst.id)
      revealTimers.set(inst.id, setTimeout(() => hideRevealedSecret(inst.id), REVEAL_AUTO_HIDE_MS))
      ms.info(t('cloudBrowser.secretRevealedNotice'))
    }
    else {
      ms.error(res.msg || t('common.failed'))
    }
  }
  finally {
    revealingId.value = null
  }
}

async function handleCopyCardSecret(inst: CloudBrowser.AdminInstance) {
  let plain = revealedSecrets.value[inst.id]
  if (!plain) {
    revealingId.value = inst.id
    try {
      const res = await revealCloudBrowserSecret(inst.id)
      if (res.code === 0 && res.data?.apiSecret) {
        plain = res.data.apiSecret
      }
      else {
        ms.error(res.msg || t('common.failed'))
        return
      }
    }
    finally {
      revealingId.value = null
    }
  }
  const ok = await copyToClipboard(plain)
  if (ok)
    ms.success(t('common.copySuccess'))
  else
    ms.error(t('common.copyFailManual'))
}

async function handleToggleModalReveal() {
  if (form.apiSecret.trim()) {
    modalShowPlain.value = !modalShowPlain.value
    return
  }
  if (!editingId.value)
    return

  if (modalRevealedSecret.value) {
    resetModalSecretPreview()
    return
  }
  revealingId.value = editingId.value
  try {
    const res = await revealCloudBrowserSecret(editingId.value)
    if (res.code === 0 && res.data?.apiSecret) {
      modalRevealedSecret.value = res.data.apiSecret
      modalShowPlain.value = true
      clearModalRevealTimer()
      modalRevealTimer = setTimeout(() => resetModalSecretPreview(), REVEAL_AUTO_HIDE_MS)
      ms.info(t('cloudBrowser.secretRevealedNotice'))
    }
    else {
      ms.error(res.msg || t('common.failed'))
    }
  }
  finally {
    revealingId.value = null
  }
}

async function handleCopyModalSecret() {
  const direct = form.apiSecret.trim() || modalRevealedSecret.value
  if (direct) {
    const ok = await copyToClipboard(direct)
    if (ok)
      ms.success(t('common.copySuccess'))
    else
      ms.error(t('common.copyFailManual'))
    return
  }
  if (!editingId.value)
    return
  const inst = instances.value.find(i => i.id === editingId.value)
  if (inst)
    await handleCopyCardSecret(inst)
}

async function handleTestSaved(inst: CloudBrowser.AdminInstance) {
  testingId.value = inst.id
  try {
    const res = await testCloudBrowserInstance(inst.id)
    if (res.code === 0 && res.data) {
      const info = res.data
      const ver = info.version ? ` v${info.version}` : ''
      const drv = info.driver ? ` · ${info.driver}` : ''
      ms.success(t('cloudBrowser.testSuccess', {
        detail: `${info.brandName || 'Cloud Browser'}${ver}${drv} (${info.state || 'OK'}, ${info.latencyMs}ms)`,
      }))
      await fetchList()
      void cloudBrowserStore.refreshInstances()
    }
    else {
      ms.error(res.msg || t('cloudBrowser.testFail'))
    }
  }
  finally {
    testingId.value = null
  }
}

async function handleTestInModal() {
  const pub = form.publicUrl.trim()
  if (!pub) {
    ms.warning(t('cloudBrowser.publicUrlRequired'))
    return
  }
  const secretInput = form.apiSecret.trim()

  // If editing an existing record and user didn't modify control endpoint/security or secret, test saved record directly.
  if (editingId.value && !secretInput && !requiresReseedSecret.value) {
    testingDraft.value = true
    try {
      const res = await testCloudBrowserInstance(editingId.value)
      if (res.code === 0 && res.data) {
        const info = res.data
        ms.success(t('cloudBrowser.testSuccess', {
          detail: `${info.brandName || 'Cloud Browser'} v${info.version || '-'} · ${info.driver || 'selkies'} (${info.state || 'OK'}, ${info.latencyMs}ms)`,
        }))
        await fetchList()
        void cloudBrowserStore.refreshInstances()
      }
      else {
        ms.error(res.msg || t('cloudBrowser.testFail'))
      }
    }
    finally {
      testingDraft.value = false
    }
    return
  }

  if (secretInput.length < 16) {
    ms.warning(t('cloudBrowser.secretRequiredForTest'))
    return
  }

  testingDraft.value = true
  try {
    const res = await testCloudBrowserDraft({
      publicUrl: pub,
      internalUrl: form.internalUrl.trim(),
      apiSecret: secretInput,
      allowLoopback: form.allowLoopback,
      insecureSkipVerify: form.insecureSkipVerify,
    })
    if (res.code === 0 && res.data) {
      const info = res.data
      ms.success(t('cloudBrowser.testSuccess', {
        detail: `${info.brandName || 'Cloud Browser'} v${info.version || '-'} · ${info.driver || 'selkies'} (${info.state || 'OK'}, ${info.latencyMs}ms)`,
      }))
    }
    else {
      ms.error(res.msg || t('cloudBrowser.testFail'))
    }
  }
  finally {
    testingDraft.value = false
  }
}

async function handleSave() {
  if (!form.name.trim()) {
    ms.warning(t('cloudBrowser.nameRequired'))
    return
  }
  if (!form.publicUrl.trim()) {
    ms.warning(t('cloudBrowser.publicUrlRequired'))
    return
  }
  const secretTrimmed = form.apiSecret.trim()
  if (!editingId.value && secretTrimmed.length < 16) {
    ms.warning(t('cloudBrowser.secretRequired'))
    return
  }
  if (editingId.value && requiresReseedSecret.value && secretTrimmed.length < 16) {
    ms.warning(t('cloudBrowser.reenterSecretRequired'))
    return
  }

  saving.value = true
  try {
    const payload: CloudBrowser.SaveInstanceRequest = {
      name: form.name.trim(),
      regionTag: form.regionTag.trim(),
      publicUrl: form.publicUrl.trim(),
      internalUrl: form.internalUrl.trim(),
      enabled: form.enabled,
      isDefault: form.isDefault,
      allowUserUse: form.allowUserUse,
      allowLoopback: form.allowLoopback,
      insecureSkipVerify: form.insecureSkipVerify,
    }
    if (secretTrimmed)
      payload.apiSecret = secretTrimmed

    const res = editingId.value
      ? await updateCloudBrowserInstance(editingId.value, payload)
      : await createCloudBrowserInstance(payload)

    if (res.code === 0) {
      ms.success(t('common.saveSuccess'))
      modalShow.value = false
      resetModalSecretPreview()
      await fetchList()
      void cloudBrowserStore.refreshInstances()
    }
    else {
      ms.error(res.msg || t('common.saveFail'))
    }
  }
  finally {
    saving.value = false
  }
}

async function handleSetDefault(inst: CloudBrowser.AdminInstance) {
  const res = await updateCloudBrowserInstance(inst.id, {
    name: inst.name,
    regionTag: inst.regionTag,
    publicUrl: inst.publicUrl,
    internalUrl: inst.internalUrl,
    enabled: true,
    isDefault: true,
    allowUserUse: inst.allowUserUse,
    allowLoopback: inst.allowLoopback,
    insecureSkipVerify: inst.insecureSkipVerify,
  })
  if (res.code === 0) {
    ms.success(t('cloudBrowser.defaultUpdated'))
    await fetchList()
    void cloudBrowserStore.refreshInstances()
  }
  else {
    ms.error(res.msg || t('common.failed'))
  }
}

function handleDelete(inst: CloudBrowser.AdminInstance) {
  dialog.warning({
    title: t('common.warning'),
    content: t('cloudBrowser.deleteConfirm', { name: inst.name }),
    positiveText: t('common.confirm'),
    negativeText: t('common.cancel'),
    transformOrigin: 'center',
    onPositiveClick: async () => {
      const res = await deleteCloudBrowserInstance(inst.id)
      if (res.code === 0) {
        hideRevealedSecret(inst.id)
        ms.success(t('common.deleteSuccess'))
        await fetchList()
        void cloudBrowserStore.refreshInstances()
      }
      else {
        ms.error(res.msg || t('common.deleteFail'))
      }
    },
  })
}

onMounted(() => {
  fetchList()
})

onBeforeUnmount(() => {
  for (const timer of revealTimers.values())
    clearTimeout(timer)
  revealTimers.clear()
  clearModalRevealTimer()
})
</script>

<template>
  <div class="cb-manage-root">
    <!-- Header toolbar -->
    <div class="cb-header-bar">
      <div class="cb-header-copy">
        <div class="cb-header-title-row">
          <h3 class="cb-title">
            {{ $t('cloudBrowser.manageTitle') }}
          </h3>
          <NTag size="small" :bordered="false" round>
            {{ instances.length }} / {{ MAX_INSTANCES }}
          </NTag>
        </div>
        <p class="cb-subtitle">
          {{ $t('cloudBrowser.manageSubtitle') }}
          <a :href="REPO_URL" target="_blank" rel="noopener noreferrer" class="cb-repo-link">
            Jeff-Chrome GitHub
            <SvgIcon icon="lucide:external-link" class="text-[12px]" />
          </a>
        </p>
      </div>
      <div class="cb-header-actions">
        <NButton size="small" secondary :loading="loading" @click="fetchList">
          <template #icon>
            <SvgIcon icon="lucide:refresh-cw" />
          </template>
          {{ $t('common.refresh') }}
        </NButton>
        <NButton type="primary" size="small" :disabled="!canAddMore" @click="openCreateModal">
          <template #icon>
            <SvgIcon icon="lucide:plus" />
          </template>
          {{ $t('cloudBrowser.addInstance') }}
        </NButton>
      </div>
    </div>

    <!-- Instance list -->
    <NSpin :show="loading">
      <div v-if="instances.length === 0 && !loading" class="cb-empty-wrap">
        <NEmpty :description="$t('cloudBrowser.emptyInstances')">
          <template #extra>
            <NButton type="primary" size="small" @click="openCreateModal">
              {{ $t('cloudBrowser.addFirstInstance') }}
            </NButton>
          </template>
        </NEmpty>
      </div>

      <div v-else class="cb-card-grid">
        <div
          v-for="inst in instances"
          :key="inst.id"
          class="cb-inst-card"
          :class="{ 'is-disabled': !inst.enabled }"
        >
          <div class="cb-inst-top">
            <div class="cb-inst-ident">
              <span class="cb-inst-icon">
                <SvgIcon icon="lucide:globe" class="text-[17px]" />
              </span>
              <div class="min-w-0">
                <div class="cb-inst-title-row">
                  <span class="cb-inst-name">{{ inst.name }}</span>
                  <NTag v-if="inst.regionTag" size="tiny" type="info" :bordered="false">
                    {{ inst.regionTag }}
                  </NTag>
                  <NTag v-if="inst.isDefault" size="tiny" type="success" :bordered="false">
                    {{ $t('cloudBrowser.defaultBadge') }}
                  </NTag>
                  <NTag v-if="!inst.enabled" size="tiny" type="warning" :bordered="false">
                    {{ $t('cloudBrowser.disabledBadge') }}
                  </NTag>
                </div>
                <div class="cb-inst-meta">
                  <span v-if="inst.lastVersion" class="cb-meta-chip">v{{ inst.lastVersion }}</span>
                  <span v-if="inst.lastDriver" class="cb-meta-chip">{{ inst.lastDriver }}</span>
                  <span v-if="inst.singleTabMode" class="cb-meta-chip is-accent">{{ $t('cloudBrowser.singleTabBadge') }}</span>
                  <span v-if="inst.allowUserUse" class="cb-meta-chip">{{ $t('cloudBrowser.allowUserBadge') }}</span>
                </div>
              </div>
            </div>

            <div class="cb-inst-actions">
              <NButton
                size="tiny"
                secondary
                :loading="testingId === inst.id"
                @click="handleTestSaved(inst)"
              >
                {{ $t('cloudBrowser.testBtn') }}
              </NButton>
              <NButton
                v-if="!inst.isDefault && inst.enabled"
                size="tiny"
                quaternary
                @click="handleSetDefault(inst)"
              >
                {{ $t('cloudBrowser.setDefaultBtn') }}
              </NButton>
              <NButton size="tiny" quaternary @click="openEditModal(inst)">
                {{ $t('common.edit') }}
              </NButton>
              <NButton size="tiny" quaternary type="error" @click="handleDelete(inst)">
                {{ $t('common.delete') }}
              </NButton>
            </div>
          </div>

          <div class="cb-inst-details">
            <div class="cb-detail-row">
              <span class="cb-detail-label">{{ $t('cloudBrowser.publicUrlLabel') }}</span>
              <span class="cb-detail-val mono">{{ inst.publicUrl }}</span>
            </div>
            <div v-if="inst.internalUrl" class="cb-detail-row">
              <span class="cb-detail-label">{{ $t('cloudBrowser.internalUrlLabel') }}</span>
              <span class="cb-detail-val mono">{{ inst.internalUrl }}</span>
            </div>
            <div class="cb-detail-row">
              <span class="cb-detail-label">{{ $t('cloudBrowser.apiSecretLabel') }}</span>
              <div class="cb-secret-inline">
                <code class="cb-secret-code">{{ revealedSecrets[inst.id] || inst.secretMasked || '••••••••' }}</code>
                <button
                  type="button"
                  class="cb-icon-btn"
                  :disabled="revealingId === inst.id"
                  :title="revealedSecrets[inst.id] ? $t('cloudBrowser.hideSecret') : $t('cloudBrowser.revealSecret')"
                  :aria-label="revealedSecrets[inst.id] ? $t('cloudBrowser.hideSecret') : $t('cloudBrowser.revealSecret')"
                  @click="handleToggleCardReveal(inst)"
                >
                  <SvgIcon :icon="revealedSecrets[inst.id] ? 'lucide:eye-off' : 'lucide:eye'" class="text-[14px]" />
                </button>
                <button
                  type="button"
                  class="cb-icon-btn"
                  :disabled="revealingId === inst.id"
                  :title="$t('cloudBrowser.copySecret')"
                  :aria-label="$t('cloudBrowser.copySecret')"
                  @click="handleCopyCardSecret(inst)"
                >
                  <SvgIcon icon="lucide:copy" class="text-[14px]" />
                </button>
              </div>
            </div>
          </div>
        </div>
      </div>
    </NSpin>

    <!-- Add / Edit Instance Modal -->
    <RoundCardModal
      v-model:show="modalShow"
      :title="editingId ? $t('cloudBrowser.editInstanceTitle') : $t('cloudBrowser.addInstanceTitle')"
      size="small"
      style="max-width: 560px; width: 92vw;"
    >
      <NForm label-placement="top" size="small">
        <div class="cb-form-two-col">
          <NFormItem :label="$t('cloudBrowser.nameLabel')" required>
            <NInput
              v-model:value="form.name"
              :maxlength="64"
              :placeholder="$t('cloudBrowser.namePlaceholder')"
            />
          </NFormItem>
          <NFormItem :label="$t('cloudBrowser.regionTagLabel')">
            <NInput
              v-model:value="form.regionTag"
              :maxlength="32"
              :placeholder="$t('cloudBrowser.regionTagPlaceholder')"
            />
          </NFormItem>
        </div>

        <NFormItem :label="$t('cloudBrowser.publicUrlLabel')" required>
          <NInput
            v-model:value="form.publicUrl"
            :maxlength="255"
            placeholder="https://chrome.example.com"
          />
        </NFormItem>

        <NFormItem :label="$t('cloudBrowser.internalUrlLabel')">
          <NInput
            v-model:value="form.internalUrl"
            :maxlength="255"
            :placeholder="$t('cloudBrowser.internalUrlPlaceholder')"
          />
        </NFormItem>

        <NFormItem
          :label="$t('cloudBrowser.apiSecretLabel')"
          :required="!editingId || requiresReseedSecret"
        >
          <div class="cb-secret-input-wrap">
            <NInput
              v-model:value="form.apiSecret"
              :type="modalShowPlain ? 'text' : 'password'"
              :placeholder="editingId
                ? (requiresReseedSecret ? $t('cloudBrowser.reenterSecretPlaceholder') : (modalRevealedSecret || $t('cloudBrowser.secretKeepPlaceholder')))
                : $t('cloudBrowser.secretPlaceholder')"
              autocomplete="off"
            />
            <NButton
              size="small"
              quaternary
              :loading="revealingId === editingId && editingId !== null"
              :title="modalShowPlain ? $t('cloudBrowser.hideSecret') : $t('cloudBrowser.revealSecret')"
              @click="handleToggleModalReveal"
            >
              <template #icon>
                <SvgIcon :icon="modalShowPlain ? 'lucide:eye-off' : 'lucide:eye'" />
              </template>
            </NButton>
            <NButton
              size="small"
              quaternary
              :title="$t('cloudBrowser.copySecret')"
              @click="handleCopyModalSecret"
            >
              <template #icon>
                <SvgIcon icon="lucide:copy" />
              </template>
            </NButton>
          </div>
          <div v-if="editingId && modalRevealedSecret && !form.apiSecret" class="cb-modal-revealed-line mono">
            {{ modalRevealedSecret }}
          </div>
        </NFormItem>

        <div class="cb-switch-grid">
          <label class="cb-switch-item">
            <span>{{ $t('cloudBrowser.enabledSwitch') }}</span>
            <NSwitch v-model:value="form.enabled" size="small" />
          </label>
          <label class="cb-switch-item">
            <span>{{ $t('cloudBrowser.defaultSwitch') }}</span>
            <NSwitch v-model:value="form.isDefault" size="small" />
          </label>
          <label class="cb-switch-item">
            <span>{{ $t('cloudBrowser.allowUserSwitch') }}</span>
            <NSwitch v-model:value="form.allowUserUse" size="small" />
          </label>
          <label class="cb-switch-item">
            <span>{{ $t('cloudBrowser.allowLoopbackSwitch') }}</span>
            <NSwitch v-model:value="form.allowLoopback" size="small" />
          </label>
          <label class="cb-switch-item">
            <span>{{ $t('cloudBrowser.insecureTlsSwitch') }}</span>
            <NSwitch v-model:value="form.insecureSkipVerify" size="small" />
          </label>
        </div>
      </NForm>

      <template #footer>
        <div class="cb-modal-footer">
          <NButton size="small" secondary :loading="testingDraft" @click="handleTestInModal">
            <template #icon>
              <SvgIcon icon="lucide:plug-zap" />
            </template>
            {{ $t('cloudBrowser.testBtn') }}
          </NButton>
          <div class="flex items-center gap-2">
            <NButton size="small" @click="modalShow = false">
              {{ $t('common.cancel') }}
            </NButton>
            <NButton type="primary" size="small" :loading="saving" @click="handleSave">
              {{ $t('common.save') }}
            </NButton>
          </div>
        </div>
      </template>
    </RoundCardModal>
  </div>
</template>

<style scoped>
.cb-manage-root {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.cb-header-bar {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.cb-header-copy {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.cb-header-title-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.cb-title {
  margin: 0;
  font-size: 15px;
  font-weight: 600;
  color: var(--sp-ink);
}

.cb-subtitle {
  margin: 0;
  font-size: 12.5px;
  color: var(--sp-ink-muted);
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}

.cb-repo-link {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  color: var(--sp-accent, #0f766e);
  text-decoration: none;
  font-weight: 500;
}

.cb-repo-link:hover {
  text-decoration: underline;
}

.cb-header-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}

.cb-empty-wrap {
  padding: 36px 16px;
  border: 1px dashed var(--sp-border);
  border-radius: var(--sp-ui-radius-md, 12px);
}

.cb-card-grid {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.cb-inst-card {
  border: 1px solid var(--sp-border);
  border-radius: var(--sp-ui-radius-md, 12px);
  padding: 14px 16px;
  background: var(--sp-surface-soft, rgba(128, 128, 128, 0.04));
  display: flex;
  flex-direction: column;
  gap: 12px;
  transition: border-color 140ms ease;
}

.cb-inst-card.is-disabled {
  opacity: 0.72;
}

.cb-inst-top {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.cb-inst-ident {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  min-width: 0;
}

.cb-inst-icon {
  width: 34px;
  height: 34px;
  border-radius: 10px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  background: rgba(15, 118, 110, 0.12);
  color: var(--sp-accent, #0f766e);
  flex-shrink: 0;
}

.cb-inst-title-row {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.cb-inst-name {
  font-size: 14px;
  font-weight: 600;
  color: var(--sp-ink);
}

.cb-inst-meta {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
  margin-top: 4px;
}

.cb-meta-chip {
  font-size: 11.5px;
  padding: 1px 7px;
  border-radius: 999px;
  background: rgba(128, 128, 128, 0.12);
  color: var(--sp-ink-muted);
}

.cb-meta-chip.is-accent {
  background: rgba(15, 118, 110, 0.14);
  color: var(--sp-accent, #0f766e);
}

.cb-inst-actions {
  display: flex;
  align-items: center;
  gap: 4px;
  flex-wrap: wrap;
}

.cb-inst-details {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding-top: 8px;
  border-top: 1px dashed var(--sp-border);
}

.cb-detail-row {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 12.5px;
  min-width: 0;
}

.cb-detail-label {
  color: var(--sp-ink-muted);
  width: 86px;
  flex-shrink: 0;
}

.cb-detail-val {
  color: var(--sp-ink);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.cb-secret-inline {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}

.cb-secret-code {
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 12px;
  color: var(--sp-ink);
  background: rgba(128, 128, 128, 0.1);
  padding: 2px 7px;
  border-radius: 6px;
  max-width: 280px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.cb-icon-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  border-radius: 6px;
  border: none;
  background: transparent;
  color: var(--sp-ink-muted);
  cursor: pointer;
}

.cb-icon-btn:hover {
  background: rgba(128, 128, 128, 0.14);
  color: var(--sp-ink);
}

.cb-form-two-col {
  display: grid;
  grid-template-columns: 1.4fr 1fr;
  gap: 12px;
}

.cb-secret-input-wrap {
  display: flex;
  align-items: center;
  gap: 4px;
  width: 100%;
}

.cb-modal-revealed-line {
  margin-top: 4px;
  font-size: 11.5px;
  color: var(--sp-ink-muted);
  word-break: break-all;
}

.cb-switch-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px 14px;
  padding-top: 4px;
}

.cb-switch-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  font-size: 12.5px;
  color: var(--sp-ink);
  cursor: pointer;
}

.cb-modal-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  width: 100%;
}

.mono {
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
}

@media (max-width: 560px) {
  .cb-form-two-col,
  .cb-switch-grid {
    grid-template-columns: 1fr;
  }
}
</style>
