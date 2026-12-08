import { useEffect, useMemo, useState } from 'react';
import { useApp } from '../App';
import { api, errorText } from '../api';
import type { FollowedLegislator, FollowItem, FollowKind, Official } from '../types';
import { Card } from './Feed';
import { Detail } from './Detail';
import { chamberName, followed, fromOfficial, stateLegislators } from '../follow';
import { IconClose, IconEye, IconPlus, IconSearch, IconUser } from '../components/Icons';
import { cls, initials } from '../util';

const TABS: { id: '' | FollowKind; label: string }[] = [
  { id: '', label: 'All' },
  { id: 'legislators', label: 'Legislators' },
  { id: 'topics', label: 'Topics' },
  { id: 'bills', label: 'Saved bills' },
  { id: 'local', label: 'Local' },
];

export function FollowingView() {
  const { follow, refresh, stats, search, focusPolicy, setFocusPolicy, settings } = useApp();
  const nothing = follow.legislators.length === 0 && follow.topics.length === 0 && !follow.legistar && stats.starred === 0;
  const [manage, setManage] = useState(nothing && !focusPolicy);
  const [tab, setTab] = useState<'' | FollowKind>('');
  const [only, setOnly] = useState<string | null>(null); // one legislator's name or one topic
  const [items, setItems] = useState<FollowItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [selected, setSelected] = useState<string | null>(focusPolicy);
  const [pinned, setPinned] = useState<string | null>(focusPolicy);
  const [q, setQ] = useState(search);

  useEffect(() => {
    const t = window.setTimeout(() => setQ(search), 180);
    return () => clearTimeout(t);
  }, [search]);

  const refreshDone = refresh && !refresh.running ? refresh.at : '';
  const refreshCount = refresh?.progress?.reduce((n, p) => n + (p.status === 'done' ? p.count : 0), 0) ?? 0;
  const followKey = JSON.stringify(follow);

  useEffect(() => {
    let alive = true;
    api.following('').then((r) => { if (alive) { setItems(r); setLoading(false); } }).catch(() => alive && setLoading(false));
    return () => { alive = false; };
  }, [followKey, refreshDone, refreshCount, stats.starred]);

  useEffect(() => {
    if (focusPolicy) { setSelected(focusPolicy); setPinned(focusPolicy); setManage(false); setFocusPolicy(null); }
  }, [focusPolicy, setFocusPolicy]);

  const counts = useMemo(() => {
    const m: Record<string, number> = { '': items.length };
    for (const it of items) for (const k of it.kinds) m[k] = (m[k] ?? 0) + 1;
    return m;
  }, [items]);

  // The search box uses the same search as the feed (full text, related
  // words, typos), narrowed to what is followed and in its order.
  const [hits, setHits] = useState<Map<string, { rank: number; match?: string }> | null>(null);
  useEffect(() => {
    if (!q.trim()) { setHits(null); return; }
    let alive = true;
    api.list({ state: settings.state, level: '', kinds: [], query: q, starred: false, limit: 20000 })
      .then((r) => { if (alive) setHits(new Map(r.map((p, i) => [p.id, { rank: i, match: p.match }]))); })
      .catch(() => {});
    return () => { alive = false; };
  }, [q, settings.state, refreshDone]);

  const visible = useMemo(() => {
    let out = items.filter((it) => {
      if (tab && !it.kinds.includes(tab)) return false;
      if (only && !it.reasons.some((r) => r.endsWith(only) || r.includes(only + ' voted') || r === 'Topic: ' + only)) return false;
      return true;
    });
    if (q.trim() && hits) {
      out = out.filter((it) => hits.has(it.policy.id))
        .sort((a, b) => hits.get(a.policy.id)!.rank - hits.get(b.policy.id)!.rank)
        .map((it) => ({ ...it, policy: { ...it.policy, match: hits.get(it.policy.id)!.match } }));
    }
    return out;
  }, [items, tab, only, q, hits]);

  useEffect(() => {
    if (loading) return;
    setSelected((cur) => (cur && (cur === pinned || visible.some((it) => it.policy.id === cur)) ? cur : visible[0]?.policy.id ?? null));
  }, [visible, loading, pinned]);

  if (manage) return <ManageFollowing onDone={nothing ? undefined : () => setManage(false)} />;

  const onUpdated = (p: FollowItem['policy']) => setItems((xs) => xs.map((x) => (x.policy.id === p.id ? { ...x, policy: p } : x)));
  const parts = [
    follow.legislators.length && `${follow.legislators.length} legislator${follow.legislators.length === 1 ? '' : 's'}`,
    follow.topics.length && `${follow.topics.length} topic${follow.topics.length === 1 ? '' : 's'}`,
    stats.starred && `${stats.starred} saved`,
    follow.legistar && (follow.locality || follow.legistar),
  ].filter(Boolean);

  return (
    <>
      <section className="feed-col">
        <div className="feed-head">
          <div className="state-title">
            <h2>Following</h2>
            <span className="sub">{parts.join(' · ')}</span>
          </div>
          <div className="row wrap" style={{ gap: 10 }}>
            <div className="tabs" role="tablist">
              {TABS.map((t) => (
                <button key={t.id} role="tab" aria-selected={tab === t.id} className={cls(tab === t.id && 'on')} onClick={() => setTab(t.id)}>
                  {t.label} <span className="seg-n">{counts[t.id] ?? 0}</span>
                </button>
              ))}
            </div>
            <button className="btn small" onClick={() => setManage(true)}><IconEye size={14} /> Manage</button>
          </div>
          {(follow.legislators.length > 0 || follow.topics.length > 0) && (
            <div className="chips">
              {follow.legislators.map((l) => (
                <button key={l.id} className={cls('chip', only === l.name && 'on')} onClick={() => setOnly(only === l.name ? null : l.name)} title="Show only theirs">
                  <IconUser size={12} />&nbsp;{l.name}
                </button>
              ))}
              {follow.topics.map((t) => (
                <button key={t} className={cls('chip', only === t && 'on')} onClick={() => setOnly(only === t ? null : t)} title="Show only this topic">{t}</button>
              ))}
            </div>
          )}
        </div>
        {refresh?.running && (
          <div className="refresh-strip">
            {(refresh.progress ?? []).filter((p) => p.source === 'following' || p.source === 'local' || p.status === 'running').map((p) => (
              <div key={p.source} className="row">
                {p.status === 'running' ? <span className="spinner" /> : <span className={cls('dot', p.status === 'done' ? 'ready' : p.status === 'error' ? 'err' : '')} />}
                <span className="grow">{p.name}</span>
                <span>{p.status === 'done' ? `${p.count} items` : p.status === 'running' ? 'reading…' : p.status}</span>
              </div>
            ))}
          </div>
        )}
        <div className="cards scroll">
          {loading ? (
            <div className="empty"><span className="spinner" /></div>
          ) : visible.length === 0 ? (
            <div className="empty">
              {q ? 'Nothing matches that search.' : refresh?.running ? 'Reading the bills of the legislators you follow…'
                : items.length === 0 ? 'Nothing yet. The bills of legislators you follow load on each refresh, and topics match items already in your feed.'
                  : 'Nothing here for this filter.'}
            </div>
          ) : (
            visible.map((it) => (
              <Card key={it.policy.id} p={it.policy} reasons={it.reasons} active={it.policy.id === selected}
                onClick={() => { setSelected(it.policy.id); setPinned(null); }} />
            ))
          )}
        </div>
      </section>
      <Detail id={selected} onUpdated={onUpdated} />
    </>
  );
}

// What the user follows, and the controls to change it.
function ManageFollowing({ onDone }: { onDone?: () => void }) {
  const { follow, setFollow, settings, reps, stats, stateName, topics: presets, profile, go, toast } = useApp();
  const [saving, setSaving] = useState(false);
  const [custom, setCustom] = useState('');
  const st = settings.state;

  const save = async (f: typeof follow, msg?: string) => {
    setSaving(true);
    try { await setFollow(f); if (msg) toast(msg); } catch (e) { toast(errorText(e)); } finally { setSaving(false); }
  };
  const add = (o: Official) => save({ ...follow, legislators: [...follow.legislators, fromOfficial(o, st)] }, `Following ${o.name}. Reading their latest bills now.`);
  const remove = (id: string) => save({ ...follow, legislators: follow.legislators.filter((l) => l.id !== id) });
  const setOpt = (id: string, k: 'sponsored' | 'cosponsored' | 'votes', v: boolean) =>
    save({ ...follow, legislators: follow.legislators.map((l) => (l.id === id ? { ...l, [k]: v } : l)) });
  const hasTopic = (t: string) => follow.topics.some((x) => x.toLowerCase() === t.toLowerCase());
  const toggleTopic = (t: string) => save({ ...follow, topics: hasTopic(t) ? follow.topics.filter((x) => x.toLowerCase() !== t.toLowerCase()) : [...follow.topics, t] });
  const addCustom = () => {
    const t = custom.trim();
    if (!t || hasTopic(t)) { setCustom(''); return; }
    save({ ...follow, topics: [...follow.topics, t] }).then(() => setCustom(''));
  };

  const mine = (reps?.officials ?? []).filter((o) => o.level === 'state' && !followed(follow, o.id));
  const customTopics = follow.topics.filter((t) => !presets.some((p) => p.name.toLowerCase() === t.toLowerCase()));
  const needsKey = follow.legislators.some((l) => l.state !== 'MA') && !(settings.openStatesKey ?? '').trim();
  const localFeeds = settings.feeds.filter((f) => f.local);

  return (
    <div className="page">
      <div className="page-inner">
        <div className="page-hero">
          <div>
            <h2>What you follow</h2>
            <p>Follow state legislators, topics and bills. What they do collects under Following, and every refresh checks for new bills, actions and votes.</p>
          </div>
          {onDone && <button className="btn primary" onClick={onDone}>Show what I follow</button>}
        </div>

        <div className="panel">
          <div className="panel-head"><h3>Legislators</h3><span className="muted" style={{ fontSize: 12.5 }}>bills they sponsor or co-sponsor, and how they vote</span></div>
          {follow.legislators.length === 0 && <div className="src-row"><p className="muted">No legislators followed yet. Follow your own, or find anyone in the {stateName(st)} legislature below.</p></div>}
          {follow.legislators.map((l) => <FollowedRow key={l.id} l={l} saving={saving} onOpt={(k, v) => setOpt(l.id, k, v)} onRemove={() => remove(l.id)} />)}
          <div className="panel-body" style={{ borderTop: follow.legislators.length ? '1px solid var(--line)' : undefined }}>
            {mine.length > 0 && (
              <div className="row wrap" style={{ gap: 8 }}>
                <span className="muted" style={{ fontSize: 12.5 }}>Your legislators:</span>
                {mine.map((o) => (
                  <button key={o.id} className="btn small" disabled={saving} onClick={() => add(o)}><IconPlus size={13} /> {o.name}</button>
                ))}
              </div>
            )}
            {!reps?.districts && (
              <span className="hint">Look up your address under <a href="#" onClick={(e) => { e.preventDefault(); go('reps'); }}>Representatives</a> to follow your own legislators in one click.</span>
            )}
            <LegislatorPicker state={st} onAdd={add} saving={saving} onProfile={(o) => profile({ id: o.id, maCode: o.maCode, name: o.name, state: o.state || st })} />
            {needsKey && (
              <div className="note-box">
                Bills and votes of legislators outside Massachusetts come from Open States, which needs a free key.
                <button className="btn small" style={{ marginLeft: 10 }} onClick={() => go('sources')}>Set it up</button>
              </div>
            )}
          </div>
        </div>

        <div className="panel">
          <div className="panel-head"><h3>Topics</h3><span className="muted" style={{ fontSize: 12.5 }}>federal and {stateName(st)} items on these subjects</span></div>
          <div className="panel-body">
            <div className="chips">
              {presets.map((t) => (
                <button key={t.name} className={cls('chip', hasTopic(t.name) && 'on')} disabled={saving} onClick={() => toggleTopic(t.name)} title={t.words.join(', ')}>
                  {t.name}
                </button>
              ))}
            </div>
            <div className="row wrap" style={{ gap: 8 }}>
              {customTopics.map((t) => (
                <span key={t} className="chip on">{t}<button className="chip-x" aria-label={`Stop following ${t}`} onClick={() => toggleTopic(t)}><IconClose size={11} /></button></span>
              ))}
              <input className="input" style={{ maxWidth: 280 }} placeholder="Your own word, e.g. parking" value={custom}
                onChange={(e) => setCustom(e.target.value)} onKeyDown={(e) => e.key === 'Enter' && addCustom()} />
              <button className="btn small" disabled={!custom.trim() || saving} onClick={addCustom}><IconPlus size={13} /> Add topic</button>
            </div>
            <span className="hint">An item is on a topic when one of the topic's words starts a word in its title, official abstract, subjects or the first line of its summary. Hover a topic to see its words.</span>
          </div>
        </div>

        <div className="panel">
          <div className="panel-head"><h3>Bills</h3><span className="muted" style={{ fontSize: 12.5 }}>the bills you save</span></div>
          <div className="src-row">
            <div>
              <h4>{stats.starred} saved</h4>
              <p>Saving a bill follows it. Each refresh reads saved state bills again for new actions and roll-call votes.</p>
            </div>
            <button className="btn small" onClick={() => go('saved')}>Open Saved</button>
          </div>
        </div>

        <div className="panel">
          <div className="panel-head"><h3>City or town</h3><span className="muted" style={{ fontSize: 12.5 }}>council legislation and local news</span></div>
          <div className="src-row">
            <div>
              <h4>{follow.legistar ? `${follow.locality || follow.legistar} council` : 'No council followed'}</h4>
              <p>{follow.legistar
                ? `Ordinances, orders and resolutions from the council's Legistar site (${follow.legistar}.legistar.com).`
                : 'Look up your address under Representatives to see your city or town and county, and follow the council when it publishes through Legistar.'}</p>
              <div className="run">{localFeeds.length} local news or agenda feed{localFeeds.length === 1 ? '' : 's'} under Sources</div>
            </div>
            <div className="row">
              {follow.legistar
                ? <button className="btn small ghost" disabled={saving} onClick={() => save({ ...follow, legistar: '', locality: '' })}>Stop following</button>
                : <button className="btn small" onClick={() => go('reps')}>Your city and county</button>}
              <button className="btn small ghost" onClick={() => go('sources')}>Add a local feed</button>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}

function FollowedRow({ l, saving, onOpt, onRemove }: {
  l: FollowedLegislator; saving: boolean; onOpt: (k: 'sponsored' | 'cosponsored' | 'votes', v: boolean) => void; onRemove: () => void;
}) {
  const { profile, stateName } = useApp();
  const opts: { k: 'sponsored' | 'cosponsored' | 'votes'; label: string }[] = [
    { k: 'sponsored', label: 'Sponsored bills' }, { k: 'cosponsored', label: 'Co-sponsored bills' }, { k: 'votes', label: 'Votes' },
  ];
  return (
    <div className="follow-row">
      <div className="ph">{initials(l.name)}</div>
      <div className="grow">
        <div className="name">{l.name}</div>
        <div className="sub">{[`${stateName(l.state)} ${chamberName(l.chamber)}`, l.district, l.party].filter(Boolean).join(' · ')}</div>
      </div>
      <div className="chips">
        {opts.map((o) => (
          <button key={o.k} className={cls('chip', l[o.k] && 'on')} disabled={saving} onClick={() => onOpt(o.k, !l[o.k])} aria-pressed={l[o.k]}>{o.label}</button>
        ))}
      </div>
      <div className="row" style={{ gap: 6 }}>
        <button className="btn small" onClick={() => profile({ id: l.id, maCode: l.maCode, name: l.name, state: l.state })}><IconUser size={13} /> Profile</button>
        <button className="btn small ghost icon" title="Unfollow" aria-label={`Unfollow ${l.name}`} disabled={saving} onClick={onRemove}><IconClose size={13} /></button>
      </div>
    </div>
  );
}

// Find any sitting legislator of the state by name or district.
function LegislatorPicker({ state, onAdd, onProfile, saving }: { state: string; onAdd: (o: Official) => void; onProfile: (o: Official) => void; saving: boolean }) {
  const { follow, stateName } = useApp();
  const [all, setAll] = useState<Official[] | null>(null);
  const [err, setErr] = useState('');
  const [q, setQ] = useState('');

  useEffect(() => {
    if (!q.trim() || all) return;
    stateLegislators(state).then(setAll).catch((e) => setErr(errorText(e)));
  }, [q, state, all]);
  useEffect(() => { setAll(null); setErr(''); }, [state]);

  const words = q.trim().toLowerCase().split(/\s+/).filter(Boolean);
  const hits = words.length && all
    ? all.filter((o) => words.every((w) => `${o.name} ${o.district} ${o.party} ${chamberName(o.chamber)}`.toLowerCase().includes(w))).slice(0, 8)
    : [];

  return (
    <div className="picker">
      <div className="search" style={{ maxWidth: 'none' }}>
        <IconSearch size={16} />
        <input className="input" placeholder={`Find a ${stateName(state)} legislator by name or district`} value={q} onChange={(e) => setQ(e.target.value)} />
      </div>
      {err && <div className="error-box">{err}</div>}
      {words.length > 0 && !all && !err && <div className="row muted" style={{ fontSize: 13 }}><span className="spinner" /> Loading the {stateName(state)} legislature…</div>}
      {words.length > 0 && all && hits.length === 0 && <span className="muted" style={{ fontSize: 13 }}>No sitting legislator matches.</span>}
      {hits.map((o) => {
        const f = followed(follow, o.id);
        return (
          <div key={o.id} className="pick-row">
            {o.photo ? <img className="ph" src={o.photo} alt="" /> : <div className="ph">{initials(o.name)}</div>}
            <div className="grow">
              <div className="name">{o.name}</div>
              <div className="sub">{[o.office, o.district, o.party].filter(Boolean).join(' · ')}</div>
            </div>
            <button className="btn small ghost" onClick={() => onProfile(o)}><IconUser size={13} /> Profile</button>
            {f ? <span className="tag ok">Following</span> : <button className="btn small primary" disabled={saving} onClick={() => onAdd(o)}><IconPlus size={13} /> Follow</button>}
          </div>
        );
      })}
    </div>
  );
}
