<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import type { PanelSession, ResolvedLang } from '@/shared/types'
import { translate } from '@/shared/i18n'

const props = defineProps<{
  session: PanelSession | null
  effectiveDark: boolean
  lang: ResolvedLang
}>()

const emit = defineEmits<{
  (e: 'open-sync'): void
  (e: 'open-settings'): void
  (e: 'open-panel'): void
  (e: 'disconnect'): void
}>()

const brandMenuOpen = ref(false)
const headerRef = ref<HTMLElement | null>(null)

const t = (key: Parameters<typeof translate>[1], params?: Record<string, string | number>) =>
  translate(props.lang, key, params)

function toggleBrandMenu() {
  brandMenuOpen.value = !brandMenuOpen.value
}

function handleOpenPanel() {
  brandMenuOpen.value = false
  emit('open-panel')
}

function handleDisconnect() {
  brandMenuOpen.value = false
  emit('disconnect')
}

function handleOpenSync() {
  brandMenuOpen.value = false
  emit('open-sync')
}

function handleOpenSettings() {
  brandMenuOpen.value = false
  emit('open-settings')
}

function handleClickOutside(e: MouseEvent) {
  if (!brandMenuOpen.value)
    return
  if (headerRef.value && !headerRef.value.contains(e.target as Node))
    brandMenuOpen.value = false
}

onMounted(() => document.addEventListener('mousedown', handleClickOutside))
onBeforeUnmount(() => document.removeEventListener('mousedown', handleClickOutside))
</script>

<template>
  <header ref="headerRef" class="ext-header">
    <div class="brand-wrap">
      <button
        type="button"
        class="brand-btn"
        :class="{ clickable: Boolean(session) }"
        :title="session ? `${session.origin} (${session.username})` : t('brand')"
        @click="session ? toggleBrandMenu() : undefined"
      >
        <!-- 爱茉莉 (Jasmine / Jeff-Board) 官方矢量 Logo（四叶环抱白茉莉） -->
        <span class="brand-logo" aria-hidden="true">
          <svg viewBox="0 0 512 512" fill="none">
            <defs>
              <clipPath id="jm-ext-nw"><circle cx="178" cy="178" r="98" /></clipPath>
              <clipPath id="jm-ext-ne"><circle cx="334" cy="178" r="98" /></clipPath>
              <clipPath id="jm-ext-sw"><circle cx="178" cy="334" r="98" /></clipPath>
              <clipPath id="jm-ext-se"><circle cx="334" cy="334" r="98" /></clipPath>
            </defs>
            <polygon points="256,24 140,140 256,256" fill="#083B2D" />
            <polygon points="256,24 372,140 256,256" fill="#0E8B67" />
            <polygon points="488,256 372,140 256,256" fill="#0B7B5C" />
            <polygon points="488,256 372,372 256,256" fill="#23CA88" />
            <polygon points="256,488 140,372 256,256" fill="#129E71" />
            <polygon points="256,488 372,372 256,256" fill="#46E2A5" />
            <polygon points="24,256 140,140 256,256" fill="#0D5641" />
            <polygon points="24,256 140,372 256,256" fill="#0E8B67" />
            <g clip-path="url(#jm-ext-nw)">
              <circle cx="178" cy="178" r="98" fill="#0A4535" />
              <polygon points="60,296 296,60 296,296" fill="#0F5A45" />
            </g>
            <g clip-path="url(#jm-ext-ne)">
              <circle cx="334" cy="178" r="98" fill="#1CC086" />
              <polygon points="216,296 452,60 452,296" fill="#0E8B67" />
            </g>
            <g clip-path="url(#jm-ext-sw)">
              <circle cx="178" cy="334" r="98" fill="#19BE83" />
              <polygon points="60,452 296,216 296,452" fill="#28D393" />
            </g>
            <g clip-path="url(#jm-ext-se)">
              <circle cx="334" cy="334" r="98" fill="#52E5AC" />
              <polygon points="216,452 452,216 452,452" fill="#6CF2BE" />
            </g>
            <path d="M256 256 C204 218 208 152 256 112 C304 152 308 218 256 256 Z" fill="#FFFFFF" />
            <path d="M256 256 C294 204 360 208 400 256 C360 304 294 308 256 256 Z" fill="#FFFFFF" />
            <path d="M256 256 C308 294 304 360 256 400 C208 360 204 294 256 256 Z" fill="#FFFFFF" />
            <path d="M256 256 C218 308 152 304 112 256 C152 208 218 204 256 256 Z" fill="#FFFFFF" />
            <circle cx="256" cy="256" r="22" fill="#4CE3A9" />
          </svg>
        </span>
        <span class="brand-title">{{ t('brand') }}</span>
      </button>

      <!-- 点击品牌呼出连接状态浮层 -->
      <div v-if="brandMenuOpen && session" class="popover-menu brand-popover" role="menu">
        <div class="popover-meta">
          <span class="status-dot" />
          <div class="meta-text">
            <div class="meta-user">{{ t('connectedAs', { user: session.username }) }}</div>
            <div class="meta-origin tabular">{{ session.origin }}</div>
          </div>
        </div>
        <div class="popover-divider" />
        <button type="button" class="popover-item" role="menuitem" @click="handleOpenPanel">
          <span class="popover-item-left">
            <svg class="menu-opt-svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
              <path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6" />
              <polyline points="15 3 21 3 21 9" />
              <line x1="10" y1="14" x2="21" y2="3" />
            </svg>
            <span>{{ t('openPanel') }}</span>
          </span>
        </button>
        <button type="button" class="popover-item is-danger" role="menuitem" @click="handleDisconnect">
          <span class="popover-item-left">
            <svg class="menu-opt-svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
              <path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4" />
              <polyline points="16 17 21 12 16 7" />
              <line x1="21" y1="12" x2="9" y2="12" />
            </svg>
            <span>{{ t('disconnect') }}</span>
          </span>
        </button>
      </div>
    </div>

    <div class="header-actions">
      <!-- 同步收藏夹按钮（已连接时显示，同主站 34px 按钮与圆角规范） -->
      <button
        v-if="session"
        type="button"
        class="header-pill-btn"
        :title="t('syncBookmarksLink')"
        :aria-label="t('syncBookmarksLink')"
        @click="handleOpenSync"
      >
        <svg class="pill-svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round">
          <path d="M4 20h16a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.93a2 2 0 0 1-1.66-.9l-.82-1.2A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13c0 1.1.9 2 2 2Z" />
          <path d="M12 10v6" />
          <path d="m9 13 3-3 3 3" />
        </svg>
        <span>{{ t('syncBookmarksLink') }}</span>
      </button>

      <!-- 连接设置按钮（主题与语言自动与连接的 AnGe-Panel 站点完全同步） -->
      <button
        type="button"
        class="icon-btn"
        :title="t('settingsLabel')"
        :aria-label="t('settingsLabel')"
        @click="handleOpenSettings"
      >
        <svg class="icon-svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
          <circle cx="12" cy="12" r="3" />
          <path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9c.26.604.852.997 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z" />
        </svg>
      </button>
    </div>
  </header>
</template>

<style scoped>
/* 顶栏内边距 100% 复用主站 .n-modal.n-card > .n-card-header */
.ext-header {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 16px 16px 14px;
  border-bottom: 1px solid var(--sp-border);
  background-color: var(--sp-surface);
}

.brand-wrap {
  position: relative;
}

.brand-btn {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  border-radius: var(--sp-ui-radius-xs);
  padding: 2px 6px 2px 2px;
  transition: background-color var(--sp-dur-fast) var(--sp-ease);
}

.brand-btn.clickable:hover {
  background-color: var(--sp-subtle);
}

.brand-logo {
  width: 24px;
  height: 24px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.brand-logo svg {
  width: 24px;
  height: 24px;
  display: block;
}

.brand-title {
  font-size: 16px;
  font-weight: 600;
  line-height: 1.4;
  letter-spacing: -0.015em;
  color: var(--sp-ink);
  white-space: nowrap;
}

.header-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

.header-pill-btn {
  height: 34px;
  padding: 0 11px;
  border-radius: var(--sp-ui-radius-xs);
  border: 1px solid var(--sp-border);
  background-color: var(--sp-surface);
  color: var(--sp-ink-secondary);
  font-size: 12.5px;
  font-weight: 500;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  white-space: nowrap;
  transition:
    background-color var(--sp-dur-fast) var(--sp-ease),
    border-color var(--sp-dur-fast) var(--sp-ease),
    box-shadow var(--sp-dur-fast) var(--sp-ease),
    color var(--sp-dur-fast) var(--sp-ease),
    transform var(--sp-dur-fast) var(--sp-ease);
}

.header-pill-btn:hover {
  border-color: var(--sp-hover-border);
  color: var(--sp-accent);
  box-shadow: 0 0 8px var(--sp-hover-ring);
}

.header-pill-btn:active {
  border-color: var(--sp-accent-pressed);
  color: var(--sp-accent-pressed);
  transform: scale(0.98);
}

.pill-svg {
  width: 14px;
  height: 14px;
  display: block;
  flex-shrink: 0;
}

/* 下拉菜单：100% 复用主站 .n-dropdown-menu / .n-popover 规范 */
.popover-menu {
  position: absolute;
  top: calc(100% + 6px);
  z-index: 40;
  padding: 4px;
  border-radius: var(--sp-ui-radius-sm);
  background-color: var(--sp-surface);
  border: 1px solid var(--sp-border);
  box-shadow: var(--sp-shadow-md);
}

.brand-popover {
  left: 0;
  min-width: 236px;
}

.popover-meta {
  display: flex;
  align-items: center;
  gap: 9px;
  padding: 6px 10px 8px;
}

.status-dot {
  width: 7px;
  height: 7px;
  border-radius: var(--sp-ui-radius-pill);
  background-color: var(--sp-emerald);
  flex-shrink: 0;
}

.meta-text {
  min-width: 0;
}

.meta-user {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--sp-ink);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.meta-origin {
  font-size: 11.5px;
  color: var(--sp-ink-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.popover-divider {
  height: 1px;
  background-color: var(--sp-border);
  margin: 4px 0;
}

.popover-item {
  width: 100%;
  min-height: 34px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 6px 10px;
  border-radius: var(--sp-ui-radius-xs);
  font-size: 13px;
  color: var(--sp-ink);
  text-align: left;
  transition:
    background-color var(--sp-dur-fast) var(--sp-ease),
    color var(--sp-dur-fast) var(--sp-ease);
}

.popover-item-left {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.menu-opt-svg {
  width: 14px;
  height: 14px;
  color: var(--sp-ink-secondary);
  flex-shrink: 0;
}

.popover-item:hover {
  background-color: var(--sp-subtle);
}

.popover-item.is-danger {
  color: var(--sp-crimson);
}

.popover-item.is-danger .menu-opt-svg {
  color: var(--sp-crimson);
}

.popover-item.is-danger:hover {
  background-color: var(--sp-crimson-bg);
}
</style>
