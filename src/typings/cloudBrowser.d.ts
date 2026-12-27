declare namespace CloudBrowser {
  export interface AdminInstance {
    id: number
    name: string
    regionTag: string
    publicUrl: string
    internalUrl: string
    secretPrefix: string
    secretSuffix: string
    secretMasked: string
    hasSecret: boolean
    enabled: boolean
    isDefault: boolean
    allowUserUse: boolean
    sortOrder: number
    insecureSkipVerify: boolean
    allowLoopback: boolean
    lastDriver: string
    lastVersion: string
    singleTabMode: boolean
  }

  export interface SaveInstanceRequest {
    name: string
    regionTag: string
    publicUrl: string
    internalUrl: string
    apiSecret?: string
    enabled: boolean
    isDefault: boolean
    allowUserUse: boolean
    sortOrder?: number
    insecureSkipVerify: boolean
    allowLoopback: boolean
  }

  export interface TestDraftRequest {
    publicUrl: string
    internalUrl: string
    apiSecret: string
    insecureSkipVerify: boolean
    allowLoopback: boolean
  }

  export interface TestResult {
    ok: boolean
    version: string
    brandName?: string
    driver: string
    poolEnabled: boolean
    state: string
    singleTabMode: boolean
    defaultUiMode?: string
    latencyMs: number
    capabilities?: string[]
  }

  export interface RuntimeInstance {
    id: number
    name: string
    regionTag: string
    publicUrl: string
    isDefault: boolean
    singleTabMode: boolean
    lastDriver: string
    lastVersion: string
  }

  export interface RuntimeStatus {
    instanceId: number
    state: 'SLEEPING' | 'WAKING' | 'READY' | 'DRAINING' | 'ERROR' | string
    activeWs: number
    lastActiveAt: number
    idleTimeoutSec: number
    disconnectGraceSec: number
    sleepInSec: number | null
    keepAliveUntil: number | null
    lastError: string
    singleTabMode: boolean
  }

  export interface LaunchResponse {
    reused: boolean
    launchUrl?: string
    state: string
    expiresIn?: number
    singleTabMode: boolean
    uiMode?: string
  }
}
