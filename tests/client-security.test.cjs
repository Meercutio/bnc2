const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

const source = fs.readFileSync('cmd/server/web/app.js', 'utf8');
function clientFunction(name, calls) {
  const match = source.match(new RegExp(`async function ${name}\\([^]*?\\n    }`));
  assert.ok(match, `client function ${name} exists`);
  const context = { HTTP_BASE: 'https://game.test', fetch: async (url, options) => {
    calls.push({url, options});
    return {ok: true, status: 200, text: async () => '{}'};
  }};
  vm.createContext(context);
  vm.runInContext(`${match[0]}; this.call = ${name};`, context);
  return context.call;
}

test('auth POST and matchmaking send the CSRF header; GET stays simple', async () => {
  const calls = [];
  const api = clientFunction('api', calls);
  await api('/api/auth/login', {method: 'POST', body: '{}'});
  await api('/api/auth/logout', {method: 'POST'});
  await api('/api/me');
  await clientFunction('matchmakingJoin', calls)();
  for (const i of [0, 1, 3]) {
    assert.equal(calls[i].options.headers['X-Requested-With'], 'XMLHttpRequest');
    assert.equal(calls[i].options.credentials, 'same-origin');
  }
  assert.equal(calls[2].options.headers['X-Requested-With'], undefined);
  assert.equal(calls[0].options.headers['Content-Type'], 'application/json');
});
