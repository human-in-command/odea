// Prints, for each JavaScript file given, its code tokens and its comments, as JSON.
// It is the screens side of tools/comment_proof.py. The TypeScript scanner is the one the
// screens typecheck already runs (tools/screens_typecheck.py, same pinned version); TS_LIB names
// its typescript.js. Output: [{path, tokens: [[kind, text, newlineBefore]],
// comments: [[text, nextTokenIndex, blankLineAfter]]}].
//
// newlineBefore counts the line breaks inside a multi-line comment: that is where automatic
// semicolons and `return` fall, so removing such a comment must show up in the tokens.
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";

const ts = createRequire(import.meta.url)(process.env.TS_LIB);
const S = ts.SyntaxKind;

// Tokens after which a slash is a division, not the start of a regular expression.
const VALUE_KINDS = new Set([
  S.Identifier, S.NumericLiteral, S.BigIntLiteral, S.StringLiteral, S.RegularExpressionLiteral,
  S.NoSubstitutionTemplateLiteral, S.TemplateTail, S.CloseParenToken, S.CloseBracketToken,
  S.CloseBraceToken, S.ThisKeyword, S.TrueKeyword, S.FalseKeyword, S.NullKeyword,
  S.SuperKeyword, S.PlusPlusToken, S.MinusMinusToken,
]);

function scanFile(path) {
  const text = readFileSync(path, "utf8");
  const scanner = ts.createScanner(ts.ScriptTarget.Latest, false, ts.LanguageVariant.Standard, text);
  const tokens = [];
  const starts = [];
  const comments = [];
  const braces = []; // "{" for a brace, "template" for a template substitution
  let newlineBefore = false;
  let previous;
  for (;;) {
    let kind = scanner.scan();
    if (kind === S.EndOfFileToken) break;
    if (kind === S.WhitespaceTrivia) continue;
    if (kind === S.NewLineTrivia) {
      newlineBefore = true;
      continue;
    }
    if (kind === S.SingleLineCommentTrivia || kind === S.MultiLineCommentTrivia) {
      const body = scanner.getTokenText();
      if (kind === S.MultiLineCommentTrivia && /[\n\r\u2028\u2029]/.test(body)) newlineBefore = true;
      comments.push({ text: body, next: tokens.length, end: scanner.getTextPos() });
      continue;
    }
    if ((kind === S.SlashToken || kind === S.SlashEqualsToken)
        && (previous === undefined || !VALUE_KINDS.has(previous))) {
      kind = scanner.reScanSlashToken();
    }
    if (kind === S.OpenBraceToken) {
      braces.push("{");
    } else if (kind === S.CloseBraceToken) {
      if (braces.at(-1) === "template") {
        braces.pop();
        kind = scanner.reScanTemplateToken(false);
        if (kind === S.TemplateMiddle) braces.push("template");
      } else {
        braces.pop();
      }
    } else if (kind === S.TemplateHead) {
      braces.push("template");
    }
    tokens.push([S[kind], scanner.getTokenText(), newlineBefore]);
    starts.push(scanner.getTokenStart());
    newlineBefore = false;
    previous = kind;
  }
  return {
    path,
    tokens,
    comments: comments.map(({ text: body, next, end }) => {
      const following = next < starts.length ? starts[next] : text.length;
      return [body, next, /\n[ \t\r]*\n/.test(text.slice(end, following))];
    }),
  };
}

const results = process.argv.slice(2).map(scanFile);
process.stdout.write(JSON.stringify(results) + "\n");
