const counts = { tests: 0, pass: 0, fail: 0, skipped: 0, todo: 0 };

export default async function* frontTestsReporter(source) {
  for await (const event of source) {
    if (event.type !== 'test:pass' && event.type !== 'test:fail') continue;
    if (event.type === 'test:fail' && event.data.nesting === 0) {
      const message = event.data.details && event.data.details.error && event.data.details.error.message;
      const where = event.data.file || event.data.name;
      yield `front-fail ${where}: ${event.data.name}${message ? `: ${String(message).split('\n')[0]}` : ''}\n`;
    }
    if (event.data.details && event.data.details.type === 'suite') continue;
    counts.tests += 1;
    if (event.type === 'test:fail') counts.fail += 1;
    else if (event.data.todo) counts.todo += 1;
    else if (event.data.skip) counts.skipped += 1;
    else counts.pass += 1;
  }
  yield `front-count tests=${counts.tests} pass=${counts.pass} fail=${counts.fail} skipped=${counts.skipped} todo=${counts.todo}\n`;
  yield 'front-end\n';
}
