import { del, get, post, put } from '@/utils/request'

// ---- Admin Management APIs (/api/system/chrome/*) ----

export function listCloudBrowserAdminInstances() {
  return get<Common.ListResponse<CloudBrowser.AdminInstance[]>>({
    url: '/system/chrome/instances',
  })
}

export function createCloudBrowserInstance(data: CloudBrowser.SaveInstanceRequest) {
  return post<CloudBrowser.AdminInstance>({
    url: '/system/chrome/instances',
    data,
  })
}

export function updateCloudBrowserInstance(id: number, data: CloudBrowser.SaveInstanceRequest) {
  return put<CloudBrowser.AdminInstance>({
    url: `/system/chrome/instances/${id}`,
    data,
  })
}

export function deleteCloudBrowserInstance(id: number) {
  return del<unknown>({
    url: `/system/chrome/instances/${id}`,
  })
}

export function sortCloudBrowserInstances(items: Array<{ id: number; sortOrder: number }>) {
  return post<unknown>({
    url: '/system/chrome/instances/sort',
    data: { items },
  })
}

export function testCloudBrowserDraft(data: CloudBrowser.TestDraftRequest) {
  return post<CloudBrowser.TestResult>({
    url: '/system/chrome/test-draft',
    data,
  })
}

export function testCloudBrowserInstance(id: number) {
  return post<CloudBrowser.TestResult>({
    url: `/system/chrome/instances/${id}/test`,
    data: {},
  })
}

export function revealCloudBrowserSecret(id: number) {
  return post<{ apiSecret: string }>({
    url: `/system/chrome/instances/${id}/reveal`,
    data: {},
  })
}

// ---- Runtime Logged-in APIs (/api/chrome/*) ----

export function listCloudBrowserRuntimeInstances() {
  return get<Common.ListResponse<CloudBrowser.RuntimeInstance[]>>({
    url: '/chrome/instances',
  })
}

export function getCloudBrowserStatus(id: number) {
  return get<CloudBrowser.RuntimeStatus>({
    url: `/chrome/instances/${id}/status`,
  })
}

export function launchCloudBrowser(id: number, data: { targetUrl?: string; mode?: 'ticket' | 'open'; keepAliveMin?: number }) {
  return post<CloudBrowser.LaunchResponse>({
    url: `/chrome/instances/${id}/launch`,
    data,
  })
}

export function sleepCloudBrowser(id: number) {
  return post<{ state: string }>({
    url: `/chrome/instances/${id}/sleep`,
    data: {},
  })
}

export function keepAliveCloudBrowser(id: number, minutes: number) {
  return post<{ keepAliveUntil: number | null }>({
    url: `/chrome/instances/${id}/keepalive`,
    data: { minutes },
  })
}
