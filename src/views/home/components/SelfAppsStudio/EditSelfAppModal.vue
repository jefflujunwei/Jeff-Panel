<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { NButton, NForm, NFormItem, NInput, NSelect, NSwitch, useMessage } from 'naive-ui'
import { RoundCardModal, SvgIcon } from '@/components/common'
import { editSelfApp } from '@/api/panel/selfApp'
import { t } from '@/locales'

const props = defineProps<{
  visible: boolean
  appInfo: Panel.SelfApp | null
}>()

const emit = defineEmits<{
  (e: 'update:visible', val: boolean): void
  (e: 'saved', app: Panel.SelfApp): void
}>()

const ms = useMessage()
const saving = ref(false)

const showModal = computed({
  get: () => props.visible,
  set: (val: boolean) => emit('update:visible', val),
})

const isEdit = computed(() => Boolean(props.appInfo?.id))

interface SelfAppFormModel {
  id?: number
  title: string
  subtitle: string
  category: string
  stack: string
  icon: string
  accentColor: string
  deployStage: Panel.SelfAppDeployStage
  domainUrl: string
  healthUrl: string
  vpsEndpoint: string
  localPort: string
  localUrl: string
  repoUrl: string
  repoPrivate: boolean
  isPrivate: boolean
  note: string
}

const defaultModel = (): SelfAppFormModel => ({
  id: undefined,
  title: '',
  subtitle: '',
  category: '医疗平台',
  stack: '',
  icon: 'lucide:box',
  accentColor: '#0E8B67',
  deployStage: 'local',
  domainUrl: '',
  healthUrl: '',
  vpsEndpoint: '',
  localPort: '',
  localUrl: '',
  repoUrl: '',
  repoPrivate: true,
  isPrivate: false,
  note: '',
})

const formModel = ref<SelfAppFormModel>(defaultModel())

const stageOptions = computed(() => [
  { label: t('selfApps.stageOnline'), value: 'online' },
  { label: t('selfApps.stageVps'), value: 'vps' },
  { label: t('selfApps.stageLocal'), value: 'local' },
  { label: t('selfApps.stageMobile'), value: 'mobile' },
])

const iconPresets = [
  'lucide:sparkles',
  'lucide:activity',
  'lucide:bar-chart-3',
  'lucide:calendar-check-2',
  'lucide:heart-pulse',
  'lucide:dna',
  'lucide:microscope',
  'lucide:shield-plus',
  'lucide:cloud-sun',
  'lucide:clipboard-list',
  'lucide:receipt',
  'lucide:dumbbell',
  'lucide:tv',
  'lucide:cpu',
  'lucide:globe',
  'lucide:terminal',
  'lucide:box',
]

const accentPresets = [
  '#0E8B67',
  '#0284C7',
  '#2563EB',
  '#16A34A',
  '#0D9488',
  '#7C3AED',
  '#4F46E5',
  '#D97706',
  '#EC4899',
  '#F59E0B',
]

watch(
  () => [props.visible, props.appInfo] as const,
  ([visible, info]) => {
    if (!visible)
      return
    if (info && info.id) {
      formModel.value = {
        id: info.id,
        title: info.title || '',
        subtitle: info.subtitle || '',
        category: info.category || '',
        stack: info.stack || '',
        icon: info.icon || 'lucide:box',
        accentColor: info.accentColor || '#0E8B67',
        deployStage: (info.deployStage || 'local') as Panel.SelfAppDeployStage,
        domainUrl: info.domainUrl || '',
        healthUrl: info.healthUrl || '',
        vpsEndpoint: info.vpsEndpoint || '',
        localPort: info.localPort || '',
        localUrl: info.localUrl || '',
        repoUrl: info.repoUrl || '',
        repoPrivate: info.repoPrivate !== false,
        isPrivate: Boolean(info.isPrivate),
        note: info.note || '',
      }
    }
    else {
      formModel.value = defaultModel()
    }
  },
  { immediate: true },
)

function handleAutoFillLocalUrl() {
  const port = formModel.value.localPort.trim().match(/\d{2,5}/)?.[0]
  if (port && !formModel.value.localUrl.trim())
    formModel.value.localUrl = `http://127.0.0.1:${port}`
}

async function handleSubmit() {
  const title = formModel.value.title.trim()
  if (!title) {
    ms.warning(t('selfApps.titleRequired'))
    return
  }

  saving.value = true
  try {
    const res = await editSelfApp({
      id: formModel.value.id,
      title,
      subtitle: formModel.value.subtitle.trim(),
      category: formModel.value.category.trim(),
      stack: formModel.value.stack.trim(),
      icon: formModel.value.icon.trim() || 'lucide:box',
      accentColor: formModel.value.accentColor.trim() || '#0E8B67',
      deployStage: formModel.value.deployStage,
      domainUrl: formModel.value.domainUrl.trim(),
      healthUrl: formModel.value.healthUrl.trim(),
      vpsEndpoint: formModel.value.vpsEndpoint.trim(),
      localPort: formModel.value.localPort.trim(),
      localUrl: formModel.value.localUrl.trim(),
      repoUrl: formModel.value.repoUrl.trim(),
      repoPrivate: formModel.value.repoPrivate,
      isPrivate: formModel.value.isPrivate,
      note: formModel.value.note.trim(),
    })
    if (res.code === 0 && res.data) {
      ms.success(t('common.saveSuccess'))
      emit('saved', res.data)
      showModal.value = false
    }
    else {
      ms.error(res.msg || t('common.saveFail'))
    }
  }
  catch {
    ms.error(t('common.networkError'))
  }
  finally {
    saving.value = false
  }
}
</script>

<template>
  <RoundCardModal
    v-model:show="showModal"
    :title="isEdit ? $t('selfApps.editApp') : $t('selfApps.addApp')"
    style="max-width: 640px; width: 94vw;"
    size="small"
  >
    <NForm label-placement="top" size="small" class="sp-selfapp-form">
      <div class="sp-selfapp-form-grid">
        <NFormItem :label="$t('selfApps.fieldTitle')" show-require-mark>
          <NInput v-model:value="formModel.title" :placeholder="$t('selfApps.placeholderTitle')" :maxlength="120" />
        </NFormItem>
        <NFormItem :label="$t('selfApps.fieldStage')">
          <NSelect v-model:value="formModel.deployStage" :options="stageOptions" />
        </NFormItem>
      </div>

      <NFormItem :label="$t('selfApps.fieldSubtitle')">
        <NInput v-model:value="formModel.subtitle" :placeholder="$t('selfApps.placeholderSubtitle')" :maxlength="240" />
      </NFormItem>

      <div class="sp-selfapp-form-grid">
        <NFormItem :label="$t('selfApps.fieldCategory')">
          <NInput v-model:value="formModel.category" :placeholder="$t('selfApps.placeholderCategory')" :maxlength="40" />
        </NFormItem>
        <NFormItem :label="$t('selfApps.fieldStack')">
          <NInput v-model:value="formModel.stack" :placeholder="$t('selfApps.placeholderStack')" :maxlength="120" />
        </NFormItem>
      </div>

      <div class="sp-selfapp-form-grid">
        <NFormItem :label="$t('selfApps.fieldDomainUrl')">
          <NInput v-model:value="formModel.domainUrl" placeholder="https://app.daoyaotu.cn" />
        </NFormItem>
        <NFormItem :label="$t('selfApps.fieldHealthUrl')">
          <NInput v-model:value="formModel.healthUrl" placeholder="https://app.daoyaotu.cn/api/health" />
        </NFormItem>
      </div>

      <div class="sp-selfapp-form-grid sp-selfapp-form-grid-3">
        <NFormItem :label="$t('selfApps.fieldVpsEndpoint')">
          <NInput v-model:value="formModel.vpsEndpoint" placeholder="VPS :9081" :maxlength="120" />
        </NFormItem>
        <NFormItem :label="$t('selfApps.fieldLocalPort')">
          <NInput
            v-model:value="formModel.localPort"
            placeholder="9019"
            :maxlength="64"
            @blur="handleAutoFillLocalUrl"
          />
        </NFormItem>
        <NFormItem :label="$t('selfApps.fieldLocalUrl')">
          <NInput v-model:value="formModel.localUrl" placeholder="http://127.0.0.1:9019" />
        </NFormItem>
      </div>

      <NFormItem :label="$t('selfApps.fieldRepoUrl')">
        <NInput v-model:value="formModel.repoUrl" placeholder="https://github.com/jefflujunwei/..." />
      </NFormItem>

      <div class="sp-selfapp-form-grid">
        <NFormItem :label="$t('selfApps.fieldIcon')">
          <div class="sp-selfapp-picker-wrap">
            <button
              v-for="ic in iconPresets"
              :key="ic"
              type="button"
              class="sp-selfapp-icon-pick"
              :class="{ 'is-selected': formModel.icon === ic }"
              :title="ic"
              @click="formModel.icon = ic"
            >
              <SvgIcon :icon="ic" class="text-[15px]" />
            </button>
          </div>
        </NFormItem>
        <NFormItem :label="$t('selfApps.fieldAccent')">
          <div class="sp-selfapp-color-wrap">
            <button
              v-for="clr in accentPresets"
              :key="clr"
              type="button"
              class="sp-selfapp-color-dot"
              :class="{ 'is-selected': formModel.accentColor.toLowerCase() === clr.toLowerCase() }"
              :style="{ backgroundColor: clr }"
              :title="clr"
              @click="formModel.accentColor = clr"
            />
          </div>
        </NFormItem>
      </div>

      <div class="sp-selfapp-switches">
        <div class="sp-selfapp-switch-row">
          <span>{{ $t('selfApps.fieldRepoPrivate') }}</span>
          <NSwitch v-model:value="formModel.repoPrivate" size="small" />
        </div>
        <div class="sp-selfapp-switch-row">
          <span>{{ $t('selfApps.fieldPrivateOnly') }}</span>
          <NSwitch v-model:value="formModel.isPrivate" size="small" />
        </div>
      </div>

      <NFormItem :label="$t('selfApps.fieldNote')">
        <NInput
          v-model:value="formModel.note"
          type="textarea"
          :autosize="{ minRows: 2, maxRows: 4 }"
          :placeholder="$t('selfApps.placeholderNote')"
        />
      </NFormItem>
    </NForm>

    <template #footer>
      <div class="sp-selfapp-modal-footer">
        <NButton @click="showModal = false">
          {{ $t('common.cancel') }}
        </NButton>
        <NButton type="primary" :loading="saving" @click="handleSubmit">
          {{ $t('common.save') }}
        </NButton>
      </div>
    </template>
  </RoundCardModal>
</template>

<style scoped>
.sp-selfapp-form-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0 12px;
}

.sp-selfapp-form-grid-3 {
  grid-template-columns: 1fr 0.8fr 1.4fr;
}

.sp-selfapp-picker-wrap {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.sp-selfapp-icon-pick {
  width: 30px;
  height: 30px;
  border-radius: 8px;
  border: 1px solid var(--sp-border);
  background: transparent;
  color: var(--sp-ink-secondary);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  transition: all 140ms ease;
}

.sp-selfapp-icon-pick:hover {
  border-color: var(--sp-accent);
  color: var(--sp-accent);
}

.sp-selfapp-icon-pick.is-selected {
  border-color: var(--sp-accent);
  background: var(--sp-accent-tint);
  color: var(--sp-accent);
}

.sp-selfapp-color-wrap {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  padding-top: 4px;
}

.sp-selfapp-color-dot {
  width: 22px;
  height: 22px;
  border-radius: 999px;
  border: 2px solid transparent;
  cursor: pointer;
  transition: transform 140ms ease, box-shadow 140ms ease;
}

.sp-selfapp-color-dot:hover {
  transform: scale(1.1);
}

.sp-selfapp-color-dot.is-selected {
  border-color: var(--sp-surface);
  box-shadow: 0 0 0 2px var(--sp-accent);
}

.sp-selfapp-switches {
  display: flex;
  flex-wrap: wrap;
  gap: 18px;
  margin-bottom: 12px;
  padding: 8px 12px;
  border-radius: 10px;
  background: var(--sp-control-subtle);
  font-size: 12.5px;
  color: var(--sp-ink-secondary);
}

.sp-selfapp-switch-row {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.sp-selfapp-modal-footer {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
}

@media (max-width: 640px) {
  .sp-selfapp-form-grid,
  .sp-selfapp-form-grid-3 {
    grid-template-columns: 1fr;
  }
}
</style>
