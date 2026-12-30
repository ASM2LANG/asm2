const vscode = require('vscode');
const assert = require('node:assert/strict');
const fs = require('node:fs');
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
    assert((await query('CompletionItem', new vscode.Position(2,0))).items.some(item=>item.label==='closure'));
    const edit = new vscode.WorkspaceEdit();
    edit.replace(doc.uri, doc.lineAt(1).range, 'add total, 3;');
    await vscode.workspace.applyEdit(edit);
    await waitFor(()=>!errors().length);
    await vscode.commands.executeCommand('workbench.action.revertAndCloseActiveEditor');
    if (process.env.ASM2_TEST_RESULT) fs.writeFileSync(process.env.ASM2_TEST_RESULT, 'passed');
    console.log('asm2 VS Code tests passed');
};
