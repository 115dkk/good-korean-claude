// The plugin in a real Claude Code, with a stand-in for the API: does each hook start, and does its answer arrive?
//   node test/claude-code.mjs <plugin folder>
// The stand-in plays both models. As the one that works it writes a file with an em-dash, one that the judge refuses and one that is good, and
// then ends with an English answer and with a Korean one. As the judge it refuses the second file. No account is needed, and nothing leaves
// this computer.
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { once } from 'node:events';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, realpathSync, rmSync } from 'node:fs';
import { createServer } from 'node:http';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';

// Windows may name the folder in the short form (RUNNER~1), and then Claude Code takes the files for others than those of the project.
const root = realpathSync.native(mkdtempSync(join(tmpdir(), 'plugin-')));
const [home, work] = ['home', 'work'].map((name) => join(root, name));
for (const folder of [home, work]) mkdirSync(folder);
const write = (name, content) => ({ type: 'tool_use', id: `toolu_${name}`, name: 'Write', input: { file_path: join(work, name), content } });
const quote = '기회의 창';
const steps = [
  write('dash.md', '한국어 문장 \u2014 끝.\n'),
  write('refused.md', `지금은 ${quote}이 열렸습니다.\n`),
  write('good.md', '지금이 기회입니다.\n'),
  { type: 'text', text: 'This answer is written in English only, all of it.' },
  { type: 'text', text: '한국어로 다시 썼습니다.' },
];

const heard = [];
const judged = [];
const text = (block) => (typeof block === 'string' ? block : (block.text ?? [block.content ?? ''].flat().map(text).join('\n')));
const all = (blocks) => [blocks ?? ''].flat().map(text).join('\n');

function answer(ask) {
  const system = all(ask.system);
  if (system.includes('You are a gate that judges Korean text')) {
    // The answer has already been given; what follows only ends the turn.
    if (ask.messages.length > 2) return { type: 'text', text: 'ok' };
    const given = ask.messages.map(({ content }) => all(content)).join('\n');
    judged.push({ system, given, by: `${ask.model}, ${ask.output_config?.effort}` });
    const findings = given.includes(quote) ? [{ quote, rule: "'창'에는 기회라는 뜻이 없습니다.", fix: '지금이 기회입니다.' }] : [];
    const input = { verdict: findings.length ? 'deny' : 'allow', findings };
    return { type: 'tool_use', id: `toolu_judge${judged.length}`, name: 'StructuredOutput', input };
  }
  // Only the conversation itself has tools with it.
  if (!ask.tools?.some(({ name }) => name === 'Write')) return { type: 'text', text: 'ok' };
  heard.push(all(ask.messages.at(-1).content));
  return steps[Math.min(heard.length, steps.length) - 1];
}

const server = createServer(async (request, response) => {
  let body = '';
  for await (const part of request.setEncoding('utf8')) body += part;
  if (request.method !== 'POST' || !/\/v1\/messages(\?|$)/.test(request.url)) {
    return response.writeHead(200, { 'content-type': 'application/json' }).end('{"input_tokens":1,"data":[]}');
  }
  const ask = JSON.parse(body);
  const block = answer(ask);
  const tool = block.type === 'tool_use';
  const usage = { input_tokens: 1, output_tokens: 1 };
  const message = { id: 'msg_1', type: 'message', role: 'assistant', model: ask.model, content: [], stop_reason: null, usage };
  const delta = tool ? { type: 'input_json_delta', partial_json: JSON.stringify(block.input) } : { type: 'text_delta', text: block.text };
  response.writeHead(200, { 'content-type': 'text/event-stream' });
  const send = (type, data = {}) => response.write(`event: ${type}\ndata: ${JSON.stringify({ type, ...data })}\n\n`);
  send('message_start', { message });
  send('content_block_start', { index: 0, content_block: tool ? { ...block, input: {} } : { type: 'text', text: '' } });
  send('content_block_delta', { index: 0, delta });
  send('content_block_stop', { index: 0 });
  send('message_delta', { delta: { stop_reason: tool ? 'tool_use' : 'end_turn' }, usage });
  send('message_stop');
  response.end();
});
server.listen(0, '127.0.0.1');
await once(server, 'listening');

// Nothing of the person's own: no account, no settings, no other hooks.
const env = Object.fromEntries(Object.entries(process.env).filter(([name]) => !/^(ANTHROPIC|CLAUDE)/i.test(name)));
Object.assign(env, {
  HOME: home,
  USERPROFILE: home,
  CLAUDE_CONFIG_DIR: join(home, '.claude'),
  ANTHROPIC_API_KEY: 'none',
  ANTHROPIC_BASE_URL: `http://127.0.0.1:${server.address().port}`,
  CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC: '1',
  DISABLE_AUTOUPDATER: '1',
  NO_PROXY: '127.0.0.1',
});
const log = join(root, 'debug.log');
const args = ['-p', 'go', '--plugin-dir', resolve(process.argv[2]), '--permission-mode', 'acceptEdits', '--output-format', 'json', '--debug-file', log];
const child = spawn('claude', args, { cwd: work, env, shell: process.platform === 'win32', stdio: ['ignore', 'pipe', 'pipe'] });
let said = '';
for (const stream of [child.stdout, child.stderr]) stream.setEncoding('utf8').on('data', (part) => (said += part));
const timer = setTimeout(() => child.kill(), 90_000);
const [code] = await once(child, 'close');
clearTimeout(timer);
server.close();
server.closeAllConnections();

const there = (name) => existsSync(join(work, name));
try {
  assert.equal(code, 0);
  assert.equal(heard.length, steps.length, 'the whole conversation took place');
  assert.match(heard[1], /em-dash\(U\+2014\)/, 'the em-dash is refused, and the model hears why');
  assert(!there('dash.md'), 'and the file is not written');
  assert(judged.length >= 2, 'the judge was asked');
  assert(judged.every(({ system }) => system.includes('# 2. 한국어')), 'with the rules');
  assert(judged.every(({ by }) => by === 'claude-sonnet-5-6, medium'), 'and it is the model that README.md names');
  assert(heard[2].includes(quote) && heard[2].includes('지금이 기회입니다.'), 'the model hears what the judge found, and how to say it');
  assert(!there('refused.md'), 'and the file is not written');
  assert(there('good.md'), 'a good file is written');
  assert.match(heard[4], /영어 비율이 100%/, 'an answer in English goes back');
  console.log('The hooks start in Claude Code, and their answers arrive.');
} catch (error) {
  console.error(JSON.stringify({ heard, judged: judged.map(({ given, by }) => ({ given, by })) }, null, 1), said.slice(-3000));
  if (existsSync(log)) console.error(readFileSync(log, 'utf8').split('\n').filter((line) => /hook/i.test(line)).slice(-60).join('\n'));
  throw error;
} finally {
  rmSync(root, { recursive: true, force: true, maxRetries: 5 });
}
