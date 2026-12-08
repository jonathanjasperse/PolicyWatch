// Plain JSON shapes of the Go types exchanged with the backend.

export type Level = 'federal' | 'state' | 'local';

export interface Summary {
  text: string;
  model: string;
  createdAt: string;
}

export interface Policy {
  id: string;
  source: string;
  sourceName: string;
  level: Level;
  state: string;
  states?: string[];
  kind: string;
  number: string;
  title: string;
  abstract: string;
  agency: string;
  status: string;
  published: string;
  updated: string;
  effectiveOn?: string;
  commentsClose?: string;
  url: string;
  textUrl?: string;
  topics?: string[];
  summary?: Summary | null;
  starred: boolean;
  fetchedAt: string;
  locality?: string; // the city, town or county of a local item, or the one a state bill is about
  hearingAt?: string; // when a hearing meets, local time
  docket?: string; // the docket number a Massachusetts bill was filed under
  match?: string; // on search results: the passage that matched, the word between  and 
  sponsors?: Sponsor[];
  actions?: Action[]; // oldest first
  votes?: Vote[]; // oldest first
}

export interface Sponsor {
  name: string;
  personId?: string; // Open States person id, or "ma:" and a Massachusetts member code
  primary: boolean;
}

export interface Action {
  date: string;
  org?: string;
  text: string;
}

export interface Voter {
  name: string;
  personId?: string;
  option: string; // yes, no, absent, not voting, ...
}

export interface Vote {
  date: string;
  org?: string;
  motion: string;
  result?: string;
  yes: number;
  no: number;
  other: number;
  voters?: Voter[];
}

export interface Filter {
  state: string;
  level: '' | Level;
  kinds: string[];
  query: string;
  starred: boolean;
  limit: number;
}

export interface StateInfo {
  code: string;
  name: string;
  legislature: string;
}

export interface Feed {
  id: string;
  label: string;
  url: string;
  state: string;
  kind: 'rss' | 'page';
  enabled: boolean;
  local: boolean; // news or agendas of a city, town or county
}

export interface FollowedLegislator {
  id: string; // Open States person id
  name: string;
  state: string;
  chamber: string;
  district: string;
  party: string;
  maCode?: string;
  sponsored: boolean;
  cosponsored: boolean;
  votes: boolean;
}

export interface Follow {
  legislators: FollowedLegislator[];
  topics: string[];
  legistar: string; // the city or county council followed in Legistar
  locality: string;
}

export interface SMTP {
  host: string;
  port: number;
  username: string;
  password: string;
  from: string;
  tls: boolean;
}

export interface Settings {
  state: string;
  name: string;
  email: string;
  address: string;
  district: string;
  openStatesKey: string;
  modelPath: string;
  threads: number;
  decodeThreads: number;
  contextSize: number;
  temperature: number;
  autoSummarize: boolean;
  sources: Record<string, boolean>;
  feeds: Feed[];
  smtp: SMTP;
  follow: Follow;
  place?: string; // the city or town of the address, from the last lookup
  onboardingDone: boolean;
  updateCheck: boolean; // ask GitHub once a day whether a newer version is out
  updateBetas: boolean; // also tell of betas when running a full release
  updateSkipped?: string; // the version the user said "Not now" to
}

// A newer version the user can install.
export interface UpdateRelease {
  version: string; // "1.0.0-beta.2"
  label: string; // "1.0.0 beta 2"
  prerelease: boolean;
  published?: string;
  page: string; // the release's page, with what's new
  download: string; // the installer for this computer
  file: string;
  size: number;
}

export interface UpdateState {
  current: string;
  enabled: boolean;
  checking: boolean;
  checkedAt?: string;
  available?: UpdateRelease | null;
  skipped?: boolean; // the user said "Not now" to available
  error?: string;
}

export interface KeyCheck {
  status: 'ok' | 'rejected' | 'unreachable';
  message: string;
}

export interface SourceInfo {
  id: string;
  name: string;
  level: Level;
  description: string;
  homepage: string;
  needsKey: boolean;
  available: boolean;
}

export interface SourceProgress {
  source: string;
  name: string;
  status: 'running' | 'done' | 'error' | 'skipped';
  count: number;
  new: number;
  error?: string;
  tookMs: number;
}

export interface DownloadProgress {
  done: number;
  total: number;
  rate: number;
  phase: 'downloading' | 'verifying';
}

export interface ModelStatus {
  state: 'missing' | 'found' | 'loading' | 'ready' | 'downloading' | 'error';
  name: string;
  path: string;
  sizeBytes: number;
  memoryBytes: number;
  threads: number;
  decodeThreads: number;
  loadMs: number;
  loadProgress: number;
  describe: string;
  error?: string;
  download?: DownloadProgress | null;
  lastPrefillTps: number;
  lastGenTps: number;
  busy: '' | 'summary' | 'chat' | 'letter';
  busyKey: string;
}

export interface Stats {
  total: number;
  federal: number;
  state: number;
  starred: number;
  refreshing: boolean;
  lastRefresh: string;
}

export interface Districts {
  matched: string;
  state: string;
  congressional: string;
  congress?: number; // the Congress whose district lines `congressional` is on, e.g. 119
  upper: string;
  upperName: string;
  upperLines?: number; // the election year whose district lines `upper` is on, e.g. 2024
  lower: string;
  lowerName: string;
  lowerLines?: number;
  place?: string; // "Newton city"
  county?: string; // "Middlesex County"
  lat: number;
  lon: number;
}

export interface Official {
  id: string;
  name: string;
  office: string;
  level: Level;
  chamber: string;
  district: string;
  party: string;
  email: string;
  phone: string;
  address: string;
  contactForm: string;
  website: string;
  photo: string;
  state?: string; // for state legislators
  maCode?: string; // Massachusetts member code
}

export interface Office {
  name: string;
  address?: string;
  phone?: string;
  fax?: string;
}

export interface LinkRef {
  label: string;
  url: string;
}

export interface Profile extends Official {
  biography?: string;
  offices: Office[];
  social: LinkRef[];
  links: string[] | null;
  leadership?: string;
  room?: string;
  notes: string[];
}

export interface CommitteeSeat {
  committee: string;
  chamber: string; // upper, lower or legislature (joint)
  role: string;
  url?: string;
}

export interface CouncilMember {
  name: string;
  title: string;
  body: string;
  email?: string;
  until?: string;
}

export interface Local {
  place: string;
  placeKind?: string;
  county: string;
  state: string;
  placeUrl?: string;
  countyUrl?: string;
  legistar?: string;
  suggested?: string;
  council: CouncilMember[] | null;
  notes: string[] | null;
}

export interface Topic {
  name: string;
  words: string[];
}

export type FollowKind = 'legislators' | 'topics' | 'bills' | 'local';

export interface FollowItem {
  policy: Policy;
  reasons: string[];
  kinds: FollowKind[];
}

export interface PersonVote {
  date: string;
  org: string;
  motion: string;
  option: string;
  result: string;
}

export interface LegislatorBill {
  policy: Policy;
  role?: 'sponsor' | 'co-sponsor';
  votes: PersonVote[];
}

export interface RepsResult {
  districts?: Districts | null;
  officials: Official[];
  notes: string[];
  at: string;
}

export interface Bootstrap {
  version: string;
  platform: string;
  dataDir: string;
  settings: Settings;
  states: StateInfo[];
  sources: SourceInfo[];
  lastRun: Record<string, SourceProgress>;
  model: ModelStatus;
  stats: Stats;
  reps?: RepsResult | null;
  smtpReady: boolean;
  update: UpdateState;
  error?: string;
}

export interface GenStats {
  promptTokens: number;
  cachedTokens: number;
  generatedTokens: number;
  prefillTime: number;
  genTime: number;
  prefillTps: number;
  genTps: number;
  stopReason: string;
}

export interface SourceRef {
  n: number;
  id: string;
  title: string;
  number: string;
  kind: string;
}

export interface Turn {
  role: 'user' | 'assistant';
  content: string;
  sources?: SourceRef[];
  stats?: GenStats | null;
  at: string;
}

export interface Conversation {
  id: string;
  policyId?: string;
  title: string;
  state: string;
  turns: Turn[] | null;
  created: string;
  updated: string;
}

export interface PolicyDetail {
  policy: Policy;
  stateName: string;
  hasText: boolean;
}

// A search that names bills by number the app does not have: they are
// looked up at their source.
export interface LookupState {
  query: string;
  looking?: string[]; // "H.R. 1234"
  done: boolean;
  found?: string[];
  missing?: string[]; // numbers the source does not have
  error?: string;
}

export interface RefreshState {
  running: boolean;
  progress: SourceProgress[] | null;
  at: string;
  new: number;
}

export interface GenEvent {
  kind: 'summary' | 'chat' | 'letter';
  key: string;
  text?: string;
  done?: number;
  total?: number;
}

export interface LetterRequest {
  policyId: string;
  stance: 'support' | 'oppose' | 'amend' | 'concerned';
  points: string;
  recipientName: string;
  recipientOffice: string;
  senderName: string;
  senderAddress: string;
}

export interface LetterDraft {
  subject: string;
  body: string;
}

export interface MailMessage {
  to: string[];
  cc: string[];
  subject: string;
  body: string;
}

export const KIND_LABELS: Record<string, string> = {
  bill: 'Bill',
  law: 'Law',
  rule: 'Final rule',
  proposed_rule: 'Proposed rule',
  executive_order: 'Executive action',
  notice: 'Notice',
  press: 'Announcement',
  hearing: 'Hearing',
};

export const KIND_ORDER = ['bill', 'law', 'hearing', 'rule', 'proposed_rule', 'executive_order', 'notice', 'press'];
