export default async function* frontTestsReporter(source) {
  for await (const event of source) {
    if (event.type === 'test:fail' && event.data.nesting === 0) {
      const message = event.data.details && event.data.details.error && event.data.details.error.message;
      const where = event.data.file || event.data.name;
      yield `front-fail ${where}: ${event.data.name}${message ? `: ${String(message).split('\n')[0]}` : ''}\n`;
    }
  }
  yield 'front-end\n';
}
