// How long a hook takes from its start to its end, beside an empty Python program. Nothing fails here: the figures are for a person to read.
import { spawnSync } from 'node:child_process';
import { join } from 'node:path';

const program = join(import.meta.dirname, '..', 'programs', process.platform === 'win32' ? 'korean-hooks.exe' : 'korean-hooks');
const input = JSON.stringify({ tool_name: 'Write', tool_input: { file_path: 'notes.md', content: '한국어 문장이 이어집니다. '.repeat(1700) } });
const answer = JSON.stringify({ last_assistant_message: '한국어로 쓴 답변입니다. '.repeat(100), stop_hook_active: true });
const rows = [
  ['emdash', program, ['emdash'], input],
  ['report', program, ['report'], answer],
  ['an empty Python program', process.platform === 'win32' ? 'python' : 'python3', ['-c', 'pass'], ''],
  ['an empty Node program', process.execPath, ['-e', '0'], ''],
];
for (const [name, command, args, stdin] of rows) {
  const times = Array.from({ length: 40 }, () => {
    const from = performance.now();
    const { error } = spawnSync(command, args, { input: stdin });
    if (error) throw error;
    return performance.now() - from;
  }).sort((a, b) => a - b);
  console.log(`${name.padEnd(26)}${times[20].toFixed(1).padStart(7)} ms, 95% under ${times[37].toFixed(1)} ms`);
}
