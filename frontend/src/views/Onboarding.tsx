import { useState } from 'react';
import { useApp } from '../App';
import { api, errorText } from '../api';
import { Engraving, PixelMark } from '../components/Art';
import { IconDownload } from '../components/Icons';
import { bytes } from '../util';

export function Onboarding() {
  const { settings, saveSettings, boot, model, toast } = useApp();
  const [state, setState] = useState(settings.state || 'CA');
  const [name, setName] = useState(settings.name);
  const [busy, setBusy] = useState(false);

  const start = async () => {
    setBusy(true);
    try {
      await saveSettings({ ...settings, state, name, onboardingDone: true });
      api.refresh();
    } catch (e) {
      toast(errorText(e));
    } finally {
      setBusy(false);
    }
  };

  const modelLine = () => {
    switch (model.state) {
      case 'ready': return `${model.name} is ready on this computer.`;
      case 'loading': return `Loading ${model.name}…`;
      case 'downloading': return model.download ? `Downloading ${bytes(model.download.done)} of ${bytes(model.download.total)}…` : 'Downloading…';
      case 'error': return model.error ?? 'The model could not be loaded.';
      default: return 'The language model is not installed yet. It is a one-time 1.3 GB download that starts by itself when there is a connection.';
    }
  };

  return (
    <div className="onboard">
      <div className="left">
        <div className="row" style={{ gap: 12 }}>
          <PixelMark size={40} />
          <span className="kicker">The Digital Commons Project</span>
        </div>
        <h1>Policy <br />Watch</h1>
        <p className="lede">
          Follow the laws, bills, rules and executive actions that affect you, from Washington and your state capitol.
          A language model running on this computer explains each one in plain words and answers your questions. Nothing you read or ask leaves your machine.
        </p>
        <div className="steps">
          <div className="field">
            <label>Your state</label>
            <select className="select" value={state} onChange={(e) => setState(e.target.value)}>
              {boot.states.map((s) => <option key={s.code} value={s.code}>{s.name}</option>)}
            </select>
          </div>
          <div className="field">
            <label>Your name (for letters to representatives, optional)</label>
            <input className="input" value={name} onChange={(e) => setName(e.target.value)} />
          </div>
          <div className="note-box" style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
            <span>{modelLine()}</span>
            {model.state === 'downloading' && model.download && (
              <div className="progress"><div style={{ width: `${(model.download.done / Math.max(1, model.download.total)) * 100}%` }} /></div>
            )}
            {(model.state === 'missing' || model.state === 'error') && (
              <div className="row">
                <button className="btn small" onClick={() => api.downloadModel()}><IconDownload size={14} /> Download Qwen3.5 2B</button>
                <button className="btn small ghost" onClick={() => api.chooseModel().catch(() => {})}>I have a GGUF file</button>
              </div>
            )}
          </div>
          <div className="row">
            <button className="btn white" style={{ height: 42, padding: '0 22px' }} disabled={busy} onClick={start}>Start watching</button>
          </div>
        </div>
      </div>
      <div className="right">
        <p className="we-the-people">We the People</p>
        <Engraving width={608} bg="var(--bg-2)" fit />
      </div>
    </div>
  );
}
