import assert from 'node:assert/strict';
import { execFileSync, spawn } from 'node:child_process';
import { once } from 'node:events';
import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import { createServer } from 'node:net';

async function until(predicate, description) {
  for (let attempt = 0; attempt < 100; attempt++) {
    if (await predicate()) return;
    await delay(70);
  }
  throw new Error('Timed out: ' + description);
}

async function connect(child) {
  let info = '';
  let failure;
  child.stderr.on('data', chunk => { info += chunk; });
  child.once('error', error => { failure = error; });
  await until(() => {
    if (failure) throw failure;
    return info.includes('DevTools listening on ws://127.0.0.1:');
  }, 'local browser started');
  const port = /DevTools listening on ws:\/\/127\.0\.0\.1:(\d+)/.exec(info)[1];
  const tabs = await (await fetch('http://127.0.0.1:' + port + '/json/list')).json();
  const socket = new WebSocket(tabs.find(item => item.type === 'page').webSocketDebuggerUrl);
  await once(socket, 'open');
  let sequence = 0;
  const pending = new Map();
  socket.addEventListener('message', event => {
    const result = JSON.parse(event.data);
    if (pending.has(result.id)) pending.get(result.id)(result);
  });
  async function send(method, params = {}) {
    const id = ++sequence;
    let timer;
    const reply = await new Promise((resolve, reject) => {
      timer = setTimeout(() => reject(new Error('Browser request timed out: ' + method)), 8_000);
      pending.set(id, resolve);
      socket.send(JSON.stringify({ id, method, params }));
    }).finally(() => {
      clearTimeout(timer);
      pending.delete(id);
    });
    if (reply.error) throw new Error(reply.error.message);
    return reply.result;
  }
  return {
    close: () => socket.close(), send,
    async evaluate(action) {
      const outcome = await send('Runtime.evaluate', {
        expression: '(' + action.toString() + ')()', returnByValue: true, awaitPromise: true,
      });
      if (outcome.exceptionDetails) throw new Error(outcome.exceptionDetails.exception?.description ?? outcome.exceptionDetails.text);
      return outcome.result.value;
    },
  };
}

const directory = await mkdtemp(join(tmpdir(), 'ribbonrelay-browser-'));
const address = createServer().listen(0, '127.0.0.1');
await once(address, 'listening');
const port = address.address().port;
await new Promise(resolve => address.close(resolve));
const serverBinary = join(directory, process.platform === 'win32' ? 'ribbonrelay.exe' : 'ribbonrelay');
execFileSync('go', ['build', '-o', serverBinary, './cmd/ribbonrelay']);
const server = spawn(serverBinary, ['-addr', '127.0.0.1:' + port, '-catalog', join(directory, 'cards.json')], { stdio: 'ignore' });
const browser = spawn(process.env.CHROMIUM_BIN ?? 'chromium', [
  '--headless', '--disable-gpu', '--remote-debugging-port=0', '--remote-debugging-address=127.0.0.1',
  '--window-size=1360,1024', '--user-data-dir=' + join(directory, 'profile'), 'about:blank',
], { stdio: ['ignore', 'ignore', 'pipe'] });
const finished = new Promise(resolve => browser.once('close', resolve));
const exited = new Promise(resolve => server.once('close', resolve));
const origin = 'http://127.0.0.1:' + port;
let page;
try {
  await until(() => fetch(origin + '/healthz').then(res => res.ok).catch(() => false), 'weaving service');
  page = await connect(browser);
  const evaluate = page.evaluate;
  await page.send('Page.navigate', { url: origin });
  await until(() => evaluate(() => document.querySelector('#draft [name=width]')?.value === '5'), 'editor is ready');
  await evaluate(() => document.querySelector('#draft').requestSubmit());
  await until(() => evaluate(() => document.querySelector('#plan-view canvas')), 'rendered actual weave');
  await evaluate(() => document.querySelector('#create-order').click());
  await until(() => evaluate(() => document.querySelector('#order-view .order-name')), 'first order');
  await evaluate(() => document.querySelector('#work').requestSubmit());
  await until(() => evaluate(() => document.querySelector('#studio-status').textContent.includes('已确认本批 2')), 'confirmed two real woven picks');
  await evaluate(() => document.querySelector('#transcript').click());
  await until(() => evaluate(() => document.querySelector('#row-view').textContent.includes('实织确认记录')), 'order transcript');
  await evaluate(() => {
    document.querySelector('[data-panel=resize]').click();
    const form = document.querySelector('#width-form');
    form.elements.namedItem('width').value = '3';
    form.elements.namedItem('anchor').value = 'right';
    form.requestSubmit();
  });
  await until(() => evaluate(() => document.querySelectorAll('#resize-comparison canvas').length === 2), 'original and resized proof');
  assert.match(await evaluate(() => document.querySelector('#resize-numbers').textContent), /裁去-1 至 0/);
  await evaluate(() => document.querySelector('#adopt-width').click());
  assert.equal(await evaluate(() => document.querySelector('#draft [name=width]').value), '3');
  await evaluate(() => {
    document.querySelector('[data-panel=library]').click();
    const form = document.querySelector('#card-form');
    form.elements.namedItem('name').value = '蓝边打样';
    form.elements.namedItem('maker').value = '样稿织工';
    form.elements.namedItem('tags').value = '试织';
    form.requestSubmit();
  });
  await until(() => evaluate(() => document.querySelector('#history').textContent.includes('第 1 版')), 'file-backed draft catalog');
  await evaluate(() => {
    document.querySelector('[data-panel=studio]').click();
    document.querySelector('#draft [name=picks]').value = '7';
    document.querySelector('[data-panel=library]').click();
    const form = document.querySelector('#card-form');
    form.elements.namedItem('change').value = '减一道纬';
    form.requestSubmit();
  });
  await until(() => evaluate(() => document.querySelector('#history').textContent.includes('第 2 版')), 'revision added');
  await evaluate(() => {
    const controls = document.querySelectorAll('#history table tbody tr button');
    controls[2].click();
  });
  assert.equal(await evaluate(() => document.querySelector('#draft [name=picks]').value), '8');
  await evaluate(() => {
    document.querySelector('[data-panel=materials]').click();
    document.querySelector('#estimator').requestSubmit();
  });
  await until(() => evaluate(() => document.querySelector('#material-result').textContent.includes('整批总用量')), 'material quantity report');
  await evaluate(() => {
    document.querySelector('[data-panel=finish]').click();
    document.querySelector('#finish-form').requestSubmit();
  });
  await until(() => evaluate(() => document.querySelector('#finish-status').textContent.includes('24 个可见交点')), 'finished weave construction stats');
  await page.send('Page.reload');
  await until(() => evaluate(() => document.querySelector('#draft [name=width]')?.value === '5'), 'real page reloaded');
  await evaluate(() => document.querySelector('[data-panel=library]').click());
  await until(() => evaluate(() => document.querySelector('#cards').textContent.includes('蓝边打样')), 'catalog entries reopened');
  console.log('PASS: real weave preview and order, committed two picks, anchored resize, catalog revisions and loading history, yarn estimate and surface analysis');
} finally {
  page?.close();
  browser.kill();
  server.kill();
  await Promise.all([finished, exited]);
  await rm(directory, { recursive: true, force: true, maxRetries: 5, retryDelay: 150 });
}
