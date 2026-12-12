'use strict';

// Between two checks on a slot, everything the slot's own user left behind goes: a check that got code running
// as that user (a browser exploit, say) could otherwise leave a process watching the next check's browser, or plant
// files the next browser reads (~/.pki/nssdb certificates, ~/.fonts, ~/.config). Linux only (it reads /proc), and
// only for a user no other slot shares: with one user for every slot, another slot's live browser is that user's.

const fs = require('node:fs');
const path = require('node:path');

const ROUNDS = 5; // a process can fork while a round kills; each round finds what the one before missed
const TMP_DIRS = ['/tmp', '/var/tmp', '/dev/shm'];

// The pids whose real uid is uid, leaving out keep (the run-server itself).
function processesOf(uid, keep, procDir = '/proc') {
  const found = [];
  let entries;
  try {
    entries = fs.readdirSync(procDir);
  } catch {
    return found;
  }
  for (const entry of entries) {
    if (!/^\d+$/.test(entry)) continue;
    const pid = Number(entry);
    if (keep.has(pid)) continue;
    let status;
    try {
      status = fs.readFileSync(path.join(procDir, entry, 'status'), 'utf8');
    } catch {
      continue; // gone already
    }
    if (/^State:\s+[ZX]/m.test(status)) continue; // already dead, waiting for its parent to reap it
    const m = /^Uid:\s+(\d+)/m.exec(status);
    if (m && Number(m[1]) === uid) found.push(pid);
  }
  return found;
}

// Whether full is one of protect, or a folder that holds one.
function holdsProtected(full, protect) {
  return protect.some((p) => p === full || p.startsWith(full + path.sep));
}

// Removes the entries of dir that uid owns (lstat: a link is removed, never followed). A folder that holds a
// protected path (the browsers' install, when it is under the user's home) is gone through instead.
function removeOwned(dir, uid, removed, protect = []) {
  let entries;
  try {
    entries = fs.readdirSync(dir);
  } catch {
    return;
  }
  for (const entry of entries) {
    const full = path.join(dir, entry);
    try {
      const st = fs.lstatSync(full);
      if (holdsProtected(full, protect)) {
        if (st.isDirectory() && !protect.includes(full)) removeOwned(full, uid, removed, protect);
        continue;
      }
      if (st.uid !== uid) continue;
      fs.rmSync(full, { recursive: true, force: true });
      removed.push(full);
    } catch {}
  }
}

// What user owns in its home and the temporary folders, removed, leaving the browsers' install alone. Returns the
// removed paths.
function removeOwnedFiles(user, { tmpDirs = TMP_DIRS, browsersPath = process.env.PLAYWRIGHT_BROWSERS_PATH } = {}) {
  const removed = [];
  const protect = [];
  if (browsersPath && browsersPath !== '0') protect.push(path.resolve(browsersPath));
  // Never the root of the file system, nor a home another user owns (a user without a home of its own has '/').
  if (user.home && user.home !== '/') {
    try {
      const inHome = [...protect, path.join(user.home, '.cache', 'ms-playwright')];
      if (fs.lstatSync(user.home).uid === user.uid) removeOwned(user.home, user.uid, removed, inHome);
    } catch {}
  }
  for (const dir of tmpDirs) removeOwned(dir, user.uid, removed, protect);
  return removed;
}

// The same, run as user itself in a child process: root in the runner container keeps no CAP_DAC_OVERRIDE or
// CAP_FOWNER to remove another user's files with. Resolves to the number of paths removed.
function removeOwnedFilesAs(user, opts = {}) {
  if (typeof process.getuid === 'function' && process.getuid() === user.uid) {
    return Promise.resolve(removeOwnedFiles(user, opts).length);
  }
  const { spawn } = require('node:child_process');
  return new Promise((resolve, reject) => {
    const args = JSON.stringify({ user: { uid: user.uid, home: user.home }, browsersPath: opts.browsersPath ?? process.env.PLAYWRIGHT_BROWSERS_PATH ?? '' });
    const child = spawn(process.execPath, [__filename, args], {
      uid: user.uid, gid: user.gid, env: { PATH: '/usr/bin:/bin' }, stdio: ['ignore', 'pipe', 'ignore'], cwd: '/',
    });
    let out = '';
    child.stdout.setEncoding('utf8').on('data', (c) => { out += c; });
    child.on('error', reject);
    child.on('exit', (code) => (code === 0 ? resolve(Number(out.trim()) || 0) : reject(new Error(`clean-up exited with ${code}`))));
  });
}

// Kills every process of user (from /etc/passwd: { name, uid, gid, home }) but keep's, then removes what it owns in
// its home and the temporary folders, as user. Returns { killed, removed } (removed: a count).
async function sweepUser(user, { keep = [], kill = process.kill, procDir = '/proc', wait = 100, removeFiles = removeOwnedFilesAs } = {}) {
  const keepSet = new Set(keep.filter((pid) => Number.isInteger(pid)));
  const killed = new Set();
  for (let round = 0; round < ROUNDS; round++) {
    const pids = processesOf(user.uid, keepSet, procDir);
    if (!pids.length) break;
    for (const pid of pids) {
      try {
        kill(pid, 'SIGKILL');
        killed.add(pid);
      } catch {}
    }
    await new Promise((resolve) => setTimeout(resolve, wait));
  }
  const removed = await removeFiles(user);
  return { killed: killed.size, removed };
}

// Run as a script (by removeOwnedFilesAs, as the slot's user): node sweep.js '{"user":{...},"browsersPath":"..."}'.
if (require.main === module) {
  const { user, browsersPath } = JSON.parse(process.argv[2]);
  process.stdout.write(String(removeOwnedFiles(user, { browsersPath }).length));
}

module.exports = { sweepUser, processesOf, removeOwnedFiles, removeOwnedFilesAs };
