// DTOs mirrored from internal/talos/types.go

export interface ClusterStatus {
  context: string;
  contexts: string[];
  endpoints?: string[];
  nodes?: string[];
  cluster?: string;
}

export interface NodeOverview {
  node: string;
  error?: string;
  hostname?: string;
  addresses?: string[];
  machineType?: string;
  talosVersion?: string;
  platform?: string;
  stage?: string;
  ready?: boolean;
  unmet?: string[];
  load1?: number;
  load5?: number;
  load15?: number;
  memTotal?: number;
  memUsed?: number;
  cpuCores?: number;
  uptimeSeconds?: number;
}

export interface Member {
  id: string;
  hostname?: string;
  addresses?: string[];
  machineType?: string;
  operatingSystem?: string;
}

export interface CPU {
  modelName?: string;
  mhz?: number;
  cores?: number;
}

export interface MemoryStats {
  total: number;
  available: number;
  used: number;
  cached?: number;
  swapTotal?: number;
  swapFree?: number;
}

export interface LoadAvg {
  load1: number;
  load5: number;
  load15: number;
}

export interface Mount {
  filesystem?: string;
  mountedOn?: string;
  size?: number;
  available?: number;
}

export interface Disk {
  deviceName?: string;
  model?: string;
  serial?: string;
  size?: number;
  type?: string;
  systemDisk?: boolean;
  readOnly?: boolean;
  busPath?: string;
}

export interface NetDevStats {
  name: string;
  rxBytes?: number;
  txBytes?: number;
  rxPackets?: number;
  txPackets?: number;
  rxErrors?: number;
  txErrors?: number;
}

export interface NodeDetail {
  node: string;
  error?: string;
  hostname?: string;
  talosVersion?: string;
  goVersion?: string;
  arch?: string;
  platform?: string;
  machineType?: string;
  stage?: string;
  ready?: boolean;
  unmet?: string[];
  secureBoot?: boolean | null;
  cpus?: CPU[];
  memory?: MemoryStats;
  load?: LoadAvg;
  mounts?: Mount[];
  disks?: Disk[];
  netDevs?: NetDevStats[];
  uptimeSeconds?: number;
}

export interface Service {
  id: string;
  state: string;
  healthy?: boolean | null;
  lastMessage?: string;
  lastChange?: string;
  events?: string[];
}

export interface NodeServices {
  node: string;
  error?: string;
  services?: Service[];
}

export interface Process {
  pid: number;
  state?: string;
  threads?: number;
  cpuTime?: number;
  virtualMemory?: number;
  residentMemory?: number;
  command?: string;
  args?: string;
}

export interface NodeProcesses {
  node: string;
  error?: string;
  processes?: Process[];
}

export interface Container {
  namespace?: string;
  id: string;
  name?: string;
  image?: string;
  podId?: string;
  status?: string;
  pid?: number;
}

export interface NodeContainers {
  node: string;
  error?: string;
  containers?: Container[];
}

export interface EtcdMember {
  id: string;
  hostname?: string;
  peerUrls?: string[];
  clientUrls?: string[];
  isLearner?: boolean;
}

export interface EtcdMembers {
  node: string;
  error?: string;
  members?: EtcdMember[];
}

export interface NodeEtcdStatus {
  node: string;
  error?: string;
  memberId?: string;
  leader?: string;
  isLeader?: boolean;
  isLearner?: boolean;
  dbSize?: number;
  dbSizeInUse?: number;
  raftIndex?: number;
  raftTerm?: number;
  raftAppliedIndex?: number;
  protocolVersion?: string;
  errors?: string[];
}

export interface EtcdAlarm {
  memberId: string;
  type: string;
}

export interface NodeEtcdAlarms {
  node: string;
  error?: string;
  alarms?: EtcdAlarm[];
}

export interface ApplyResult {
  node: string;
  error?: string;
  mode?: string;
  modeDetails?: string;
  warnings?: string[];
}

export interface LogLine {
  node: string;
  line: string;
}

export interface TalosEvent {
  node: string;
  type?: string;
  id?: string;
  actorId?: string;
  payload?: unknown;
  time?: number;
}

export interface FileInfo {
  name: string;
  relativeName?: string;
  size?: number;
  mode?: number;
  modified?: number;
  isDir?: boolean;
  link?: string;
  error?: string;
}

export interface AuditEntry {
  time: string;
  user?: string;
  action: string;
  node?: string;
  detail?: string;
  status: string;
}

export interface AuthState {
  authRequired: boolean;
  authenticated: boolean;
  csrf: string;
}
