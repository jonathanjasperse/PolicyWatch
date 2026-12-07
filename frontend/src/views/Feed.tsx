import { useEffect, useMemo, useRef, useState } from 'react';
import { useApp } from '../App';
import { api } from '../api';
import { KIND_ORDER, type Policy } from '../types';
import { Detail } from './Detail';
import { IconBookmarkFilled } from '../components/Icons';
import { ago, cls, hearingWhen, kindLabel, shortDate } from '../util';
import { matchTopics } from '../follow';

export function FeedView({ saved }: { saved: boolean }) {
  const { settings, stateName, stats, refresh, search, focusPolicy, setFocusPolicy, go, follow } = useApp();
  const [level, setLevel] = useState<'' | 'federal' | 'state' | 'local'>('');
  const [kinds, setKinds] = useState<string[]>([]);
  const [items, setItems] = useState<Policy[]>([]);
  const [loading, setLoading] = useState(true);
  const [selected, setSelected] = useState<string | null>(focusPolicy);
  const listRef = useRef<HTMLDivElement>(null);
  const [q, setQ] = useState(search);

  // debounce the search box
  useEffect(() => {
    const t = window.setTimeout(() => setQ(search), 180);
    return () => clearTimeout(t);
  }, [search]);

  const refreshDone = refresh && !refresh.running ? refresh.at : '';
  const refreshNew = refresh?.progress?.reduce((n, p) => n + (p.status === 'done' ? p.count : 0), 0) ?? 0;

  useEffect(() => {
    let alive = true;
    api.list({ state: settings.state, level, kinds: [], query: q, starred: saved, limit: 400 }).then((r) => {
      if (!alive) return;
      setItems(r);
      setLoading(false);
    });
    return () => { alive = false; };
  }, [settings.state, level, q, saved, refreshDone, refreshNew, stats.starred]);

  const visible = useMemo(() => (kinds.length ? items.filter((p) => kinds.includes(p.kind)) : items), [items, kinds]);

  // keep the selection valid as the list changes
  useEffect(() => {
    if (loading) return;
    setSelected((cur) => (cur && (visible.some((p) => p.id === cur) || cur === focusPolicy) ? cur : visible[0]?.id ?? null));
  }, [visible, loading]);

  useEffect(() => {
    if (focusPolicy) { setSelected(focusPolicy); setFocusPolicy(null); }
  }, [focusPolicy, setFocusPolicy]);

  const toggleKind = (k: string) => setKinds((ks) => (ks.includes(k) ? ks.filter((x) => x !== k) : [...ks, k]));
  const st = stateName(settings.state);

  const kindCounts = useMemo(() => {
    const m: Record<string, number> = {};
    for (const p of items) m[p.kind] = (m[p.kind] ?? 0) + 1;
    return m;
  }, [items]);

  const onUpdated = (p: Policy) => setItems((xs) => xs.map((x) => (x.id === p.id ? p : x)));

  return (
    <>
      <section className="feed-col">
        <div className="feed-head">
          <div className="state-title">
            <h2>{saved ? 'Saved' : st}</h2>
            <span className="sub">{saved ? 'policies you are tracking' : '+ federal government'}</span>
          </div>
          {!saved && (
            <div className="counts">
              <span><b>{stats.federal}</b> federal</span>
              <span><b>{stats.state}</b> {st}</span>
              <span>updated <b>{ago(stats.lastRefresh)}</b></span>
            </div>
          )}
          <div className="row wrap" style={{ gap: 12 }}>
            <div className="seg">
              <button className={cls(level === '' && 'on')} onClick={() => setLevel('')}>All</button>
              <button className={cls(level === 'federal' && 'on')} onClick={() => setLevel('federal')}>Federal</button>
              <button className={cls(level === 'state' && 'on')} onClick={() => setLevel('state')}>{st}</button>
              {(follow.legistar || settings.feeds.some((f) => f.local) || level === 'local') && (
                <button className={cls(level === 'local' && 'on')} onClick={() => setLevel('local')}>{follow.locality || 'Local'}</button>
              )}
            </div>
          </div>
          {!saved && level === 'state' && !(settings.openStatesKey ?? '').trim() && settings.sources.openstates !== false && (
            <div className="feed-hint">
              {st} bills need a free Open States key.
              <button className="linklike" onClick={() => go('sources')}>Set it up</button>
            </div>
          )}
          <div className="chips">
            {KIND_ORDER.filter((k) => kindCounts[k] || kinds.includes(k)).map((k) => (
              <button key={k} className={cls('chip', kinds.includes(k) && 'on')} onClick={() => toggleKind(k)}>
                {kindLabel(k)} <span className="mono muted" style={{ marginLeft: 4 }}>{kindCounts[k] ?? 0}</span>
              </button>
            ))}
          </div>
        </div>
        {refresh?.running && (
          <div className="refresh-strip">
            {(refresh.progress ?? []).map((p) => (
              <div key={p.source} className="row">
                {p.status === 'running' ? <span className="spinner" /> : <span className={cls('dot', p.status === 'done' ? 'ready' : p.status === 'error' ? 'err' : '')} />}
                <span className="grow">{p.name}</span>
                <span>{p.status === 'done' ? `${p.count} items` : p.status === 'running' ? 'reading…' : p.status}</span>
              </div>
            ))}
          </div>
        )}
        <div className="cards scroll" ref={listRef}>
          {loading ? (
            <div className="empty"><span className="spinner" /></div>
          ) : visible.length === 0 ? (
            <div className="empty">
              {saved ? 'Save policies with the bookmark button to track them here.' : q ? 'Nothing matches that search.' : refresh?.running ? 'Reading sources…' : 'No policies yet. Press Refresh to check the sources.'}
            </div>
          ) : (
            visible.map((p) => <Card key={p.id} p={p} active={p.id === selected} onClick={() => setSelected(p.id)} />)
          )}
        </div>
      </section>
      <Detail id={selected} onUpdated={onUpdated} />
    </>
  );
}

// A policy in a list. reasons say why it is in the Following list; elsewhere
// the card shows which followed topics it is on.
export function Card({ p, active, onClick, reasons }: { p: Policy; active: boolean; onClick: () => void; reasons?: string[] }) {
  const { stateName, follow, topics } = useApp();
  const onTopics = reasons ? [] : matchTopics(p, follow.topics, topics).slice(0, 2);
  return (
    <button className={cls('card', active && 'active')} onClick={onClick}>
      <div className="meta">
        <span className="tag kind">{kindLabel(p.kind)}</span>
        {p.level === 'state' ? <span className="tag state">{stateName(p.state)}</span>
          : p.level === 'local' ? <span className="tag local">{p.locality || 'Local'}</span>
            : <span className="tag">Federal</span>}
        {p.level === 'state' && p.locality && <span className="tag local">{p.locality}</span>}
        {p.states && p.states.length > 0 && p.level === 'federal' && <span className="tag">{p.states.join(' ')}</span>}
        {onTopics.map((t) => <span key={t} className="tag topic">{t}</span>)}
        {p.hearingAt
          ? <span className="date" title="When the hearing meets">{hearingWhen(p.hearingAt)}</span>
          : <span className="date">{shortDate(p.published)}</span>}
      </div>
      <h3>{p.title}</h3>
      {reasons && reasons.length > 0 && (
        <div className="reasons">{reasons.slice(0, 4).map((r) => <span key={r}>{r}</span>)}{reasons.length > 4 && <span>+{reasons.length - 4} more</span>}</div>
      )}
      {(p.summary?.text || p.abstract) && <p>{firstLine(p.summary?.text) || p.abstract}</p>}
      <div className="foot">
        {p.number && !p.number.startsWith('FR Doc.') && <span>{p.number}</span>}
        <span>{p.agency.split(' · ')[0]}</span>
        {p.summary && <span className="sum">Summarized</span>}
      </div>
      {p.starred && <span className="star"><IconBookmarkFilled size={15} /></span>}
    </button>
  );
}

function firstLine(s?: string) {
  if (!s) return '';
  const t = s.split('\n').find((l) => l.trim()) ?? '';
  return t.replace(/^In short:\s*/i, '');
}
