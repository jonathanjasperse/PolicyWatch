// Typed access to the Go backend. The generated bindings return Wails model
// classes; the UI works with the plain JSON shapes in types.ts.
import * as Go from '../wailsjs/go/main/App';
import { EventsOn } from '../wailsjs/runtime/runtime';
import type {
  Bootstrap, CommitteeSeat, Conversation, Feed, Filter, Follow, FollowItem, GenEvent, KeyCheck, LegislatorBill,
  LetterDraft, LetterRequest, Local, LookupState, MailMessage, ModelStatus, Official, Policy, PolicyDetail, Profile,
  RefreshState, RepsResult, Settings, SourceInfo, SourceProgress, Stats, Summary, Topic, Turn, UpdateState,
} from './types';

const g = Go as unknown as Record<string, (...args: unknown[]) => Promise<unknown>>;
const call = <T,>(name: string, ...args: unknown[]) => g[name](...args) as Promise<T>;

export const api = {
  bootstrap: () => call<Bootstrap>('GetBootstrap'),
  stats: () => call<Stats>('GetStats'),
  saveSettings: (s: Settings) => call<Settings>('SaveSettings', s),
  sources: () => call<{ sources: SourceInfo[]; lastRun: Record<string, SourceProgress> }>('GetSources'),

  list: (f: Filter) => call<Policy[] | null>('ListPolicies', f).then((r) => r ?? []),
  policy: (id: string) => call<PolicyDetail>('GetPolicy', id),
  star: (id: string, v: boolean) => call<void>('SetStarred', id, v),
  refresh: () => call<void>('Refresh'),
  cancelRefresh: () => call<void>('CancelRefresh'),

  modelStatus: () => call<ModelStatus>('ModelStatus'),
  loadModel: () => call<void>('LoadModel'),
  unloadModel: () => call<void>('UnloadModel'),
  chooseModel: () => call<string>('ChooseModelFile'),
  downloadModel: () => call<void>('DownloadModel'),
  cancelDownload: () => call<void>('CancelDownload'),

  summarize: (id: string) => call<Summary | null>('Summarize', id),
  stop: () => call<void>('StopGeneration'),
  newConversation: (policyId: string) => call<Conversation>('NewConversation', policyId),
  conversations: () => call<Conversation[] | null>('Conversations').then((r) => r ?? []),
  conversation: (id: string) => call<Conversation>('GetConversation', id),
  deleteConversation: (id: string) => call<void>('DeleteConversation', id),
  ask: (convId: string, q: string) => call<Turn>('Ask', convId, q),

  reps: () => call<RepsResult>('GetReps'),
  lookupReps: (address: string) => call<RepsResult>('LookupReps', address),
  letterTemplate: (r: LetterRequest) => call<LetterDraft>('LetterTemplate', r),
  draftLetter: (r: LetterRequest) => call<LetterDraft>('DraftLetter', r),
  sendEmail: (m: MailMessage) => call<void>('SendEmail', m),
  openMail: (m: MailMessage) => call<void>('OpenInMailApp', m),
  openURL: (u: string) => call<void>('OpenURL', u),
  copy: (s: string) => call<void>('CopyText', s),

  testFeed: (f: Feed) => call<Policy[]>('TestFeed', f),
  newFeedId: () => call<string>('NewFeedID'),
  testOpenStatesKey: (key: string) => call<KeyCheck>('TestOpenStatesKey', key),

  profile: (state: string, id: string) => call<Profile>('GetProfile', state, id),
  committees: (state: string, id: string, name: string) => call<CommitteeSeat[] | null>('GetCommittees', state, id, name).then((r) => r ?? []),
  stateLegislators: (state: string) => call<Official[] | null>('StateLegislators', state).then((r) => r ?? []),
  local: () => call<Local>('GetLocal'),
  topics: () => call<Topic[]>('TopicChoices'),
  setFollow: (f: Follow) => call<Follow>('SetFollow', f),
  following: (kind: string) => call<FollowItem[] | null>('ListFollowing', kind).then((r) => r ?? []),
  legislatorRecord: (state: string, id: string, maCode: string, name: string) =>
    call<LegislatorBill[] | null>('LegislatorRecord', state, id, maCode, name).then((r) => r ?? []),

  update: () => call<UpdateState>('GetUpdate'),
  checkUpdate: () => call<UpdateState>('CheckForUpdate'),
  skipUpdate: (version: string) => call<UpdateState>('SkipUpdate', version),
};

export const on = {
  model: (fn: (m: ModelStatus) => void) => EventsOn('model', fn),
  refresh: (fn: (r: RefreshState) => void) => EventsOn('refresh', fn),
  stats: (fn: (s: Stats) => void) => EventsOn('stats', fn),
  token: (fn: (e: GenEvent) => void) => EventsOn('gen:token', fn),
  prefill: (fn: (e: GenEvent) => void) => EventsOn('gen:prefill', fn),
  // a policy was read again, such as a bill's history after it was opened
  policy: (fn: (id: string) => void) => EventsOn('policy', fn),
  // bills a search names by number, looked up at their source
  lookup: (fn: (s: LookupState) => void) => EventsOn('lookup', fn),
  // what the app knows about newer versions of itself
  update: (fn: (s: UpdateState) => void) => EventsOn('update', fn),
};

export function errorText(e: unknown): string {
  if (typeof e === 'string') return e;
  if (e instanceof Error) return e.message;
  return String(e);
}
