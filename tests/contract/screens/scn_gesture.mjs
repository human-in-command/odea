// The basic gesture: write a message, attach a file, answer a card.
import zlib from 'node:zlib';

function png(width, height) {
  const chunk = (tag, data) => {
    const body = Buffer.concat([Buffer.from(tag), data]);
    const out = Buffer.alloc(body.length + 8);
    out.writeUInt32BE(data.length, 0);
    body.copy(out, 4);
    out.writeUInt32BE(zlib.crc32(body) >>> 0, body.length + 4);
    return out;
  };
  const head = Buffer.alloc(13);
  head.writeUInt32BE(width, 0);
  head.writeUInt32BE(height, 4);
  head.set([8, 2, 0, 0, 0], 8);
  const row = Buffer.concat([Buffer.from([0]), Buffer.alloc(width * 3, 0x70)]);
  return Buffer.concat([Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]), chunk('IHDR', head),
    chunk('IDAT', zlib.deflateSync(Buffer.concat(Array(height).fill(row)))), chunk('IEND', Buffer.alloc(0))]);
}

export default async function ({ page, seed, step, shot, open, note, variant }) {
  const data = seed.gesture[variant.name];
  const main = page.locator('#thread-main');
  const text = 'Here is the mock-up, and the note that goes with it.';

  await step('open-thread', async () => {
    await open(`/threads/${data.thread}`);
    await main.locator('.cmp-text').waitFor();
    await shot('thread');
  });
  await step('write-and-attach', async () => {
    await main.locator('.composer .cmp-text').fill(text);
    await main.locator('.composer input[type="file"]').first().setInputFiles([
      { name: 'mock-up.png', mimeType: 'image/png', buffer: png(320, 200) },
      { name: 'note.txt', mimeType: 'text/plain', buffer: Buffer.from('Delivery note\nTwo lines.\n') },
    ]);
    await main.locator('.cmp-attachment').nth(1).waitFor();
    await shot('composed');
    await main.locator('.composer .cmp-send').click();
    await page.waitForFunction((expected) => {
      const thread = document.querySelector('#thread-main');
      return thread && thread.textContent.includes(expected) && !thread.querySelector('.composer .cmp-attachment');
    }, text);
    await shot('sent');
  });
  await step('after-reload', async () => {
    await open(`/threads/${data.thread}`);
    await main.getByText(text).first().waitFor();
    await main.getByText('note.txt').first().waitFor();
    await shot('reloaded');
  });
  await step('answer-card', async () => {
    await open('/');
    const card = page.locator('#view-pourtoi .pt-card.above', { hasText: data.question });
    await page.locator('#view-pourtoi .pt-card').first().waitFor();
    if (!await card.count()) note('the card of this variant is not the top one of For you');
    // Cards of the other variants wait too: go through them to reach this one.
    for (let i = 0; i < 12 && !await card.count(); i += 1) {
      await page.keyboard.press('ArrowRight');
      await page.waitForTimeout(500);
    }
    await card.locator('.pt-copt').nth(1).click();
    await shot('card-chosen');
    await card.locator('.pt-reply .btn.primary').click();
    await card.waitFor({ state: 'detached' });
    await shot('card-answered');
  });
  await step('answer-in-thread', async () => {
    await open(`/threads/${data.thread}`);
    await main.locator('.msg-options-ro.answered').first().waitFor();
    await shot('thread-answered');
    note(`thread after answer: ${(await main.innerText()).slice(0, 1200)}`);
  });
}
