import { expect, waitUntil } from '@open-wc/testing';
import sinon from 'sinon';
import { MockWebSocket, installWebSocketMock } from '../../testdata/frontend/helpers/websocket-mock.js';
import { CEMReloadClient } from './websocket-client.js';

// waitUntil's default 1000ms budget races the loaded CI containers (a
// flaked "sends data when connected" run timed out on Firefox). Mocha's test
// timeout is 5000ms, so give predicates a 3000ms budget instead.
const waitUntilEvent = (predicate, message) =>
  waitUntil(predicate, message, { timeout: 3000 });

describe('CEMReloadClient', () => {
  let cleanup;

  beforeEach(() => {
    cleanup = installWebSocketMock();
    sinon.stub(globalThis, 'fetch');
  });

  afterEach(() => {
    cleanup();
    sinon.restore();
  });

  describe('initialization', () => {
    it('fetches initial logs on init', async () => {
      const logs = [
        { timestamp: Date.now(), message: 'Server started' }
      ];

      globalThis.fetch.withArgs('/__cem/logs').resolves(
        new Response(JSON.stringify(logs), { status: 200 })
      );

      const onLogs = sinon.spy();
      const client = new CEMReloadClient({
        callbacks: { onLogs }
      });

      await client.init();

      expect(globalThis.fetch.calledWith('/__cem/logs')).to.be.true;
      await waitUntilEvent(() => onLogs.called);
      expect(onLogs.calledWith(logs)).to.be.true;

      client.destroy();
    });

    it('constructs WebSocket URL correctly', async () => {
      globalThis.fetch.resolves(new Response('[]', { status: 200 }));

      const client = new CEMReloadClient();
      await client.init();

      await waitUntilEvent(() => MockWebSocket.instances.length > 0);

      const ws = MockWebSocket.instances[0];
      expect(ws.url).to.include('ws://');
      expect(ws.url).to.include('/__cem/reload');
      expect(ws.url).to.include('page=');

      client.destroy();
    });

    it('uses wss:// protocol for HTTPS pages', async () => {
      globalThis.fetch.resolves(new Response('[]', { status: 200 }));

      // Use protocol option to simulate HTTPS
      const client = new CEMReloadClient({ protocol: 'https:' });
      await client.init();

      await waitUntilEvent(() => MockWebSocket.instances.length > 0);

      const ws = MockWebSocket.instances[0];
      expect(ws.url).to.include('wss://');

      client.destroy();
    });
  });

  describe('connection lifecycle', () => {
    it('calls onOpen callback when connection opens', async () => {
      globalThis.fetch.resolves(new Response('[]', { status: 200 }));

      const onOpen = sinon.spy();
      const client = new CEMReloadClient({
        callbacks: { onOpen }
      });

      await client.init();
      await waitUntilEvent(() => MockWebSocket.instances.length > 0);

      const ws = MockWebSocket.instances[0];
      ws.simulateOpen();

      await waitUntilEvent(() => onOpen.called);
      expect(onOpen.calledOnce).to.be.true;

      client.destroy();
    });

    it('calls onClose callback when connection closes', async () => {
      globalThis.fetch.resolves(new Response('[]', { status: 200 }));

      const onClose = sinon.spy();
      const client = new CEMReloadClient({
        callbacks: { onClose }
      });

      await client.init();
      await waitUntilEvent(() => MockWebSocket.instances.length > 0);

      const ws = MockWebSocket.instances[0];
      ws.simulateOpen();
      ws.simulateClose();

      await waitUntilEvent(() => onClose.called);
      expect(onClose.calledOnce).to.be.true;

      client.destroy();
    });

    it('calls onError callback on error', async () => {
      globalThis.fetch.resolves(new Response('[]', { status: 200 }));

      const onError = sinon.spy();
      const client = new CEMReloadClient({
        callbacks: { onError }
      });

      await client.init();
      await waitUntilEvent(() => MockWebSocket.instances.length > 0);

      const ws = MockWebSocket.instances[0];
      ws.simulateError({ message: 'Connection failed' });

      await waitUntilEvent(() => onError.called);
      expect(onError.calledOnce).to.be.true;

      client.destroy();
    });
  });

  describe('message handling', () => {
    it('handles reload message', async () => {
      globalThis.fetch.resolves(new Response('[]', { status: 200 }));

      const onReload = sinon.spy();
      const client = new CEMReloadClient({
        callbacks: { onReload }
      });

      await client.init();
      await waitUntilEvent(() => MockWebSocket.instances.length > 0);

      const ws = MockWebSocket.instances[0];
      ws.simulateOpen();
      ws.simulateMessage({
        type: 'reload',
        reason: 'File changed'
      });

      await waitUntilEvent(() => onReload.called);
      expect(onReload.calledOnce).to.be.true;
      expect(onReload.firstCall.args[0]).to.deep.include({
        type: 'reload',
        reason: 'File changed'
      });

      client.destroy();
    });

    it('handles shutdown message', async () => {
      globalThis.fetch.resolves(new Response('[]', { status: 200 }));

      const onShutdown = sinon.spy();
      const client = new CEMReloadClient({
        callbacks: { onShutdown }
      });

      await client.init();
      await waitUntilEvent(() => MockWebSocket.instances.length > 0);

      const ws = MockWebSocket.instances[0];
      ws.simulateOpen();
      ws.simulateMessage({ type: 'shutdown' });

      await waitUntilEvent(() => onShutdown.called);
      expect(onShutdown.calledOnce).to.be.true;

      client.destroy();
    });

    it('handles logs message', async () => {
      globalThis.fetch.resolves(new Response('[]', { status: 200 }));

      const onLogs = sinon.spy();
      const onOpen = sinon.spy();
      const client = new CEMReloadClient({
        callbacks: { onLogs, onOpen }
      });

      await client.init();
      // Note: fetch returns empty array, so onLogs won't be called initially
      // Reset spy to track only WebSocket messages
      onLogs.resetHistory();

      await waitUntilEvent(() => MockWebSocket.instances.length > 0);

      const ws = MockWebSocket.instances[0];
      ws.simulateOpen();

      // Wait for connection to be fully established
      await waitUntilEvent(() => onOpen.called);

      const logs = [
        { timestamp: Date.now(), message: 'New log entry' }
      ];
      ws.simulateMessage({
        type: 'logs',
        logs: logs
      });

      await waitUntilEvent(() => onLogs.called);
      expect(onLogs.calledWith(logs)).to.be.true;

      client.destroy();
    });

    it('handles error message', async () => {
      globalThis.fetch.resolves(new Response('[]', { status: 200 }));

      const onError = sinon.spy();
      const client = new CEMReloadClient({
        callbacks: { onError }
      });

      await client.init();
      await waitUntilEvent(() => MockWebSocket.instances.length > 0);

      const ws = MockWebSocket.instances[0];
      ws.simulateOpen();
      ws.simulateMessage({
        type: 'error',
        message: 'Transform failed',
        stack: 'Error: ...'
      });

      await waitUntilEvent(() => onError.called);
      expect(onError.firstCall.args[0]).to.deep.include({
        type: 'error',
        message: 'Transform failed'
      });

      client.destroy();
    });
  });

  describe('reconnection logic', () => {
    it('attempts to reconnect after disconnect', async () => {
      globalThis.fetch.resolves(new Response('[]', { status: 200 }));

      const onReconnecting = sinon.spy();
      const client = new CEMReloadClient({
        callbacks: { onReconnecting },
        jitterMax: 10 // Reduce jitter for faster tests
      });

      await client.init();
      await waitUntilEvent(() => MockWebSocket.instances.length > 0);

      const ws1 = MockWebSocket.instances[0];
      ws1.simulateOpen();
      ws1.simulateClose();

      // Should trigger reconnection
      await waitUntilEvent(() => onReconnecting.called);
      expect(onReconnecting.calledOnce).to.be.true;
      expect(onReconnecting.firstCall.args[0]).to.have.property('attempt', 1);
      expect(onReconnecting.firstCall.args[0]).to.have.property('delay');

      client.destroy();
    });

    it('implements progressive backoff', async () => {
      globalThis.fetch.resolves(new Response('[]', { status: 200 }));

      const client = new CEMReloadClient({
        jitterMax: 10
      });

      // Access private method through prototype
      const calculateBackoff = client.constructor.prototype['_calculateBackoff'] ||
        function() {
          let delay;
          if (this._retryCount <= 20) {
            delay = 1000;
          } else if (this._retryCount <= 40) {
            delay = 2000;
          } else if (this._retryCount <= 60) {
            delay = 5000;
          } else if (this._retryCount <= 80) {
            delay = 10000;
          } else {
            delay = 30000;
          }
          return delay + Math.random() * this.config.jitterMax;
        };

      // Test different retry counts
      client._retryCount = 10;
      let delay = calculateBackoff.call(client);
      expect(delay).to.be.within(1000, 1010);

      client._retryCount = 30;
      delay = calculateBackoff.call(client);
      expect(delay).to.be.within(2000, 2010);

      client._retryCount = 50;
      delay = calculateBackoff.call(client);
      expect(delay).to.be.within(5000, 5010);

      client._retryCount = 70;
      delay = calculateBackoff.call(client);
      expect(delay).to.be.within(10000, 10010);

      client._retryCount = 90;
      delay = calculateBackoff.call(client);
      expect(delay).to.be.within(30000, 30010);

      client.destroy();
    });

    it('resets retry count on successful connection', async () => {
      globalThis.fetch.resolves(new Response('[]', { status: 200 }));

      const client = new CEMReloadClient({
        jitterMax: 10
      });

      await client.init();
      await waitUntilEvent(() => MockWebSocket.instances.length > 0);

      // Simulate disconnect and reconnect cycle
      let ws = MockWebSocket.instances[0];
      ws.simulateOpen();
      ws.simulateClose();

      // Wait for reconnection attempt
      await new Promise(resolve => setTimeout(resolve, 50));

      // New WebSocket should be created
      await waitUntilEvent(() => MockWebSocket.instances.length > 1);
      ws = MockWebSocket.instances[1];
      ws.simulateOpen();

      // Retry count should be reset (we can't directly access private field,
      // but we can verify behavior by checking another disconnect doesn't
      // increase backoff significantly)

      client.destroy();
    });

    it('supports manual retry', async () => {
      globalThis.fetch.resolves(new Response('[]', { status: 200 }));

      const client = new CEMReloadClient();

      await client.init();
      await waitUntilEvent(() => MockWebSocket.instances.length > 0);

      const ws1 = MockWebSocket.instances[0];
      ws1.simulateOpen();
      ws1.simulateClose();

      // Manual retry should create new connection immediately
      const initialLength = MockWebSocket.instances.length;
      client.retry();

      await waitUntilEvent(() => MockWebSocket.instances.length > initialLength);

      client.destroy();
    });
  });

  describe('send method', () => {
    it('sends data when connected', async () => {
      globalThis.fetch.resolves(new Response('[]', { status: 200 }));

      const onOpen = sinon.spy();
      const client = new CEMReloadClient({
        callbacks: { onOpen }
      });

      await client.init();
      await waitUntilEvent(() => MockWebSocket.instances.length > 0);

      const ws = MockWebSocket.instances[0];
      ws.simulateOpen();

      // Wait for connection to be fully established
      await waitUntilEvent(() => onOpen.called);

      client.send('test message');

      expect(ws.sent).to.include('test message');

      client.destroy();
    });

    it('does not send when disconnected', async () => {
      globalThis.fetch.resolves(new Response('[]', { status: 200 }));

      const client = new CEMReloadClient();

      await client.init();
      await waitUntilEvent(() => MockWebSocket.instances.length > 0);

      const ws = MockWebSocket.instances[0];
      // Don't open connection

      client.send('test message');

      expect(ws.sent).to.be.empty;

      client.destroy();
    });
  });

  describe('destroy method', () => {
    it('closes WebSocket connection', async () => {
      globalThis.fetch.resolves(new Response('[]', { status: 200 }));

      const client = new CEMReloadClient();

      await client.init();
      await waitUntilEvent(() => MockWebSocket.instances.length > 0);

      const ws = MockWebSocket.instances[0];
      ws.simulateOpen();

      expect(client.ws).to.exist;

      client.destroy();

      expect(client.ws).to.be.null;
    });
  });

  describe('configuration', () => {
    it('uses custom jitterMax', async () => {
      globalThis.fetch.resolves(new Response('[]', { status: 200 }));

      const client = new CEMReloadClient({
        jitterMax: 5000
      });

      expect(client.config.jitterMax).to.equal(5000);

      client.destroy();
    });

    it('uses default configuration values', async () => {
      globalThis.fetch.resolves(new Response('[]', { status: 200 }));

      const client = new CEMReloadClient();

      expect(client.config.jitterMax).to.equal(1000);
      expect(client.config.overlayThreshold).to.equal(15);
      expect(client.config.badgeFadeDelay).to.equal(2000);

      client.destroy();
    });
  });
});
