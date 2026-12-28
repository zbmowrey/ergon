// Run from the repository root with node tools/browser/forms.mjs.
import assert from 'node:assert/strict';
import { build } from 'vite';
import { chromium } from 'playwright-core';
const entry = 'tools/browser/forms.jsx';
const [result] = await build({
    configFile: false,
    logLevel: 'error',
    define: { 'process.env.NODE_ENV': '"production"' },
    build: { write: false, lib: { entry, formats: ['iife'], name: 'Fixture' } },
});
const browser = await chromium.launch({ executablePath: process.env.BROWSER_BIN });
try {
    const page = await browser.newPage();
    await page.route('**/*', (r) => r.abort());
    page.on('pageerror', (e) => console.error(e.message));
    await page.route('http://fixture.invalid/', (r) => r.fulfill({ contentType: 'text/html', body: '<main></main>' }));
    await page.goto('http://fixture.invalid/');
    await page.addScriptTag({ content: result.output[0].code });
    page.setDefaultTimeout(2000);
    const editor = page.locator('form:has(#comment-edit-demo)');
    await page.click('[aria-label="Edit this comment"]');
    await page.fill('#comment-edit-demo', 'submitted');
    await editor.locator('button[type=submit]').click();
    await editor.getByText('Saving…').waitFor();
    await page.fill('#comment-edit-demo', 'later text');
    assert.equal(await page.evaluate(() => window.submitted.body), 'submitted');
    await page.evaluate(() => window.complete());
    await editor.getByText('Save', { exact: true }).waitFor();
    assert.equal(await page.inputValue('#comment-edit-demo'), 'later text');
    assert.equal(await editor.locator('[name=version]').inputValue(), '2');
    await page.evaluate(() => window.update(3));
    assert.equal(await editor.locator('[name=version]').inputValue(), '2');
    console.log('PASS delayed comment save');
    await editor.getByText('Cancel').click();
    await page.evaluate(() => window.update(1));
    await page.click('[aria-label="Edit this comment"]');
    await page.fill('#comment-edit-demo', 'a'.repeat(100000));
    await editor.locator('button[type=submit]').click();
    await page.getByText('Body too long', { exact: false }).first().waitFor();
    await page.evaluate(() => window.update(2));
    await page.fill('#comment-edit-demo', 'Corrected draft');
    const version = editor.locator('[name=version]');
    assert.equal(await version.inputValue(), '1');
    await editor.locator('button[type=submit]').click();
    await page.getByText('Stale edit', { exact: false }).first().waitFor();
    assert.equal(await version.inputValue(), '2');
    await page.evaluate(() => window.update(3));
    assert.equal(await version.inputValue(), '2');
    assert.equal(await page.inputValue('#comment-edit-demo'), 'Corrected draft');
    console.log('PASS comment validation and conflict');
    await page.evaluate(() => window.update(1));
    await page.selectOption('#status-op', 'task.drop');
    await page.fill('#status-reason', 'Example reason');
    await page.evaluate(() => window.update(2));
    const status = page.locator('form:has(#status-op)');
    const apply = status.locator('button[type=submit]');
    const fields = () => status.evaluate((form) => Object.fromEntries(new FormData(form)));
    assert.equal(await apply.isDisabled(), true);
    assert.equal(await page.inputValue('#status-op'), '');
    assert.equal((await fields()).resolution, undefined);
    assert.equal((await fields()).op, undefined);
    await page.selectOption('#status-op', 'task.reopen');
    assert.equal(await apply.isEnabled(), true);
    assert.deepEqual(await fields(), { op: 'task.reopen', reason: 'Example reason' });
    console.log('PASS status choice after refresh');
    await page.evaluate(() => window.update(1));
    await page.fill('#answer-Q-1', 'First draft');
    await page.fill('#answer-Q-2', 'Second draft');
    await page.fill('#answer-Q-3', 'Sent');
    await page.getByRole('button', { name: 'Answer Q-3' }).click();
    await page.evaluate(() => window.update(2));
    const recovered = page.locator('textarea[readonly]');
    const values = () => recovered.evaluateAll((boxes) => boxes.map((b) => b.value));
    assert.deepEqual(await values(), ['First draft', 'Second draft']);
    await page.getByRole('button', { name: 'Discard draft for Q-1' }).click();
    assert.deepEqual(await values(), ['Second draft']);
    await page.evaluate(() => window.update(1));
    assert.equal(await page.inputValue('#answer-Q-1'), '');
    assert.equal(await page.inputValue('#answer-Q-2'), 'Second draft');
    assert.equal(await page.inputValue('#answer-Q-3'), '');
    console.log('PASS per-question draft recovery, success and discard');

    await page.evaluate(() => window.showApproval(true));
    await page.fill('#note-handoff', 'Next attempt');
    await page.getByRole('button', { name: /Approve ERG-2/ }).click();
    assert.deepEqual(await page.evaluate(() => window.decision), ['ERG-2', 'approved', 'Next attempt', 2]);
    await page.evaluate(() => window.showApproval(true, 6));
    for (const name of [/Approve ERG-2/, /Decline ERG-2/]) {
        assert.equal(await page.getByRole('button', { name }).isDisabled(), true);
    }
    await page.getByRole('button', { name: 'I have read it' }).click();
    await page.getByRole('button', { name: /Decline ERG-2/ }).click();
    assert.deepEqual(await page.evaluate(() => window.decision), ['ERG-2', 'declined', 'Next attempt', 6]);
    await page.evaluate(() => window.showApproval(false));
    assert.equal(await page.getByTestId('approval-row').count(), 0);
    assert.equal(await page.getByRole('button', { name: /Decline ERG-2/ }).count(), 0);
    await page.evaluate(() => window.showApproval(true));
    assert.equal(await page.inputValue('#note-handoff'), '');
    console.log('PASS a new approval wait starts with a fresh note');
} finally {
    await browser.close();
}
