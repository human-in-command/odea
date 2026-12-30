export default async function* frontTestsReporter(source) {
  const files = new Set();
  for await (const event of source) {
    const file = event.data && event.data.file;
    if (file && event.type === 'test:enqueue' && !files.has(file)) {
      files.add(file);
      yield `front-file ${file}\n`;
    }
    if (event.type === 'test:fail' && event.data.nesting === 0) {
      const message = event.data.details && event.data.details.error && event.data.details.error.message;
      yield `front-fail ${file} ${event.data.name}${message ? `: ${String(message).split('\n')[0]}` : ''}\n`;
    }
  }
}
