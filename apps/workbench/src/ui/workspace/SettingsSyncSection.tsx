import type { MutableRefObject } from "react";
import { inShell } from "../../shell/platform";
import { DisplacedRevisionsPanel } from "./DisplacedRevisionsPanel";
import { conflictPair } from "./syncConflictSummary";
import { confirmDialog } from "./AppDialog";

export interface SyncConflictItem {
  id: string;
  entityKind: string;
  entityId: string;
  localRev: number;
  remoteRev: number;
  localJson: string;
  remoteJson: string;
}

export interface SyncDeviceItem {
  id: string;
  revokedAt?: number | null;
}

export interface SettingsSyncSectionProps {
  dir: string;
  webdavReady: boolean;
  webdavBusy: boolean;
  syncPassphrase: string;
  syncPassphraseDraft: string;
  onSyncPassphraseDraftChange: (value: string) => void;
  onSaveSyncPassphrase: () => void;
  onClearSyncPassphrase: () => void;
  onRunSyncNow: () => void;
  onResealRemote: () => void;
  onRefreshSyncState: () => void;
  androidImportBusy: boolean;
  onImportFromAndroid: () => void;
  syncMessage: string;
  syncConflicts: SyncConflictItem[];
  conflictTitles: MutableRefObject<Map<string, string>>;
  conflictDrafts: MutableRefObject<Map<string, string>>;
  onResolveSyncConflict: (id: string, resolution: "keep_local" | "keep_remote" | "merged", body?: string, title?: string) => void;
  syncDevices: SyncDeviceItem[];
  onRevokeSyncDevice: (deviceId: string) => void;
  syncSnapshots: string[];
  syncSnapshotBusy: boolean;
  onRestoreMergeSnapshot: (snapshotPath: string) => void;
}

/** 设置页「多端同步」子节：通道加密口令、双向同步、冲突并排处置、设备撤销与合并前快照回退。 */
export function SettingsSyncSection({
  dir,
  webdavReady,
  webdavBusy,
  syncPassphrase,
  syncPassphraseDraft,
  onSyncPassphraseDraftChange,
  onSaveSyncPassphrase,
  onClearSyncPassphrase,
  onRunSyncNow,
  onResealRemote,
  onRefreshSyncState,
  androidImportBusy,
  onImportFromAndroid,
  syncMessage,
  syncConflicts,
  conflictTitles,
  conflictDrafts,
  onResolveSyncConflict,
  syncDevices,
  onRevokeSyncDevice,
  syncSnapshots,
  syncSnapshotBusy,
  onRestoreMergeSnapshot,
}: SettingsSyncSectionProps) {
  return (
    <section className="mail-section" data-section="sync" aria-label="多端同步" style={{ display: "grid", gap: 10, marginTop: 4 }}>
      <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 8, flexWrap: "wrap" }}>
        <h4 style={{ margin: 0 }}>多端同步</h4>
        <span className="ws-sync-status-pill" data-encrypted={syncPassphrase ? "true" : "false"}>
          {syncPassphrase ? "已启用通道加密" : "明文同步（设置口令即可加密）"}
        </span>
      </div>
      <details className="ws-adv">
        <summary>同步与通道加密说明</summary>
        <p className="ws-hint" style={{ margin: "8px 0 0" }}>
          与上面的「上传备份」不是一回事：同步是双向的，会把远端的改动合到本机。
          开始编辑后才有同步身份；每次同步前会在库目录的 sync-snapshots 里留一份可回退的 .kfbackup。
          {syncPassphrase ? (
            <>
              已启用<b>通道加密</b>：分片以密文上行，服务端只见密文。
              口令丢失后远端密文无法解开——<b>本机库不受影响</b>，但换设备需要同一口令。
            </>
          ) : (
            <>
              目前是<b>明文同步</b>——分片不以密文上行。
              在下面设置同步口令即可开启加密。<b>注意</b>：远端已有的明文分片不会被自动改写
              （对象名按明文内容寻址，同名就跳过），所以它们是<b>边读边迁</b>：只读不改的内容仍是明文，
              改动过的实体会以新版本号上传为密文。要让远端已有的明文<b>一次全部</b>变成密文，用下面的
              「加密远端已有分片」：它把远端现有分片<b>就地加密、同名覆盖</b>，
              所以别的设备上传的、更早历史修订的分片都一并覆盖。
              同步目录里不属于同步分片的文件（例如备份包）原样不动。
            </>
          )}
        </p>
      </details>
      <div style={{ display: "flex", gap: 8, alignItems: "center", flexWrap: "wrap" }}>
        <input
          type="password"
          aria-label="同步加密口令"
          data-field="sync-passphrase"
          placeholder={syncPassphrase ? "已设置（留空表示不修改）" : "设置后即开启通道加密"}
          value={syncPassphraseDraft}
          onChange={(e) => onSyncPassphraseDraftChange(e.target.value)}
          style={{ flex: "1 1 200px", minWidth: 160 }}
        />
        <button
          type="button"
          className="ws-bordered"
          data-action="sync-save-passphrase"
          disabled={!inShell() || webdavBusy}
          onClick={onSaveSyncPassphrase}
        >
          保存口令
        </button>
        {syncPassphrase ? (
          <button type="button" className="ws-bordered" data-action="sync-clear-passphrase" disabled={!inShell() || webdavBusy} onClick={onClearSyncPassphrase}>
            关闭通道加密
          </button>
        ) : null}
      </div>
      {/* 撤销设备的边界写在这里、不在设备列表里：没有设备列表时用户同样需要知道
          「撤销 = 停通道，不是收回数据」。藏进列表等于只在特定状态下才说真话。 */}
      <p className="ws-hint" style={{ margin: 0 }}>
        撤销设备只能停掉同步通道，撤不掉已经下载到那台机器上的内容。
      </p>
      <div style={{ display: "flex", gap: 8, alignItems: "center", flexWrap: "wrap" }}>
        <button type="button" className="ws-primary" data-action="sync-run" disabled={!inShell() || !webdavReady || webdavBusy} onClick={onRunSyncNow}>
          立即同步
        </button>
        {/* 始终渲染：入口「有时出现有时消失」比「灰着但说明原因」更难理解。
            未设口令时禁用并给出下一步（与「立即同步」同一口径）。 */}
        <button
          type="button"
          className="ws-bordered"
          data-action="sync-repush-all"
          disabled={!inShell() || !webdavReady || webdavBusy || !syncPassphrase}
          title={syncPassphrase ? "把远端已有的明文分片就地加密：跨设备、历史修订一次全覆盖；名字不合规的文件原样不碰" : "先设置同步口令才能加密——没有口令加不了密，加完也读不回来"}
          onClick={onResealRemote}
        >
          加密远端已有分片
        </button>
        <button type="button" className="ws-bordered" data-action="sync-refresh" disabled={!inShell() || !webdavReady} onClick={onRefreshSyncState}>
          刷新同步状态
        </button>
        <button type="button" className="ws-bordered" data-action="import-android-notes" disabled={!inShell() || androidImportBusy} onClick={onImportFromAndroid}>
          {androidImportBusy ? "正在导入…" : "从安卓导入笔记"}
        </button>
        {syncMessage ? <span className="ws-hint" role="status">{syncMessage}</span> : null}
      </div>
      {syncConflicts.length > 0 ? (
        <div style={{ display: "grid", gap: 6 }}>
          <p className="ws-hint" style={{ margin: 0 }}>
            {syncConflicts.length} 条冲突待处理——两端都改过同一条内容，本机数据没有被覆盖。
          </p>
          {syncConflicts.map((item) => {
            // 两端内容并排给出来：只显示修订号的话，用户点的「保留本机」
            // 其实是盲选——他不知道另一边写了什么。
            const pair = conflictPair(item.localJson, item.remoteJson);
            return (
              <div key={item.id} style={{ display: "grid", gap: 4, padding: "6px 0", borderTop: "1px solid var(--ws-border, rgba(0,0,0,0.08))" }}>
                <div style={{ display: "flex", gap: 8, alignItems: "center", flexWrap: "wrap" }}>
                  <code>{item.entityKind}/{item.entityId}</code>
                  <span className="ws-hint">本机 r{item.localRev} / 远端 r{item.remoteRev}</span>
                  <button type="button" className="ws-bordered" disabled={!inShell()} onClick={() => onResolveSyncConflict(item.id, "keep_local")}>保留本机</button>
                  <button type="button" className="ws-bordered" disabled={!inShell()} onClick={() => onResolveSyncConflict(item.id, "keep_remote")}>采用远端</button>
                </div>
                <label className="ws-hint" style={{ display: "grid", gap: 4 }}>
                  合并后的标题（留空则沿用本机标题）
                  <input
                    aria-label="合并后的标题"
                    defaultValue=""
                    onChange={(e) => { conflictTitles.current.set(item.id, e.target.value); }}
                    disabled={!inShell()}
                  />
                </label>
                <label className="ws-hint" style={{ display: "grid", gap: 4 }}>
                  合并后的正文（把两端并成一份后粘进来，再点「已人工合并」）
                  <textarea
                    aria-label="合并后的正文"
                    rows={3}
                    defaultValue=""
                    onChange={(e) => { conflictDrafts.current.set(item.id, e.target.value); }}
                    disabled={!inShell()}
                  />
                </label>
                <div>
                  <button
                    type="button"
                    className="ws-primary"
                    disabled={!inShell()}
                    onClick={() => onResolveSyncConflict(item.id, "merged", conflictDrafts.current.get(item.id) ?? "", conflictTitles.current.get(item.id) ?? "")}
                  >
                    已人工合并
                  </button>
                </div>
                <div data-conflict-side="local" style={{ display: "grid", gap: 2 }}>
                  <span className="ws-hint">本机这一版{pair.local.title ? " · " + pair.local.title : ""}{pair.local.raw ? " · 原样保存，未解析" : ""}</span>
                  <span className="ws-hint" style={{ wordBreak: "break-word" }}>{pair.local.body}</span>
                </div>
                <div data-conflict-side="remote" style={{ display: "grid", gap: 2 }}>
                  <span className="ws-hint">远端那一版{pair.remote.title ? " · " + pair.remote.title : ""}{pair.remote.raw ? " · 原样保存，未解析" : ""}</span>
                  <span className="ws-hint" style={{ wordBreak: "break-word" }}>{pair.remote.body}</span>
                </div>
              </div>
            );
          })}
        </div>
      ) : null}
      {syncDevices.length > 0 ? (
        <div style={{ display: "grid", gap: 4 }}>
          {syncDevices.map((device) => (
            <div key={device.id} style={{ display: "flex", gap: 8, alignItems: "center", flexWrap: "wrap" }}>
              <code>{device.id}</code>
              <span className="ws-hint">{device.revokedAt ? "已撤销" : "可同步"}</span>
              {device.revokedAt ? null : (
                <button type="button" className="ws-bordered" disabled={!inShell()} onClick={() => onRevokeSyncDevice(device.id)}>撤销</button>
              )}
            </div>
          ))}
        </div>
      ) : null}
      {inShell() ? <DisplacedRevisionsPanel key={dir} dir={dir} /> : null}
      {syncSnapshots.length > 0 ? (
        <div style={{ display: "grid", gap: 6 }}>
          <p className="ws-hint" style={{ margin: 0 }}>可回退的合并前快照 {syncSnapshots.length} 份（最新在前）。回退会强制覆盖快照里出现的笔记与素材，不是「跳过已有」的合并恢复。</p>
          <ul className="ws-mcp-grant-list">{syncSnapshots.map((p) => {
            const name = p.split(/[/\\]/).pop() ?? p;
            return (
              <li key={p}>
                <span><code>{name}</code></span>
                <button
                  type="button"
                  className="ws-bordered"
                  disabled={syncSnapshotBusy || !inShell()}
                  onClick={() => {
                    void (async () => {
                      if (!(await confirmDialog({
                        title: "回退到合并前快照？",
                        message: `用快照「${name}」覆盖本库备份里出现的笔记与素材？合并后新建的本地行不会删除；未出现在快照里的卡片等不会动。`,
                        confirmLabel: "确认回退",
                        destructive: true,
                      }))) return;
                      onRestoreMergeSnapshot(p);
                    })();
                  }}
                >
                  回退到此快照
                </button>
              </li>
            );
          })}</ul>
        </div>
      ) : null}
    </section>
  );
}
