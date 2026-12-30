export interface ServerCaps {
  root?: boolean
  termux?: boolean
  userland?: boolean
  termuxApi?: boolean
  adb?: boolean
  pkg?: boolean
  pkgManager?: string
  pkgInstall?: boolean
  ip?: string
  sshPort?: string
  engines?: Record<string, boolean>
  containerRuntime?: string
  tools?: Record<string, boolean>
  thermalZones?: number
  battery?: boolean
  chargeControl?: boolean
  cpus?: number
  home?: string
  updatePubPinned?: boolean
  runsvdirCount?: number
  [key: string]: unknown
}

export interface Metrics {
  cpuPercent: number
  memUsed: number
  memTotal: number
  diskUsed: number
  diskTotal: number
  tempC: number
  batteryPct: number
  batteryTemp: number
  charging: boolean
  load1: number
  netRx: number
  netTx: number
  uptime: number
  at: number
}

export interface Sample extends Metrics {
  ts: number
}

export interface Server {
  id: string
  name: string
  hostname: string
  os: string
  arch: string
  agentVersion: string
  caps: ServerCaps
  labels: Record<string, string>
  status: string
  drain: boolean
  lastSeen: number
  createdAt: number
  updatedAt: number
  online: boolean
  latest?: Sample
}

export interface EventItem {
  id: number
  ts: number
  actor: string
  action: string
  target: string
  detail: string
}

export interface EventsPage {
  events: EventItem[]
  page: {
    limit: number
    hasMore: boolean
    total: number
    nextBefore?: number
  }
}

export interface FSEntry {
  name: string
  path: string
  dir: boolean
  symlink: boolean
  size: number
  mode: string
  modTime: number
}

export interface FSList {
  path: string
  parent: string
  roots: string[]
  entries: FSEntry[]
}

export interface FSRead {
  path: string
  data: string
  size: number
  mode: string
  modTime: number
  binary: boolean
  truncated: boolean
}

export interface Proc {
  pid: number
  user: string
  command: string
  cpu: number
  rss: number
}

export interface ExecResult {
  output: string
  exitCode: number
  durationMs: number
}

export interface Me {
  authenticated: boolean
  version: string
  dataDir: string
  publicUrl: string
  agentsOnline: number
  role?: 'admin' | 'deployer' | 'viewer'
  username?: string
}

export interface Meta {
  version: string
  publicUrl: string
  totpRequired?: boolean
}

export interface Placement {
  projectId: string
  serverId: string
  port: number
  status: string
  desired: string
  pid: number
  restarts: number
  release: string
  lastError: string
  updatedAt: number
}

export interface PlacementView extends Placement {
  serverName: string
  online: boolean
  drained: boolean
}

export interface Deployment {
  id: string
  projectId: string
  serverId: string
  ref?: string
  commitSha: string
  status: string
  release: string
  startedAt: number
  finishedAt: number
  detail: string
}

export interface Project {
  id: string
  name: string
  slug: string
  repo: string
  branch: string
  gitAuthType?: 'https' | 'ssh' | ''
  gitAuthUsername?: string
  runtime: string
  buildCmd: string
  startCmd: string
  staticDir?: string
  healthPath: string
  hostname: string
  customHostname?: string
  owner?: string
  selector: string
  replicas: number
  pinnedServer: string
  sourceType: string
  sourceSize: number
  sourceUpdatedAt: number
  artifactUrl?: string
  artifactSha256?: string
  basicAuthUser?: string
  parentId?: string
  kind?: string
  stackOrder?: number
  createdAt: number
}

export interface PortForward {
  id: string
  projectId: string
  name: string
  protocol: 'tcp' | 'udp' | string
  publicPort: number
  targetPort: number
  enabled: boolean
  ipAllowlist?: string
  createdAt: number
}

export interface ProjectView extends Project {
  env?: Record<string, string>
  placements: PlacementView[]
  services?: ProjectView[]
  addons?: Addon[]
  latest?: Deployment
  url: string
  webhook?: boolean
  basicAuth?: boolean
  gitAuth?: boolean
}

export interface ExtraPort {
  port: number
  proto?: 'tcp' | 'udp' | 'both' | string
  label?: string
}

export interface EngineInfo {
  id: string
  name: string
  kind: string
  summary: string
  service: boolean
  category?: string
  subcategory?: string
  website?: string
  source?: string
  icon?: string
  version?: string
  runtime?: 'binary' | 'static' | 'container' | string
  coopCoep?: boolean
  containerImage?: string
  ingress: boolean
  requires?: string[]
  package: string
  binaries: string[]
  minRamMb: number
  platforms?: string[]
  embedded: boolean
  customInstall: boolean
  console: boolean
  noBackup: boolean
  replication: string
  defaultPort: number
}

export interface AddonPlacement {
  addonId: string
  serverId: string
  role: string
  status: string
  desired: string
  port: number
  pid: number
  restarts: number
  lagMs: number
  lastError: string
  updatedAt: number
  serverName: string
  online: boolean
  drained: boolean
}

export interface AddonRelay {
  addonId: string
  serverId: string
  port: number
  updatedAt: number
  serverName: string
  online: boolean
}

export interface AddonBinding {
  addonId: string
  projectId: string
  createdAt: number
}

export interface Backup {
  id: string
  addonId: string
  serverId: string
  kind: string
  status: string
  size: number
  checksum?: string
  encrypted?: boolean
  remoteStatus?: string
  remoteKey?: string
  remoteError?: string
  remoteAt?: number
  error?: string
  createdAt: number
  finishedAt: number
}

export interface RestoreDrill {
  id: string
  addonId: string
  backupId: string
  status: string
  detail?: string
  startedAt: number
  finishedAt: number
}

export interface BackupRemoteConfig {
  enabled: boolean
  target: string
  rclonePath: string
}

export interface BackupDrillConfig {
  enabled: boolean
  intervalHours: number
  lastRun: number
  lastStatus: string
  lastDetail: string
}

export interface UptimeStatus {
  projectId: string
  checkedAt: number
  ok: boolean
  statusCode: number
  error?: string
}

export interface ProjectSecret {
  name: string
  updatedAt: number
}

export interface FleetResult {
  serverId: string
  name?: string
  ok: boolean
  output?: string
  exitCode?: number
  error?: string
}

export interface Addon {
  id: string
  name: string
  slug: string
  engine: string
  kind: string
  ownerProjectId?: string
  pinnedServer: string
  port: number
  bridgePort?: number
  publicPort?: number
  publicProto?: 'tcp' | 'udp' | 'both' | string
  publicTargetPort?: number
  publicExposed?: boolean
  publicIpAllowlist?: string
  hostname?: string
  owner?: string
  epoch: number
  dataDir?: string
  sizeLimitMB: number
  replicationMode: string
  autoFailover: boolean
  failoverAfterSec: number
  maxLagMs: number
  leaseSec: number
  leaseUntil: number
  status: string
  lastError?: string
  createdAt: number
  updatedAt: number
  engineName: string
  embedded: boolean
  console: boolean
  noBackup: boolean
  service: boolean
  appId?: string
  version?: string
  category?: string
  subcategory?: string
  website?: string
  source?: string
  icon?: string
  extraPorts?: ExtraPort[]
  ingress: boolean
  tunnelGateActive?: boolean
  installed: boolean
  bridgeActive: boolean
  placements: AddonPlacement[]
  bindings: AddonBinding[]
  relays?: AddonRelay[]
  backups?: Backup[]
  env?: Record<string, string>
  url?: string
  s3Endpoint?: string
  publicEndpoint?: string
}

export interface AddonExposure {
  id: string
  addonId: string
  name: string
  kind: 'port' | 'tls' | string
  protocol?: string
  targetPort: number
  publicPort: number
  bindIp?: string
  bridgePort: number
  domain?: string
  alpn?: string
  tlsMode?: string
  ipAllowlist?: string
  enabled: boolean
  createdAt: number
  updatedAt: number
  endpoint?: string
  active: boolean
}

export interface ExposureInput {
  name?: string
  kind?: 'port' | 'tls' | string
  protocol?: string
  targetPort?: number
  publicPort?: number
  bindIp?: string
  domain?: string
  alpn?: string
  tlsMode?: string
  ipAllowlist?: string
  enabled?: boolean
}

export interface VerifyCheck {
  name: string
  status: 'ok' | 'warn' | 'fail' | 'skip' | string
  detail?: string
  durationMs?: number
}

export interface VerifyResult {
  ok: boolean
  target?: string
  checkedAt: number
  checks: VerifyCheck[]
}

export interface AddonConnection {
  env: Record<string, string>
  url: string
  user: string
  password: string
  database: string
  host: string
  port: number
  publicEndpoint?: string
  publicExposed?: boolean
  note: string
}

export interface AddonLog {
  ts: number
  line: string
}

export type ConfigFieldType = 'string' | 'text' | 'int' | 'bool' | 'select' | 'secret'

export interface ConfigFieldOption {
  value: string
  label?: string
}

export interface ConfigField {
  key: string
  label: string
  description?: string
  type: ConfigFieldType
  default?: string | number | boolean
  options?: ConfigFieldOption[]
  min?: number
  max?: number
  required?: boolean
  placeholder?: string
  envVar?: string
  advanced?: boolean
}

export interface ConfigFileDef {
  path: string
  label?: string
  description?: string
  template: string
  mode?: string
}

export interface RenderedConfigFile {
  path: string
  content: string
  mode?: string
  overridden?: boolean
}

export interface WorkloadConfig {
  options?: Record<string, unknown>
  env?: Record<string, string>
  files?: Record<string, string>
  command?: string
}

export interface WorkloadConfigPreview {
  command: string
  env?: Record<string, string>
  files?: RenderedConfigFile[]
}

export interface WorkloadConfigView {
  resourceType: 'addon' | 'service' | string
  resourceId: string
  engine: string
  engineName: string
  schema: ConfigField[]
  schemaFiles: ConfigFileDef[]
  config: WorkloadConfig
  effectiveOptions: Record<string, unknown>
  preview: WorkloadConfigPreview
  previewError?: string
  canApply: boolean
  online: boolean
  canOverrideCommand: boolean
}

export interface ServiceInput {
  name: string
  slug: string
  kind?: string
  artifactUrl?: string
  artifactSha256?: string
  buildCmd: string
  startCmd: string
  staticDir?: string
  healthPath: string
  env?: Record<string, string>
}

export interface DeployLog {
  ts: number
  line: string
}

export interface DeploymentDetail {
  deployment: Deployment
  logs: DeployLog[]
}

export interface AppLogs {
  slug: string
  path: string
  size: number
  truncated: boolean
  serverId: string
  logs: string
}

export interface Alert {
  id: number
  key: string
  kind: string
  severity: string
  status: string
  target: string
  message: string
  createdAt: number
  updatedAt: number
  resolvedAt: number
}

export interface AlertRules {
  tempC: number
  batteryPct: number
  diskPct: number
  offlineSec: number
}

export interface NotifyConfig {
  telegramToken?: string
  telegramChat: string
  webhookUrl?: string
  ntfyUrl?: string
  gotifyUrl: string
  gotifyToken?: string
  discordUrl?: string
  slackUrl?: string
  smtpHost: string
  smtpPort: number
  smtpUser: string
  smtpPass?: string
  emailFrom: string
  emailTo: string
  quietHours: boolean
  quietStart: number
  quietEnd: number
  maintenanceUntil: number
  hasTelegramToken?: boolean
  hasWebhookUrl?: boolean
  hasNtfyUrl?: boolean
  hasGotifyToken?: boolean
  hasDiscordUrl?: boolean
  hasSlackUrl?: boolean
  hasSmtpPass?: boolean
}

export interface DeployResult {
  deployments: { id: string; serverId: string; port: number; status: string; error?: string }[]
  skipped: string[]
}

export interface SetupInfo {
  serverUrl: string
  agentToken: string
  sshAvailable: boolean
}

export interface TunnelStatus {
  configured: boolean
  publicUrl: string
  tunnelId: string
  tunnelName: string
  serviceInstalled: boolean
  serviceStatus: string
  startType: string
  mode: string
  running: boolean
  pid?: number
  binary?: string
  logPath?: string
  error?: string
}

export interface ProvisionResult {
  ok: boolean
  output?: string
  error?: string
  jobId?: string
}

export interface User {
  id: string
  username: string
  role: 'admin' | 'deployer' | 'viewer'
  disabled: boolean
  createdAt: number
  updatedAt: number
}

export interface APIToken {
  id: string
  name: string
  role: 'admin' | 'deployer' | 'viewer'
  createdAt: number
  lastUsedAt: number
}

export interface Job {
  id: string
  kind: string
  target: string
  status: 'running' | 'succeeded' | 'failed'
  output: string
  error?: string
  createdAt: number
  updatedAt: number
}

export interface Task {
  id: string
  name: string
  serverId: string
  projectId?: string
  command: string
  cron: string
  timeoutSec: number
  enabled: boolean
  lastRun: number
  lastStatus: string
  lastExit: number
  lastError: string
  lastOutput?: string
  createdAt: number
  updatedAt: number
  nextRun: number
  serverName?: string
  projectName?: string
  available: boolean
}

export interface TaskLogs {
  taskId: string
  path: string
  size: number
  truncated: boolean
  logs: string
}

export interface AppSample {
  ts: number
  cpuPercent: number
  rss: number
}

export interface RequestLogItem {
  id: number
  projectId: string
  serverId: string
  ts: number
  method: string
  path: string
  status: number
  bytes: number
  durationMs: number
  host: string
  ip: string
}

export interface AppRelease {
  name: string
  path: string
  current: boolean
  modifiedAt: number
}

export interface WebhookInfo {
  configured: boolean
  githubUrl: string
  gitlabUrl: string
  secret?: string
}
