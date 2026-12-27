import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import {
  getCloudBrowserStatus,
  keepAliveCloudBrowser,
  launchCloudBrowser,
  listCloudBrowserRuntimeInstances,
  sleepCloudBrowser,
} from '@/api/chrome'

export interface CloudBrowserLaunchOutcome {
  ok: boolean
  reused?: boolean
  state?: string
  message?: string
}

export const useCloudBrowserStore = defineStore('cloud-browser-store', () => {
  const instances = ref<CloudBrowser.RuntimeInstance[]>([])
  const statusMap = ref<Record<number, CloudBrowser.RuntimeStatus>>({})
  const statusLoadingMap = ref<Record<number, boolean>>({})
  const loaded = ref(false)
  const loading = ref(false)
  const launching = ref(false)

  // Track opened window references per instance for single-tab reuse (cleared on reset/account switch).
  const openWindows = new Map<number, Window>()
  let loadGeneration = 0

  const hasInstances = computed(() => instances.value.length > 0)

  const defaultInstance = computed<CloudBrowser.RuntimeInstance | null>(() => {
    if (instances.value.length === 0)
      return null
    return instances.value.find(i => i.isDefault) || instances.value[0]
  })

  function reset() {
    loadGeneration++
    instances.value = []
    statusMap.value = {}
    statusLoadingMap.value = {}
    loaded.value = false
    loading.value = false
    launching.value = false
    openWindows.clear()
  }

  async function refreshInstances(): Promise<CloudBrowser.RuntimeInstance[]> {
    const gen = ++loadGeneration
    loading.value = true
    try {
      const res = await listCloudBrowserRuntimeInstances()
      if (gen !== loadGeneration)
        return instances.value
      if (res.code === 0 && Array.isArray(res.data?.list)) {
        instances.value = res.data.list
        loaded.value = true
      }
      else {
        instances.value = []
      }
      return instances.value
    }
    catch {
      if (gen === loadGeneration)
        instances.value = []
      return []
    }
    finally {
      if (gen === loadGeneration)
        loading.value = false
    }
  }

  async function refreshStatus(id: number): Promise<CloudBrowser.RuntimeStatus | null> {
    const gen = loadGeneration
    statusLoadingMap.value = { ...statusLoadingMap.value, [id]: true }
    try {
      const res = await getCloudBrowserStatus(id)
      if (gen !== loadGeneration)
        return null
      if (res.code === 0 && res.data) {
        statusMap.value = { ...statusMap.value, [id]: res.data }
        const idx = instances.value.findIndex(i => i.id === id)
        if (idx >= 0 && typeof res.data.singleTabMode === 'boolean' && instances.value[idx].singleTabMode !== res.data.singleTabMode)
          instances.value[idx] = { ...instances.value[idx], singleTabMode: res.data.singleTabMode }
        return res.data
      }
      return null
    }
    catch {
      return null
    }
    finally {
      if (gen === loadGeneration)
        statusLoadingMap.value = { ...statusLoadingMap.value, [id]: false }
    }
  }

  async function refreshAllStatuses() {
    const ids = instances.value.map(i => i.id)
    await Promise.all(ids.map(id => refreshStatus(id)))
  }

  async function launch(targetUrl = '', instanceId?: number): Promise<CloudBrowserLaunchOutcome> {
    const targetInst = instanceId
      ? instances.value.find(i => i.id === instanceId)
      : defaultInstance.value
    if (!targetInst) {
      return { ok: false, message: 'No available cloud browser instance' }
    }

    const gen = loadGeneration
    const trimmedUrl = (targetUrl || '').trim()
    const existingWin = openWindows.get(targetInst.id)
    const hasOpenSingleTab = Boolean(
      targetInst.singleTabMode
      && trimmedUrl
      && existingWin
      && !existingWin.closed,
    )

    // Pre-open a blank tab synchronously inside the click gesture when not doing pure in-place single-tab reuse,
    // so browser popup blockers never block the redirect after the async ticket API call resolves.
    let placeholderWin: Window | null = null
    if (!hasOpenSingleTab) {
      placeholderWin = window.open('', '_blank')
      if (placeholderWin) {
        try {
          placeholderWin.opener = null
        }
        catch {
          // ignore cross-origin restrictions
        }
      }
    }

    launching.value = true
    try {
      const res = await launchCloudBrowser(targetInst.id, {
        targetUrl: trimmedUrl,
        mode: hasOpenSingleTab ? 'open' : 'ticket',
      })
      if (gen !== loadGeneration) {
        placeholderWin?.close()
        return { ok: false }
      }
      if (res.code !== 0 || !res.data) {
        placeholderWin?.close()
        return { ok: false, message: res.msg || 'Launch failed' }
      }

      const data = res.data
      if (typeof data.singleTabMode === 'boolean' && targetInst.singleTabMode !== data.singleTabMode) {
        const idx = instances.value.findIndex(i => i.id === targetInst.id)
        if (idx >= 0)
          instances.value[idx] = { ...instances.value[idx], singleTabMode: data.singleTabMode }
      }

      if (data.reused) {
        placeholderWin?.close()
        try {
          existingWin?.focus()
        }
        catch {
          // ignore focus restrictions
        }
        void refreshStatus(targetInst.id)
        return { ok: true, reused: true, state: data.state }
      }

      const launchUrl = (data.launchUrl || '').trim()
      if (!launchUrl) {
        placeholderWin?.close()
        return { ok: false, message: 'Missing launchUrl from server' }
      }

      if (placeholderWin && !placeholderWin.closed) {
        placeholderWin.location.replace(launchUrl)
        openWindows.set(targetInst.id, placeholderWin)
      }
      else {
        const fallbackWin = window.open(launchUrl, '_blank', 'noopener')
        if (fallbackWin)
          openWindows.set(targetInst.id, fallbackWin)
      }

      void refreshStatus(targetInst.id)
      return { ok: true, reused: false, state: data.state }
    }
    catch (err: any) {
      placeholderWin?.close()
      return { ok: false, message: err?.message || 'Launch failed' }
    }
    finally {
      if (gen === loadGeneration)
        launching.value = false
    }
  }

  async function sleep(id: number): Promise<{ ok: boolean; message?: string }> {
    try {
      const res = await sleepCloudBrowser(id)
      if (res.code !== 0)
        return { ok: false, message: res.msg }
      const win = openWindows.get(id)
      if (win && !win.closed) {
        try {
          win.close()
        }
        catch {
          // ignore
        }
      }
      openWindows.delete(id)
      await refreshStatus(id)
      return { ok: true }
    }
    catch (err: any) {
      return { ok: false, message: err?.message }
    }
  }

  async function keepAlive(id: number, minutes: number): Promise<{ ok: boolean; message?: string }> {
    try {
      const res = await keepAliveCloudBrowser(id, minutes)
      if (res.code !== 0)
        return { ok: false, message: res.msg }
      await refreshStatus(id)
      return { ok: true }
    }
    catch (err: any) {
      return { ok: false, message: err?.message }
    }
  }

  return {
    instances,
    statusMap,
    statusLoadingMap,
    loaded,
    loading,
    launching,
    hasInstances,
    defaultInstance,
    reset,
    refreshInstances,
    refreshStatus,
    refreshAllStatuses,
    launch,
    sleep,
    keepAlive,
  }
})
