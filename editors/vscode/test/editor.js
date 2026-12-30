const vscode = require('vscode');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const os = require('node:os');
async function waitFor(fn) {
    for (let i = 0; i < 100; i++) {
        const value = await fn();
        if (value) return value;
        await new Promise(resolve => setTimeout(resolve, 100));
    }
    throw new Error('Timed out waiting for ' + fn);
}
exports.run = async function() {
    const doc = await vscode.workspace.openTextDocument({language:'asm2', content:'var total, 1;\nadd total, "bad";\n'});
    await vscode.window.showTextDocument(doc);
    const ext = vscode.extensions.getExtension('asm2.asm2-language');
    assert(ext);
    await ext.activate();
    const errors = () => vscode.languages.getDiagnostics(doc.uri).filter(d=>d.source==='asm2');
    await waitFor(()=>errors().length);
    assert.equal(errors()[0].range.start.line, 1);
    const query = (name,pos) => vscode.commands.executeCommand('vscode.execute'+ name +'Provider', doc.uri, pos);
    const pos = new vscode.Position(1,6);
    const defs = await query('Definition', pos);
    assert.equal(defs[0].range.start.line, 0);
    assert((await query('Hover', pos)).length);
    const completions = (await query('CompletionItem', new vscode.Position(2,0))).items;
    for (const word of ['closure','tokenize','ifparse','then_do','token','lex','staticly_analyze','embed','repeat','say','reject','declare','ordered','keyword','collect','match','case','fold','range','len','eq','ge','and','or','not']) {
        assert(completions.some(item=>item.label===word));
    }
    const edit = new vscode.WorkspaceEdit();
    edit.replace(doc.uri, doc.lineAt(1).range, 'add total, 3;');
    await vscode.workspace.applyEdit(edit);
    await waitFor(()=>!errors().length);
    await vscode.commands.executeCommand('workbench.action.revertAndCloseActiveEditor');
    // A change to a dependency must invalidate the importing document.
    const folder = fs.mkdtempSync(path.join(os.tmpdir(), 'asm2-editor-'));
    const lib = path.join(folder, 'math.asm2');
    const entry = path.join(folder, 'main.asm2');
    fs.writeFileSync(lib, 'defmacro bump[x] (quasiquote add (unquote x), 1;)');
    fs.writeFileSync(entry, 'import "math.asm2";\nvar x, 1;\nbump!(x);');
    const main = await vscode.workspace.openTextDocument(entry);
    await vscode.window.showTextDocument(main);
    assert.equal(main.languageId, 'asm2');
    const target = new vscode.Position(2, 1);
    const [definition] = await vscode.commands.executeCommand('vscode.executeDefinitionProvider', main.uri, target);
    assert.equal(definition.uri.fsPath, lib);
    const helper = await vscode.workspace.openTextDocument(lib);
    const change = async text => {
        const edit = new vscode.WorkspaceEdit();
        edit.replace(helper.uri, helper.lineAt(0).range, text);
        await vscode.workspace.applyEdit(edit);
    };
    const mainErrors = () => vscode.languages.getDiagnostics(main.uri).filter(d => d.source === 'asm2');
    await change('macro bump[x, y] (add $x, $y;)');
    await waitFor(() => mainErrors().some(e => e.message.includes('expects 2')));
    await change(fs.readFileSync(lib, 'utf8'));
    await waitFor(() => mainErrors().length === 0);
    await vscode.window.showTextDocument(helper);
    await vscode.commands.executeCommand('workbench.action.revertAndCloseActiveEditor');
    await vscode.commands.executeCommand('workbench.action.closeActiveEditor');
    const config = path.join(folder, 'bad.aon');
    fs.writeFileSync(config, '.{ .x = 1, .x = 2 }');
    const data = await vscode.workspace.openTextDocument(config);
    await vscode.window.showTextDocument(data);
    assert.equal(data.languageId, 'asm2-aon');
    await waitFor(() => vscode.languages.getDiagnostics(data.uri).some(e => e.message.includes('duplicate key')));
    await vscode.commands.executeCommand('workbench.action.closeActiveEditor');
    const ink = path.join(folder, 'bad.ink');
    fs.writeFileSync(ink, 'say 1;\nif false { say 1 + "bad"; }');
    const program = await vscode.workspace.openTextDocument(ink);
    await vscode.window.showTextDocument(program);
    assert.equal(program.languageId, 'asm2-ink');
    await waitFor(() => vscode.languages.getDiagnostics(program.uri).some(e => e.range.start.line === 1 && e.message.includes('expected int')));
    await vscode.commands.executeCommand('workbench.action.closeActiveEditor');
    if (process.env.ASM2_TEST_RESULT) fs.writeFileSync(process.env.ASM2_TEST_RESULT, 'passed');
    console.log('asm2 VS Code tests passed');
};
