import { useEffect, useState } from 'react';
import { useApp } from '../App';
import { api, errorText } from '../api';
import type { CommitteeSeat, LegislatorBill, Profile } from '../types';
import { chamberName, followed, fromOfficial, resolvePerson, type Person } from '../follow';
import { IconClose, IconCopy, IconExternal, IconEye, IconMail, IconMegaphone, IconPhone } from './Icons';
import { cls, initials, kindLabel, shortDate, voteClass } from '../util';

// A state legislator's profile: offices, leadership, committees, and the
// bills and votes Policy Watch has loaded, with what to follow of theirs.
export function ProfileModal({ who, onClose }: { who: Person; onClose: () => void }) {
  const { reps, demand, toast, go, follow, setFollow, settings, stateName } = useApp();
  const [profile, setProfile] = useState<Profile | null>(null);
  const [err, setErr] = useState('');
  const [seats, setSeats] = useState<CommitteeSeat[] | null>(null);
  const [seatsErr, setSeatsErr] = useState('');
  const [record, setRecord] = useState<LegislatorBill[] | null>(null);
  const [imgOk, setImgOk] = useState(true);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    let alive = true;
    (async () => {
      try {
        let id = who.id;
        if (!id) {
          const o = await resolvePerson(who);
          if (!o) throw new Error(`${who.name} is not among the sitting legislators of ${stateName(who.state)} in Open States.`);
          id = o.id;
        }
        const p = await api.profile(who.state, id);
        if (!alive) return;
        setProfile(p);
        api.committees(who.state, p.id, p.name)
          .then((s) => alive && setSeats(s))
          .catch((e) => { if (alive) { setSeatsErr(errorText(e)); setSeats([]); } });
        api.legislatorRecord(who.state, p.id, p.maCode ?? '', p.name).then((r) => alive && setRecord(r)).catch(() => alive && setRecord([]));
      } catch (e) {
        if (alive) setErr(errorText(e));
      }
    })();
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && onClose();
    window.addEventListener('keydown', onKey);
    return () => { alive = false; window.removeEventListener('keydown', onKey); };
  }, [who.id, who.maCode, who.name, who.state]);

  const f = profile ? followed(follow, profile.id) : undefined;
  const mine = profile && reps?.officials.find((o) => o.id === profile.id);
  const needsKey = profile && profile.state !== 'MA' && !(settings.openStatesKey ?? '').trim();

  const save = async (fn: () => typeof follow) => {
    setSaving(true);
    try { await setFollow(fn()); } catch (e) { toast(errorText(e)); } finally { setSaving(false); }
  };
  const startFollowing = () => profile && save(() => ({ ...follow, legislators: [...follow.legislators, fromOfficial(profile, profile.state || who.state)] }))
    .then(() => toast(`Following ${profile.name}. Reading their latest bills now.`));
  const unfollow = () => profile && save(() => ({ ...follow, legislators: follow.legislators.filter((l) => l.id !== profile.id) }));
  const setOpt = (k: 'sponsored' | 'cosponsored' | 'votes', v: boolean) =>
    profile && save(() => ({ ...follow, legislators: follow.legislators.map((l) => (l.id === profile.id ? { ...l, [k]: v } : l)) }));

  const copy = (s: string) => { api.copy(s); toast(`Copied ${s}`); };
  const openBill = (id: string) => { onClose(); go('following', { policy: id }); };

  const sponsored = record?.filter((b) => b.role === 'sponsor') ?? [];
  const cosponsored = record?.filter((b) => b.role === 'co-sponsor') ?? [];
  const voted = record?.filter((b) => b.votes.length > 0) ?? [];

  return (
    <div className="overlay" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <div className="modal profile-modal" role="dialog" aria-modal="true" aria-labelledby="profile-title">
        <div className="modal-head">
          {profile?.photo && imgOk ? <img className="profile-photo" src={profile.photo} alt="" onError={() => setImgOk(false)} />
            : <div className="profile-photo ph">{initials(profile?.name ?? who.name)}</div>}
          <div className="grow">
            <div className="profile-office">{profile ? profile.office : 'State legislator'}{profile?.leadership && <span className="tag kind">{profile.leadership}</span>}</div>
            <h2 id="profile-title">{profile?.name ?? who.name}</h2>
            <div className="sub">{profile ? [profile.party, profile.district, stateName(profile.state || who.state)].filter(Boolean).join(' · ') : stateName(who.state)}</div>
          </div>
          <button className="btn ghost icon" onClick={onClose} aria-label="Close"><IconClose size={18} /></button>
        </div>

        <div className="modal-body">
          {err && <div className="error-box">{err}</div>}
          {!profile && !err && <div className="row muted"><span className="spinner" /> Reading the profile…</div>}
          {profile && (
            <>
              <div className="follow-box">
                {f ? (
                  <>
                    <div className="row wrap" style={{ gap: 8 }}>
                      <span className="tag ok"><IconEye size={13} />&nbsp;Following</span>
                      <span className="muted grow" style={{ fontSize: 12.5 }}>Their bills and votes appear under Following.</span>
                      <button className="btn small ghost" disabled={saving} onClick={unfollow}>Unfollow</button>
                    </div>
                    <div className="follow-opts">
                      <FollowOpt label="Bills they sponsor" on={f.sponsored} disabled={saving} set={(v) => setOpt('sponsored', v)} />
                      <FollowOpt label="Bills they co-sponsor" on={f.cosponsored} disabled={saving} set={(v) => setOpt('cosponsored', v)} />
                      <FollowOpt label="How they vote" on={f.votes} disabled={saving} set={(v) => setOpt('votes', v)} />
                    </div>
                  </>
                ) : (
                  <div className="row wrap" style={{ gap: 10 }}>
                    <button className="btn primary" disabled={saving} onClick={startFollowing}>{saving ? <span className="spinner" /> : <IconEye size={15} />} Follow {profile.name.split(' ')[0]}</button>
                    <span className="muted grow" style={{ fontSize: 12.5 }}>See the bills they sponsor and how they vote under Following.</span>
                  </div>
                )}
                {needsKey && (
                  <span className="hint">Bills and votes of {stateName(profile.state || who.state)} legislators come from Open States, which needs a free key. <a href="#" onClick={(e) => { e.preventDefault(); onClose(); go('sources'); }}>Set it up</a></span>
                )}
              </div>

              <div className="profile-grid">
                {profile.offices.map((o) => (
                  <div key={o.name} className="office-card">
                    <h5>{o.name}</h5>
                    {o.address && <p>{o.address}</p>}
                    <div className="row wrap" style={{ gap: 6 }}>
                      {o.phone && <button className="btn small" onClick={() => copy(o.phone!)}><IconPhone size={13} /> {o.phone}</button>}
                      {o.fax && <span className="mono muted" style={{ fontSize: 11 }}>Fax {o.fax}</span>}
                    </div>
                  </div>
                ))}
                {(profile.email || profile.website || profile.social.length > 0) && (
                  <div className="office-card">
                    <h5>Online</h5>
                    <div className="row wrap" style={{ gap: 6 }}>
                      {profile.email && <button className="btn small" onClick={() => copy(profile.email)}><IconMail size={13} /> {profile.email}</button>}
                      {profile.website && <button className="btn small ghost" onClick={() => api.openURL(profile.website)}><IconExternal size={13} /> Website</button>}
                      {profile.social.map((s) => <button key={s.url} className="btn small ghost" onClick={() => api.openURL(s.url)}><IconExternal size={13} /> {s.label}</button>)}
                    </div>
                  </div>
                )}
              </div>

              {profile.biography && <p className="abstract">{profile.biography}</p>}

              <section className="profile-section">
                <h4 className="section-title">Committees</h4>
                {seats === null ? (
                  <div className="row muted" style={{ fontSize: 13 }}><span className="spinner" /> Reading committee rosters. The first time for a state takes up to a minute.</div>
                ) : seats.length === 0 ? (
                  <span className="muted" style={{ fontSize: 13 }}>{seatsErr ? `Could not read committees: ${seatsErr}` : 'No committee seats listed in the Open States rosters.'}</span>
                ) : (
                  <div className="seat-list">
                    {seats.map((s) => (
                      <div key={s.committee + s.chamber} className="seat">
                        <span className={cls('tag', /chair/i.test(s.role) && !/vice/i.test(s.role) ? 'state' : /vice|rank/i.test(s.role) ? 'kind' : '')}>{s.role || 'member'}</span>
                        {s.url ? <a href="#" className="grow" onClick={(e) => { e.preventDefault(); api.openURL(s.url!); }}>{s.committee}</a> : <span className="grow">{s.committee}</span>}
                        <span className="mono muted" style={{ fontSize: 11 }}>{chamberName(s.chamber)}</span>
                      </div>
                    ))}
                  </div>
                )}
              </section>

              <section className="profile-section">
                <h4 className="section-title">Bills and votes</h4>
                {record === null ? (
                  <div className="row muted" style={{ fontSize: 13 }}><span className="spinner" /> Loading…</div>
                ) : record.length === 0 ? (
                  <span className="muted" style={{ fontSize: 13 }}>
                    {f ? 'Nothing loaded yet. Their latest bills are being read; check back after the refresh finishes.' : 'Follow them to load the bills they sponsor and how they voted.'}
                  </span>
                ) : (
                  <>
                    <div className="counts">
                      <span><b>{sponsored.length}</b> sponsored</span>
                      <span><b>{cosponsored.length}</b> co-sponsored</span>
                      <span><b>{voted.length}</b> with recorded votes</span>
                    </div>
                    <div className="record-list">
                      {record.slice(0, 60).map((b) => (
                        <button key={b.policy.id} className="record" onClick={() => openBill(b.policy.id)}>
                          <div className="row wrap" style={{ gap: 6 }}>
                            {b.role && <span className={cls('tag', b.role === 'sponsor' ? 'state' : 'kind')}>{b.role === 'sponsor' ? 'Sponsor' : 'Co-sponsor'}</span>}
                            <span className="mono" style={{ fontSize: 11.5 }}>{b.policy.number || kindLabel(b.policy.kind)}</span>
                            <span className="mono muted" style={{ fontSize: 11, marginLeft: 'auto' }}>{shortDate(b.policy.updated || b.policy.published)}</span>
                          </div>
                          <span className="title">{b.policy.title}</span>
                          {b.votes.slice(-3).reverse().map((v, i) => (
                            <span key={i} className="vote-line">
                              <span className={cls('vote-opt', voteClass(v.option))}>{v.option}</span>
                              {v.motion || 'Roll call'}{v.org ? ` · ${v.org}` : ''}{v.date ? ` · ${shortDate(v.date)}` : ''}{v.result ? ` · ${v.result === 'pass' ? 'passed' : v.result === 'fail' ? 'failed' : v.result}` : ''}
                            </span>
                          ))}
                        </button>
                      ))}
                    </div>
                  </>
                )}
              </section>

              {(profile.links ?? []).length > 0 && (
                <div className="row wrap" style={{ gap: 6 }}>
                  {(profile.links ?? []).map((u) => <button key={u} className="btn small ghost" onClick={() => api.openURL(u)}><IconExternal size={13} /> {hostOf(u)}</button>)}
                </div>
              )}
              {profile.notes.map((n, i) => <div key={i} className="note-box">{n}</div>)}
              <span className="hint">Profile and committees: Open States.{profile.maCode ? ' Leadership, office and bills: the Massachusetts Legislature.' : ''} Bills and votes are those Policy Watch has loaded.</span>
            </>
          )}
        </div>

        {profile && (
          <div className="modal-foot">
            {mine && <button className="btn primary" onClick={() => { onClose(); demand({ official: mine }); }}><IconMegaphone size={15} /> Write to them</button>}
            {!mine && profile.email && <button className="btn" onClick={() => copy(profile.email)}><IconCopy size={14} /> Copy email</button>}
            {profile.website && <button className="btn ghost" onClick={() => api.openURL(profile.website)}><IconExternal size={14} /> Official page</button>}
          </div>
        )}
      </div>
    </div>
  );
}

function FollowOpt({ label, on, set, disabled }: { label: string; on: boolean; set: (v: boolean) => void; disabled?: boolean }) {
  return (
    <label className="follow-opt">
      <span className="toggle"><input type="checkbox" checked={on} disabled={disabled} onChange={(e) => set(e.target.checked)} /><span /></span>
      {label}
    </label>
  );
}

function hostOf(u: string) {
  try { return new URL(u).host.replace(/^www\./, ''); } catch { return u; }
}
