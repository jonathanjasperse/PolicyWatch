import { useEffect, useState } from 'react';
import { useApp } from '../App';
import { api, errorText } from '../api';
import type { Local, Official } from '../types';
import {
  IconBuilding, IconExternal, IconEye, IconForm, IconMail, IconMegaphone, IconPhone, IconPin, IconUser,
} from '../components/Icons';
import { ago, initials } from '../util';
import { followed, fromOfficial } from '../follow';

export function RepsView() {
  const { settings, saveSettings, reps, setReps, stateName, demand, toast, follow, setFollow, profile } = useApp();
  const [address, setAddress] = useState(settings.address);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');

  useEffect(() => {
    if (!reps) {
      setBusy(true);
      api.reps().then(setReps).catch((e) => setErr(errorText(e))).finally(() => setBusy(false));
    }
  }, []);

  const lookup = async () => {
    setBusy(true); setErr('');
    try {
      // save through the normal path so every view sees the new address
      const addr = address.trim();
      if (addr !== settings.address) await saveSettings({ ...settings, address: addr });
      setReps(await api.lookupReps(addr));
    } catch (e) {
      setErr(errorText(e));
    } finally {
      setBusy(false);
    }
  };

  const fed = reps?.officials.filter((o) => o.level === 'federal') ?? [];
  const st = reps?.officials.filter((o) => o.level === 'state') ?? [];
  const d = reps?.districts;
  const stCode = d?.state || settings.state;
  const notFollowed = st.filter((o) => !followed(follow, o.id));

  const followAll = (os: Official[]) => setFollow({ ...follow, legislators: [...follow.legislators, ...os.map((o) => fromOfficial(o, stCode))] })
    .then(() => toast(os.length === 1 ? `Following ${os[0].name}. Reading their latest bills now.` : 'Following your legislators. Reading their latest bills now.'))
    .catch((e) => toast(errorText(e)));
  const unfollow = (o: Official) => setFollow({ ...follow, legislators: follow.legislators.filter((l) => l.id !== o.id) }).catch((e) => toast(errorText(e)));

  return (
    <div className="page">
      <div className="page-inner">
        <div className="page-hero">
          <div>
            <h2>Who represents you</h2>
            <p>Enter your home address to find your members of Congress and state legislators. The address goes only to the U.S. Census Bureau, to look up your districts.</p>
          </div>
        </div>

        <div className="panel">
          <div className="panel-body">
            <div className="field">
              <label htmlFor="addr">Home address</label>
              <div className="row">
                <input id="addr" className="input" placeholder="Street, city, state ZIP" value={address}
                  onChange={(e) => setAddress(e.target.value)} onKeyDown={(e) => e.key === 'Enter' && lookup()} />
                <button className="btn primary" onClick={lookup} disabled={busy}>{busy ? <span className="spinner" /> : <IconPin size={16} />} Find</button>
              </div>
            </div>
            {d && (
              <div className="row wrap" style={{ gap: 8 }}>
                <span className="mono muted" style={{ fontSize: 11.5 }}>{d.matched}</span>
                <span className="tag state">{stateName(d.state)}</span>
                <span className="tag">{d.congressional === '0' ? 'At-large district' : `Congressional district ${d.congressional}`}</span>
                {d.upperName && <span className="tag">{d.upperName}</span>}
                {d.lowerName && <span className="tag">{d.lowerName}</span>}
                {d.place && <span className="tag">{d.place}</span>}
                {d.county && <span className="tag">{d.county}</span>}
              </div>
            )}
            {err && <div className="error-box">{err}</div>}
            {reps?.notes.map((n, i) => <div key={i} className="note-box">{n}</div>)}
          </div>
        </div>

        {fed.length > 0 && (
          <section style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
            <h4 className="section-title">U.S. Congress</h4>
            <div className="reps-grid">{fed.map((o) => <RepCard key={o.id} o={o} onWrite={() => demand({ official: o })} onCopy={toast} />)}</div>
          </section>
        )}
        {st.length > 0 && (
          <section style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
            <div className="row wrap" style={{ gap: 10 }}>
              <h4 className="section-title grow">{stCode === 'DC' ? 'Council of the District of Columbia' : `${stateName(stCode)} legislature`}</h4>
              {notFollowed.length > 1 && <button className="btn small" onClick={() => followAll(notFollowed)}><IconEye size={14} /> Follow {notFollowed.length === 2 ? 'both' : 'all'}</button>}
            </div>
            <div className="reps-grid">
              {st.map((o) => (
                <RepCard key={o.id} o={o} onWrite={() => demand({ official: o })} onCopy={toast}
                  onProfile={() => profile({ id: o.id, maCode: o.maCode, name: o.name, state: o.state || stCode })}
                  following={!!followed(follow, o.id)} onFollow={(v) => (v ? followAll([o]) : unfollow(o))} />
              ))}
            </div>
            <span className="hint">Open a profile for committees, leadership roles, offices, and the bills they sponsor and how they vote. Follow them to see their new bills under Following.</span>
          </section>
        )}
        {d && <LocalSection />}
        {reps && <span className="hint">Looked up {ago(reps.at)}. Districts: U.S. Census Bureau. Congress: the public congress-legislators dataset. State legislators: Open States.</span>}
      </div>
    </div>
  );
}

function RepCard({ o, onWrite, onCopy, onProfile, following, onFollow }: {
  o: Official; onWrite: () => void; onCopy: (m: string) => void;
  onProfile?: () => void; following?: boolean; onFollow?: (v: boolean) => void;
}) {
  const [imgOk, setImgOk] = useState(true);
  return (
    <div className="rep">
      <div className="top">
        {o.photo && imgOk ? <img className="photo" src={o.photo} alt="" onError={() => setImgOk(false)} /> : <div className="ph">{initials(o.name)}</div>}
        <div className="grow">
          <div className="office">{o.office}</div>
          <div className="name">{o.name}</div>
          <div className="sub">{[o.party, o.district].filter(Boolean).join(' · ')}</div>
        </div>
      </div>
      {o.address && <div className="sub" style={{ fontSize: 12 }}>{o.address}</div>}
      <div className="contact">
        <button className="btn small primary" onClick={onWrite}><IconMegaphone size={14} /> Write</button>
        {o.email && <button className="btn small" onClick={() => { api.copy(o.email); onCopy(`Copied ${o.email}`); }}><IconMail size={14} /> Email</button>}
        {o.contactForm && <button className="btn small" onClick={() => api.openURL(o.contactForm)}><IconForm size={14} /> Contact form</button>}
        {o.phone && <button className="btn small" onClick={() => { api.copy(o.phone); onCopy(`Copied ${o.phone}`); }}><IconPhone size={14} /> {o.phone}</button>}
        {o.website && <button className="btn small ghost" onClick={() => api.openURL(o.website)}><IconExternal size={14} /> Website</button>}
      </div>
      {onProfile && (
        <div className="contact rep-follow">
          <button className="btn small" onClick={onProfile}><IconUser size={14} /> Profile</button>
          {onFollow && (following
            ? <button className="btn small ghost" onClick={() => onFollow(false)} title="Stop following"><IconEye size={14} /> Following</button>
            : <button className="btn small" onClick={() => onFollow(true)}><IconEye size={14} /> Follow</button>)}
        </div>
      )}
    </div>
  );
}

// The city or town and county of the address, with its council when the
// council publishes its legislation through Legistar.
function LocalSection() {
  const { reps, follow, setFollow, toast, go, stateName } = useApp();
  const [local, setLocal] = useState<Local | null>(null);
  const [busy, setBusy] = useState(true);
  const [err, setErr] = useState('');
  const [saving, setSaving] = useState(false);
  const d = reps?.districts;

  useEffect(() => {
    let alive = true;
    setBusy(true); setErr('');
    api.local().then((l) => alive && setLocal(l)).catch((e) => alive && setErr(errorText(e))).finally(() => alive && setBusy(false));
    return () => { alive = false; };
  }, [d?.matched, follow.legistar]);

  const followCouncil = async (name: string) => {
    if (!local) return;
    setSaving(true);
    try {
      await setFollow({ ...follow, legistar: name, locality: local.place });
      toast(`Following the ${local.place} council. Reading its legislation now.`);
    } catch (e) { toast(errorText(e)); } finally { setSaving(false); }
  };
  const stop = async () => {
    setSaving(true);
    try { await setFollow({ ...follow, legistar: '', locality: '' }); } catch (e) { toast(errorText(e)); } finally { setSaving(false); }
  };

  const council = local?.council ?? [];
  const where = local ? [local.place && `${local.place}${local.placeKind ? ` (${local.placeKind})` : ''}`, local.county, stateName(local.state)].filter(Boolean).join(' · ') : '';
  return (
    <section style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
      <h4 className="section-title">Your city or town and county</h4>
      <div className="panel">
        {busy && !local ? (
          <div className="panel-body"><div className="row muted"><span className="spinner" /> Looking for your city or town council…</div></div>
        ) : err ? (
          <div className="panel-body"><div className="error-box">{err}</div></div>
        ) : local && (
          <>
            <div className="panel-head">
              <IconBuilding size={17} />
              <h3 className="grow">{where || 'Your area'}</h3>
              {local.placeUrl && <button className="btn small ghost" onClick={() => api.openURL(local.placeUrl!)}><IconExternal size={13} /> About {local.place}</button>}
              {local.countyUrl && <button className="btn small ghost" onClick={() => api.openURL(local.countyUrl!)}><IconExternal size={13} /> About {local.county}</button>}
            </div>
            <div className="panel-body">
              {local.legistar ? (
                <div className="row wrap" style={{ gap: 10 }}>
                  <span className="tag ok"><IconEye size={13} />&nbsp;Following</span>
                  <span className="grow" style={{ fontSize: 13.5 }}>The {follow.locality || local.place} council's ordinances, orders and resolutions appear under Following → Local and in your feed.</span>
                  <button className="btn small" onClick={() => go('following')}>Open Following</button>
                  <button className="btn small ghost" disabled={saving} onClick={stop}>Stop following</button>
                </div>
              ) : local.suggested ? (
                <div className="row wrap" style={{ gap: 10 }}>
                  <span className="grow" style={{ fontSize: 13.5 }}>
                    A council named <b className="mono">{local.suggested}</b> publishes its legislation through Legistar. If that is the {local.place} council, follow it to see its new ordinances, orders and votes.
                  </span>
                  <button className="btn small ghost" onClick={() => api.openURL(`https://${local.suggested}.legistar.com/`)}><IconExternal size={13} /> Check the site</button>
                  <button className="btn small primary" disabled={saving} onClick={() => followCouncil(local.suggested!)}>{saving ? <span className="spinner" /> : <IconEye size={14} />} Follow the council</button>
                </div>
              ) : null}
              {council.length > 0 && (
                <div className="council">
                  {council.map((m) => (
                    <div key={m.name} className="council-member">
                      <div className="ph">{initials(m.name)}</div>
                      <div className="grow">
                        <div className="name">{m.name}</div>
                        <div className="sub">{[m.title, m.until && `term to ${m.until.slice(0, 4)}`].filter(Boolean).join(' · ')}</div>
                      </div>
                      {m.email && <button className="btn small ghost icon" title={`Copy ${m.email}`} onClick={() => { api.copy(m.email!); toast(`Copied ${m.email}`); }}><IconMail size={13} /></button>}
                    </div>
                  ))}
                </div>
              )}
              {(local.notes ?? []).map((n, i) => <div key={i} className="note-box">{n}</div>)}
              <span className="hint">
                Add your city or town's news, agenda or meeting feed under <a href="#" onClick={(e) => { e.preventDefault(); go('sources'); }}>Sources</a> and mark it as local to follow it here.
                Places: U.S. Census Bureau. Councils: Legistar.
              </span>
            </div>
          </>
        )}
      </div>
    </section>
  );
}
