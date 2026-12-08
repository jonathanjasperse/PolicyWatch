import { useEffect, useState } from 'react';
import { useApp } from '../App';
import { api, errorText } from '../api';
import type { Settings } from '../types';
import { IconChip, IconDownload } from '../components/Icons';
import { useUpdateActions } from '../components/UpdateNote';
import { ago, bytes } from '../util';

export function SettingsView() {
  const { settings, saveSettings, model, boot, toast, update, setUpdate } = useApp();
  const upd = useUpdateActions();
  const onBeta = update.current.includes('-');
  const checkNow = () => api.checkUpdate().then(setUpdate).catch((e) => toast(errorText(e)));
  const [s, setS] = useState<Settings>(settings);
  const [saving, setSaving] = useState(false);
  useEffect(() => setS(settings), [settings]);

  const dirty = JSON.stringify(s) !== JSON.stringify(settings);
  const save = async () => {
    setSaving(true);
    try { await saveSettings(s); toast('Settings saved'); } catch (e) { toast(errorText(e)); } finally { setSaving(false); }
  };
  const set = <K extends keyof Settings>(k: K, v: Settings[K]) => setS({ ...s, [k]: v });
  const smtp = (k: keyof Settings['smtp'], v: string | number | boolean) => setS({ ...s, smtp: { ...s.smtp, [k]: v } });

  const dl = model.download;

  return (
    <div className="page">
      <div className="page-inner">
        <div className="page-hero">
          <div>
            <h2>Settings</h2>
            <p>Everything is stored on this computer in <span className="mono" style={{ fontSize: 12 }}>{boot.dataDir}</span>.</p>
          </div>
          <button className="btn primary" disabled={!dirty || saving} onClick={save}>{saving && <span className="spinner" />} Save changes</button>
        </div>

        <div className="panel">
          <div className="panel-head"><IconChip size={17} /><h3>Local model</h3></div>
          <div className="panel-body">
            <dl className="kv">
              <dt>Model</dt><dd>{model.name} <span className="muted">· {model.state}{model.loadMs ? ` · loaded in ${(model.loadMs / 1000).toFixed(1)} s` : ''}</span></dd>
              {model.path && <><dt>File</dt><dd className="mono" style={{ fontSize: 12 }}>{model.path}</dd></>}
              {model.describe && <><dt>Architecture</dt><dd>{model.describe}</dd></>}
              {model.memoryBytes > 0 && <><dt>Memory</dt><dd>{bytes(model.memoryBytes)} of weights · {model.threads} prompt threads, {model.decodeThreads} generation threads</dd></>}
              {model.lastGenTps > 0 && <><dt>Last run</dt><dd>{model.lastPrefillTps ? `${Math.round(model.lastPrefillTps)} tok/s reading · ` : ''}{model.lastGenTps.toFixed(1)} tok/s writing</dd></>}
              <dt>Runner</dt><dd>Policy Watch runner (Go, AVX2 kernels on x86-64), modeled on llama.cpp</dd>
            </dl>
            {model.error && <div className="error-box">{model.error}</div>}
            {model.state === 'downloading' && dl && (
              <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                <span className="mono muted" style={{ fontSize: 11.5 }}>
                  {dl.phase === 'verifying' ? 'Verifying checksum…' : `${bytes(dl.done)} of ${bytes(dl.total)} · ${bytes(dl.rate)}/s`}
                </span>
                <div className="progress"><div style={{ width: `${(dl.done / Math.max(1, dl.total)) * 100}%` }} /></div>
              </div>
            )}
            <div className="row wrap">
              {model.state === 'downloading' ? (
                <button className="btn" onClick={() => api.cancelDownload()}>Pause download</button>
              ) : model.state !== 'ready' && model.state !== 'loading' ? (
                <button className="btn primary" onClick={() => api.downloadModel()}><IconDownload size={15} /> Download Qwen3.5 2B (1.3 GB)</button>
              ) : null}
              <button className="btn" onClick={() => api.chooseModel().catch((e) => toast(errorText(e)))}>Choose a GGUF file…</button>
              {model.state === 'ready' && <button className="btn ghost" onClick={() => api.unloadModel()}>Unload</button>}
              {(model.state === 'found' || model.state === 'error') && <button className="btn" onClick={() => api.loadModel().catch((e) => toast(errorText(e)))}>Load</button>}
            </div>
            <div className="grid3">
              <div className="field">
                <label>Context window (tokens)</label>
                <select className="select" value={s.contextSize} onChange={(e) => set('contextSize', Number(e.target.value))}>
                  {[4096, 8192, 16384, 32768].map((n) => <option key={n} value={n}>{n.toLocaleString()}</option>)}
                </select>
              </div>
              <div className="field">
                <label>Creativity ({s.temperature.toFixed(1)})</label>
                <input type="range" min={0} max={1.2} step={0.1} value={s.temperature} onChange={(e) => set('temperature', Number(e.target.value))} style={{ accentColor: 'var(--rust)' }} />
              </div>
              <div className="field">
                <label>Threads (0 = automatic)</label>
                <div className="row">
                  <input className="input" type="number" min={0} max={64} value={s.threads} onChange={(e) => set('threads', Number(e.target.value))} title="Reading threads" />
                  <input className="input" type="number" min={0} max={64} value={s.decodeThreads} onChange={(e) => set('decodeThreads', Number(e.target.value))} title="Writing threads" />
                </div>
                <span className="hint">Reading / writing. Applies the next time the model loads.</span>
              </div>
            </div>
          </div>
        </div>

        <div className="panel">
          <div className="panel-head"><h3>You</h3><span className="muted" style={{ fontSize: 12.5 }}>used to sign letters and find your districts</span></div>
          <div className="panel-body">
            <div className="grid2">
              <div className="field"><label>Name</label><input className="input" value={s.name} onChange={(e) => set('name', e.target.value)} /></div>
              <div className="field"><label>Email</label><input className="input" value={s.email} onChange={(e) => set('email', e.target.value)} /></div>
            </div>
            <div className="grid2">
              <div className="field"><label>Home address</label><input className="input" placeholder="Street, city, state ZIP" value={s.address} onChange={(e) => set('address', e.target.value)} /></div>
              <div className="field">
                <label>State you follow</label>
                <select className="select" value={s.state} onChange={(e) => set('state', e.target.value)}>
                  {boot.states.map((x) => <option key={x.code} value={x.code}>{x.name}</option>)}
                </select>
              </div>
            </div>
          </div>
        </div>

        <div className="panel">
          <div className="panel-head"><h3>Sending email</h3><span className="muted" style={{ fontSize: 12.5 }}>optional; without it, letters open in your mail app</span></div>
          <div className="panel-body">
            <div className="grid3">
              <div className="field"><label>SMTP server</label><input className="input" placeholder="smtp.example.com" value={s.smtp.host} onChange={(e) => smtp('host', e.target.value)} /></div>
              <div className="field"><label>Port</label><input className="input" type="number" value={s.smtp.port} onChange={(e) => smtp('port', Number(e.target.value))} /></div>
              <div className="field"><label>From address</label><input className="input" placeholder="you@example.com" value={s.smtp.from} onChange={(e) => smtp('from', e.target.value)} /></div>
              <div className="field"><label>Username</label><input className="input" value={s.smtp.username} onChange={(e) => smtp('username', e.target.value)} /></div>
              <div className="field"><label>Password or app password</label><input className="input" type="password" value={s.smtp.password} onChange={(e) => smtp('password', e.target.value)} /></div>
              <div className="field">
                <label>Connection</label>
                <select className="select" value={s.smtp.tls ? 'tls' : 'starttls'} onChange={(e) => smtp('tls', e.target.value === 'tls')}>
                  <option value="starttls">STARTTLS (587)</option>
                  <option value="tls">TLS (465)</option>
                </select>
              </div>
            </div>
            <span className="hint">The password is saved in plain text in settings.json on this computer, readable by your user account. Use an app-specific password where your provider offers one.</span>
          </div>
        </div>

        <div className="panel">
          <div className="panel-head"><h3>Updates</h3><span className="muted" style={{ fontSize: 12.5 }}>new versions are published on GitHub</span></div>
          <div className="panel-body">
            <div className="update-status">
              {update.checking ? (
                <span className="row"><span className="spinner" /> Checking GitHub…</span>
              ) : update.available ? (
                <>
                  <span><strong>Policy Watch {update.available.label}</strong> is out{update.available.size > 0 ? ` (${bytes(update.available.size)})` : ''}.</span>
                  <button className="btn small primary" onClick={() => upd.download(update.available!)}><IconDownload size={14} /> Download</button>
                  <button className="btn small" onClick={() => upd.whatsNew(update.available!)}>What's new</button>
                </>
              ) : update.error ? (
                <span className="muted">{update.error}</span>
              ) : update.checkedAt ? (
                <span>You have the newest version. <span className="muted">Checked {ago(update.checkedAt)}.</span></span>
              ) : (
                <span className="muted">Not checked yet.</span>
              )}
              {!update.checking && <button className="btn small ghost" onClick={checkNow}>Check now</button>}
            </div>
            {update.available && update.error && <span className="hint">{update.error}</span>}
            <label className="check-line">
              <input type="checkbox" checked={s.updateCheck} onChange={(e) => set('updateCheck', e.target.checked)} />
              Check for new versions once a day
            </label>
            {!onBeta && (
              <label className="check-line">
                <input type="checkbox" checked={s.updateBetas} disabled={!s.updateCheck} onChange={(e) => set('updateBetas', e.target.checked)} />
                Tell me about beta versions too
              </label>
            )}
            <span className="hint">
              The app asks GitHub for the list of Policy Watch releases and nothing else. No information about you is sent; GitHub sees your internet address, as any website does.
              {onBeta && ' You are using a beta, so you also hear about the next one.'} Updates never install by themselves.
            </span>
          </div>
        </div>

        <div className="panel">
          <div className="panel-head"><h3>About</h3></div>
          <div className="panel-body">
            <dl className="kv">
              <dt>Version</dt><dd>Policy Watch {boot.version} · {boot.platform}</dd>
              <dt>Made by</dt><dd>The Digital Commons Project</dd>
              <dt>License</dt><dd>Free and open source under the Apache License 2.0. Third-party licenses are in THIRD_PARTY_NOTICES.txt in the install folder.</dd>
              <dt>Model license</dt><dd>Qwen3.5 2B by the Qwen team, Apache 2.0</dd>
              <dt>Data</dt><dd>Federal Register, GovInfo, Census geocoder and maps, congress-legislators, Open States. Public records; summaries are machine-written and may contain mistakes.</dd>
            </dl>
            <div className="notice">
              <p><strong>Not legal advice.</strong> Summaries, answers and draft letters are written by a language model and can be wrong or incomplete. Check the official text before relying on them, and consult a licensed attorney about your situation.</p>
              <p>Policy Watch is made by The Digital Commons Project, a nonprofit. It is not affiliated with or endorsed by any government body. It is provided as is, without warranty. The full notice is in DISCLAIMER.txt in the install folder.</p>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}
