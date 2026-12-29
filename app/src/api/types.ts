// The shapes of what the field's computer sends. Those of the FMS's own messages keep the names Go gives them.

import type { FieldNotices } from './types-alerts';

export interface Alliance { id: string; name: string; short: string; color: string }
export interface Phase { id: string; name: string; duration: number; robots: string; start: number }
export interface GameOption { id: string; name: string }
export interface GameElement {
  id: string;
  name: string;
  type: 'counter' | 'boolean' | 'enum' | 'timer' | 'number';
  scope: 'alliance' | 'robot' | 'field';
  options?: GameOption[];
  edit: string[];
  phases: string[];
  phasePoints?: boolean;
  group: string;
  widget: string;
  order: number;
  hidden?: boolean;
  row?: string;
  column?: string;
  min?: number;
  max?: number;
  step?: number;
  unit?: string;
}
export interface Panel { id: string; name: string; alliances: string[]; groups: string[] }
export interface GameView {
  id: string;
  name: string;
  hash: string;
  allianceSize: number;
  alliances: Alliance[];
  stations: string[];
  phases: Phase[];
  scoreGrace: number;
  elements: GameElement[];
  foulTypes: { id: string; name: string; points: number }[];
  rules: { id: string; name: string; text: string; foul: string }[];
  cards: { id: string; name: string; color: string; secondBecomes: string; disqualifies: boolean }[];
  breakdown: { id: string; name: string }[];
  rankingPoints: { id: string; name: string }[];
  panels: Panel[];
}

export interface RawValue {
  counts?: Record<string, number>;
  bool?: boolean;
  option?: string;
  phase?: string;
  number?: number;
  seconds?: number;
  running?: boolean;
  since?: number;
}
export interface Foul { id: number; type: string; robot?: number; rule?: string }
export interface AllianceState {
  elements: Record<string, RawValue>;
  robots: Record<string, RawValue>[];
  fouls: Foul[];
  cards: Record<string, string>;
}
export interface AllianceScore {
  score: number;
  foulPoints: number;
  breakdown: { id: string; name: string; value: number }[];
  rp: Record<string, number>;
  rpTotal: number;
  state?: AllianceState;
}
export interface RealtimeScore {
  gameHash: string;
  seq: number;
  winner: string;
  field?: { state: Record<string, RawValue> };
  alliances: Record<string, AllianceScore>;
}
export interface ScoreChange {
  seq: number;
  alliance?: string;
  robot?: number;
  element: string;
  op: string;
  value?: unknown;
  bucket?: string;
  phase?: string;
  source?: { kind: string; name?: string };
}
export interface Clock { state: string; phaseIndex: number; matchTimeSec: number }

export interface MatchTime {
  MatchState: number;
  MatchTimeSec: number;
  PhaseIndex: number;
  PhaseId: string;
  TimeoutDurationSec: number;
  // Of a practice that does not end with the game's phases.
  RemainingSec?: number;
}
export interface StationTeam { Id: number; Nickname: string; YellowCard?: boolean; FtaNotes?: string }
export interface DsConn {
  DsLinked: boolean;
  RadioLinked: boolean;
  RioLinked: boolean;
  RobotLinked: boolean;
  BatteryVoltage: number;
  Enabled: boolean;
  WrongStation: string;
  DsRobotTripTimeMs: number;
  MissedPacketCount: number;
}
export interface Station {
  DsConn: DsConn | null;
  Ethernet: boolean;
  AStop: boolean;
  EStop: boolean;
  Bypass: boolean;
  Team: StationTeam | null;
  WifiStatus: { RadioLinked: boolean; MBits: number; SignalNoiseRatio: number; ConnectionQuality: number };
}
export interface StationCheck { Light: string; Items: { Name: string; Ok: boolean; Detail: string }[] }
export interface ArenaStatus {
  MatchId: number;
  AllianceStations: Record<string, Station>;
  MatchState: number;
  CanStartMatch: boolean;
  StartMatchConditions: string[] | null;
  StationChecks: Record<string, StationCheck> | null;
  AccessPointStatus: string;
  SwitchStatus: string;
  PlcIsHealthy: boolean;
  FieldEStop: boolean;
  DriverStationsInControl?: boolean;
}
export interface FmsMatch {
  Id: number;
  Type: number;
  LongName: string;
  ShortName: string;
  PlayoffRedAlliance: number;
  PlayoffBlueAlliance: number;
}
export interface MatchLoad {
  Match: FmsMatch;
  AllowSubstitution: boolean;
  IsReplay: boolean;
  Teams: Record<string, StationTeam | null>;
  PlayoffRedAllianceYellowCard: boolean;
  PlayoffBlueAllianceYellowCard: boolean;
}
export interface PanelStatus { Ready: boolean; NumPanels: number; NumPanelsReady: number }
export interface ScoringStatus {
  RefereeScoreReady: boolean;
  PositionStatuses: Record<string, PanelStatus>;
  LineReferees?: PanelStatus;
}
export interface DeviceFault { device: string; binding: string; reason: string; time: string }
export interface QueueEntry { Id: number; TeamId: number; Note: string; JoinedAt: string; Position: number }
export interface QueueMatch { Id: number; ShortName: string; Alliances: number[][]; OnField: boolean }
export interface QueueState { Entries: QueueEntry[] | null; MatchSize: number; Matches?: QueueMatch[] | null }
export interface PostedScore {
  match: FmsMatch;
  alliances: Record<string, { name: string; score: number; rpTotal: number; teams: number[] }>;
}

// The driver's practice. Not there before the Galaxia of 2026-12-29.
export interface PracticeRun {
  id: number;
  startedAt: string;
  driver: string;
  teams: Record<string, number>;
  part: string;
  partName: string;
  seconds: number;
  plannedSeconds: number;
  stopped: boolean;
  score: Record<string, number> | null;
  minBattery: number;
  linkLostSec: number;
  // Seconds since the start at which somebody saw the robot score.
  marks?: number[] | null;
  note?: string;
}
export interface PracticeState {
  active: boolean;
  teams: Record<string, number> | null;
  part: string;
  driver: string;
  freeMinutes: number;
  maxFreeMinutes?: number;
  parts: { id: string; name: string; seconds?: number }[];
  state: 'idle' | 'ready' | 'waiting' | 'countdown' | 'running' | 'over' | 'busy';
  phase?: string;
  remainingSec?: number;
  // The length of the whole run before it starts, and what is left of it then.
  runSec?: number;
  elapsedSec?: number;
  waitingFor?: string[] | null;
  // False in the field's normal mode and while the driver stations enable the robots: then this only runs a clock.
  robotsHeld: boolean;
  score?: Record<string, number> | null;
  drivers?: string[] | null;
  onField?: string;
  marks?: number[] | null;
  lastRun?: PracticeRun | null;
}

export interface LiveMessages {
  practice: PracticeState;
  game: GameView;
  matchTime: MatchTime;
  matchLoad: MatchLoad;
  arenaStatus: ArenaStatus;
  realtimeScore: RealtimeScore;
  scoringStatus: ScoringStatus;
  scorePosted: PostedScore;
  practiceQueue: QueueState;
  deviceFaults: DeviceFault[];
  audienceDisplayMode: string;
  allianceStationDisplayMode: string;
  eventStatus: { CycleTime: string; EarlyLateMessage: string };
  // Only to accounts that may let computers in, and that may read the robot.
  computers: { waiting: number };
  robot: Omit<RobotNow, 'console' | 'limits'>;
  notices: FieldNotices;
}

// Version 1 API.
export interface ApiMatch {
  id: number;
  type: string;
  shortName: string;
  longName: string;
  time: string;
  startedAt: string | null;
  status: string;
  teams: Record<string, number[]>;
  result: { winner: string; tiebreak: string; scores: Record<string, number> } | null;
}
export interface ApiTeam {
  id: number;
  name: string;
  nickname: string;
  city: string;
  stateProv: string;
  country: string;
  schoolName: string;
  rookieYear: number;
  robotName: string;
}

export interface FieldInfo {
  id: string;
  name: string;
  version?: string;
  event?: string;
  signInRequired?: boolean;
  hasAccounts: boolean;
  canSetUp: boolean;
  canRequest: boolean;
}
export interface Account {
  id: number;
  username: string;
  name: string;
  role: string;
  roleName: string;
  team: number;
  extra?: string[] | null;
  // What comes with the role and was taken away from this account. Not there before the Galaxia of 2026-12-28.
  withheld?: string[] | null;
  permissions: string[];
  // When the account stops by itself. Not there before the Galaxia of 2026-12-28.
  endsAt?: string | null;
  ended?: boolean;
  disabled?: boolean;
  pending?: boolean;
  createdAt?: string;
  lastSeenAt?: string;
}
export interface Role { id: string; name: string; description: string; permissions: string[] }
export interface Roles { roles: Role[]; permissions: { id: string; name: string }[] }

// What a person or a device of the field can reach. Not there before the Galaxia of 2026-12-28.
export interface AccessPerson extends Account { can?: string; rolePermissions?: string[] | null; devices?: string[] | null }
export interface AccessReach { thing: string; level: 'yes' | 'no' | 'asks' | 'open'; text: string; choice?: string; limit?: string }
export interface AccessDevice {
  mac: string;
  ip: string;
  name: string;
  kind: string;
  detail?: string;
  vendor?: string;
  port?: number;
  wireless?: boolean;
  online: boolean;
  person?: string;
  changed?: boolean;
  fixed?: string;
  needed?: string;
  reach: AccessReach[] | null;
  wifiOnly?: boolean;
  can?: string;
  endsAt?: string | null;
  // Who may open this computer. The computer keeps the others out itself, with a small program that is its guard.
  openedBy?: {
    from: string[] | null; why: string; setup: string; guarded: boolean; asking: boolean; key: string;
    tried?: { name: string; in: boolean; should: boolean }[] | null;
  } | null;
  keptOutBy?: string[] | null;
}
// An old choice is only kept where a device has it already.
export interface AccessChoice { value: string; name: string; closes?: boolean; old?: boolean }
export interface AccessThing { id: string; name: string; choices?: AccessChoice[] | null }
export interface Access {
  signInRequired: boolean;
  address?: string;
  columns: { id: string; name: string }[];
  people: AccessPerson[] | null;
  programs?: { id: number; name: string; role: string; roleName: string; lastUsedAt: string | null }[] | null;
  notes?: { text: string; link?: string }[] | null;
  devicesError?: string;
  network: {
    things: AccessThing[] | null;
    presets: { id: string; name: string; text?: string; things?: Record<string, string> | null; closes?: boolean }[] | null;
    devices: AccessDevice[] | null;
    // A guard keeps others out of its computer; a station is a driver station app that wants to change the field.
    asking?: { key: string; name: string; kind?: 'guard' | 'station'; code?: string; address?: string }[] | null;
    stations?: { key: string; name: string; nameNow?: string; here: boolean; address?: string; byAddress?: boolean }[] | null;
    problems?: string[] | null;
    simulated?: boolean;
    signInPage?: boolean;
  } | null;
}

export interface DeviceInfo {
  id: string;
  name: string;
  state: string;
  required: boolean;
  notes: string;
  online: boolean;
  lastSeen: string;
  manifest: {
    fw?: string;
    board?: string;
    channels: { id: string; dir: string; type: string; name?: string; safety?: boolean; unit?: string }[];
  } | null;
  status: { rssi?: number; ip?: string; up?: number; batt?: number; update?: string } | null;
  inputs: Record<string, { value: unknown }> | null;
  faults: DeviceFault[] | null;
  stopBound: boolean;
}

export type HealthLevel = 'good' | 'note' | 'warning' | 'problem';
export interface DeviceHealth { level: HealthLevel; items: { level: HealthLevel; code: string; text: string; fix?: string }[] }
export interface DeviceMotion { parts: number; lock: { reason: string; since: string; active: boolean } | null }
export interface DeviceSummary {
  id: string;
  name: string;
  place: string;
  state: string;
  online: boolean;
  required: boolean;
  board: string;
  lastSeen: string | null;
  health: DeviceHealth;
}
export interface DeviceChannel {
  id: string;
  name: string;
  dir: 'in' | 'out';
  type: string;
  unit: string;
  safety: boolean;
  moving: boolean;
  value: unknown;
  job: { job: string; text: string; answers: Record<string, unknown> | null; problems?: string[] | null } | null;
  check: { ok: boolean; time: string } | null;
  checking: '' | 'waiting' | 'half' | 'ok' | 'failed';
}
export interface DeviceDetail extends DeviceSummary { builtIn: boolean; notes: string; channels: DeviceChannel[] }
export interface DeviceList { devices: DeviceDetail[]; motion: DeviceMotion }

export interface ModeView {
  id: string;
  title: string;
  description: string;
  blocker?: string;
  driverStationsInControl?: boolean;
}
export interface FieldStep {
  id: string;
  title: string;
  detail: string;
  state: string;
  error?: string;
  manual?: string[];
}
export interface FieldAppState {
  fieldName: string;
  mode: string;
  modes: ModeView[];
  radio: { reachable: boolean; detail: string; linked: number };
  switch: { model: string; detail: string };
  change: { target: string; state: string; steps: FieldStep[] } | null;
  simulated: boolean;
}

export interface Automation {
  id: string;
  name: string;
  off: boolean;
  broken: boolean;
  running: boolean;
  step?: number;
  steps: number;
  count: number;
  lastTime?: string;
  lastText?: string;
  failed: boolean;
  when: string;
  conditions: string[] | null;
  does: string[] | null;
  moves: boolean;
}

// What the field does by itself, and how it stands.
export interface FieldControl {
  paused: boolean;
  broken?: string;
  loadError?: string;
  stop?: string;
  lock: DeviceMotion['lock'];
  outputsOff: boolean;
  movingParts: unknown[] | null;
  automations: Automation[] | null;
  checks: { id: string; name: string; ok: boolean; problem?: string; onlyWarn: boolean; ignored: boolean }[] | null;
  notices: { seq: number; time: string; text: string; warning: boolean }[] | null;
}

// The programming team's robot, as the field's computer reads it. Not there before the Galaxia of 2026-12-29.
export interface RobotCode { project?: string; version?: string; branch?: string; changed?: boolean; built?: string }
export interface RobotAlert { level: string; text: string; since?: string; at?: number }
export interface RobotLimit { id: string; name: string; topic: string; kind: string; value: number; now?: number | null; over: boolean }
export interface RobotValue {
  name: string; kind?: string; unit?: string; value?: unknown; age?: number;
  // In a recording there is no value now, but these.
  min?: number; max?: number; last?: unknown;
}
export interface RobotSeries { name: string; unit?: string; times: number[] | null; values: (number | boolean | null)[] | null }
export interface RobotMark { at: number; text: string; by?: string }
export interface Recording {
  id: string;
  team: number;
  started: string;
  seconds: number;
  goingOn: boolean;
  // Recorded because somebody asked for it, also while the robot was disabled.
  byHand?: boolean;
  modes: { mode: string; at: number }[] | null;
  end: string;
  title: string;
  note: string;
  result: '' | 'good' | 'bad';
  starred: boolean;
  code: RobotCode | null;
  batteryStart: number | null;
  batteryLow: number | null;
  alerts: RobotAlert[] | null;
  limits: { name: string; at: number; worst: number; seconds: number }[] | null;
  marks?: RobotMark[] | null;
}
export interface RobotNow {
  team: number;
  address: string;
  connected: boolean;
  problem: string;
  // Seconds since the robot last said anything, null if it never did.
  age?: number | null;
  enabled: boolean | null;
  mode: string;
  eStop: boolean;
  battery: number | null;
  batteryAge?: number | null;
  // Left alone while a match runs.
  resting?: boolean;
  code: RobotCode | null;
  alerts: RobotAlert[] | null;
  console: { time: string; text: string }[] | null;
  limits: RobotLimit[] | null;
  recording: Recording | null;
  holder?: { name: string; note: string; since: string } | null;
}

// Computers that want to reach the robot, and those that were let in. Not there before the Galaxia of 2026-12-29.
export interface WaitingComputer {
  key: string; name: string; address: string; code: string; wants: string[] | null; text: string; since: string;
  mayLetIn: boolean; why: string;
  // Another one that waits has the same name.
  sameName?: boolean; station?: boolean;
}
export interface RobotComputer {
  key: string; name: string; here: boolean; robot: boolean; address: string; robotAddress: string; list: string;
  until: string | null; station: boolean; state: string;
}
export interface RobotComputers { waiting: WaitingComputer[] | null; computers: RobotComputer[] | null; simulated: boolean }

// The field's devices while no match runs. Not there before the Galaxia of 2026-12-29.
export interface BenchTrigger { device: string; channel: string; off: boolean; text?: string }
export interface BenchSensor {
  device: string; channel: string; deviceName: string; name: string; type: string; unit?: string; safety?: boolean;
  online: boolean; value: unknown; since: string | null; count: number | null; lastOnSec: number | null;
}
export interface BenchOutput {
  device: string; channel: string; deviceName: string; name: string; type: string; online: boolean; shows: unknown;
  byHand: boolean; until: string | null; robot: boolean; robotAsks: string | number | boolean | null; problem: string;
  // Whether somebody said that no motor hangs on it. Until then the field keeps it off. Null where no motor can.
  nothingMoves?: boolean | null;
}
export interface Stopwatch {
  id: string; name: string; startText: string; stopText: string; longestSec: number; since: string | null; count: number;
  last: number | null; best: number | null; average: number | null; spread: number | null;
  runs: { at: string; seconds: number }[] | null; note: string;
}
export interface Bench {
  inMatch: boolean;
  stop: string;
  robot: { on: boolean; connected: boolean; address: string; problem: string; refused: { time: string; text: string }[] | null };
  sensors: BenchSensor[] | null;
  outputs: BenchOutput[] | null;
  stopwatches: Stopwatch[] | null;
  triggers: BenchTrigger[] | null;
}
