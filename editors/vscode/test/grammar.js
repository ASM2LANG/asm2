const fs = require('node:fs');
const assert = require('node:assert/strict');
const tm = require('vscode-textmate');
const onig = require('vscode-oniguruma');
(async () => {
  await onig.loadWASM(fs.readFileSync(require.resolve('vscode-oniguruma/release/onig.wasm')));
  const registry = new tm.Registry({
    onigLib: Promise.resolve(onig),
    loadGrammar: async scope => scope === 'source.go' ? null : require('../syntaxes/asm2.tmLanguage.json')
  });
  const grammar = await registry.loadGrammar('source.asm2');
  for (const [line, word, scope] of [
    ['import "lib.asm2";', 'import', 'storage.modifier'],
    ['keyword pos, [%s] (', 'pos', 'entity.name.function'],
    ['say and(lt(x, 4), not(done));', 'and', 'keyword.operator'],
    ['say gt(mul(a, b), 5);', 'gt', 'keyword.operator'],
    ['fold total, i in range(5), 0 -> add total, i;', 'fold', 'keyword.operator'],
    ['collect out, x in xs;', 'collect', 'keyword.operator'],
    ['match x (case _ ())', 'match', 'keyword.control'],
    ['case jg 0 (', 'case', 'keyword.control'],
    ['defmacro twice[x] (', 'twice', 'entity.name.function'],
    ['try err, load doc, path;', 'load', 'keyword.operator'],
    ['tokenize words, input;', 'tokenize', 'keyword.operator'],
    ['ifparse .word, at, words, pos; then_do match;', 'ifparse', 'keyword.control'],
    ['then_do, Token;', 'then_do', 'keyword.control'],
    ['token x, 10;', 'token', 'storage.modifier'],
    ['lex t, src;', 'lex', 'keyword.operator'],
    ['staticly_analyze p, t;', 'staticly_analyze', 'keyword.operator'],
    ['embed "say 5;";', 'embed', 'keyword.operator'],
    ['repeat 2 (say x;)', 'repeat', 'keyword.operator'],
    ['say x;', 'say', 'keyword.operator'],
    ['reject t, "wrong";', 'reject', 'keyword.operator'],
    ['fn max[%T: ordered][%T a, %T b] -> %T (', '%T', 'storage.type.register'],
    ['declare;', 'declare', 'keyword.operator'],
    ['macro cap[x] (', 'cap', 'entity.name.function'],
    ['cap!(x);', 'cap!', 'entity.name.function.macro'],
    ['mov $dst, 1;', '$dst', 'variable.parameter.macro'],
    ['%%done:', '%%done', 'variable.other.local'],
    ['closure addOne[int x] (', 'addOne', 'entity.name.function'],
    ['done:', 'done', 'entity.name.label'],
    ['var x, slices.Max[[]int](nums);', 'Max', 'entity.name.function'],
    ['print .ready;', '.ready', 'constant.language.atom'],
    ['cmp x, 0xFF;', '0xFF', 'constant.numeric'],
    ['call f(@bump);', '@bump', 'variable.function.callback'],
    ['print "ok"; — note', '— note', 'comment.line']
  ]) {
    const {tokens} = grammar.tokenizeLine(line, tm.INITIAL);
    assert(tokens.some(t=>line.slice(t.startIndex,t.endIndex)===word && t.scopes.at(-1).startsWith(scope)), line);
  }
})().catch(e=>{console.error(e);process.exitCode=1});
