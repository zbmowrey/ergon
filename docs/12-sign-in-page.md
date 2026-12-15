# Sign-in page — Ergon

Written 2026-12-13 by task 20261213-60 (`ergon-signin-page-design`). Builds on story S-04
(`requirements/system.md`), `04-api.md` section 3.4, decisions W2-18a to W2-18d, the rules of
`07-dashboard-views.md` section 1 and the palette of `wireframes/`. Decisions are SI-a to SI-f
in `decisions.md`.

What this doc settles: what the sign-in page looks like, every state it can be in, its words, how
it is used without a mouse or without sight, and the colour tokens it brings, which the phase 5
views reuse. What it does not settle: who may sign in and how tries are slowed (S-04, W2-18b,
W2-18c), and the dashboard's own views (`07-dashboard-views.md`).

## 1. Rules

- **SI-1 One job.** The page signs the owner in. It carries no navigation, no task data and no
  link a guest could follow (S-04 criterion 1). There is no "remember me" (the session lives on
  the server for its lifetime, W2-18c), no sign-up and no reset by email: v1 has one human (D-10),
  who sets the password from the server's console (`ergon user:owner-login`, W2-18e). A line
  under the panel says so.
- **SI-2 The server writes a refusal's words; the page writes its own labels.** The page shows the
  sentence it is given and never builds one from a code, with one exception: when the server
  cannot be reached there is nobody to write it (section 3, state 8).
- **SI-3 A refusal never says which field was wrong.** A wrong email and a wrong password get the
  same sentence, shown above both fields, so the page does not tell a stranger which emails exist.
- **SI-4 Nothing leaves the instance.** The page asks no other host for anything: no web fonts, no
  scripts, no images. Text is set in the system's own font, as in the wireframes.
- **SI-5 Not by colour alone** (V-6). A refusal has a warning shape and a sentence; a field in
  error has a thicker border and a sentence under it.
- **SI-6 The address is kept** (V-5). After sign-in the owner lands on the address first asked for
  (a task link from Conductor, a saved view), or on the dashboard when there was none.
- **SI-7 Light and dark follow the system.** A page names a colour token and never a colour or a
  dark variant (section 4).

## 2. Layout

One column, centred, at most 24rem wide with 1rem of page on each side, starting 16% of the
window's height from the top so that a message appearing above the fields moves nothing off
screen. A window narrower than the column gets the column at full width; a short window scrolls.

```text
                      [=] Ergon                    brand: mark and the instance's name
        +----------------------------------+
        |  Sign in                         |      h1, 20px semibold
        |  [ message, when there is one ]  |      section 3
        |  Email                           |      label, 14px medium
        |  [______________________________]|      44px tall, 16px text
        |  Password                  Show  |
        |  [______________________________]|
        |  [           Sign in            ]|      44px tall, accent
        +----------------------------------+      panel: 1px line, 12px radius, 24px padding
          Forgot the password? Set a new one        14px, muted, centred
          on the server with ergon user:owner-login.
```

Reading order: the brand, the heading, the message, Email, Password, Show, Sign in, the line
under the panel. Tab order: Email, Password, Show, Sign in. "Show" sits on the label's row but comes
after the field in the page's source, so Tab goes from Email straight to Password. The brand is a
paragraph, not a heading; the page has one heading, "Sign in". The tab's title is "Sign in ·
Ergon" (the instance's name).

## 3. States

| # | State | When | What shows | Focus |
|---|---|---|---|---|
| 1 | Empty | First visit, or a guest sent here from any address | Empty fields, the button "Sign in" | Email |
| 2 | Signed out | Straight after sign-out | A plain note above the fields: "You signed out." It shows once; a reload clears it | Email |
| 3 | Sending | The form was posted and no answer has come | The button reads "Signing in…" and cannot be pressed again; the framework's progress bar appears when the answer is slow | Stays |
| 4 | Refused | Wrong email or password | A refusal above the fields: "Wrong email or password." The email stays; the password is emptied | Password |
| 5 | Locked | One more try after five wrong ones in a minute (W2-18b) | The refusal "Too many tries. Try again in 42 seconds." The button cannot be pressed and reads "Wait 42 s", counting down each second. The fields stay usable | Password |
| 6 | Wait over | The count reached 0 | The refusal gives way to the note "You can try again now."; the button reads "Sign in" again | Stays |
| 7 | Field error | An empty field or a malformed email that got past the browser's own check | The field's border thickens and turns to the error colour, with the server's sentence under it | First field in error |
| 8 | Unreachable | The post got no answer at all | The refusal "Could not reach Ergon. Try again." The email and the password both stay, so trying again is one press | Stays |
| 9 | Signed in | Right email and password | No message: the page first asked for, or the dashboard (SI-6) | The new page's |

Notes on the states:

- **Locked counts on the button, not in the sentence.** The refusal is an alert, which a screen
  reader reads when it appears; a number changing inside it would be read again every second. So
  the sentence stays as the server wrote it and the count runs on the button, which is not a live
  region. The server sends the wait twice: in the sentence, and as a number the page counts down
  (section 6). The count is measured against the clock, so a tab the browser slowed ends on time.
- **A reload while locked** shows the empty page: the server, not the page, holds the limit, and
  the next try brings the refusal back with the time that is left.
- **A message is one of three, never two:** a refusal replaces the "You signed out." note, and
  "You can try again now." replaces the refusal it follows.
- **A server fault** (a 5xx answer) is not a state of this page: the error page shows it, as on
  every page.
- **Without JavaScript** the page says "Ergon needs JavaScript to show this page." The pages are
  rendered in the browser (no server-side rendering in the released image).

## 4. Colour tokens

The palette is the wireframes', kept as tokens in `resources/css/app.css`. Each token holds a
light and a dark value and the page's `color-scheme` follows the system, so a page writes
`bg-panel` or `text-ink` and is right in both. A manual switch, if the owner wants one, is a
phase 5 question. Contrast is against the surface named, light then dark (WCAG 2.2 asks 4.5 for
text and 3 for the edges of controls and for focus marks).

| Token | Light | Dark | Used for | Contrast |
|---|---|---|---|---|
| `bg` | #f8fafc | #0b1120 | The page; plain notes | |
| `panel` | #ffffff | #111827 | The panel, the fields | |
| `ink` | #0f172a | #f1f5f9 | Text | on panel 17.9, 16.2; on bg 17.1, 17.2 |
| `muted` | #64748b | #94a3b8 | Secondary text: the line under the panel | on panel 4.8, 6.9; on bg 4.6, 7.3 |
| `line` | #e2e8f0 | #1f2a3d | Panel and note borders; the button while it cannot be pressed | decoration |
| `edge` | #64748b | #94a3b8 | Field borders | on panel 4.8, 6.9 |
| `accent` | #4f46e5 | #818cf8 | The button, "Show", the focus ring | on panel 6.3, 6.0; on bg 6.0, 6.3 |
| `accent-ink` | #ffffff | #0b1120 | The button's label | on accent 6.3, 6.3 |
| `stuck` | #b91c1c | #f87171 | Refusal and field-error text, the border of a field in error | on stuck-bg 5.9, 6.4; on panel 6.5, 6.4 |
| `stuck-bg` | #fef2f2 | #2a1215 | The refusal's background | |
| `stuck-line` | #fca5a5 | #991b1b | The refusal's border | decoration |

The dashboard's views add the rest of the wireframes' palette under the same rule (task
20261215-60): `panel2` (table heads, board columns), `ink2` (secondary text on `panel2`, where
`muted` is under 4.5), `line2`, `accent-soft` (chips), `ok`, `slow`, `wait` (each with `-bg`,
`slow` and `wait` with `-line`), `high` (priority high), and `hd`, `hd-ink`, `hd-panel`,
`hd-line` for the frame's header, which is dark in both schemes. `resources/css/app.css` holds the
values and the few component classes built on them (`panel`, `btn`, `field`, `pill`, `tab`); axe
checks the pairs in both schemes.

Two departures from the wireframes: field borders use `edge`, not the wireframes' lighter line
(1.5 against the panel, under the 3 that a control's edge needs), and the names `stuck`,
`stuck-bg` and `stuck-line` are kept because the dashboard's stuck marker uses the same three.
The build turns each token into a pair chosen by the system's setting, so a browser without the
`light-dark()` colour function still gets both (seen in the built stylesheet).

## 5. Accessibility

The target is DOD-S-18: WCAG 2.2 level AA, use by keyboard alone, and every state shown. The
criterion numbers are WCAG 2.2's (<https://www.w3.org/TR/WCAG22/>; the text was not read again for
this doc).

| Need | How the page meets it |
|---|---|
| Names and roles (1.3.1, 4.1.2) | Each field has a visible label tied to it; the form is named by its heading; "Show" is a button whose full name is "Show password" or "Hide password" |
| Purpose of fields (1.3.5) | `autocomplete` is `username` and `current-password`, so a password manager fills both |
| Contrast (1.4.3, 1.4.11) | The table in section 4; nothing on the page is under 4.5 for text or 3 for an edge |
| Reflow and zoom (1.4.4, 1.4.10) | One column that narrows to 320px; sizes in rem; field text is 16px, so a phone does not zoom in on focus |
| Keyboard (2.1.1, 2.4.3) | Everything is a native field or button; the order is section 2's |
| Focus (2.4.7, 2.4.11) | A 2px accent ring, 2px clear of the control, on every control; nothing covers a focused control |
| Target size (2.5.8) | Fields and the button are 44px tall; "Show" is at least 24px by 24px |
| Errors (3.3.1, 3.3.3) | In words, beside what they are about; each field is tied to its own error and to the refusal (`aria-describedby`), so moving focus to Password after a refusal reads the refusal |
| Signing in (3.3.8) | Nothing to remember but the password: paste and password managers work, and "Show" lets the owner check what was typed |
| Messages (4.1.3) | A refusal is an alert, read at once; "You signed out." and "You can try again now." are status notes, read when the reader is idle |
| Motion | None of its own; the progress bar is the framework's |

Checked on 2026-12-13 in Chrome with axe-core 4.14.1 (its WCAG 2.0 to 2.2 A and AA rules and its
best practices): no finding in states 1, 2, 4, 5, 6 and 7, light and dark. That was a run by
hand. The gate (F7 accessibility checks, `09-repo-guard-rails.md`) arrives with the phase 5
views and should take this page as its first case.

## 6. Words and where they come from

| Words | Written by | Sent as |
|---|---|---|
| "Sign in", "Email", "Password", "Show", "Hide", "Signing in…", "Wait 42 s", "You can try again now." | the page | |
| "Forgot the password? Set a new one on the server with `ergon user:owner-login`." | the page | |
| "Could not reach Ergon. Try again." | the page (SI-2) | |
| "Wrong email or password." | the server | the error `form` |
| "Too many tries. Try again in 42 seconds." | the server | the error `form`, and the flash value `wait` (whole seconds, 1 to 60) |
| "You signed out." | the server | the shared prop `status` (the session's flash) |
| "The email field is required." and the like | the framework's validation | the errors `email` and `password` |
| "Ergon" | the instance's name | the shared prop `name` |

The page says "sign in" and "sign out", the words of S-04. The addresses stay `/login` and
`/logout`: they are not words the owner reads, and links to them exist.

## 7. Left for later

- **The F7 gate and component tests** (TS-9) for this page, with the phase 5 views. Today the
  server's side of every state is tested (`tests/feature/s04_test.go`) and the count's arithmetic
  has unit tests; the page's own rendering was checked by hand in a browser.
- **A sign-in frame in the wireframes.** This doc and the page itself are the reference.
- **The error page and the skeleton live page** now use the tokens and nothing more; their design
  is phase 5's.
- **A Caps Lock hint** on the password field: "Show" covers the need.
