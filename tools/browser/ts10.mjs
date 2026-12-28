// TS-10, the Observer's path in a browser (03#5, E5.1, W5-11), run by tools/browser/run.sh against
// a built Ergon: sign in, see a task move on the List without reloading, open its page, make a
// break-glass edit, and have a stale edit refused, then saved again. axe-core audits every view the
// path passes for WCAG 2.2 AA (E5.2). Any failed step or violation exits 1, naming it.
import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { randomUUID } from 'node:crypto';

import { chromium } from 'playwright-core';

const require = createRequire(import.meta.url);
const axeSource = readFileSync(require.resolve('axe-core/axe.min.js'), 'utf8');
const base = process.env.ERGON_URL;
const token = readFileSync(process.env.ERGON_TOKEN_FILE, 'utf8').trim().split('\n').at(-1).trim();
const LIVE_MS = 5000;
const TAGS = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa'];

let failed = 0;
function fail(step, why) {
    failed++;
    console.log('TS-10 FAIL ' + step + ': ' + why);
}
function pass(step, note = '') {
    console.log('TS-10 ok   ' + step + (note ? ' (' + note + ')' : ''));
}

async function api(method, path, body) {
    const headers = { authorization: 'Bearer ' + token, accept: 'application/json' };
    if (method !== 'GET') {
        headers['content-type'] = 'application/json';
        headers['idempotency-key'] = randomUUID();
    }
    const res = await fetch(base + '/api/v1' + path, { method, headers, body: body && JSON.stringify(body) });
    const text = await res.text();
    if (!res.ok) throw new Error(method + ' ' + path + ' answered ' + res.status + ': ' + text.slice(0, 300));
    return JSON.parse(text);
}

async function audit(page, view) {
    await page.addScriptTag({ content: axeSource });
    const result = await page.evaluate(
        (tags) => globalThis.axe.run(document, { runOnly: { type: 'tag', values: tags } }),
        TAGS,
    );
    if (result.violations.length === 0) return pass('axe ' + view, 'no WCAG 2.2 AA violation');
    for (const v of result.violations) {
        fail('axe ' + view, v.id + ' (' + v.impact + ', ' + v.nodes.length + ' nodes): ' + v.help);
    }
}

// E6.5 (E5.2 for phase 6's views): Tab from the top of the page reaches every visible control once, in
// order, and each shows a focus ring when the keyboard puts it there.
async function keyboardWalk(page, view) {
    const n = await page.evaluate(() => {
        const sel = 'a[href], button:not([disabled]), input:not([disabled]):not([type=hidden]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])';
        const els = [...document.querySelectorAll(sel)].filter((e) => e.getClientRects().length > 0);
        els.forEach((e, i) => e.setAttribute('data-kw', String(i)));
        if (document.activeElement instanceof HTMLElement) document.activeElement.blur();
        return els.length;
    });
    const reached = new Set();
    const unringed = [];
    // A date field takes a Tab per part (month, day, year), so allow a few per control.
    for (let i = 0; i < n * 4 && reached.size < n; i++) {
        await page.keyboard.press('Tab');
        const at = await page.evaluate(() => {
            const e = document.activeElement;
            if (!(e instanceof HTMLElement) || e.dataset.kw === undefined) return null;
            const s = getComputedStyle(e);
            const ring = (s.outlineStyle !== 'none' && parseFloat(s.outlineWidth) > 0) || s.boxShadow !== 'none';
            return { kw: e.dataset.kw, ring, what: e.tagName.toLowerCase() + ' ' + (e.textContent || e.getAttribute('aria-label') || '').trim().slice(0, 40) };
        });
        if (!at) continue;
        reached.add(at.kw);
        if (!at.ring) unringed.push(at.what);
    }
    if (reached.size === n && unringed.length === 0) pass('keyboard walk ' + view, n + ' controls, each with a focus ring');
    else fail('keyboard walk ' + view, 'reached ' + reached.size + ' of ' + n + (unringed.length ? '; no focus ring on ' + unringed.slice(0, 5).join(', ') : ''));
}

// LV-8 (ERG-2653): a refusal shown as a page message outlives a live reload on Waiting on me, Workers
// and Settings, and goes at the next change the person sends.
async function keepsPageRefusals(page, project) {
    const task = await api('POST', '/tasks', {
        title: 'TS-10 approval', project, goal: 'be approved', lane: 'any', requires_approval: true,
    });
    const reviewed = await api('POST', '/tasks/' + task.key + '/ready', {});
    await page.goto(base + '/board?project=' + project);
    const card = page.getByTestId('card').filter({ has: page.getByRole('link', { name: task.key, exact: true }) });
    await card.getByRole('link', { name: 'Review in Waiting on me' }).waitFor();
    if (await card.getByText(/Approve/, { exact: false }).count()) fail('Board offered approval', task.key);
    await card.getByRole('link', { name: 'Review in Waiting on me' }).click();
    await page.waitForURL(base + '/waiting');
    await page.getByRole('button', { name: 'Approve ' + task.key }).waitFor();
    pass('Board directs approvals to Waiting on me', task.key);
    await api('PUT', '/actors/ts10-worker', { kind: 'agent', display_name: 'TS-10 worker', agent_kind: 'other', capabilities: [] });
    const row = page.locator('[data-handle=ts10-worker]');
    const hold = async (reason) => {
        await row.getByLabel('Reason').fill(reason);
        await row.getByRole('button', { name: 'Hold ts10-worker' }).click();
    };
    // No live refresh before the submit, so the row is still there to be refused.
    const refuseRefresh = (r) =>
        r.request().method() === 'GET' && r.request().headers()['x-inertia'] ? r.abort() : r.continue();
    const pages = [
        ['waiting', 'decide-problem', async () => {
            await page.getByRole('button', { name: 'Approve ' + task.key }).waitFor();
            await api('POST', '/tasks/' + task.key + '/decide_approval', { decision: 'approved', expected_version: reviewed.version });
            await page.getByRole('button', { name: 'Approve ' + task.key }).click();
        }],
        ['settings', 'settings-problem', async () => {
            const form = page.locator('form', { has: page.locator('input[name=key]') }).first();
            await form.locator('input[name=value]').fill('not a number');
            await form.locator('input[name=reason]').fill('TS-10 is refused');
            await form.getByRole('button').click();
        }],
        ['workers', 'hold-problem', () => hold('x'.repeat(2000))],
    ];
    for (const [path, id, refuse] of pages) {
        const url = base + '/' + path + '*';
        await page.route(url, refuseRefresh);
        await page.goto(base + '/' + path);
        await refuse();
        const said = await page.getByTestId(id).innerText();
        await page.unroute(url, refuseRefresh);
        await liveReload(page);
        const kept = page.getByTestId(id);
        if ((await kept.count()) === 1 && (await kept.innerText()) === said) pass('keeps a page refusal on a live reload', path);
        else fail('page refusal on ' + path, 'gone after a live reload: ' + said.slice(0, 80));
    }
    await hold('TS-10 holds it');
    await row.getByTestId('held').waitFor();
    await page.getByTestId('hold-problem').waitFor({ state: 'detached' });
    pass('the next change clears the refusal');
}

// Shows the tab again, which refetches the page (LV-7), and waits until its answer is drawn.
async function liveReload(page) {
    await page.evaluate(
        () =>
            new Promise((drawn, reject) => {
                setTimeout(() => reject(new Error('no live reload within 10 s')), 10000);
                const next = () => requestAnimationFrame(() => requestAnimationFrame(drawn));
                document.addEventListener('inertia:success', next, { once: true });
                document.dispatchEvent(new Event('visibilitychange'));
            }),
    );
}

async function main() {
    const browser = await chromium.launch({ executablePath: process.env.ERGON_CHROME, headless: true });
    const page = await browser.newPage();
    page.setDefaultTimeout(10000);
    try {
        await page.goto(base + '/login');
        await audit(page, 'sign-in');
        await page.fill('#email', process.env.ERGON_EMAIL);
        await page.fill('#password', process.env.ERGON_PASSWORD);
        await page.click('button[type=submit]');
        await page.waitForURL('**/tasks');
        pass('sign in');

        const project = 'ts10-' + Date.now();
        const filed = await api('POST', '/tasks', { title: 'TS-10 first title', project, priority: 'high' });
        await api('POST', '/tasks', { title: 'TS-10 neighbour', project, priority: 'low' });
        const key = filed.key;

        await page.goto(base + '/tasks?project=' + project);
        const row = page.locator('[data-testid=task-row]', { hasText: key });
        await row.waitFor();
        pass('the List shows the filed task', key);
        await audit(page, 'List');

        // Sees a task move: a Producer's change shows on the open List with no action.
        const live = page.locator('[data-testid=task-row]', { hasText: 'TS-10 moved by a Producer' });
        const before = Date.now();
        await api('PATCH', '/tasks/' + key, { title: 'TS-10 moved by a Producer', expected_version: filed.version });
        try {
            await live.waitFor({ timeout: LIVE_MS });
            pass('sees the task move without reloading', Date.now() - before + ' ms');
        } catch {
            fail('sees the task move', 'the change did not show within ' + LIVE_MS + ' ms');
        }

        await page.goto(base + '/board?project=' + project);
        await page.getByText(key).first().waitFor();
        await audit(page, 'Board');

        // W6-09 (E6.4, first half): save the List's filters and sort as a view, reopen it from its
        // address, see it read the same screen, and delete it.
        const viewName = 'TS-10 view ' + Date.now();
        await page.goto(base + '/tasks?project=' + project + '&sort=-created_at&priority=high');
        await page.getByLabel('View name').fill(viewName);
        await page.getByRole('button', { name: 'Save as' }).click();
        await page.getByRole('link', { name: viewName }).waitFor();
        await audit(page, 'List with the views menu');
        const slug = viewName.toLowerCase().replace(/[^a-z0-9]+/g, '-');
        await page.goto(base + '/views/' + slug);
        await page.waitForURL('**/tasks?*');
        const reopened = new URL(page.url()).searchParams;
        if (reopened.get('project') === project && reopened.get('sort') === '-created_at' && reopened.get('priority') === 'high') {
            pass('a saved view reopens its filters and sort from its address');
        } else fail('saved view', 'reopened at ' + page.url());
        await page.goto(base + '/tasks?task=' + key);
        await page.waitForURL('**/t/' + key);
        pass('task=<key> opens the task');
        await page.goto(base + '/tasks?project=' + project);
        await page.getByRole('button', { name: 'Delete ' + viewName }).click();
        await page.getByRole('link', { name: viewName }).waitFor({ state: 'detached' });
        await page.goto(base + '/views/' + slug);
        await page.getByText('No saved view named').waitFor();
        pass('a deleted view is the "No saved view" page');
        await page.goto(base + '/waiting');
        await audit(page, 'Waiting on me');
        // ERG-2289: withdraw a question by keyboard on Waiting on me, and one on the task page in a
        // narrow window; each shows its note on the task page.
        const moot = await api('POST', '/tasks', { title: 'TS-10 asks twice', project });
        for (const [back, note] of [['waiting', 'Settled in the plan.'], ['t/' + moot.key, 'Asked twice.']]) {
            const asked = await api('POST', '/tasks/' + moot.key + '/questions', { body: 'Which way, for ' + back + '?' });
            const narrow = back !== 'waiting';
            if (narrow) await page.setViewportSize({ width: 360, height: 740 });
            await page.goto(base + '/' + back);
            await page.getByText('Withdraw ' + asked.key + '…').focus();
            await page.keyboard.press('Enter');
            await page.keyboard.press('Tab');
            await page.keyboard.type(note);
            await audit(page, 'withdraw form on ' + back);
            const over = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
            if (narrow && over > 0) fail('withdraw form, narrow', 'the page scrolls sideways by ' + over + ' px');
            await page.keyboard.press('Tab');
            await page.keyboard.press('Enter');
            await page.getByText('Withdraw ' + asked.key + '…').waitFor({ state: 'detached' });
            await page.goto(base + '/t/' + moot.key);
            await page.getByText('Withdrawn: ' + note).waitFor();
            pass('withdraws a question by keyboard' + (narrow ? ', 360 px wide' : ''), asked.key + ' from ' + back);
        }
        await page.setViewportSize({ width: 1280, height: 720 });
        // ERG-2324: a question closed elsewhere while its form is open: the refusal stays on the page
        // when the form goes, on Waiting on me and on the task page. ERG-2510: with the typed text and how
        // the question was closed.
        const refuseRefresh = (r) =>
            r.request().method() === 'GET' && r.request().headers()['x-inertia'] ? r.abort() : r.continue();
        for (const back of ['waiting', 't/' + moot.key]) {
            for (const [verb, box] of [['Answer', '#answer-'], ['Withdraw', '#withdraw-note-']]) {
                const asked = await api('POST', '/tasks/' + moot.key + '/questions', { body: verb + ' too late?' });
                // No live refresh before the submit, so the form is still there to be refused.
                await page.route(base + '/' + back + '*', refuseRefresh);
                await page.goto(base + '/' + back);
                if (verb === 'Withdraw') await page.getByText('Withdraw ' + asked.key + '…').click();
                await page.fill(box + asked.key, 'Too late.');
                await api('POST', '/questions/' + asked.key + '/withdraw', { note: 'Closed elsewhere.' });
                await page.getByRole('button', { name: verb + ' ' + asked.key, exact: true }).click();
                await page.locator(box + asked.key).waitFor({ state: 'detached' });
                const kept = page.getByRole('alert').filter({ hasText: asked.key + ':' });
                await kept.waitFor();
                await page.unroute(base + '/' + back + '*', refuseRefresh);
                const refetched = page.waitForResponse((r) => r.url().startsWith(base + '/' + back) && r.request().method() === 'GET');
                await api('POST', '/tasks/' + moot.key + '/comments', { body: 'A change that refreshes the page.' });
                await (await refetched).finished();
                await kept.waitFor();
                // A lost answer is kept as its question's draft; a lost withdrawal note beside the refusal.
                const label = verb === 'Answer' ? asked.key + ' is no longer open here' : 'What you typed';
                const typed = await page.getByLabel(label).inputValue();
                const said = await kept.innerText();
                if (typed !== 'Too late.') fail('keeps the typed text', JSON.stringify(typed));
                else if (!/Withdrawn at .* UTC: Closed elsewhere\./.test(said)) fail('says how it was closed', said);
                else pass('keeps the refusal of a closed question and the typed text', verb.toLowerCase() + ' ' + asked.key + ' on ' + back);
            }
        }
        await audit(page, 'a refusal kept');
        await keepsPageRefusals(page, project);
        await page.goto(base + '/settings');
        await audit(page, 'Settings');
        await keyboardWalk(page, 'Settings');
        await page.goto(base + '/workers');
        await audit(page, 'Workers');
        await keyboardWalk(page, 'Workers');
        await page.goto(base + '/today');
        await page.getByTestId('today-done').waitFor();
        // ERG-1639: a scheduler's report shows on the open page, in the runs' own section.
        const seen = new Date().toISOString();
        const run = { source: 'ts10', run_id: 'run-1', seq: 1, job: 'TS-10 job', state: 'waiting', started_at: seen, observed_at: seen };
        await api('POST', '/runs', run);
        await page.getByTestId('run-row').filter({ hasText: 'TS-10 job' }).waitFor({ timeout: LIVE_MS });
        pass('a reported run shows on Today without reloading');
        await audit(page, 'Today');
        await keyboardWalk(page, 'Today');
        await page.goto(base + '/flow?project=' + project);
        await audit(page, 'Flow');
        await keyboardWalk(page, 'Flow');
        await page.goto(base + '/new');
        await audit(page, 'New task');

        // Opens the task's page from the List.
        await page.goto(base + '/tasks?project=' + project);
        await row.getByRole('link', { name: key }).click();
        await page.waitForURL('**/t/' + key);
        await page.getByRole('heading', { name: /TS-10 moved by a Producer/ }).first().waitFor();
        pass('opens the task page', key);
        await audit(page, 'task page');

        // A break-glass edit: the owner changes the title in the page and it is stored.
        await page.getByRole('button', { name: 'Edit Title' }).click();
        await page.fill('#edit-title', 'TS-10 edited by the owner');
        await page.getByRole('button', { name: 'Save' }).click();
        await page.getByRole('button', { name: 'Edit Title' }).waitFor();
        let got = await api('GET', '/tasks/' + key);
        if (got.title === 'TS-10 edited by the owner') pass('break-glass edit stored', 'version ' + got.version);
        else fail('break-glass edit', 'stored title is ' + JSON.stringify(got.title));

        // A stale edit is refused: the task changes after the editor opened, so Save says so and
        // keeps the text; saving again applies it to the task as it is now.
        await page.getByRole('button', { name: 'Edit Title' }).click();
        await page.fill('#edit-title', 'TS-10 owner text kept');
        await api('PATCH', '/tasks/' + key, { description: 'changed meanwhile', expected_version: got.version });
        await page.getByRole('button', { name: 'Save' }).click();
        const refusal = page.locator('#edit-title-refused');
        try {
            await refusal.waitFor();
            const kept = await page.inputValue('#edit-title');
            if (kept === 'TS-10 owner text kept') pass('stale edit refused, text kept', (await refusal.innerText()).trim());
            else fail('stale edit', 'the editor lost the text: ' + JSON.stringify(kept));
            // BG-2: the conflict view names the field changed meanwhile, beside the owner's text.
            const conflict = await page.getByTestId('conflict').innerText();
            if (conflict.includes('Description') && conflict.includes('changed meanwhile')) pass('conflict view names the change');
            else fail('conflict view', JSON.stringify(conflict));
            await audit(page, 'task page, stale refusal');
        } catch {
            fail('stale edit', 'no refusal shown');
        }
        got = await api('GET', '/tasks/' + key);
        if (got.title !== 'TS-10 edited by the owner') fail('stale edit', 'it overwrote the task: ' + got.title);
        await page.getByRole('button', { name: 'Apply mine on top' }).click();
        await page.getByRole('button', { name: 'Edit Title' }).waitFor();
        got = await api('GET', '/tasks/' + key);
        if (got.title === 'TS-10 owner text kept' && got.description === 'changed meanwhile') {
            pass('saving again applies the kept text');
        } else fail('save again', 'stored ' + JSON.stringify({ title: got.title, description: got.description }));

        // ERG-2370: a choice, an estimate cleared again and a time in the instance's zone (Kolkata, +05:30).
        await api('PUT', '/settings/instance.time_zone', { value: 'Asia/Kolkata', reason: 'TS-10 reads times in a zone' });
        await page.reload();
        const save = async (label, set) => {
            await page.getByRole('button', { name: 'Edit ' + label, exact: true }).click();
            await set();
            await page.getByRole('button', { name: 'Save' }).click();
            await page.getByRole('button', { name: 'Edit ' + label, exact: true }).waitFor();
        };
        await save('Type', () => page.selectOption('#edit-type', 'bug'));
        await save('Effort', () => page.selectOption('#edit-effort', '3'));
        await save('Effort', () => page.selectOption('#edit-effort', ''));
        await save('Expected minutes', () => page.fill('#edit-expected_minutes', '45'));
        await save('Due', () => page.fill('#edit-due_at', '2031-03-31T17:00'));
        got = await api('GET', '/tasks/' + key);
        const stored = [got.type, got.effort ?? null, got.expected_minutes, new Date(got.due_at).toISOString()].join(' ');
        if (stored === 'bug  45 2031-03-31T11:30:00.000Z') pass('type, estimates and due date edited', stored);
        else fail('fact edits', stored);
        await page.getByRole('button', { name: 'Edit Due', exact: true }).click();
        if (await page.getByRole('button', { name: 'Save' }).isEnabled()) fail('unchanged due date', 'Save is offered');
        // The zone changes under the open editor: it keeps the one it opened in.
        await api('PUT', '/settings/instance.time_zone', { value: 'UTC', reason: 'TS-10 puts it back' });
        await page.fill('#edit-due_at', '2031-04-30T09:15');
        await audit(page, 'task page, due date editor');
        await api('PATCH', '/tasks/' + key, { due_at: '2031-06-01T00:00:00Z', expected_version: got.version });
        await page.getByRole('button', { name: 'Save' }).click();
        await page.locator('#edit-due_at-refused').waitFor();
        const times = await page.getByTestId('conflict').innerText();
        const wanted = ['2031-03-31 17:00 (Asia/Kolkata)', '2031-06-01 00:00 (UTC)', '2031-04-30 09:15 (Asia/Kolkata)'];
        if (wanted.every((at) => times.includes(at))) pass('stale due date refused, the times readable');
        else fail('stale due date', JSON.stringify(times));
        got = await api('GET', '/tasks/' + key);
        if (!got.due_at.startsWith('2031-06-01T00:00')) fail('stale due date', 'it overwrote the task: ' + got.due_at);
        await page.getByRole('button', { name: 'Discard mine' }).click();

        // W6-07 (O-08 criteria 4 to 6, S-17): a claimed task whose heartbeat goes late is marked stuck on
        // the open List with no event, counted in the frame, and unmarked after one heartbeat, no reload.
        await api('PUT', '/settings/lease.late_after_seconds', { value: 20, reason: 'TS-10 plants a late heartbeat' });
        const held = await api('POST', '/tasks', { title: 'TS-10 held', project, goal: 'be held', lane: 'any' });
        await api('POST', '/tasks/' + held.key + '/ready', {});
        const claim = await api('POST', '/queue/claim', { task: held.key });
        const mark = page.locator('[data-testid=task-row]', { hasText: 'TS-10 held' }).getByTestId('flag');
        await page.goto(base + '/tasks?project=' + project);
        const asked = Date.now();
        try {
            await mark.waitFor({ timeout: 60000 });
            pass('a late heartbeat is marked on the open List with no event', Math.round((Date.now() - asked) / 1000) + ' s');
            const words = await mark.first().innerText();
            const stuck = await page.getByTestId('stuck-count').innerText();
            if (words.includes('Stuck') && /Stuck\s*[1-9]/.test(stuck)) pass('shape and word, and the frame counts it', stuck.replace(/\s+/g, ' '));
            else fail('stuck marker', JSON.stringify({ words, stuck }));
            await audit(page, 'List with a stuck marker');
            await page.getByTestId('stuck-count').click();
            await page.waitForURL('**/tasks?attention=stuck');
            await page.locator('[data-testid=task-row]', { hasText: 'TS-10 held' }).waitFor();
            pass('one click from the count lists the stuck tasks');
            await page.goto(base + '/tasks?project=' + project);
            await mark.waitFor();
            const cleared = Date.now();
            await api('POST', '/attempts/' + claim.attempt.id + '/heartbeat', {});
            await mark.waitFor({ state: 'detached', timeout: LIVE_MS });
            pass('one heartbeat clears the marker with no reload', Date.now() - cleared + ' ms');
        } catch (err) {
            fail('stuck marker', err instanceof Error ? err.message : String(err));
        }
        await api('PUT', '/settings/lease.late_after_seconds', { value: 600, reason: 'TS-10 puts it back' });
    } catch (err) {
        fail('path', err instanceof Error ? err.message : String(err));
    } finally {
        await browser.close();
    }
    console.log(failed === 0 ? 'TS-10: the Observer path passed' : 'TS-10: ' + failed + ' failure(s)');
    process.exit(failed === 0 ? 0 : 1);
}

await main();
