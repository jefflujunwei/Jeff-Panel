import { post } from '@/utils/request'

export function getSelfAppList<T = Common.ListResponse<Panel.SelfApp[]>>() {
  return post<T>({
    url: '/panel/selfApp/getList',
    data: {},
  })
}

export function editSelfApp<T = Panel.SelfApp>(req: Partial<Panel.SelfApp>) {
  return post<T>({
    url: '/panel/selfApp/edit',
    data: req,
  })
}

export function deleteSelfApps<T = unknown>(ids: number[]) {
  return post<T>({
    url: '/panel/selfApp/deletes',
    data: { ids },
  })
}

export function saveSelfAppSort<T = unknown>(sortItems: Common.SortItemRequest[]) {
  return post<T>({
    url: '/panel/selfApp/saveSort',
    data: { sortItems },
  })
}

export function probeSelfApps<T = Common.ListResponse<Panel.SelfAppProbeItem[]>>(ids?: number[]) {
  return post<T>({
    url: '/panel/selfApp/probe',
    data: ids && ids.length > 0 ? { ids } : {},
  })
}
