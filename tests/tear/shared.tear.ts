import { choice, expect, host, test } from "@anomaly/tear/mbt";
import { spawn } from "node:child_process";
import { createInterface } from "node:readline";

type Action = { op: "replace" | "preserveTime" | "evict" | "download" | "evictSettings" | "favorite" };
type Snapshot = { disk: string; shown: string; offline: boolean; second: boolean; settingsOffline: boolean; settingsPresent: boolean; favorite: boolean };
const proc = spawn("./grove.test", ["-test.run=^TestTearShared$"], {stdio: ["pipe","pipe","inherit"]});
const lines = createInterface({ input: proc.stdout })[Symbol.asyncIterator]();
async function drive(op: string): Promise<Snapshot> {
  proc.stdin.write(op + "\n");
  const line = await lines.next();
  if (line.done) throw Error("Grove test host exited");
  return JSON.parse(line.value);
}
const grove = host<{view: Snapshot}, Action, null, Snapshot>({
  open: async () => ({ view: await drive("reset") }),
  async act(app, action) {
    app.view = await drive(action.op);
    return null;
  },
  observe: app => app.view,
});

export default test({
  id: "grove-shared-notes",
  maxSteps: 10,
  hosts: { grove },
  choices(w) {
    return [
      choice<Action>({ op: "replace" }),
      choice<Action>({ op: "favorite" }),
      ...(!w.snapshots.grove.settingsOffline ? [choice<Action>({ op: "evictSettings" })] : []),
      choice<Action>({op:"preserveTime"}),
      choice<Action>({op:w.snapshots.grove.offline ? "download" : "evict"}),
    ];
  },
  act(w, action: Action) { w.hosts.grove.send(action); },
  check(w) {
    const s = w.snapshots.grove;
    expect(s.settingsOffline && s.settingsPresent, "no-duplicate-settings").toEqual(false);
    expect(s.favorite, "keep-existing-favorite").toEqual(true);
    expect(s.shown,"fresh-open-page").toEqual(s.disk);
    expect(s.second,"eviction-is-not-deletion").toEqual(true);
  },
});
