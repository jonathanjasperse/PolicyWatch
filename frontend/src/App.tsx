import type { JSX } from 'react';
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState } from 'react';
import { getTheme, setTheme, type Theme } from './theme';
import { api, errorText, on } from './api';
import type { Bootstrap, Follow, ModelStatus, Official, Policy, RefreshState, RepsResult, Settings, Stats, Topic, UpdateState } from './types';
import { PixelMark } from './components/Art';
import {
  IconBookmark, IconChat, IconEye, IconFeed, IconMoon, IconPeople, IconRefresh, IconSun, IconSearch, IconSettings, IconSources,
} from './components/Icons';
import { ModelChip } from './components/ModelChip';
import { UpdateNote } from './components/UpdateNote';
import { DemandModal } from './components/DemandModal';
import { ProfileModal } from './components/ProfileModal';
import { FeedView } from './views/Feed';
import { FollowingView } from './views/Following';
import { ChatView } from './views/Chat';
import { RepsView } from './views/Reps';
import { SourcesView } from './views/Sources';
import { SettingsView } from './views/Settings';
import { Onboarding } from './views/Onboarding';
import { ErrorBoundary } from './components/ErrorBoundary';
import type { Settings as SettingsT } from './types';
import { ago, cls } from './util';
import { normalizeFollow, type Person } from './follow';

export type View = 'feed' | 'following' | 'saved' | 'chat' | 'reps' | 'sources' | 'settings';

interface DemandTarget { policy?: Policy | null; official?: Official | null }

interface AppCtx {
  boot: Bootstrap;
  settings: Settings;
  saveSettings: (s: Settings) => Promise<Settings>;
  model: ModelStatus;
  stats: Stats;
  refresh: RefreshState | null;
  reps: RepsResult | null;
  setReps: (r: RepsResult | null) => void;
  stateName: (code: string) => string;
  view: View;
  go: (v: View, opts?: { conversation?: string; policy?: string }) => void;
  chatTarget: string | null;
  focusPolicy: string | null;
  setFocusPolicy: (id: string | null) => void;
  demand: (t: DemandTarget) => void;
  toast: (msg: string) => void;
  search: string;
  follow: Follow;
  setFollow: (f: Follow) => Promise<Follow>;
  topics: Topic[]; // the topics offered to follow
  profile: (p: Person) => void; // open a state legislator's profile
  update: UpdateState; // newer versions of the app
  setUpdate: (u: UpdateState) => void;
}

const Ctx = createContext<AppCtx | null>(null);
export const useApp = () => {
  const c = useContext(Ctx);
  if (!c) throw new Error('no app context');
  return c;
};

const NAV: { id: View; label: string; icon: (p: { size?: number }) => JSX.Element }[] = [
  { id: 'feed', label: 'Policy feed', icon: IconFeed },
  { id: 'following', label: 'Following', icon: IconEye },
  { id: 'saved', label: 'Saved', icon: IconBookmark },
  { id: 'chat', label: 'Policy chat', icon: IconChat },
  { id: 'reps', label: 'Representatives', icon: IconPeople },
  { id: 'sources', label: 'Sources', icon: IconSources },
  { id: 'settings', label: 'Settings', icon: IconSettings },
];

const TITLES: Record<View, string> = {
  feed: 'Policy feed', following: 'Following', saved: 'Saved policies', chat: 'Policy chat', reps: 'Your representatives',
  sources: 'Sources', settings: 'Settings',
};

function normalize(s: SettingsT): SettingsT {
  return { ...s, feeds: (s.feeds ?? []).map((f) => ({ ...f, local: !!f.local })), sources: s.sources ?? {}, follow: normalizeFollow(s.follow), smtp: s.smtp ?? { host: '', port: 587, username: '', password: '', from: '', tls: false } };
}

export default function App() {
  const [boot, setBoot] = useState<Bootstrap | null>(null);
  const [fatal, setFatal] = useState('');
  const [settings, setSettings] = useState<Settings | null>(null);
  const [model, setModel] = useState<ModelStatus | null>(null);
  const [stats, setStats] = useState<Stats | null>(null);
  const [refresh, setRefresh] = useState<RefreshState | null>(null);
  const [reps, setReps] = useState<RepsResult | null>(null);
  const [view, setView] = useState<View>('feed');
  const [chatTarget, setChatTarget] = useState<string | null>(null);
  const [focusPolicy, setFocusPolicy] = useState<string | null>(null);
  const [demandTarget, setDemandTarget] = useState<DemandTarget | null>(null);
  const [toastMsg, setToastMsg] = useState('');
  const [search, setSearch] = useState('');
  const [theme, setThemeState] = useState<Theme>(getTheme());
  const flipTheme = () => { const t: Theme = theme === 'light' ? 'dark' : 'light'; setTheme(t); setThemeState(t); };
  const [topics, setTopics] = useState<Topic[]>([]);
  const [profileOf, setProfileOf] = useState<Person | null>(null);
  const [update, setUpdate] = useState<UpdateState | null>(null);
  const toastTimer = useRef<number | undefined>(undefined);

  useEffect(() => {
    api.bootstrap().then((b) => {
      if (b.error) { setFatal(b.error); return; }
      setBoot(b); setSettings(normalize(b.settings)); setModel(b.model); setStats(b.stats); setReps(b.reps ?? null);
      setUpdate((u) => u ?? b.update);
    }).catch((e) => setFatal(errorText(e)));
    api.topics().then((t) => setTopics(t ?? [])).catch(() => {});
    const offs = [
      on.model((m) => setModel(m)),
      on.stats((s) => setStats(s)),
      on.refresh((r) => {
        setRefresh(r);
        if (!r.running) api.stats().then(setStats).catch(() => {});
      }),
      on.update((u) => setUpdate(u)),
    ];
    return () => offs.forEach((f) => f && f());
  }, []);

  // keep "updated x min ago" fresh
  const [, tick] = useState(0);
  useEffect(() => { const t = window.setInterval(() => tick((x) => x + 1), 30000); return () => clearInterval(t); }, []);

  const toast = useCallback((msg: string) => {
    setToastMsg(msg);
    window.clearTimeout(toastTimer.current);
    toastTimer.current = window.setTimeout(() => setToastMsg(''), 3200);
  }, []);

  const saveSettings = useCallback(async (s: Settings) => {
    const saved = normalize(await api.saveSettings(s));
    setSettings(saved);
    api.stats().then(setStats).catch(() => {});
    return saved;
  }, []);

  const setFollow = useCallback(async (f: Follow) => {
    const saved = normalizeFollow(await api.setFollow(f));
    setSettings((s) => (s ? { ...s, follow: saved } : s));
    return saved;
  }, []);

  const stateName = useCallback((code: string) => boot?.states.find((s) => s.code === code)?.name ?? code, [boot]);

  const go = useCallback((v: View, opts?: { conversation?: string; policy?: string }) => {
    setView(v);
    if (opts?.conversation !== undefined) setChatTarget(opts.conversation);
    if (opts?.policy !== undefined) setFocusPolicy(opts.policy);
  }, []);

  const ctx = useMemo<AppCtx | null>(() => {
    if (!boot || !settings || !model || !stats) return null;
    return {
      boot, settings, saveSettings, model, stats, refresh, reps, setReps, stateName, view, go,
      chatTarget, focusPolicy, setFocusPolicy, demand: setDemandTarget, toast, search,
      follow: settings.follow, setFollow, topics, profile: setProfileOf,
      update: update ?? boot.update, setUpdate,
    };
  }, [boot, settings, saveSettings, model, stats, refresh, reps, stateName, view, go, chatTarget, focusPolicy, toast, search, setFollow, topics, update]);

  if (fatal) return <div className="empty"><div className="error-box">Policy Watch could not start: {fatal}</div></div>;
  if (!ctx) return <div className="empty" style={{ paddingTop: '40vh' }}><div className="row" style={{ justifyContent: 'center' }}><span className="spinner" /> Loading</div></div>;

  const searchable = view === 'feed' || view === 'saved' || view === 'following';
  const running = refresh?.running ?? stats!.refreshing;

  return (
    <Ctx.Provider value={ctx}>
      <div className="app">
        <aside className="sidebar">
          <div className="brand">
            <PixelMark size={30} />
            <div className="brand-name">Policy Watch<small>{settings!.state ? stateName(settings!.state) : ''} · federal</small></div>
          </div>
          <div className="side-section">
            <div className="side-label">Your state</div>
            <select className="select" value={settings!.state}
              onChange={(e) => saveSettings({ ...settings!, state: e.target.value }).catch((er) => toast(errorText(er)))}>
              {boot!.states.map((s) => <option key={s.code} value={s.code}>{s.name}</option>)}
            </select>
          </div>
          <div className="side-section">
            <div className="side-label">Workspace</div>
            <nav className="nav">
              {NAV.map((n) => (
                <button key={n.id} className={cls(view === n.id && 'active')} onClick={() => go(n.id)}>
                  <n.icon size={17} />
                  {n.label}
                  {n.id === 'feed' && <span className="count">{stats!.total}</span>}
                  {n.id === 'following' && followCount(settings!.follow) > 0 && <span className="count">{followCount(settings!.follow)}</span>}
                  {n.id === 'saved' && stats!.starred > 0 && <span className="count">{stats!.starred}</span>}
                </button>
              ))}
            </nav>
          </div>
          <div className="side-foot">
            <UpdateNote />
            <ModelChip />
            <div className="org"><strong>The Digital Commons Project</strong>Public records, read locally. v{boot!.version}</div>
          </div>
        </aside>

        <main className="main">
          <header className="topbar">
            <h1>{TITLES[view]}</h1>
            {searchable && (
              <div className="search">
                <IconSearch size={16} />
                <input className="input" placeholder="Search bills, laws and their text: privacy, H.4267, a sponsor…" value={search}
                  onChange={(e) => setSearch(e.target.value)} />
              </div>
            )}
            <div className="spacer" />
            <span className="updated">{running ? 'Checking sources…' : `Updated ${ago(stats!.lastRefresh)}`}</span>
            <button className="btn small" onClick={() => (running ? api.cancelRefresh() : api.refresh())} title="Check all sources now">
              {running ? <span className="spinner" /> : <IconRefresh size={15} />}
              {running ? 'Stop' : 'Refresh'}
            </button>
            <button className="btn small theme-toggle" role="switch" aria-checked={theme === 'light'} onClick={flipTheme}
              title={theme === 'light' ? 'Switch to dark mode' : 'Switch to light mode'}>
              {theme === 'light' ? <IconMoon size={15} /> : <IconSun size={15} />}
              {theme === 'light' ? 'Dark' : 'Light'}
            </button>
          </header>
          <div className="content">
            <ErrorBoundary resetKey={view}>
              {(view === 'feed' || view === 'saved') && <FeedView saved={view === 'saved'} />}
              {view === 'following' && <FollowingView />}
              {view === 'chat' && <ChatView />}
              {view === 'reps' && <RepsView />}
              {view === 'sources' && <SourcesView />}
              {view === 'settings' && <SettingsView />}
            </ErrorBoundary>
          </div>
        </main>
      </div>
      {profileOf && <ProfileModal who={profileOf} onClose={() => setProfileOf(null)} />}
      {demandTarget && <DemandModal target={demandTarget} onClose={() => setDemandTarget(null)} />}
      {!settings!.onboardingDone && <Onboarding />}
      {toastMsg && <div className="toast">{toastMsg}</div>}
    </Ctx.Provider>
  );
}

// How many legislators, topics and councils are followed.
function followCount(f: Follow) {
  return f.legislators.length + f.topics.length + (f.legistar ? 1 : 0);
}
