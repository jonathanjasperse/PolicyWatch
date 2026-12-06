import { useApp } from '../App';
import { api, errorText } from '../api';
import { bytes, cls } from '../util';

export function ModelChip() {
  const { model, go, toast } = useApp();
  const busy = model.busy !== '';
  let line = '';
  switch (model.state) {
    case 'ready':
      line = busy ? `Working on ${model.busy}…` : model.lastGenTps ? `${model.lastGenTps.toFixed(1)} tok/s · ${bytes(model.memoryBytes)}` : `Ready · ${bytes(model.memoryBytes)}`;
      break;
    case 'loading':
      line = `Loading ${Math.round(model.loadProgress * 100)}%`;
      break;
    case 'downloading':
      line = model.download ? `Downloading ${Math.round((model.download.done / Math.max(1, model.download.total)) * 100)}%` : 'Downloading';
      break;
    case 'missing':
      line = 'No model file yet';
      break;
    case 'found':
      line = 'Not loaded';
      break;
    case 'error':
      line = 'Needs attention';
      break;
  }
  const dot = model.state === 'ready' ? (busy ? 'busy' : 'ready') : model.state === 'error' ? 'err' : model.state === 'loading' || model.state === 'downloading' ? 'busy' : '';
  return (
    <div className="model-chip">
      <div className="row">
        <span className={cls('dot', dot)} />
        <span className="name">{model.name || 'Local model'}</span>
        {busy && <button className="btn small ghost" style={{ marginLeft: 'auto', height: 22 }} onClick={() => api.stop()}>Stop</button>}
      </div>
      <div className="meta">{line}</div>
      {(model.state === 'loading' || model.state === 'downloading') && (
        <div className="progress"><div style={{ width: `${Math.round((model.state === 'loading' ? model.loadProgress : (model.download?.done ?? 0) / Math.max(1, model.download?.total ?? 1)) * 100)}%` }} /></div>
      )}
      {(model.state === 'missing' || model.state === 'error' || model.state === 'found') && (
        <button className="btn small" onClick={() => {
          if (model.state === 'found') api.loadModel().catch((e) => toast(errorText(e)));
          else go('settings');
        }}>{model.state === 'found' ? 'Load model' : 'Set up model'}</button>
      )}
    </div>
  );
}
