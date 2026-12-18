import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { createInterface } from 'node:readline';
import { setTimeout, clearTimeout } from 'node:timers';

// Exercises the desktop executable itself. It never installs a connector.
export class EmbeddedMcpClient {
  pending = new Map();
  sequence = 0;
  errors = '';

  constructor(session, name) {
    this.name = name;
    this.child = spawn(session.path, ['--mcp', '--server', session.apiURL], {
      windowsHide: true,
      env: { ...process.env, ...session.environment },
      stdio: ['pipe', 'pipe', 'pipe'],
    });
    this.exited = new Promise((resolve) => this.child.once('close', resolve));
    this.child.stderr.on('data', (chunk) => {
      this.errors = (this.errors + chunk).slice(-8192);
    });
    this.child.once('error', (error) => this.rejectPending(error));
    this.child.once('close', (code) => {
      this.rejectPending(Error(`${name} MCP exited (${code}): ${this.errors}`));
    });
    createInterface({ input: this.child.stdout }).on('line', (line) => {
      try {
        const reply = JSON.parse(line);
        const pending = this.pending.get(reply.id);
        if (!pending) return;
        this.pending.delete(reply.id);
        clearTimeout(pending.timeout);
        if (reply.error) pending.reject(Error(JSON.stringify(reply.error)));
        else pending.resolve(reply.result);
      } catch (error) {
        this.rejectPending(Error('Invalid MCP stdout', { cause: error }));
      }
    });
  }

  rejectPending(error) {
    for (const pending of this.pending.values()) {
      clearTimeout(pending.timeout);
      pending.reject(error);
    }
    this.pending.clear();
  }

  request(method, params = {}) {
    const id = ++this.sequence;
    return new Promise((resolve, reject) => {
      const timeout = setTimeout(() => {
        this.pending.delete(id);
        reject(Error(`${this.name}: ${method} timed out`));
      }, 60000);
      this.pending.set(id, { resolve, reject, timeout });
      this.child.stdin.write(
        JSON.stringify({ jsonrpc: '2.0', id, method, params }) + '\n',
      );
    });
  }

  async initialize(protocolVersion) {
    const hello = await this.request('initialize', {
      protocolVersion,
      capabilities: {},
      clientInfo: { name: this.name, version: 'synthetic-validation' },
    });
    assert.equal(hello.serverInfo.name, 'flashflow');
    assert.equal(hello.protocolVersion, protocolVersion);
    this.child.stdin.write(
      JSON.stringify({ jsonrpc: '2.0', method: 'notifications/initialized' }) +
        '\n',
    );
    const catalogue = await this.request('tools/list');
    assert.equal(catalogue.tools.length, 46);
    return catalogue.tools;
  }

  async tool(name, args = {}) {
    const result = await this.request('tools/call', { name, arguments: args });
    if (result.isError)
      throw Error(`${name}: ${JSON.stringify(result.content)}`);
    return JSON.parse(
      result.content.find((block) => block.type === 'text').text,
    );
  }

  async close() {
    this.child.stdin.end();
    const timeout = setTimeout(() => this.child.kill(), 10000);
    const code = await this.exited;
    clearTimeout(timeout);
    assert.equal(code, 0, this.errors);
  }
}
