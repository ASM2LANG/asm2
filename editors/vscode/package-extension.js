const {execFileSync} = require('node:child_process');
const path = require('node:path');
const fs = require('node:fs');

const root = path.resolve(__dirname, '../..');
const executable = process.platform === 'win32' ? 'asm2.exe' : 'asm2';
const output = path.join(__dirname, 'bin', executable);
fs.mkdirSync(path.dirname(output), {recursive: true});
execFileSync('go', ['build', '-trimpath', '-ldflags=-s -w', '-o', output, '.'], {
    cwd: root, stdio: 'inherit'
});
execFileSync(process.execPath, [
    require.resolve('@vscode/vsce/vsce'), 'package',
    '--target', process.platform + '-' + process.arch,
    '--allow-missing-repository', '--skip-license', '--out', 'asm2.vsix'
], {stdio: 'inherit'});
