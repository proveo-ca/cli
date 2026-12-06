#!/usr/bin/env node
// SPEC: _spec/defs/codex/codex-topology.puml
'use strict';

const fs = require('node:fs');
const path = require('node:path');
const { spawn } = require('node:child_process');
const { createInterface } = require('node:readline');
const { DatabaseSync, backup } = require('node:sqlite');

const database = /^[^.][^/]*\.(?:sqlite|sqlite3|db)$/;
const generation = /^generation-[A-Za-z0-9_-]+$/;
const baselineFile = '.proveo-sqlite-base';

function optionalText(file) {
  try {
    return fs.readFileSync(file, 'utf8').trim();
  } catch (error) {
    if (error.code === 'ENOENT') return null;
    throw error;
  }
}

function databases(dir) {
  return fs.readdirSync(dir, { withFileTypes: true })
    .filter(entry => database.test(entry.name) && entry.isFile())
    .map(entry => entry.name).sort();
}

function open(file) {
  const db = new DatabaseSync(file, { readOnly: true });
  try {
    db.exec('PRAGMA busy_timeout = 3000');
    return db;
  } catch (error) {
    db.close();
    throw error;
  }
}

function validate(file) {
  const db = open(file);
  try {
    const rows = db.prepare('PRAGMA quick_check').all();
    if (rows.length !== 1 || rows[0].quick_check !== 'ok') {
      throw new Error('SQLite quick_check failed');
    }
  } finally {
    db.close();
  }
}

function flush(file) {
  const fd = fs.openSync(file, 'r');
  try {
    fs.fsyncSync(fd);
  } finally {
    fs.closeSync(fd);
  }
}

async function snapshot(src, dst) {
  const names = databases(src);
  const sources = [];
  try {
    for (const name of names) {
      const source = open(path.join(src, name));
      const tracked = { name, source };
      sources.push(tracked);
      tracked.version = source.prepare('PRAGMA data_version').get().data_version;
    }
    for (const { name, source } of sources) {
      const target = path.join(dst, name);
      try {
        await backup(source, target);
        const db = new DatabaseSync(target);
        try {
          db.exec('PRAGMA journal_mode = DELETE');
        } finally {
          db.close();
        }
        validate(target);
        fs.chmodSync(target, 0o600);
        flush(target);
      } catch (error) {
        throw new Error(`${name}: ${error.message}`, { cause: error });
      }
    }
    const changed = sources.some(({ source, version }) =>
      source.prepare('PRAGMA data_version').get().data_version !== version);
    if (changed || names.join('\0') !== databases(src).join('\0')) {
      throw new Error('Codex SQLite stores changed during capture; retry after writers stop');
    }
    flush(dst);
  } finally {
    for (const { source } of sources) source.close();
  }
}

function legacyCurrent(store) {
  const value = optionalText(path.join(store, 'current'));
  if (value === null) return 'legacy';
  if (!generation.test(value)) throw new Error('invalid Codex SQLite generation pointer');
  return value;
}

function successor(store, base) {
  return path.join(store, 'next-' + base);
}

function current(store) {
  const seen = new Set();
  let base = 'legacy';
  for (;;) {
    const next = optionalText(path.join(successor(store, base), 'generation'));
    if (next === null) return base;
    if (!generation.test(next) || seen.has(next)) {
      throw new Error('invalid Codex SQLite generation chain');
    }
    seen.add(next);
    base = next;
  }
}

function restoreSource(host, store, base) {
  if (base !== 'legacy') return path.join(store, base);
  const root = path.dirname(store);
  for (const previousStore of [path.join(root, 'v2'), root]) {
    const previous = legacyCurrent(previousStore);
    if (previous !== 'legacy') return path.join(previousStore, previous);
  }
  return host;
}

async function save(host, guest, store) {
  const base = optionalText(path.join(guest, baselineFile));
  const hasDatabases = databases(guest).length > 0;
  if (base === null) {
    if (!hasDatabases && databases(restoreSource(host, store, current(store))).length === 0) return;
    throw new Error('this guest has no verified SQLite restore baseline; its history stays in the sandbox');
  }
  if (!hasDatabases) return;
  const staged = fs.mkdtempSync(path.join(store, 'generation-'));
  try {
    await snapshot(guest, staged);
  } catch (error) {
    fs.rmSync(staged, { recursive: true });
    throw error;
  }
  try {
    publish(guest, store, path.basename(staged), base);
  } catch (error) {
    throw new Error(`${error.message}; validated snapshot retained at ${staged}`, { cause: error });
  }
}

function publish(guest, store, name, base) {
  const live = current(store);
  if (base !== live) throw new Error(`SQLite save conflicts with ${live}`);
  const staged = path.join(store, name);
  const claim = path.join(staged, 'publication');
  fs.mkdirSync(claim, { mode: 0o700 });
  const pointer = path.join(claim, 'generation');
  fs.writeFileSync(pointer, name, { mode: 0o600 });
  flush(pointer);
  flush(claim);
  flush(staged);
  flush(store);
  try {
    fs.renameSync(claim, successor(store, base));
  } catch (error) {
    if (error.code !== 'EEXIST' && error.code !== 'ENOTEMPTY') throw error;
    throw new Error(`SQLite save conflicts with ${current(store)}`, { cause: error });
  }
  flush(store);
  fs.writeFileSync(path.join(guest, baselineFile), name, { mode: 0o600 });
}

async function restore(host, guest, store) {
  const marker = path.join(guest, baselineFile);
  if (databases(guest).length > 0) {
    if (optionalText(marker) === null) {
      throw new Error('existing guest SQLite files preserved; this guest has no verified restore baseline');
    }
    return;
  }
  const base = current(store);
  const source = restoreSource(host, store, base);
  const staged = fs.mkdtempSync(path.join(guest, '.proveo-sqlite-restore-'));
  const installed = [];
  try {
    await snapshot(source, staged);
    for (const name of databases(staged)) {
      const dest = path.join(guest, name);
      fs.linkSync(path.join(staged, name), dest);
      installed.push(dest);
    }
    fs.writeFileSync(marker, base, { mode: 0o600 });
  } catch (error) {
    for (const file of installed) fs.unlinkSync(file);
    throw error;
  } finally {
    fs.rmSync(staged, { recursive: true });
  }
}

function rollout(dir, thread) {
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const child = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      const result = rollout(child, thread);
      if (result) return result;
    } else if (entry.isFile() && entry.name.endsWith(`-${thread}.jsonl`)) {
      return child;
    }
  }
  return null;
}

async function resumeProbe(home, thread, rolloutPath) {
  const proc = spawn('codex', ['-c', `sqlite_home=${JSON.stringify(home)}`, 'app-server'], {
    env: { ...process.env, CODEX_HOME: home, CODEX_SQLITE_HOME: home },
    stdio: ['pipe', 'pipe', 'ignore'],
  });
  const send = message => proc.stdin.write(JSON.stringify(message) + '\n');
  return await new Promise((resolve, reject) => {
    let outcome;
    let shutdown;
    const timer = setTimeout(() => finish(new Error('Codex resume probe timed out')), 15000);
    function finish(error, turns) {
      if (outcome) return;
      clearTimeout(timer);
      outcome = { error, turns };
      proc.stdin.end();
      shutdown = setTimeout(() => proc.kill('SIGKILL'), 2000);
    }
    proc.on('error', reject);
    proc.on('close', () => {
      clearTimeout(timer);
      clearTimeout(shutdown);
      if (!outcome) reject(new Error('Codex app-server exited before verifying resume'));
      else if (outcome.error) reject(outcome.error);
      else resolve(outcome.turns);
    });
    proc.stdin.on('error', error => finish(error));
    createInterface({ input: proc.stdout }).on('line', line => {
      let message;
      try {
        message = JSON.parse(line);
      } catch {
        finish(new Error('Codex returned an invalid app-server response'));
        return;
      }
      if (message.id === 1 && message.result) {
        send({ method: 'initialized' });
        send({ id: 2, method: 'thread/resume', params: { threadId: thread, path: rolloutPath } });
      } else if (message.id === 2 && message.result?.thread?.id === thread) {
        const turns = message.result.thread.turns?.length ?? 0;
        finish(turns > 0 ? null : new Error('Codex resumed without history turns'), turns);
      } else if (message.id === 1 || message.id === 2) {
        const type = message.error?.data?.type;
        finish(new Error(type === 'modelProviderNotConfigured'
          ? 'the rollout requires a model provider absent from the staged config'
          : 'Codex could not resume the staged history'));
      }
    });
    send({ id: 1, method: 'initialize', params: {
      clientInfo: { name: 'proveo-history-recovery', version: '1' },
      capabilities: { experimentalApi: true },
    } });
  });
}

async function recover(host, guest, store, thread, source = 'rollout') {
  if (!/^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i.test(thread)) {
    throw new Error('expected a Codex thread UUID');
  }
  if (source !== 'rollout' && source !== 'snapshot') {
    throw new Error('recovery source must be rollout or snapshot');
  }
  const sessions = path.join(guest, 'sessions');
  const saved = path.join(host, 'sessions');
  const local = fs.existsSync(sessions) ? rollout(sessions, thread) : null;
  const retained = !local && fs.existsSync(saved) ? rollout(saved, thread) : null;
  const file = local || retained;
  if (!file) throw new Error(`no retained rollout found for ${thread}`);
  const stage = fs.mkdtempSync(path.join(store, 'recovery-'));
  try {
    if (source === 'snapshot') {
      const base = current(store);
      const snapshotSource = restoreSource(host, store, base);
      if (snapshotSource === host) throw new Error('no published SQLite generation');
      await snapshot(snapshotSource, stage);
    }
    const config = path.join(guest, 'config.toml');
    if (fs.existsSync(config)) {
      const copy = path.join(stage, 'config.toml');
      fs.copyFileSync(config, copy);
      fs.chmodSync(copy, 0o600);
    }
    const dest = path.join(stage, 'sessions', path.relative(local ? sessions : saved, file));
    fs.mkdirSync(path.dirname(dest), { recursive: true, mode: 0o700 });
    fs.copyFileSync(file, dest);
    fs.chmodSync(dest, 0o600);
    const turns = await resumeProbe(stage, thread, dest);
    console.log(`Recovered ${thread} with ${turns} turn(s) in staged Codex home ${stage}`);
  } catch (error) {
    throw new Error(`staged recovery at ${stage}: ${error.message}`, { cause: error });
  }
}

async function main() {
  const [mode, host, guest, thread, source] = process.argv.slice(2);
  if (!host || !guest || !['save', 'restore', 'recover'].includes(mode)) {
    throw new Error('usage: history-state.cjs save|restore|recover host-codex-home guest-codex-home [thread] [rollout|snapshot]');
  }
  const store = path.join(host, '.proveo-sqlite', 'v3');
  fs.mkdirSync(guest, { recursive: true, mode: 0o700 });
  fs.mkdirSync(store, { recursive: true, mode: 0o700 });
  if (mode === 'save') await save(host, guest, store);
  else if (mode === 'restore') await restore(host, guest, store);
  else await recover(host, guest, store, thread, source);
}

main().catch(error => {
  console.error(`proveo: Codex history: ${error.message}`);
  process.exitCode = 1;
});
