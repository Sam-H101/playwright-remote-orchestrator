'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { sweepUser, processesOf, removeOwnedFiles } = require('../lib/sweep');

const UID = 4242;

// The sweep runs only on Linux agents (Slot.ownUser); these need POSIX uids and file owners.
const posixOnly = { skip: typeof process.getuid !== 'function' && 'POSIX uids only; the sweep runs on Linux agents' };

// A /proc of the given processes ({pid: [uid, state]}), and a home and a temporary folder.
function world(procs) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'sweep-'));
  const proc = path.join(root, 'proc');
  for (const [pid, [uid, state = 'S (sleeping)']] of Object.entries(procs)) {
    fs.mkdirSync(path.join(proc, pid), { recursive: true });
    fs.writeFileSync(path.join(proc, pid, 'status'), `Name:\tx\nState:\t${state}\nUid:\t${uid}\t${uid}\t${uid}\t${uid}\n`);
  }
  fs.mkdirSync(path.join(proc, 'self'), { recursive: true });
  const home = path.join(root, 'home');
  const tmp = path.join(root, 'tmp');
  fs.mkdirSync(home);
  fs.mkdirSync(tmp);
  return { root, proc, home, tmp };
}

test('finds the user\'s live processes, leaving out run-server and the dead', () => {
  const w = world({ 10: [UID], 11: [UID, 'Z (zombie)'], 12: [0], 13: [UID] });
  assert.deepEqual(processesOf(UID, new Set([13]), w.proc).sort(), [10]);
});

test('kills what the user left running and removes what it owns, but not run-server, others\' files or the browsers', posixOnly, async () => {
  const w = world({ 20: [UID], 21: [UID], 22: [1000] });
  const me = process.getuid();
  // Files the user owns are those whose owner is the test's own uid here.
  fs.mkdirSync(path.join(w.home, '.pki', 'nssdb'), { recursive: true });
  fs.writeFileSync(path.join(w.home, '.pki', 'nssdb', 'cert9.db'), 'planted');
  fs.mkdirSync(path.join(w.home, '.cache', 'ms-playwright', 'chromium-1'), { recursive: true });
  fs.writeFileSync(path.join(w.home, '.cache', 'fontconfig'), 'planted');
  fs.writeFileSync(path.join(w.tmp, 'planted'), 'x');
  fs.symlinkSync('/etc/passwd', path.join(w.tmp, 'link'));
  const killed = [];
  const kill = (pid, sig) => {
    killed.push([pid, sig]);
    fs.rmSync(path.join(w.proc, String(pid)), { recursive: true }); // it's gone
  };
  const removeFiles = (user) => removeOwnedFiles(user, { tmpDirs: [w.tmp], browsersPath: undefined }).length;
  const result = await sweepUser({ name: 'pwuser1', uid: me, home: w.home }, { keep: [21], kill, procDir: w.proc, wait: 0, removeFiles });
  // uid in /proc is UID, not me: nothing of me runs there, so only the files go.
  assert.deepEqual(killed, []);
  assert.equal(fs.existsSync(path.join(w.home, '.pki')), false);
  assert.equal(fs.existsSync(path.join(w.home, '.cache', 'fontconfig')), false);
  assert.equal(fs.existsSync(path.join(w.home, '.cache', 'ms-playwright', 'chromium-1')), true);
  assert.equal(fs.existsSync(path.join(w.tmp, 'planted')), false);
  assert.equal(fs.existsSync('/etc/passwd'), true);
  assert.equal(fs.existsSync(path.join(w.tmp, 'link')), false);
  assert.ok(result.removed >= 4);

  const again = await sweepUser({ name: 'pwuser1', uid: UID, home: '/' }, { keep: [21], kill, procDir: w.proc, wait: 0, removeFiles: () => 0 });
  assert.deepEqual(killed, [[20, 'SIGKILL']]);
  assert.equal(again.killed, 1);
  assert.ok(fs.existsSync(path.join(w.proc, '21')) && fs.existsSync(path.join(w.proc, '22')));
});

test('leaves the browsers\' install alone wherever PLAYWRIGHT_BROWSERS_PATH puts it', posixOnly, async () => {
  const w = world({});
  const browsers = path.join(w.tmp, 'ms-playwright');
  fs.mkdirSync(path.join(browsers, 'chromium-1'), { recursive: true });
  fs.writeFileSync(path.join(w.tmp, 'other'), 'x');
  removeOwnedFiles({ name: 'u', uid: process.getuid(), home: '/' }, { tmpDirs: [w.tmp], browsersPath: browsers });
  assert.equal(fs.existsSync(path.join(browsers, 'chromium-1')), true);
  assert.equal(fs.existsSync(path.join(w.tmp, 'other')), false);
});
