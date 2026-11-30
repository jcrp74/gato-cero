import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import { fileURLToPath } from 'node:url';
import vm from 'node:vm';

const corePath = fileURLToPath(new URL('../extension/core.js', import.meta.url));
const coreTestPath = fileURLToPath(new URL('core.test.js', import.meta.url));
const bridgePath = fileURLToPath(new URL('../extension/gato-bridge.js', import.meta.url));

const coreCode = fs.readFileSync(corePath, 'utf8');
const coreTestCode = fs.readFileSync(coreTestPath, 'utf8');
const bridgeCode = fs.readFileSync(bridgePath, 'utf8');

test('core.test.js suite original', () => {
  const coreContext = vm.createContext({});
  vm.runInContext(coreCode, coreContext);
  const core = coreContext.AlexaTimersCore;

  const testContext = vm.createContext({ AlexaTimersCore: core });
  vm.runInContext(coreTestCode, testContext);
  const tests = testContext.AlexaTimersTests;

  const results = tests.run();
  assert.strictEqual(results.passed, results.total);
  assert(results.results.every(r => r.ok));
});

test('reportPoll: pollOk true, empty notifications', async () => {
  const bridgeContext = vm.createContext({});
  vm.runInContext(bridgeCode, bridgeContext);
  const bridge = bridgeContext.AlexaGatoBridge;

  const sentFrames = [];
  const sendNative = (host, msg) => {
    sentFrames.push(msg);
    return Promise.resolve();
  };

  const result = await bridge.reportPoll({
    pollOk: true,
    rawNotifications: [],
    extensionId: 'njnilegieoakpmdaeedcplhnniamphbo',
    sendNative,
  });

  assert.strictEqual(result.sent, true);
  assert.strictEqual(sentFrames.length, 1);
  const frame = sentFrames[0];
  assert.strictEqual(frame.schema, 'gato-heartbeat-v1');
  assert.strictEqual(frame.apps[0].app_id, 'alexa');
  assert.strictEqual(frame.apps[0].status, 'ok');
  assert.strictEqual(frame.apps[0].needs_login, false);
});

test('reportPoll: auth error', async () => {
  const bridgeContext = vm.createContext({});
  vm.runInContext(bridgeCode, bridgeContext);
  const bridge = bridgeContext.AlexaGatoBridge;

  const sentFrames = [];
  const sendNative = (host, msg) => {
    sentFrames.push(msg);
    return Promise.resolve();
  };

  const result = await bridge.reportPoll({
    pollOk: false,
    error: { kind: 'auth', message: '401' },
    extensionId: 'njnilegieoakpmdaeedcplhnniamphbo',
    sendNative,
  });

  assert.strictEqual(result.sent, true);
  assert.strictEqual(sentFrames.length, 1);
  const frame = sentFrames[0];
  assert.strictEqual(frame.apps[0].status, 'auth_wall');
  assert.strictEqual(frame.apps[0].needs_login, true);
});

test('reportPoll: parse error with sensitive data', async () => {
  const bridgeContext = vm.createContext({});
  vm.runInContext(bridgeCode, bridgeContext);
  const bridge = bridgeContext.AlexaGatoBridge;

  const sentFrames = [];
  const sendNative = (host, msg) => {
    sentFrames.push(msg);
    return Promise.resolve();
  };

  const result = await bridge.reportPoll({
    pollOk: false,
    error: { kind: 'parse', message: 'bad json' },
    rawNotifications: { csrf: 'secreto123', notifications: 'bad' },
    extensionId: 'njnilegieoakpmdaeedcplhnniamphbo',
    sendNative,
  });

  assert.strictEqual(result.sent, true);
  assert.strictEqual(sentFrames.length, 2);
  const captureRot = sentFrames[0];
  const heartbeat = sentFrames[1];
  assert.strictEqual(captureRot.event, 'capture_rot');
  assert.strictEqual(heartbeat.schema, 'gato-heartbeat-v1');
  assert.doesNotMatch(JSON.stringify(captureRot), /secreto123/);
  assert.doesNotMatch(JSON.stringify(heartbeat), /secreto123/);
});

test('reportPoll: transient error', async () => {
  const bridgeContext = vm.createContext({});
  vm.runInContext(bridgeCode, bridgeContext);
  const bridge = bridgeContext.AlexaGatoBridge;

  const result = await bridge.reportPoll({
    pollOk: false,
    error: { kind: 'rate' },
  });

  assert.strictEqual(result.sent, false);
  assert.strictEqual(result.outcome.status, 'transient');
});

test('reportPoll: native host not found', async () => {
  const bridgeContext = vm.createContext({});
  vm.runInContext(bridgeCode, bridgeContext);
  const bridge = bridgeContext.AlexaGatoBridge;

  const sendNative = () => Promise.reject(new Error('Specified native messaging host not found'));

  const result = await bridge.reportPoll({
    pollOk: true,
    rawNotifications: [],
    extensionId: 'njnilegieoakpmdaeedcplhnniamphbo',
    sendNative,
  });

  assert.strictEqual(result.sent, false);
});
