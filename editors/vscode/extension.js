const vscode = require('vscode');
const path = require('node:path');
const { LanguageClient, TransportKind } = require('vscode-languageclient/node');

let client;
async function activate(context) {
    const configured = vscode.workspace.getConfiguration('asm2').get('serverPath');
    const exe = process.platform === 'win32' ? 'asm2.exe' : 'asm2';
    const command = configured || context.asAbsolutePath(path.join('bin', exe));
    const cwd = vscode.workspace.workspaceFolders?.[0]?.uri.fsPath || context.extensionPath;
    const watcher = vscode.workspace.createFileSystemWatcher('**/*.{asm2,aon,ink}');
    context.subscriptions.push(watcher);
    client = new LanguageClient('asm2', 'asm2', {
        command, args: ['lsp'], transport: TransportKind.stdio, options: { cwd }
    }, {
        synchronize: {fileEvents: watcher},
        documentSelector: [{ scheme: 'file', language: 'asm2-ink' }, { scheme: 'file', language: 'asm2-aon' }, { scheme: 'file', language: 'asm2' }, { scheme: 'untitled', language: 'asm2' }]
    });
    await client.start();
}
async function deactivate() {
    if (client) await client.stop();
}
module.exports = {activate, deactivate};
