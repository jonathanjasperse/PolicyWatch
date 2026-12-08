import { useApp } from '../App';
import { api, errorText } from '../api';
import type { UpdateRelease } from '../types';
import { IconDownload } from './Icons';

// Opens the installer for this computer in the browser, which downloads it.
export function useUpdateActions() {
  const { boot, toast, setUpdate } = useApp();
  const mac = boot.platform.startsWith('darwin');
  return {
    download: (r: UpdateRelease) => api.openURL(r.download)
      .then(() => toast(mac
        ? 'Downloading in your browser. Open the disk image and drag Policy Watch to Applications to replace this version.'
        : 'Downloading in your browser. Close Policy Watch, then run the installer. Your settings and saved items stay.'))
      .catch((e) => toast(errorText(e))),
    whatsNew: (r: UpdateRelease) => api.openURL(r.page).catch((e) => toast(errorText(e))),
    skip: (r: UpdateRelease) => api.skipUpdate(r.version).then(setUpdate).catch((e) => toast(errorText(e))),
  };
}

// The sidebar's note that a newer version is out.
export function UpdateNote() {
  const { update } = useApp();
  const act = useUpdateActions();
  const r = update.available;
  if (!update.enabled || !r || update.skipped) return null;
  return (
    <div className="update-note" role="status">
      <div className="update-title">Policy Watch {r.label} is out</div>
      <div className="update-actions">
        <button className="btn small primary" onClick={() => act.download(r)}><IconDownload size={14} /> Download</button>
      </div>
      <div className="update-actions">
        <button className="linklike" onClick={() => act.whatsNew(r)}>What's new</button>
        <button className="linklike" onClick={() => act.skip(r)}>Not now</button>
      </div>
    </div>
  );
}
