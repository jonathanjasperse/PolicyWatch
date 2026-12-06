import { useEffect, useState } from 'react';
import { useApp } from '../App';
import { api, errorText } from '../api';
import type { Feed, KeyCheck, Policy, SourceInfo, SourceProgress } from '../types';
import { IconExternal, IconPlus, IconTrash } from '../components/Icons';
import { cls, shortDate } from '../util';

export function SourcesView() {
  const { settings, saveSettings, stateName, refresh, toast, boot } = useApp();
  const [info, setInfo] = useState<SourceInfo[]>([]);
  const [lastRun, setLastRun] = useState<Record<string, SourceProgress>>({});
  const [draft, setDraft] = useState<Feed>({ id: '', label: '', url: '', state: settings.state, kind: 'rss', enabled: true, local: false });
  const [preview, setPreview] = useState<Policy[] | null>(null);
  const [testing, setTesting] = useState(false);
  const [err, setErr] = useState('');

  useEffect(() => {
    api.sources().then((r) => { setInfo(r.sources); setLastRun(r.lastRun ?? {}); });
  }, [settings.state, refresh?.running]);

  const progressFor = (id: string) => refresh?.progress?.find((p) => p.source === id) ?? lastRun[id];

  const toggle = (id: string, v: boolean) => saveSettings({ ...settings, sources: { ...settings.sources, [id]: v } }).catch((e) => toast(errorText(e)));

  const test = async () => {
    setErr(''); setPreview(null); setTesting(true);
    try { setPreview(await api.testFeed(draft)); } catch (e) { setErr(errorText(e)); } finally { setTesting(false); }
  };
  const add = async () => {
    const id = await api.newFeedId();
    await saveSettings({ ...settings, feeds: [...settings.feeds, { ...draft, id, label: draft.label || new URL(draft.url).host }] });
    setDraft({ id: '', label: '', url: '', state: settings.state, kind: 'rss', enabled: true, local: false });
    setPreview(null);
    toast('Source added; checking it now');
  };
  const removeFeed = (id: string) => saveSettings({ ...settings, feeds: settings.feeds.filter((f) => f.id !== id) });
  const toggleFeed = (id: string, v: boolean) => saveSettings({ ...settings, feeds: settings.feeds.map((f) => (f.id === id ? { ...f, enabled: v } : f)) });
  const setLocal = (id: string, v: boolean) => saveSettings({ ...settings, feeds: settings.feeds.map((f) => (f.id === id ? { ...f, local: v } : f)) });
  const levelTag = (level: string) => (level === 'state' ? st : level === 'local' ? 'Local' : 'Federal');

  const st = stateName(settings.state);

  return (
    <div className="page">
      <div className="page-inner">
        <div className="page-hero">
          <div>
            <h2>Sources</h2>
            <p>Policy Watch reads official public sources directly, at a polite pace, honoring each site's robots.txt. Nothing is sent anywhere except the requests to these sites.</p>
          </div>
        </div>

        <div className="panel">
          <div className="panel-head"><h3>Built-in sources</h3><span className="muted" style={{ fontSize: 12.5 }}>for {st} and the federal government</span></div>
          {info.map((s) => {
            const pr = progressFor(s.id);
            const enabled = settings.sources[s.id] !== false;
            return (
              <div key={s.id} className="src-row">
                <div>
                  <h4>{s.name} <span className={cls('tag', s.level === 'state' && 'state', s.level === 'local' && 'local')}>{levelTag(s.level)}</span></h4>
                  <p>{s.description}</p>
                  {s.id === 'openstates' && s.available && <OpenStatesKey />}
                  <div className="run">
                    {!s.available ? 'Not available for this state yet.' : pr ? (
                      pr.status === 'running' ? 'Reading now…' : pr.status === 'done' ? `${pr.count} items, ${pr.new} new · ${(pr.tookMs / 1000).toFixed(1)} s` : pr.status === 'skipped' ? `Skipped: ${pr.error}` : `Last check failed: ${pr.error}`
                    ) : 'Not checked yet this session.'}
                    {s.homepage && <> · <a href="#" onClick={(e) => { e.preventDefault(); api.openURL(s.homepage); }}>{s.homepage.replace(/^https?:\/\//, '').replace(/\/$/, '')}</a></>}
                  </div>
                </div>
                <label className="toggle" title={enabled ? 'On' : 'Off'}>
                  <input type="checkbox" checked={enabled && s.available} disabled={!s.available} onChange={(e) => toggle(s.id, e.target.checked)} />
                  <span />
                </label>
              </div>
            );
          })}
        </div>

        <div className="panel">
          <div className="panel-head"><h3>Your sources</h3><span className="muted" style={{ fontSize: 12.5 }}>RSS or Atom feeds, or a page to watch for new links</span></div>
          {(settings.feeds ?? []).length === 0 && <div className="src-row"><p className="muted">Add a city council agenda feed, a state agency newsroom, or your governor's press page.</p></div>}
          {(settings.feeds ?? []).map((f) => {
            const pr = progressFor('feed:' + f.id);
            return (
              <div key={f.id} className="src-row">
                <div>
                  <h4>{f.label} <span className="tag">{f.kind === 'rss' ? 'Feed' : 'Page'}</span> <span className={cls('tag', f.state !== 'US' && 'state')}>{f.state === 'US' ? 'Federal' : stateName(f.state)}</span>{f.local && <span className="tag local">Local</span>}</h4>
                  <p className="mono" style={{ fontSize: 11.5 }}>{f.url}</p>
                  <div className="run">{pr ? (pr.status === 'done' ? `${pr.count} items, ${pr.new} new` : pr.status === 'running' ? 'Reading now…' : `Failed: ${pr.error}`) : 'Not checked yet this session.'}</div>
                  {f.state !== 'US' && (
                    <label className="check-line"><input type="checkbox" checked={f.local} onChange={(e) => setLocal(f.id, e.target.checked)} /> City, town or county news (shown under Following → Local)</label>
                  )}
                </div>
                <div className="row">
                  <button className="btn small ghost icon" title="Remove" onClick={() => removeFeed(f.id)}><IconTrash size={14} /></button>
                  <label className="toggle"><input type="checkbox" checked={f.enabled} onChange={(e) => toggleFeed(f.id, e.target.checked)} /><span /></label>
                </div>
              </div>
            );
          })}
          <div className="panel-body" style={{ borderTop: '1px solid var(--line)' }}>
            <div className="grid3">
              <div className="field" style={{ gridColumn: 'span 2' }}>
                <label>Address</label>
                <input className="input" placeholder="https://…" value={draft.url} onChange={(e) => setDraft({ ...draft, url: e.target.value })} />
              </div>
              <div className="field">
                <label>Name</label>
                <input className="input" placeholder="e.g. Governor's newsroom" value={draft.label} onChange={(e) => setDraft({ ...draft, label: e.target.value })} />
              </div>
              <div className="field">
                <label>Type</label>
                <select className="select" value={draft.kind} onChange={(e) => setDraft({ ...draft, kind: e.target.value as Feed['kind'] })}>
                  <option value="rss">RSS or Atom feed</option>
                  <option value="page">Web page (watch for new links)</option>
                </select>
              </div>
              <div className="field">
                <label>Covers</label>
                <select className="select" value={draft.state} onChange={(e) => setDraft({ ...draft, state: e.target.value })}>
                  <option value="US">Federal</option>
                  {boot.states.map((s) => <option key={s.code} value={s.code}>{s.name}</option>)}
                </select>
              </div>
              <div className="field" style={{ justifyContent: 'flex-end' }}>
                <label className="check-line">
                  <input type="checkbox" checked={draft.local} disabled={draft.state === 'US'} onChange={(e) => setDraft({ ...draft, local: e.target.checked })} />
                  City, town or county news
                </label>
                <div className="row">
                  <button className="btn" onClick={test} disabled={!draft.url || testing}>{testing ? <span className="spinner" /> : null} Test</button>
                  <button className="btn primary" onClick={add} disabled={!preview?.length}><IconPlus size={15} /> Add source</button>
                </div>
              </div>
            </div>
            {err && <div className="error-box">{err}</div>}
            {preview && (
              <div className="note-box" style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                <span className="mono muted" style={{ fontSize: 11 }}>Found {preview.length}+ items, for example:</span>
                {preview.map((p) => <div key={p.id} style={{ fontSize: 13 }}>{p.title} <span className="muted mono" style={{ fontSize: 11 }}>{shortDate(p.published)}</span></div>)}
              </div>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}

const SIGNUP_URL = 'https://open.pluralpolicy.com/accounts/signup/';
const PROFILE_URL = 'https://open.pluralpolicy.com/accounts/profile/';

// Guided setup for the optional Open States key. Only state bills need it;
// state legislators come from Open States' public files without one.
function OpenStatesKey() {
  const { settings, saveSettings, toast } = useApp();
  const saved = (settings.openStatesKey ?? '').trim();
  const [editing, setEditing] = useState(!saved);
  const [key, setKey] = useState('');
  const [checking, setChecking] = useState(false);
  const [result, setResult] = useState<KeyCheck | null>(null);

  const save = async (k: string) => {
    await saveSettings({ ...settings, openStatesKey: k });
    setEditing(false);
    setKey('');
  };
  const check = async (k: string, andSave: boolean) => {
    setChecking(true);
    setResult(null);
    try {
      const r = await api.testOpenStatesKey(k);
      if (r.status === 'ok' && andSave) {
        await save(k.trim());
        setResult({ status: 'ok', message: 'The key works. State bills are loading now.' });
      } else {
        setResult(r);
      }
    } catch (e) {
      setResult({ status: 'unreachable', message: errorText(e) });
    } finally {
      setChecking(false);
    }
  };
  const remove = () => saveSettings({ ...settings, openStatesKey: '' })
    .then(() => { setEditing(true); setResult(null); toast('Open States key removed'); })
    .catch((e) => toast(errorText(e)));
  const saveAnyway = () => save(key.trim())
    .then(() => setResult({ status: 'ok', message: 'Key saved without checking. State bills will load on the next check.' }))
    .catch((e) => toast(errorText(e)));

  if (!editing) {
    return (
      <div className="key-setup">
        <div className="row wrap" style={{ gap: 8 }}>
          <span className="key-saved mono">Key saved, ending in {saved.slice(-4)}</span>
          <button className="btn small" onClick={() => check(saved, false)} disabled={checking}>{checking && <span className="spinner" />} Test key</button>
          <button className="btn small ghost" onClick={() => { setEditing(true); setResult(null); }}>Change key</button>
          <button className="btn small ghost" onClick={remove}>Remove key</button>
        </div>
        {result && <KeyResult r={result} />}
      </div>
    );
  }

  return (
    <div className="key-setup">
      <p>State bills come from Open States, a nonprofit project that asks for a free key. Getting one takes about three minutes. Everything else, including your state legislators, works without it.</p>
      <ol className="key-steps">
        <li>
          <span>Create a free account and confirm your email address.</span>
          <button className="btn small ghost" onClick={() => api.openURL(SIGNUP_URL)}><IconExternal size={14} /> Open sign-up page</button>
        </li>
        <li>
          <span>Sign in and open your profile page. Copy the API key shown there.</span>
          <button className="btn small ghost" onClick={() => api.openURL(PROFILE_URL)}><IconExternal size={14} /> Open profile page</button>
        </li>
        <li><span>Paste the key here, then choose Test and save.</span></li>
      </ol>
      <div className="row" style={{ gap: 8 }}>
        <input className="input" type="password" placeholder="Paste your Open States API key" aria-label="Open States API key" value={key}
          onChange={(e) => { setKey(e.target.value); setResult(null); }}
          onKeyDown={(e) => { if (e.key === 'Enter' && key.trim() && !checking) check(key, true); }} />
        <button className="btn primary" onClick={() => check(key, true)} disabled={!key.trim() || checking}>{checking && <span className="spinner" />} Test and save</button>
        {saved && <button className="btn ghost" onClick={() => { setEditing(false); setKey(''); setResult(null); }}>Cancel</button>}
      </div>
      {result && <KeyResult r={result} onSaveAnyway={result.status === 'unreachable' && key.trim() ? saveAnyway : undefined} />}
    </div>
  );
}

function KeyResult({ r, onSaveAnyway }: { r: KeyCheck; onSaveAnyway?: () => void }) {
  return (
    <div className={r.status === 'ok' ? 'note-box' : 'error-box'} role="status">
      {r.message}
      {onSaveAnyway && <button className="btn small" style={{ marginLeft: 10 }} onClick={onSaveAnyway}>Save anyway</button>}
    </div>
  );
}
