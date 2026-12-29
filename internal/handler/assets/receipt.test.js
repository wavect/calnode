const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const addReceipt = vm.runInNewContext(fs.readFileSync(__dirname + '/receipt.js', 'utf8') + '\naddReceipt');
const slot = { start: '2030-01-03T08:30:00Z', end: '2030-01-03T09:00:00Z' };
const confirmed = {
  status: 'confirmed', id: '36a5ab7d-50da-42f3-a29e-3c65e086ff43',
  event_type_id: 'event', start_at: slot.start, end_at: slot.end,
};
// PNG decoding and dimensions are validated by the Go loader. These tests
// exercise the browser gate before any DOM access or image request.
const panel = {
  event_id: 'event', lang: 'de', quote_lang: 'en', quote: 'Example',
  attribution: 'Example client', ranking: 'Example list, 2025', clients: 'Clients',
  back: 'Back', confirmed: 'Booked',
  marks: ['A', 'B', 'C'].map(name => ({ name, png: 'iVBORw0KGgoAAAA' })),
};

test('only the current confirmed free slot can reach the receipt view', () => {
  let lookups = 0;
  const card = { querySelector() { lookups++; return null; } };
  for (const changes of [
    { status: 'cancelled' }, { cancelled: true }, { status: 'pending' }, { status: null },
    { payment_status: 'pending' }, { payment_status: 'refunded' }, { payment_required: true },
    { checkout_url: 'https://example.invalid/' }, { id: '' }, { event_type_id: 'other' },
    { start_at: slot.end }, { end_at: slot.start }, { start_at: '' },
  ]) addReceipt(card, panel, { ...confirmed, ...changes }, slot);
  assert.equal(lookups, 0);
  addReceipt(card, panel, confirmed, slot);
  assert.equal(lookups, 1);
});

test('missing, malformed and non-local marks do not render', () => {
  const card = { querySelector() { assert.fail('unexpected DOM access'); } };
  for (const p of [
    null, {}, { ...panel, quote: '' }, { ...panel, marks: [] },
    { ...panel, marks: [...panel.marks, { name: 'External', png: 'https://example.invalid/image.png' }] },
    { ...panel, marks: [...panel.marks, { name: 'Broken', png: 'data:image/svg+xml,markup' }] },
  ]) addReceipt(card, p, confirmed, slot);
});
