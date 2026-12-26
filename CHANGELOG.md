# Changelog

## [1.1.0](https://github.com/zbmowrey/ergon/compare/v1.0.0...v1.1.0) (2026-12-26)


### Features

* **api:** approve risky requests with a passkey (ERG-2543) ([#533](https://github.com/zbmowrey/ergon/issues/533)) ([5d48181](https://github.com/zbmowrey/ergon/commit/5d48181b61c222febd3f8718fcb42d4a02cbeef9))
* **web:** keep the text of a late answer (ERG-2510) ([#547](https://github.com/zbmowrey/ergon/issues/547)) ([1c62a9d](https://github.com/zbmowrey/ergon/commit/1c62a9dbbdb50a76b37c700c95d402b8d2de3bb9))


### Bug Fixes

* **api:** tell callers task.get includes questions (ERG-2434) ([#539](https://github.com/zbmowrey/ergon/issues/539)) ([e76bb6f](https://github.com/zbmowrey/ergon/commit/e76bb6fb516d1635c0da3f50c03fcb3fdd669aaa))
* **core:** close no task over an open child (ERG-2525) ([#537](https://github.com/zbmowrey/ergon/issues/537)) ([3dc6b81](https://github.com/zbmowrey/ergon/commit/3dc6b814a85c77615adad24887f79bf6660e6013))
* **core:** never hold a parent; name a taken ref (ERG-2603) ([#540](https://github.com/zbmowrey/ergon/issues/540)) ([f964214](https://github.com/zbmowrey/ergon/commit/f9642142661fb127725bf44a1e28c7013ee2c1d5))
* **core:** refuse to make a held task a group (ERG-2642) ([#548](https://github.com/zbmowrey/ergon/issues/548)) ([331bc71](https://github.com/zbmowrey/ergon/commit/331bc71ffd5dce6411da81b3bf0db093acd65ec1))
* **core:** take the locks of every write in one order (ERG-2525) ([#538](https://github.com/zbmowrey/ergon/issues/538)) ([1899b64](https://github.com/zbmowrey/ergon/commit/1899b64fdf38ea44ecf492181c05b2958a530c01))
* **deploy:** a finished pod no longer rolls a release back ([#534](https://github.com/zbmowrey/ergon/issues/534)) ([6fdecd7](https://github.com/zbmowrey/ergon/commit/6fdecd7cd0b443b181583832bdecdb9e5ffb1d73))
* **store:** end a deadlock of parent and child writes (ERG-2525) ([#536](https://github.com/zbmowrey/ergon/issues/536)) ([f1f28ef](https://github.com/zbmowrey/ergon/commit/f1f28ef9769f01b3e87697ee06fc5d1f751fd0ef))
* **web:** keep a page's refusal on a live reload (ERG-2653) ([#549](https://github.com/zbmowrey/ergon/issues/549)) ([a442604](https://github.com/zbmowrey/ergon/commit/a4426047d32419bde8ca0e9938008a259a7b6a77))
* **web:** keep a refused edit open on a live reload (ERG-2641) ([#543](https://github.com/zbmowrey/ergon/issues/543)) ([549dc87](https://github.com/zbmowrey/ergon/commit/549dc87dc3e4423927ae99d42d8963d95e938d4c))
* **web:** keep a view's refusal on a live reload (ERG-2641) ([#545](https://github.com/zbmowrey/ergon/issues/545)) ([8009597](https://github.com/zbmowrey/ergon/commit/80095976159e782260449b915f2ab4f6115cc6ab))

## [1.0.0](https://github.com/zbmowrey/ergon/compare/v0.37.0...v1.0.0) (2026-12-25)


### Features

* **api:** name the open operations in task.get (ERG-2348) ([#527](https://github.com/zbmowrey/ergon/issues/527)) ([2e8542c](https://github.com/zbmowrey/ergon/commit/2e8542c194ab00b4bc4a977de47cbaa9a26bbf91))
* **api:** refuse an open task under a closed parent (ERG-2433) ([#531](https://github.com/zbmowrey/ergon/issues/531)) ([b2e9603](https://github.com/zbmowrey/ergon/commit/b2e96039d272242670761317303116bb71dbc773))


### Bug Fixes

* **realtime:** keep the text of a crash out of the log ([#530](https://github.com/zbmowrey/ergon/issues/530)) ([28ca724](https://github.com/zbmowrey/ergon/commit/28ca7249f6117dee1372753b0585b147b33f6b2f))


### Documentation

* **release:** close phase 7 for 1.0.0 (ERG-1975) ([#532](https://github.com/zbmowrey/ergon/issues/532)) ([0559188](https://github.com/zbmowrey/ergon/commit/05591887f5c5215ad02f83886adb6e64ea0cfe83))

## [0.37.0](https://github.com/zbmowrey/ergon/compare/v0.36.0...v0.37.0) (2026-12-25)


### Features

* **api:** drop a parent with its open children (ERG-2372) ([#525](https://github.com/zbmowrey/ergon/issues/525)) ([5631e67](https://github.com/zbmowrey/ergon/commit/5631e67bce8cc90c9f46fa936365912a8ca85f7e))
* **mcp:** open questions resource and two prompts (ERG-2371) ([#524](https://github.com/zbmowrey/ergon/issues/524)) ([dbf907d](https://github.com/zbmowrey/ergon/commit/dbf907dbdc7537f04136cfdb7f497ca106031f76))
* **ui:** edit type, repo, area, estimates, dates (ERG-2370) ([#522](https://github.com/zbmowrey/ergon/issues/522)) ([b4743fc](https://github.com/zbmowrey/ergon/commit/b4743fc26955cb9df3a659be4ec9438312482c49))


### Bug Fixes

* **ui:** count a silent waiting run as waiting (ERG-2347) ([#520](https://github.com/zbmowrey/ergon/issues/520)) ([bdfdc8f](https://github.com/zbmowrey/ergon/commit/bdfdc8ffa5196a3dee13a4a016d6961b9b1fcb22))


### Performance Improvements

* **mcp:** register tools without copying the contract (ERG-2373) ([#526](https://github.com/zbmowrey/ergon/issues/526)) ([a164539](https://github.com/zbmowrey/ergon/commit/a164539e8de4c2e5e4a0f04ac1025d583b1649ca))

## [0.36.0](https://github.com/zbmowrey/ergon/compare/v0.35.0...v0.36.0) (2026-12-25)


### ⚠ BREAKING CHANGES

* **api:** PUT /settings/{key} refuses lease.heartbeat_seconds over 3600 and lease.max_expired_attempts over 100, and every task write refuses expected_minutes over 525600. A client that sends more must send at most the max that GET /meta lists.

### Bug Fixes

* **api:** bound the last lease and estimate values (ERG-2321) ([#516](https://github.com/zbmowrey/ergon/issues/516)) ([fa3c088](https://github.com/zbmowrey/ergon/commit/fa3c088e75c3dd04f36428451d27897f61f6eca8))
* **api:** close small gaps in bundle, forms and paging ([#517](https://github.com/zbmowrey/ergon/issues/517)) ([9ce5780](https://github.com/zbmowrey/ergon/commit/9ce578006d8e5fc131c550381c150b4ee7e226bb))
* **store:** tell of more after 200 questions (ERG-2356) ([#519](https://github.com/zbmowrey/ergon/issues/519)) ([6704bdf](https://github.com/zbmowrey/ergon/commit/6704bdf6d9e1cf2f3d10f035a62a7b6ac941af5d))

## [0.35.0](https://github.com/zbmowrey/ergon/compare/v0.34.1...v0.35.0) (2026-12-25)


### ⚠ BREAKING CHANGES

* **api:** PUT /lanes/{lane} and PUT /settings/{key} refuse a lease over 86400 seconds, and any other duration setting over 365 days, and a time factor over 100. A client that sends a longer one must send at most the setting's max, which GET /meta lists.

### Features

* **api:** filter comment.list by attempt (ERG-2291) ([#515](https://github.com/zbmowrey/ergon/issues/515)) ([444b491](https://github.com/zbmowrey/ergon/commit/444b491e6d32523fa158104fe336a3dace9a5c09))
* **api:** filter comment.list by time, newest first (ERG-2291) ([#512](https://github.com/zbmowrey/ergon/issues/512)) ([1f71a23](https://github.com/zbmowrey/ergon/commit/1f71a235982f569ad3abf0f158e0432e5dc70587))
* filter task.list by holder, flag and waiting (ERG-2290) ([#514](https://github.com/zbmowrey/ergon/issues/514)) ([e6b9051](https://github.com/zbmowrey/ergon/commit/e6b90513b45da651d2e81a48319ee265a4d44f7a))
* **ui:** withdraw an open question (ERG-2289) ([#513](https://github.com/zbmowrey/ergon/issues/513)) ([0b33da7](https://github.com/zbmowrey/ergon/commit/0b33da75da85acaaae3542c9d3cfc263eef0fd98))


### Bug Fixes

* **api:** cap lease lengths, sort lanes by bytes (ERG-2287) ([#510](https://github.com/zbmowrey/ergon/issues/510)) ([83caecf](https://github.com/zbmowrey/ergon/commit/83caecf8cc63ca2f2c5de4e9d2ae4b00e02bfdc1))
* **mcp:** keep serving when one call panics (ERG-2225) ([#507](https://github.com/zbmowrey/ergon/issues/507)) ([d3aa11c](https://github.com/zbmowrey/ergon/commit/d3aa11c615ff89d16fb8a5fac7c312cafb28dc19))
* **mcp:** match tool hints to the docs, name bundle questions ([#511](https://github.com/zbmowrey/ergon/issues/511)) ([19e3da0](https://github.com/zbmowrey/ergon/commit/19e3da08c82dd34429ad17cb135335f584bb3a3e))

## [0.34.1](https://github.com/zbmowrey/ergon/compare/v0.34.0...v0.34.1) (2026-12-24)


### Bug Fixes

* **web:** Today survives a failed read of the runs (ERG-2088) ([#503](https://github.com/zbmowrey/ergon/issues/503)) ([33a791b](https://github.com/zbmowrey/ergon/commit/33a791bb14a015ed2853e1965836cf6306502f46))

## [0.34.0](https://github.com/zbmowrey/ergon/compare/v0.33.0...v0.34.0) (2026-12-24)


### ⚠ BREAKING CHANGES

* task_create_batch and POST /tasks/create_batch no longer list inherit on items. Both always refused it, so a client has nothing to change.

### Features

* **store:** prune expired idempotency records (ERG-1668) ([#481](https://github.com/zbmowrey/ergon/issues/481)) ([bbf46c4](https://github.com/zbmowrey/ergon/commit/bbf46c406b726fd86c2c41afc489ddd50573b8e4))
* **ui:** open a stored file from the task page (ERG-2046) ([#500](https://github.com/zbmowrey/ergon/issues/500)) ([0d2701f](https://github.com/zbmowrey/ergon/commit/0d2701f437439757eeb1b7578d40a17a1fc555a8))
* **ui:** scheduled runs on the Today page (ERG-1639, 2/2) ([#480](https://github.com/zbmowrey/ergon/issues/480)) ([6f4889f](https://github.com/zbmowrey/ergon/commit/6f4889fb763072f4bcf25c9b0ba70440f86d2531))
* **web:** Today reads the scheduled runs (ERG-1639, 1/2) ([#479](https://github.com/zbmowrey/ergon/issues/479)) ([ab877c3](https://github.com/zbmowrey/ergon/commit/ab877c36fb1ef8833299e1a15d83cc3a2db8c8d7))


### Bug Fixes

* 4xx for bad MCP reads, surrogates, huge numbers (ERG-1784) ([#488](https://github.com/zbmowrey/ergon/issues/488)) ([56a08cd](https://github.com/zbmowrey/ergon/commit/56a08cdcc08e0e4c20ea753eea6ce454dfa63b97))
* answer 4xx to bad text in REST and the User-Agent (ERG-1770) ([#486](https://github.com/zbmowrey/ergon/issues/486)) ([18ce0ed](https://github.com/zbmowrey/ergon/commit/18ce0ed58dbe3b7e7ee275776f8863c1901a052e))
* cap custom by its read-back size (ERG-1794) ([#491](https://github.com/zbmowrey/ergon/issues/491)) ([e9f337d](https://github.com/zbmowrey/ergon/commit/e9f337df6db98eb93840fd48a0148faf436a26b9))
* **mcp:** answer a call past its deadline (ERG-1824) ([#495](https://github.com/zbmowrey/ergon/issues/495)) ([a36cf91](https://github.com/zbmowrey/ergon/commit/a36cf913dc6061a48b659a16b5224d165e0dcb2d))
* name parent_id in the triage prompt, correct MCP returns ([#490](https://github.com/zbmowrey/ergon/issues/490)) ([7de18b5](https://github.com/zbmowrey/ergon/commit/7de18b58545dca0203451618d4e29872bf55c1f9))
* refuse input that made a write answer 500 (ERG-1811) ([#493](https://github.com/zbmowrey/ergon/issues/493)) ([63824d6](https://github.com/zbmowrey/ergon/commit/63824d61ba31cb3f0207c33b97d071cad3da2ac7))
* refuse unstorable text in the core's writes (ERG-1770) ([#487](https://github.com/zbmowrey/ergon/issues/487)) ([d36e88e](https://github.com/zbmowrey/ergon/commit/d36e88e03a3f4c0f16cb81b2cdf07cc126b1c9b1))
* stop offering inherit on task_create_batch items (ERG-1817) ([#494](https://github.com/zbmowrey/ergon/issues/494)) ([ee6eaa1](https://github.com/zbmowrey/ergon/commit/ee6eaa1388651672248600d72d04726a1326608c))
* **web:** refuse a NUL in a dashboard query (ERG-1698) ([#483](https://github.com/zbmowrey/ergon/issues/483)) ([08f8f43](https://github.com/zbmowrey/ergon/commit/08f8f43dda7bd6f1e7060c79c4fbcc3a2eaee3f8))
* **web:** refuse invalid UTF-8 as well as NUL (ERG-1748) ([8a09efe](https://github.com/zbmowrey/ergon/commit/8a09efe55381fccf0253ff3b9d0a01a37030be59))
* **web:** refuse invalid UTF-8 as well as NUL (ERG-1748) ([#485](https://github.com/zbmowrey/ergon/issues/485)) ([8a09efe](https://github.com/zbmowrey/ergon/commit/8a09efe55381fccf0253ff3b9d0a01a37030be59))

## [0.33.0](https://github.com/zbmowrey/ergon/compare/v0.32.0...v0.33.0) (2026-12-23)


### Features

* **api:** redact a run's text and refuse NUL (ERG-1658) ([#478](https://github.com/zbmowrey/ergon/issues/478)) ([e554096](https://github.com/zbmowrey/ergon/commit/e5540960fbdb2acbefbd351db68b784cd454c15b))
* **api:** run.list and the adapter contract (ERG-1637, part 5) ([#477](https://github.com/zbmowrey/ergon/issues/477)) ([9f1a7be](https://github.com/zbmowrey/ergon/commit/9f1a7be372f06e5cc0ff3f9b9eb2737b8c170834))
* **api:** run.report, POST /runs (ERG-1637, part 4) ([#476](https://github.com/zbmowrey/ergon/issues/476)) ([1c8fb5d](https://github.com/zbmowrey/ergon/commit/1c8fb5dc4a562221197d03d2ce66a861d4a3b9da))
* **core:** the rules of a run report (ERG-1637, part 1) ([#473](https://github.com/zbmowrey/ergon/issues/473)) ([ac95095](https://github.com/zbmowrey/ergon/commit/ac9509520e54f04285d62ead7ae41598ab076524))
* **store:** report capability and runs table (ERG-1637, part 2) ([#474](https://github.com/zbmowrey/ergon/issues/474)) ([7e6c8b6](https://github.com/zbmowrey/ergon/commit/7e6c8b6256833516dfee9846c132a2a145943061))
* **store:** scheduled runs in both stores (ERG-1637, part 3) ([#475](https://github.com/zbmowrey/ergon/issues/475)) ([056b431](https://github.com/zbmowrey/ergon/commit/056b4317f04013056f60933c3547370102d5648b))

## [0.32.0](https://github.com/zbmowrey/ergon/compare/v0.31.1...v0.32.0) (2026-12-22)


### Features

* **ui:** active work, waits and the queue on Today ([#470](https://github.com/zbmowrey/ergon/issues/470)) ([7167c8f](https://github.com/zbmowrey/ergon/commit/7167c8f39af74a93b3aa1115906afc41a81ba31b))
* **ui:** results on finished tasks, and the Today docs ([#471](https://github.com/zbmowrey/ergon/issues/471)) ([92c25d9](https://github.com/zbmowrey/ergon/commit/92c25d98ad4b5422ef5652946cfae58889a8e39d))
* **ui:** the local day and words of the Today page ([#467](https://github.com/zbmowrey/ergon/issues/467)) ([7994140](https://github.com/zbmowrey/ergon/commit/7994140ab8c34a90d8789a789c971df61405ba1c))
* **ui:** the Today page lists what a day finished ([#469](https://github.com/zbmowrey/ergon/issues/469)) ([23899b8](https://github.com/zbmowrey/ergon/commit/23899b88f2b828251f9851c9d1ce868e1b41345d))
* **ui:** the Today view ([#468](https://github.com/zbmowrey/ergon/issues/468)) ([7471483](https://github.com/zbmowrey/ergon/commit/7471483a23729cc8e97f9d8b64616e8baff300b2))

## [0.31.1](https://github.com/zbmowrey/ergon/compare/v0.31.0...v0.31.1) (2026-12-15)


### Bug Fixes

* **core:** refuse a move note over status_note's limit (ERG-1330) ([#458](https://github.com/zbmowrey/ergon/issues/458)) ([1f4bcd0](https://github.com/zbmowrey/ergon/commit/1f4bcd0ccc5096d91975d9c4bc00b17165a93dad))
* **ui:** date field focus ring; phase 6 done (W6-11) ([#456](https://github.com/zbmowrey/ergon/issues/456)) ([3844f1a](https://github.com/zbmowrey/ergon/commit/3844f1a5ef6897c673a18e16c98b6edb870d923a))

## [0.31.0](https://github.com/zbmowrey/ergon/compare/v0.30.0...v0.31.0) (2026-12-15)


### Features

* **api:** save a view over REST, POST /views (W6-03d) ([#455](https://github.com/zbmowrey/ergon/issues/455)) ([4afafad](https://github.com/zbmowrey/ergon/commit/4afafadda232f652b81df73a6cd005170ac526d4))

## [0.30.0](https://github.com/zbmowrey/ergon/compare/v0.29.0...v0.30.0) (2026-12-15)


### Features

* **ui:** measured stays beside each threshold (W6-08) ([#440](https://github.com/zbmowrey/ergon/issues/440)) ([03f9c8c](https://github.com/zbmowrey/ergon/commit/03f9c8cf5afce433b73cd4d275d663e770c6fe9e))
* **ui:** the Flow page with period, filters and links (W6-08) ([#444](https://github.com/zbmowrey/ergon/issues/444)) ([e3a0dc9](https://github.com/zbmowrey/ergon/commit/e3a0dc91578af1153aff64b8da2e3089cf041174))
* **ui:** the Flow page's words, trends and task links (W6-08) ([#443](https://github.com/zbmowrey/ergon/issues/443)) ([31f7b09](https://github.com/zbmowrey/ergon/commit/31f7b09112386aabc5c94efca142f099aa4b91f9))
* **ui:** the List opens the tasks named by keys (W6-08) ([#441](https://github.com/zbmowrey/ergon/issues/441)) ([8cb2642](https://github.com/zbmowrey/ergon/commit/8cb2642377fa11bcaa2661ef30418a199bee58a9))
* **web:** Flow numbers at /flow with their task keys (W6-08) ([#442](https://github.com/zbmowrey/ergon/issues/442)) ([0c61fe3](https://github.com/zbmowrey/ergon/commit/0c61fe3659c267d10177adf9d25c1856fc9f7d1b))
* **web:** the Flow page counts open tasks by flag (W6-08) ([#445](https://github.com/zbmowrey/ergon/issues/445)) ([ea3d84a](https://github.com/zbmowrey/ergon/commit/ea3d84af7e0721d7ede026e32ded5f286c1437d0))

## [0.29.0](https://github.com/zbmowrey/ergon/compare/v0.28.0...v0.29.0) (2026-12-15)


### Features

* **api:** flow.summary on REST and MCP (W6-04, 5/5) ([#433](https://github.com/zbmowrey/ergon/issues/433)) ([7cefefa](https://github.com/zbmowrey/ergon/commit/7cefefa06d238341ec33761ca0bc9802bc9c3897))
* **core:** adaptive slow thresholds (W6-04, 2/4) ([#428](https://github.com/zbmowrey/ergon/issues/428)) ([4e0165e](https://github.com/zbmowrey/ergon/commit/4e0165ebd86487d52b841dff7da363cc3545a99d))
* **core:** flow.summary counts and attention (W6-04, 3/4) ([#431](https://github.com/zbmowrey/ergon/issues/431)) ([e0ecf5c](https://github.com/zbmowrey/ergon/commit/e0ecf5cab5bb8e51b65ad51bd0f1c33fec7f0c04))
* **core:** flow.summary period numbers (W6-04, 4/5) ([#432](https://github.com/zbmowrey/ergon/issues/432)) ([767975f](https://github.com/zbmowrey/ergon/commit/767975f1de2effac24738abec40d88acba92c306))
* **core:** task.delete and task.restore, soft delete (W5-17) ([#413](https://github.com/zbmowrey/ergon/issues/413)) ([898b206](https://github.com/zbmowrey/ergon/commit/898b206cc0d3cf09cfc454f11fcd33a7ef6ba041))
* **store:** read the status moves of tasks (W6-04, 1/4) ([#427](https://github.com/zbmowrey/ergon/issues/427)) ([0d2f51a](https://github.com/zbmowrey/ergon/commit/0d2f51ad5b1b3e5d36e3b8e8df604f14bb2a5319))
* **ui:** /settings saves thresholds (W6-06, part 2) ([#400](https://github.com/zbmowrey/ergon/issues/400)) ([23e9003](https://github.com/zbmowrey/ergon/commit/23e90037feae4e3e6f04426cfbda26c2d0516100))
* **ui:** delete and restore a closed task from its page (W5-17) ([#414](https://github.com/zbmowrey/ergon/issues/414)) ([a4609d7](https://github.com/zbmowrey/ergon/commit/a4609d7ab37028687ef5ea00533ec5e7cd1f6aa4))
* **ui:** link the Workers page; W6-05 done ([#435](https://github.com/zbmowrey/ergon/issues/435)) ([cd87e47](https://github.com/zbmowrey/ergon/commit/cd87e47a246afe9dbdd52936ae785b65381f3880))
* **ui:** stuck and slow markers on three views (W6-07) ([#429](https://github.com/zbmowrey/ergon/issues/429)) ([3ab6dc3](https://github.com/zbmowrey/ergon/commit/3ab6dc371858775584222585231ff57e9c7b97df))
* **ui:** take a task back from its page (W6-10) ([#436](https://github.com/zbmowrey/ergon/issues/436)) ([49af7df](https://github.com/zbmowrey/ergon/commit/49af7df891c7ddbc8ce81e9e714f4ede983ef31f))
* **ui:** the Board grouped by holder (O-18, W6-05) ([#419](https://github.com/zbmowrey/ergon/issues/419)) ([caade0e](https://github.com/zbmowrey/ergon/commit/caade0eee37ccf6463c38fab71e0d1d4875b4c2d))
* **ui:** the Workers page component (O-18, W6-05) ([#423](https://github.com/zbmowrey/ergon/issues/423)) ([235efd2](https://github.com/zbmowrey/ergon/commit/235efd24fc2eeccf2e72e5be0a43f64dc9d2ab9d))
* **ui:** views menu, Save and Save as, modified (W6-09) ([#439](https://github.com/zbmowrey/ergon/issues/439)) ([1d85b1a](https://github.com/zbmowrey/ergon/commit/1d85b1a11f18e590fdc25d7575f8200911ebf04f))
* **web:** delete a view and set the default (W6-03, part 5) ([#422](https://github.com/zbmowrey/ergon/issues/422)) ([268b26e](https://github.com/zbmowrey/ergon/commit/268b26eecccb74ad989a8c03fff975837fab8661))
* **web:** move a view in the menu (W6-03, part 6) ([#430](https://github.com/zbmowrey/ergon/issues/430)) ([756bc36](https://github.com/zbmowrey/ergon/commit/756bc36737931e6516711d020aa29d3aeb1078b1))
* **web:** open saved views, default at /, task= (W6-09) ([#437](https://github.com/zbmowrey/ergon/issues/437)) ([6e56b63](https://github.com/zbmowrey/ergon/commit/6e56b63121d422d56ff5f744156c463822c125c7))
* **web:** the Workers read and hold handler (O-18, W6-05) ([#420](https://github.com/zbmowrey/ergon/issues/420)) ([2a6b3c1](https://github.com/zbmowrey/ergon/commit/2a6b3c1818f1e0bf0a9b94319adf93ef16ea6c04))


### Performance Improvements

* **core:** read a page's dependency links at once (W6-04) ([#434](https://github.com/zbmowrey/ergon/issues/434)) ([bbe4a8e](https://github.com/zbmowrey/ergon/commit/bbe4a8ebcf7ed137f0542c68a7993a8aaf5fe501))

## [0.28.0](https://github.com/zbmowrey/ergon/compare/v0.27.0...v0.28.0) (2026-12-15)


### Features

* **api:** flags and attention on the wire (W6-01, 3/3) ([#417](https://github.com/zbmowrey/ergon/issues/417)) ([fcbc8ab](https://github.com/zbmowrey/ergon/commit/fcbc8abbe6d1973a1fa8d09c3fd58f7980baec51))
* **api:** GET /views lists the saved views (W6-03, part 3) ([#416](https://github.com/zbmowrey/ergon/issues/416)) ([170357d](https://github.com/zbmowrey/ergon/commit/170357d8cb0fbf49a23a62850a1681fadbe193ce))
* **core:** flags on task reads and attention filter (W6-01, 2/3) ([#408](https://github.com/zbmowrey/ergon/issues/408)) ([9e703f0](https://github.com/zbmowrey/ergon/commit/9e703f079351a958d857b096cc196ff2db5694b0))
* **store:** views table and stores (W6-03, part 2) ([#409](https://github.com/zbmowrey/ergon/issues/409)) ([9063224](https://github.com/zbmowrey/ergon/commit/906322470810374b2b56c62acd6fb2d45a5a11f2))
* **ui:** a failed read keeps the view, with Retry (W5-17) ([#402](https://github.com/zbmowrey/ergon/issues/402)) ([2a7de19](https://github.com/zbmowrey/ergon/commit/2a7de19b2c39b7e73ea718678098233a74c82d39))
* **ui:** Board cards flash; moved rows say so (W5-17) ([#403](https://github.com/zbmowrey/ergon/issues/403)) ([bf598db](https://github.com/zbmowrey/ergon/commit/bf598db11cd9f5b4673ec6000af53131b3fd3a7c))
* **ui:** history shows time in status, text diffs (W5-17) ([#405](https://github.com/zbmowrey/ergon/issues/405)) ([a1e4fb8](https://github.com/zbmowrey/ergon/commit/a1e4fb89960eb3e540decdf0a33c4c96a9f0c752))
* **ui:** Settings page and threshold table (W6-06, part 1) ([#415](https://github.com/zbmowrey/ergon/issues/415)) ([d642cc6](https://github.com/zbmowrey/ergon/commit/d642cc65d9808bb9569e5ec2dc2d49c61296b683))
* **ui:** task page keeps a gone task, closes on Esc (W5-17) ([#404](https://github.com/zbmowrey/ergon/issues/404)) ([857a127](https://github.com/zbmowrey/ergon/commit/857a127724acc585af5283118c056a5a2b1acbcf))
* **ui:** the field editor prompts for a reason (W5-17) ([#411](https://github.com/zbmowrey/ergon/issues/411)) ([37202b4](https://github.com/zbmowrey/ergon/commit/37202b46e9a40fc78db3d8a443c8435dcaed611b))
* **ui:** the Workers view component (O-18, W6-05) ([#421](https://github.com/zbmowrey/ergon/issues/421)) ([565b83d](https://github.com/zbmowrey/ergon/commit/565b83de69c47f91eec43ef47dd2df6eb14d5884))
* **web:** Board filters, filtered counts, see more (W5-17) ([#410](https://github.com/zbmowrey/ergon/issues/410)) ([02c9a64](https://github.com/zbmowrey/ergon/commit/02c9a6465c122179d1d03bfd2484cf4ba031472f))
* **web:** save a view from the dashboard (W6-03, part 4) ([#418](https://github.com/zbmowrey/ergon/issues/418)) ([3fda1b2](https://github.com/zbmowrey/ergon/commit/3fda1b29dd01684a8d7973650f04bb037ac8a21b))

## [0.27.0](https://github.com/zbmowrey/ergon/compare/v0.26.0...v0.27.0) (2026-12-15)


### Features

* **core:** saved view rules (W6-03, part 1) ([#401](https://github.com/zbmowrey/ergon/issues/401)) ([b554092](https://github.com/zbmowrey/ergon/commit/b554092b6b1fd453c2ee371fe625669c989b2e5b))
* **core:** the flags of 02[#15](https://github.com/zbmowrey/ergon/issues/15) as pure domain rules (W6-01, 1/3) ([#399](https://github.com/zbmowrey/ergon/issues/399)) ([0236461](https://github.com/zbmowrey/ergon/commit/02364613745c95c9d34a143031845ce3bed4372c))
* **ui:** retire the skeleton /live page (W5-12, E5.7) ([#362](https://github.com/zbmowrey/ergon/issues/362)) ([e97e4a0](https://github.com/zbmowrey/ergon/commit/e97e4a06f308fd9fa1bea35440dd4bcbff2797c9))

## [0.26.0](https://github.com/zbmowrey/ergon/compare/v0.25.0...v0.26.0) (2026-12-15)


### Features

* **ui:** a List row changed by a live refresh is marked briefly ([#386](https://github.com/zbmowrey/ergon/issues/386)) ([11f392a](https://github.com/zbmowrey/ergon/commit/11f392a7462b521bf36e2e1599273e7eaa6b11f8))
* **ui:** the Board as columns of cards ([#383](https://github.com/zbmowrey/ergon/issues/383)) ([a5dcd14](https://github.com/zbmowrey/ergon/commit/a5dcd14ddf929cb549bda821915817aefd20a937))
* **ui:** the task page and New task in panels under a top bar ([#384](https://github.com/zbmowrey/ergon/issues/384)) ([60ce290](https://github.com/zbmowrey/ergon/commit/60ce2901c748653090634212dafb029b05c508b6))
* **ui:** Waiting on me and the answer forms restyled ([#385](https://github.com/zbmowrey/ergon/issues/385)) ([9349913](https://github.com/zbmowrey/ergon/commit/93499130078a5f4047a376af64742e7ff9e741d4))


### Bug Fixes

* **ci:** threshold-guard drops a deleted package's floor ([#382](https://github.com/zbmowrey/ergon/issues/382)) ([fe4d0eb](https://github.com/zbmowrey/ergon/commit/fe4d0ebcc9d8208cf663c725f321749434d8f6f0))

## [0.25.0](https://github.com/zbmowrey/ergon/compare/v0.24.0...v0.25.0) (2026-12-15)


### Features

* **ui:** the List as a table in a panel with status marks ([#380](https://github.com/zbmowrey/ergon/issues/380)) ([1cfd7e7](https://github.com/zbmowrey/ergon/commit/1cfd7e77c8d430015b6277e4308298e30d588142))

## [0.24.0](https://github.com/zbmowrey/ergon/compare/v0.23.0...v0.24.0) (2026-12-15)


### Features

* **core:** lease series and lane-live expiry labels (W4-18) ([#376](https://github.com/zbmowrey/ergon/issues/376)) ([46acf31](https://github.com/zbmowrey/ergon/commit/46acf316527b2d05d5f0def245fcf5e541f9252a))
* **ui:** design tokens, shared parts and the frame's header ([#379](https://github.com/zbmowrey/ergon/issues/379)) ([be5e884](https://github.com/zbmowrey/ergon/commit/be5e884b91636dbd8b714d800e8dee013db03a7d))

## [0.23.0](https://github.com/zbmowrey/ergon/compare/v0.22.0...v0.23.0) (2026-12-15)


### Features

* **ui:** stale edit conflicts field by field (BG-2, W5-13) ([#365](https://github.com/zbmowrey/ergon/issues/365)) ([0a65e09](https://github.com/zbmowrey/ergon/commit/0a65e0949ef60bd32d5d79dd280c96a54d30029b))

## [0.22.0](https://github.com/zbmowrey/ergon/compare/v0.21.0...v0.22.0) (2026-12-15)


### Features

* **core:** comment.edit on REST and MCP (W5-14, 1/2) ([#363](https://github.com/zbmowrey/ergon/issues/363)) ([7633301](https://github.com/zbmowrey/ergon/commit/7633301c751c640091cd6c7c96430eb6fe0efb51))
* **core:** earlier attempts in the task bundle (W4-20) ([#371](https://github.com/zbmowrey/ergon/issues/371)) ([46f4da3](https://github.com/zbmowrey/ergon/commit/46f4da347794efcf42c61d3d2ebf69eeb01722fb))
* **deploy:** smoke reads the List; live and 5xx checks (W5-12) ([#360](https://github.com/zbmowrey/ergon/issues/360)) ([dff5929](https://github.com/zbmowrey/ergon/commit/dff5929fc180a9c052829fa2a5713df017badbed))
* **ui:** board card moves on the server (W5-13, 1/2) ([#367](https://github.com/zbmowrey/ergon/issues/367)) ([fff7a41](https://github.com/zbmowrey/ergon/commit/fff7a415757140d2ea8aceb2010471ef1eb20a50))
* **ui:** edit your own comments in the task page (W5-14, 2/2) ([#372](https://github.com/zbmowrey/ergon/issues/372)) ([0649d3d](https://github.com/zbmowrey/ergon/commit/0649d3d9d4fae8d34c1689ef32c90689faeebb05))
* **ui:** move board cards by drag, keys or menu (W5-13, 2/2) ([#368](https://github.com/zbmowrey/ergon/issues/368)) ([9c0e29d](https://github.com/zbmowrey/ergon/commit/9c0e29d07cc3a0f36f849d57fb1228c7b951690e))
* **ui:** replay the missed events on reconnect (LV-5, W5-13) ([#364](https://github.com/zbmowrey/ergon/issues/364)) ([d5bbed6](https://github.com/zbmowrey/ergon/commit/d5bbed6f177776b6ce4c8bc69226e9d21d99eeee))


### Bug Fixes

* **deploy:** smoke task cycle matches the live server (W4-16c) ([#357](https://github.com/zbmowrey/ergon/issues/357)) ([d764fbe](https://github.com/zbmowrey/ergon/commit/d764fbea1fdb4b7770ceb804e08e22eed1f79683))

## [0.21.0](https://github.com/zbmowrey/ergon/compare/v0.20.0...v0.21.0) (2026-12-15)


### Features

* **deploy:** smoke task in the stability window (W4-16) ([#354](https://github.com/zbmowrey/ergon/issues/354)) ([bb0249c](https://github.com/zbmowrey/ergon/commit/bb0249c41321ce70417d73cfa3d9c2b6ec4442d2))


### Bug Fixes

* **ui:** refuse a stale field edit while live; a11y fixes (W5-10) ([#356](https://github.com/zbmowrey/ergon/issues/356)) ([7b9d3aa](https://github.com/zbmowrey/ergon/commit/7b9d3aa52390eb37563ca50a076c8cf7f12ae2eb))

## [0.20.0](https://github.com/zbmowrey/ergon/compare/v0.19.0...v0.20.0) (2026-12-15)


### Features

* **api:** holds and usage: hold, unhold, record_usage (W4-11) ([#350](https://github.com/zbmowrey/ergon/issues/350)) ([8af0311](https://github.com/zbmowrey/ergon/commit/8af03114424cec953b31757ef8ee53cfe649f10b))
* **ui:** holder and lease on list rows and board cards (W5-08) ([#348](https://github.com/zbmowrey/ergon/issues/348)) ([00c3b19](https://github.com/zbmowrey/ergon/commit/00c3b19d8c5a10a646612e1ec7252eef2ec6275f))
* **ui:** the task page Attempts section (W5-08) ([#352](https://github.com/zbmowrey/ergon/issues/352)) ([a5c2a44](https://github.com/zbmowrey/ergon/commit/a5c2a44d6d5e99d25958e2c2a1704323a2aaf223))

## [0.19.0](https://github.com/zbmowrey/ergon/compare/v0.18.0...v0.19.0) (2026-12-15)


### Features

* **api:** attempt.get and attempt.list on REST and MCP (W4-05) ([#336](https://github.com/zbmowrey/ergon/issues/336)) ([a628742](https://github.com/zbmowrey/ergon/commit/a628742afd6f5d7c478e1d66cf3b7b2b86ecb5a5))
* **api:** force, attempt_ended and notices (W4-08) ([#343](https://github.com/zbmowrey/ergon/issues/343)) ([734c49c](https://github.com/zbmowrey/ergon/commit/734c49c2db87e7ba35168521390ea8044fdbfdf4))
* **api:** review.accept and review.request_changes (W4-07) ([#345](https://github.com/zbmowrey/ergon/issues/345)) ([fe754b8](https://github.com/zbmowrey/ergon/commit/fe754b8171791b1b9d3dc7925f93b66f7ab330ab))
* **api:** stuck as data: attempt.nudge and the beat (W4-09) ([#346](https://github.com/zbmowrey/ergon/issues/346)) ([0909a09](https://github.com/zbmowrey/ergon/commit/0909a09d4fa9b9dfcfdcfd5344a29c3583cabc6c))
* **core:** lane counts in queue.peek (W4-10) ([#334](https://github.com/zbmowrey/ergon/issues/334)) ([04104bb](https://github.com/zbmowrey/ergon/commit/04104bb08d6744dc430ee46ed2ba67e645a5ea6d))
* **core:** questions: ask, answer, list and withdraw (W4-06) ([#341](https://github.com/zbmowrey/ergon/issues/341)) ([fcbadb3](https://github.com/zbmowrey/ergon/commit/fcbadb3bd7dfd4d3b19e9a16cf07934f1ef5fbe4))
* **ui:** answer questions, accept or return reviews (W5-09) ([#349](https://github.com/zbmowrey/ergon/issues/349)) ([cdfc17b](https://github.com/zbmowrey/ergon/commit/cdfc17bc3729c19feca4f71aa7eed8a143cd2fe7))


### Bug Fixes

* **core:** a dispatcher claims for a holder without consume ([#342](https://github.com/zbmowrey/ergon/issues/342)) ([38e0356](https://github.com/zbmowrey/ergon/commit/38e035621fe10556dc4803570025a4b3f7cabd8d))

## [0.18.0](https://github.com/zbmowrey/ergon/compare/v0.17.0...v0.18.0) (2026-12-15)


### Features

* **api:** attempt.finish, results and the holder's notes (W4-04) ([#339](https://github.com/zbmowrey/ergon/issues/339)) ([a08bc43](https://github.com/zbmowrey/ergon/commit/a08bc43564f9a8758b803cf75283b87d32785693))
* **ui:** field edits in the task page (W5-07) ([#338](https://github.com/zbmowrey/ergon/issues/338)) ([fc073c4](https://github.com/zbmowrey/ergon/commit/fc073c428150bd0270c673e02cfa4b1844078a84))

## [0.17.0](https://github.com/zbmowrey/ergon/compare/v0.16.0...v0.17.0) (2026-12-15)


### Features

* **ui:** Waiting on me at /waiting, approve and decline (W5-06) ([#327](https://github.com/zbmowrey/ergon/issues/327)) ([86139f3](https://github.com/zbmowrey/ergon/commit/86139f3b4ba513833da3abb7240e6bd6d7e5a0d8))

## [0.16.0](https://github.com/zbmowrey/ergon/compare/v0.15.0...v0.16.0) (2026-12-15)


### Features

* **api:** admin.redact on REST (W3-09) ([#333](https://github.com/zbmowrey/ergon/issues/333)) ([7526320](https://github.com/zbmowrey/ergon/commit/7526320fd96159e3b8b0608e73879b680ea01b25))
* **ui:** new task, comment, status menu and move (W5-05) ([#325](https://github.com/zbmowrey/ergon/issues/325)) ([90d230a](https://github.com/zbmowrey/ergon/commit/90d230a3e5bf12648b3527b97f7684d2c20e7f67))

## [0.15.0](https://github.com/zbmowrey/ergon/compare/v0.14.0...v0.15.0) (2026-12-15)


### Features

* **api:** claim, peek and attempt ops on REST and MCP (W4-01) ([#322](https://github.com/zbmowrey/ergon/issues/322)) ([b1f7319](https://github.com/zbmowrey/ergon/commit/b1f7319ff7a32755a1266de6f7ed292656ca29aa))
* **core:** a short text file's text in the bundle (W3-05) ([#326](https://github.com/zbmowrey/ergon/issues/326)) ([438eed8](https://github.com/zbmowrey/ergon/commit/438eed8bfe7fa86c424124bfeee61b3e1116adf5))
* **ui:** live views, 30 s refetch, not-live banner (W5-04) ([#324](https://github.com/zbmowrey/ergon/issues/324)) ([065abbd](https://github.com/zbmowrey/ergon/commit/065abbd0b685b010f4ee945ed4d93123c16346fe))

## [0.14.0](https://github.com/zbmowrey/ergon/compare/v0.13.0...v0.14.0) (2026-12-15)


### Features

* **ui:** the Board at /board (W5-03) ([#323](https://github.com/zbmowrey/ergon/issues/323)) ([ad7c50b](https://github.com/zbmowrey/ergon/commit/ad7c50b40e020ceaea9e164db2c25271c4b93ef5))

## [0.13.0](https://github.com/zbmowrey/ergon/compare/v0.12.0...v0.13.0) (2026-12-15)


### Features

* **api:** attachment.remove on REST and MCP (W3-05) ([#320](https://github.com/zbmowrey/ergon/issues/320)) ([81548e9](https://github.com/zbmowrey/ergon/commit/81548e99aa199033af0528af5632a4d250b3200e))
* **api:** attachment.update on REST and MCP (W3-05) ([#318](https://github.com/zbmowrey/ergon/issues/318)) ([c4bcd71](https://github.com/zbmowrey/ergon/commit/c4bcd71518179844748c5fed4b2ddb176f1a87e6))
* **api:** task and attachment series, two alerts (W4-03) ([#317](https://github.com/zbmowrey/ergon/issues/317)) ([28e4ac8](https://github.com/zbmowrey/ergon/commit/28e4ac87f48b9029a64462ab7bbbb34451b4d8b7))
* **store:** attempts table and the claim query (W4-01 part 1) ([#312](https://github.com/zbmowrey/ergon/issues/312)) ([f7d6ad0](https://github.com/zbmowrey/ergon/commit/f7d6ad08e375898502beed46168bda822733d7c5))
* **ui:** the task page route /t/{key} (W5-02, part 2) ([#316](https://github.com/zbmowrey/ergon/issues/316)) ([07739aa](https://github.com/zbmowrey/ergon/commit/07739aaf82f87fb487bdce2178bb770c410f57b7))

## [0.12.0](https://github.com/zbmowrey/ergon/compare/v0.11.0...v0.12.0) (2026-12-15)


### Features

* **api:** attachment.download on REST (W3-05) ([#306](https://github.com/zbmowrey/ergon/issues/306)) ([74d5ab0](https://github.com/zbmowrey/ergon/commit/74d5ab0c9b6c94382d63f0216b38dbcce3ce48b7))
* **mcp:** attachment_download and its resource (W3-05) ([#311](https://github.com/zbmowrey/ergon/issues/311)) ([ccfd714](https://github.com/zbmowrey/ergon/commit/ccfd71467680c76f8fb642afe653ce22354c59af))
* **ui:** task page view and its component test (W5-02, part 1) ([#315](https://github.com/zbmowrey/ergon/issues/315)) ([40814fe](https://github.com/zbmowrey/ergon/commit/40814fec34bf5d53753f22f27a432d4ca9cae8a4))
* **ui:** the frame: views, counts by status, live mark (W5-01) ([#310](https://github.com/zbmowrey/ergon/issues/310)) ([5c1feb8](https://github.com/zbmowrey/ergon/commit/5c1feb8bb6442577d2236ef472c4a99828bd5a81))
* **ui:** the task List at /tasks (W5-01) ([#314](https://github.com/zbmowrey/ergon/issues/314)) ([9d1c6d5](https://github.com/zbmowrey/ergon/commit/9d1c6d50049a4b5987edb3a50daa0cf79bffba98))

## [0.11.0](https://github.com/zbmowrey/ergon/compare/v0.10.0...v0.11.0) (2026-12-15)


### Features

* **api:** a parent's children on task.get (W3-08, part 2) ([#286](https://github.com/zbmowrey/ergon/issues/286)) ([4f7cddf](https://github.com/zbmowrey/ergon/commit/4f7cddf84ab2852b17bde72922f221077ea4483a))
* **api:** attachment.get on REST and MCP (W3-05) ([#297](https://github.com/zbmowrey/ergon/issues/297)) ([ce9ced1](https://github.com/zbmowrey/ergon/commit/ce9ced192c5a53cbdbbe2aa3a2c1bef2850e4ace))
* **api:** attachment.list on REST and MCP (W3-05) ([#298](https://github.com/zbmowrey/ergon/issues/298)) ([9158550](https://github.com/zbmowrey/ergon/commit/91585505396581afe409cdf9810bd71f10aeb018))
* **api:** attachment.upload on REST and MCP (W3-05) ([#303](https://github.com/zbmowrey/ergon/issues/303)) ([475b5ee](https://github.com/zbmowrey/ergon/commit/475b5eec4ef2bda092b76121e135dad22f0b2370))
* **api:** inherit a parent's fields once (W3-08, part 3) ([#287](https://github.com/zbmowrey/ergon/issues/287)) ([049afbb](https://github.com/zbmowrey/ergon/commit/049afbb2ae6f240699fccc551f79648070a217be))
* **api:** task.bundle on REST and MCP (W3-04) ([#292](https://github.com/zbmowrey/ergon/issues/292)) ([a7888cc](https://github.com/zbmowrey/ergon/commit/a7888cc467bfda200e3b2dc9b1020e91909ca7d0))
* **api:** task.create_batch, up to 50 tasks all or none (W3-07) ([#281](https://github.com/zbmowrey/ergon/issues/281)) ([ee6912b](https://github.com/zbmowrey/ergon/commit/ee6912ba568841076d1645df1b3328be3df51dca))
* **api:** task.search on REST and MCP (W3-06) ([#283](https://github.com/zbmowrey/ergon/issues/283)) ([1a48672](https://github.com/zbmowrey/ergon/commit/1a48672ff36e6a555200dd34e2e34d5199f314eb))
* **core:** a file's rules and the blob and media ports (W3-05) ([#293](https://github.com/zbmowrey/ergon/issues/293)) ([34710ce](https://github.com/zbmowrey/ergon/commit/34710ce0622cd28bf1c76985ba1aa3eea30b0d06))
* **core:** link a child to its parent safely (W3-08, part 1) ([#285](https://github.com/zbmowrey/ergon/issues/285)) ([ad03d54](https://github.com/zbmowrey/ergon/commit/ad03d549dae5c459f1564594ea25ec4821485f01))
* **core:** receive a file's bytes with their checks (W3-05) ([#301](https://github.com/zbmowrey/ergon/issues/301)) ([bc1a608](https://github.com/zbmowrey/ergon/commit/bc1a60865e8c9b10b5f60ce4f09280bd05bd1126))
* **mcp:** read the upload's arguments and Repr-Digest (W3-05) ([#302](https://github.com/zbmowrey/ergon/issues/302)) ([8869b5a](https://github.com/zbmowrey/ergon/commit/8869b5ae73a0f9883295b812607c3ef553c26d20))
* **mcp:** resources and prompts; E3.3 (W3-11) ([#300](https://github.com/zbmowrey/ergon/issues/300)) ([6edb187](https://github.com/zbmowrey/ergon/commit/6edb1871ca176bc899fae0effd19efef2290c54d))
* **store:** a file's bytes as chunk rows, streamed (W3-05) ([#290](https://github.com/zbmowrey/ergon/issues/290)) ([1e98776](https://github.com/zbmowrey/ergon/commit/1e987763a0247f12b3e703156094c388522eaaf4))
* **store:** a file's columns and the attachment reads (W3-05) ([#280](https://github.com/zbmowrey/ergon/issues/280)) ([3a15eef](https://github.com/zbmowrey/ergon/commit/3a15eef96df983f678ce8dcbf5f94d43ac835812))

## [0.10.0](https://github.com/zbmowrey/ergon/compare/v0.9.0...v0.10.0) (2026-12-14)


### ⚠ BREAKING CHANGES

* **api:** task.get's answer schema (TaskGot) lists only the summary view's fields as required, since view=summary leaves the others out. The default answer (view=full) is unchanged.

### Features

* **api:** comment.add on REST (W2-31) ([#258](https://github.com/zbmowrey/ergon/issues/258)) ([30eb6c7](https://github.com/zbmowrey/ergon/commit/30eb6c7a0d3625c55dd1bc314f69f0965f662e97))
* **api:** comment.list on REST (W2-31) ([#262](https://github.com/zbmowrey/ergon/issues/262)) ([b68271b](https://github.com/zbmowrey/ergon/commit/b68271b84a88984764917eb7a654139ca5a9360d))
* **api:** custom keys: at most 50, none a field's name (W2-40) ([#254](https://github.com/zbmowrey/ergon/issues/254)) ([b4dfdc7](https://github.com/zbmowrey/ergon/commit/b4dfdc731a62e90844bfb3e9c04d3af9b72f8528))
* **api:** not-before and due times, a zone required (W2-39) ([#244](https://github.com/zbmowrey/ergon/issues/244)) ([336571e](https://github.com/zbmowrey/ergon/commit/336571e9e63664a069222e43b5512b9129d378a5))
* **api:** P-16 filters and acceptance tests (W2-34) ([#234](https://github.com/zbmowrey/ergon/issues/234)) ([239a5d0](https://github.com/zbmowrey/ergon/commit/239a5d09a9b8d5d0199551a8d5f81518bde003e6))
* **api:** task.decide_approval on REST (W2-35) ([#250](https://github.com/zbmowrey/ergon/issues/250)) ([9dc254a](https://github.com/zbmowrey/ergon/commit/9dc254abbf489d88709019cd93aeeff5dfa5421b))
* **api:** task.get view=summary and closest keys (W2-37) ([#267](https://github.com/zbmowrey/ergon/issues/267)) ([646df14](https://github.com/zbmowrey/ergon/commit/646df14e507afa154b01441aada1cf0cf64a3ba6))
* **api:** task.move on REST (W2-28) ([#240](https://github.com/zbmowrey/ergon/issues/240)) ([9af4b68](https://github.com/zbmowrey/ergon/commit/9af4b684d601ce5d8a572154059b94a57fbeffd7))
* **api:** task.ready on REST (W2-35) ([#246](https://github.com/zbmowrey/ergon/issues/246)) ([d96e56e](https://github.com/zbmowrey/ergon/commit/d96e56e99109489505718ea074880c477214279d))
* **api:** task.unready and task.block on REST (W2-38) ([#259](https://github.com/zbmowrey/ergon/issues/259)) ([935658d](https://github.com/zbmowrey/ergon/commit/935658dc9efbc78c59d5a59beb51da8926f7c587))
* **core:** a comment's rules (W2-31) ([#243](https://github.com/zbmowrey/ergon/issues/243)) ([ca1e43c](https://github.com/zbmowrey/ergon/commit/ca1e43c013e2aa88e31573b94f5c4ac299b09e4a))
* **core:** changed approved contract goes back to owner (W2-35) ([#253](https://github.com/zbmowrey/ergon/issues/253)) ([be6392e](https://github.com/zbmowrey/ergon/commit/be6392e272102bb7a74b4e012daf131130bc0ac3))
* **core:** estimate refusals give their scale; P08_AC1-4 (W2-29) ([#241](https://github.com/zbmowrey/ergon/issues/241)) ([febd64b](https://github.com/zbmowrey/ergon/commit/febd64b78209a4d5e171296cb163d65e26c649cd))
* **core:** task.get's summary view and closest keys (W2-37) ([#266](https://github.com/zbmowrey/ergon/issues/266)) ([69e68b7](https://github.com/zbmowrey/ergon/commit/69e68b7a1b158d42faa2dfb25f621a3a2958c901))
* **mcp:** task_move tool and P-07 tests (W2-28) ([#249](https://github.com/zbmowrey/ergon/issues/249)) ([22e0100](https://github.com/zbmowrey/ergon/commit/22e0100ead2de6957e91c14b83c54f622f474ef7))
* **mcp:** task_ready and task_decide_approval tools (W2-35) ([#252](https://github.com/zbmowrey/ergon/issues/252)) ([2a8976c](https://github.com/zbmowrey/ergon/commit/2a8976c93a3e73a5554fd6221f5b709adf402bc5))
* **mcp:** task.unblock; unready, block, unblock tools (W2-38) ([#260](https://github.com/zbmowrey/ergon/issues/260)) ([9f6e296](https://github.com/zbmowrey/ergon/commit/9f6e29633b4a36c959694fb3a7d80e7f152a8b29))
* **mcp:** the comment_add and comment_list tools (W2-31) ([#263](https://github.com/zbmowrey/ergon/issues/263)) ([61bfe29](https://github.com/zbmowrey/ergon/commit/61bfe293caee05a9767b850c1d992dd4f473be56))
* **store:** last comments and nearest task numbers (W2-37) ([#265](https://github.com/zbmowrey/ergon/issues/265)) ([95a3ddb](https://github.com/zbmowrey/ergon/commit/95a3ddb42c6f428b10c001eec9ee560634f1d13e))
* **store:** the comments table and its store (W2-31) ([#248](https://github.com/zbmowrey/ergon/issues/248)) ([e513997](https://github.com/zbmowrey/ergon/commit/e513997b49ee4bf26528f83dc80525460f524ee1))


### Bug Fixes

* **api:** build the contract once per process ([#257](https://github.com/zbmowrey/ergon/issues/257)) ([b2355dd](https://github.com/zbmowrey/ergon/commit/b2355ddec6445618f923b536fb456e6cc595a58a))

## [0.9.0](https://github.com/zbmowrey/ergon/compare/v0.8.0...v0.9.0) (2026-12-14)


### Features

* **api:** read task.drop's arguments (W2-36) ([#229](https://github.com/zbmowrey/ergon/issues/229)) ([929e975](https://github.com/zbmowrey/ergon/commit/929e97522a351cb8c055cfe731129615e77e2e9c))
* **api:** task.close on REST (W2-24) ([#235](https://github.com/zbmowrey/ergon/issues/235)) ([42a2052](https://github.com/zbmowrey/ergon/commit/42a205266697c1f72c9ba067559d8078274d01ae))
* **api:** task.drop on REST (W2-36) ([#230](https://github.com/zbmowrey/ergon/issues/230)) ([d6ed24c](https://github.com/zbmowrey/ergon/commit/d6ed24cf3195256dde8ad6b1f08724720e548207))
* **api:** task.reopen on REST (W2-24) ([#236](https://github.com/zbmowrey/ergon/issues/236)) ([fcd60b2](https://github.com/zbmowrey/ergon/commit/fcd60b27b76657dd1e56cf569d7e685223ef812b))
* **api:** task.tag and task.untag (W2-27) ([#224](https://github.com/zbmowrey/ergon/issues/224)) ([2795d70](https://github.com/zbmowrey/ergon/commit/2795d70b617d9cce793f89f65be356514525a134))
* **core:** guarded lanes and known agent kinds (W2-34) ([#233](https://github.com/zbmowrey/ergon/issues/233)) ([8567fc7](https://github.com/zbmowrey/ergon/commit/8567fc7ebd9b0b766a274ab67acb03fe8b717910))
* **core:** tag names without their spaces (W2-27) ([#223](https://github.com/zbmowrey/ergon/issues/223)) ([65a211f](https://github.com/zbmowrey/ergon/commit/65a211fd718724c4d75337670d3b94028b4c91a0))
* **core:** task.drop's rules (W2-36) ([#228](https://github.com/zbmowrey/ergon/issues/228)) ([597b8fb](https://github.com/zbmowrey/ergon/commit/597b8fb7ba0014d9c895f5e83614593e1582c142))
* **core:** task.move's rules and arguments (W2-28) ([#238](https://github.com/zbmowrey/ergon/issues/238)) ([2610731](https://github.com/zbmowrey/ergon/commit/26107317edf4387d11ec887608e8a8dd9f4ba3ea))
* **core:** the order lock, neighbours and OR-3 (W2-28) ([#237](https://github.com/zbmowrey/ergon/issues/237)) ([8a34acc](https://github.com/zbmowrey/ergon/commit/8a34accef41b910cbd6b1305de152e195af9c590))
* **mcp:** task_close and task_reopen tools (W2-24) ([#239](https://github.com/zbmowrey/ergon/issues/239)) ([d684c41](https://github.com/zbmowrey/ergon/commit/d684c414be421138ff2a1ef4ca0cd87c89cda596))
* **mcp:** the task_drop tool; P-18 tests (W2-36) ([#232](https://github.com/zbmowrey/ergon/issues/232)) ([339aa81](https://github.com/zbmowrey/ergon/commit/339aa81de976474ff2795e71dab07dba075ef7e0))

## [0.8.0](https://github.com/zbmowrey/ergon/compare/v0.7.0...v0.8.0) (2026-12-14)


### ⚠ BREAKING CHANGES

* **api:** every write requires an idempotency key (IK-1) ([#216](https://github.com/zbmowrey/ergon/issues/216))
* **api:** task.update requires expected_version (W2-22) ([#199](https://github.com/zbmowrey/ergon/issues/199))

### Features

* **api:** attachment.add over REST (W2-32) ([#209](https://github.com/zbmowrey/ergon/issues/209)) ([d794f64](https://github.com/zbmowrey/ergon/commit/d794f64bdf0f8b7c1d5d9445f3b3f1bf072aeead))
* **api:** detail-pane link on task.create, P01 tests (W2-21) ([#197](https://github.com/zbmowrey/ergon/issues/197)) ([175f757](https://github.com/zbmowrey/ergon/commit/175f7572d79053553a17d696bccd8a19787bbdae))
* **api:** every write requires an idempotency key (IK-1) ([#216](https://github.com/zbmowrey/ergon/issues/216)) ([f45d381](https://github.com/zbmowrey/ergon/commit/f45d381e60f53768c47f16ed4219bad031ca0f69))
* **api:** link.add on REST (W2-33) ([#217](https://github.com/zbmowrey/ergon/issues/217)) ([23b8d35](https://github.com/zbmowrey/ergon/commit/23b8d35d5098d0f2626974534c4f2fc6ecf27f99))
* **api:** link.remove on REST (W2-33) ([#218](https://github.com/zbmowrey/ergon/issues/218)) ([f36bcd1](https://github.com/zbmowrey/ergon/commit/f36bcd16fdc12a90c1da75b8f96da2b031e48648))
* **api:** read task.list's arguments (W2-23) ([#205](https://github.com/zbmowrey/ergon/issues/205)) ([5dfe6a7](https://github.com/zbmowrey/ergon/commit/5dfe6a7dc7f8bdff419119629630f69176130c87))
* **api:** replayed answers say so; P-02 tests (W2-25) ([#206](https://github.com/zbmowrey/ergon/issues/206)) ([25a12b7](https://github.com/zbmowrey/ergon/commit/25a12b7b0e6f82a1e421a26c2205e5e2ff5f8cc8))
* **api:** task.get include=links; P-14 tests (W2-33) ([#220](https://github.com/zbmowrey/ergon/issues/220)) ([2e68618](https://github.com/zbmowrey/ergon/commit/2e68618a806febc59277d957bd9f0d4cef0d3c4f))
* **api:** task.get lists attachments; P-12 tests (W2-32) ([#214](https://github.com/zbmowrey/ergon/issues/214)) ([1a3e9fb](https://github.com/zbmowrey/ergon/commit/1a3e9fbab1baefdac49869edeedeeecb13fa67be))
* **api:** task.list on REST (W2-23) ([#208](https://github.com/zbmowrey/ergon/issues/208)) ([84709a4](https://github.com/zbmowrey/ergon/commit/84709a4d0039056d5ea78efcb7831380bc31e4f1))
* **api:** task.update over the field table on REST (W2-21) ([#194](https://github.com/zbmowrey/ergon/issues/194)) ([938192c](https://github.com/zbmowrey/ergon/commit/938192cb9744b4e835b2555d0db82ddc8a07d766))
* **api:** task.update requires expected_version (W2-22) ([#199](https://github.com/zbmowrey/ergon/issues/199)) ([d779a07](https://github.com/zbmowrey/ergon/commit/d779a070f764866b530362f0531f8e0abddde654))
* **core:** link rules, cycle and duplicate members (W2-33) ([#211](https://github.com/zbmowrey/ergon/issues/211)) ([5d39f0a](https://github.com/zbmowrey/ergon/commit/5d39f0a3a634c7c1dfceb51cace164b443a31968))
* **core:** task list cursors and status groups (W2-23) ([#202](https://github.com/zbmowrey/ergon/issues/202)) ([71dfb73](https://github.com/zbmowrey/ergon/commit/71dfb736ac1294729c7737ab63639d5d545a24ca))
* **core:** the depends_on walk, the link wire form (W2-33) ([#215](https://github.com/zbmowrey/ergon/issues/215)) ([bc92fa6](https://github.com/zbmowrey/ergon/commit/bc92fa640b9244359b2231960db41f5dd5fca44b))
* **core:** the form of each attachment reference (W2-32) ([#203](https://github.com/zbmowrey/ergon/issues/203)) ([e3bf313](https://github.com/zbmowrey/ergon/commit/e3bf3135d7e67a73968d1a5fb1fa19b1822d161c))
* **core:** the task list's filters and one order (W2-23) ([#200](https://github.com/zbmowrey/ergon/issues/200)) ([5468087](https://github.com/zbmowrey/ergon/commit/5468087f365a93f2466c514d67df2870aa26b264))
* **mcp:** the attachment_add tool (W2-32) ([#212](https://github.com/zbmowrey/ergon/issues/212)) ([d90503d](https://github.com/zbmowrey/ergon/commit/d90503de9f9861952403536b97daaeb6e720c109))
* **mcp:** the link_add and link_remove tools (W2-33) ([#219](https://github.com/zbmowrey/ergon/issues/219)) ([3a0aa9c](https://github.com/zbmowrey/ergon/commit/3a0aa9c79fb086ddaee99bd382f1273047be0940))
* **mcp:** the task_list tool (W2-23) ([#210](https://github.com/zbmowrey/ergon/issues/210)) ([09b4391](https://github.com/zbmowrey/ergon/commit/09b4391e78476fa2698fe08e5584c79104055a9f))
* **mcp:** the task_update tool (W2-21) ([#196](https://github.com/zbmowrey/ergon/issues/196)) ([459d0f9](https://github.com/zbmowrey/ergon/commit/459d0f9026b8cfba9be13e8be9bba1d74232e2be))
* **store:** list tasks with hand-built SQL (W2-23) ([#204](https://github.com/zbmowrey/ergon/issues/204)) ([fcca895](https://github.com/zbmowrey/ergon/commit/fcca8958198eafedfa398dace46e2c40417619ae))
* **store:** lock and rewrite a stored task (W2-21) ([#192](https://github.com/zbmowrey/ergon/issues/192)) ([09bcf90](https://github.com/zbmowrey/ergon/commit/09bcf903bc70015578d8a25a7b287a5ff6bd2131))
* **store:** the attachments table and its store (W2-32) ([#207](https://github.com/zbmowrey/ergon/issues/207)) ([03264cc](https://github.com/zbmowrey/ergon/commit/03264cc98eda7b0d56f982caf8fe2c20fda79f33))
* **store:** the links table, its stores, the graph lock (W2-33) ([#213](https://github.com/zbmowrey/ergon/issues/213)) ([39633cc](https://github.com/zbmowrey/ergon/commit/39633cc81eea71f09ec30dac2e75e4a6d33594a8))

## [0.7.0](https://github.com/zbmowrey/ergon/compare/v0.6.1...v0.7.0) (2026-12-13)


### Features

* **api:** the generated openapi.yaml, diffed in check (W2-16) ([#180](https://github.com/zbmowrey/ergon/issues/180)) ([f25f96a](https://github.com/zbmowrey/ergon/commit/f25f96adb886245c7f9e2c67a0b59161b08ae582))
* **mcp:** list only the tools a caller may call (MCP-05) ([#185](https://github.com/zbmowrey/ergon/issues/185)) ([582cc08](https://github.com/zbmowrey/ergon/commit/582cc089ba9a6b0f9c0b6f120172bbb2acaf6339))


### Bug Fixes

* **deploy:** ergon on PATH; console commands skip metrics ([#187](https://github.com/zbmowrey/ergon/issues/187)) ([a5a4f51](https://github.com/zbmowrey/ergon/commit/a5a4f51c13e4fdd1b1d91734622f9c3793380456))

## [0.6.1](https://github.com/zbmowrey/ergon/compare/v0.6.0...v0.6.1) (2026-12-13)


### Bug Fixes

* **ci:** draft releases so assets land before immutability ([#181](https://github.com/zbmowrey/ergon/issues/181)) ([2c093ce](https://github.com/zbmowrey/ergon/commit/2c093ce7ce94adb7022fc7fd5199e7ba10f34917))

## [0.6.0](https://github.com/zbmowrey/ergon/compare/v0.5.0...v0.6.0) (2026-12-13)


### ⚠ BREAKING CHANGES

* **mcp:** tools take their schemas from the contract (W2-16) ([#174](https://github.com/zbmowrey/ergon/issues/174))

### Features

* **api:** openapi.yaml generated from the contract (W2-16) ([#177](https://github.com/zbmowrey/ergon/issues/177)) ([438e506](https://github.com/zbmowrey/ergon/commit/438e5063baf1e67948c6e2731329fabe7d7dc596))
* **mcp:** tools take their schemas from the contract (W2-16) ([#174](https://github.com/zbmowrey/ergon/issues/174)) ([43d8663](https://github.com/zbmowrey/ergon/commit/43d86632beb774303f2786cdb4e95d86f47176e9))

## [0.5.0](https://github.com/zbmowrey/ergon/compare/v0.4.0...v0.5.0) (2026-12-13)


### Features

* **api:** a contract entry for every operation (W2-16) ([#172](https://github.com/zbmowrey/ergon/issues/172)) ([133deae](https://github.com/zbmowrey/ergon/commit/133deae938c792f3b0dead290af5a57cc06cf7ec))
* **api:** contract package with the task's schema (W2-16) ([#169](https://github.com/zbmowrey/ergon/issues/169)) ([392ee63](https://github.com/zbmowrey/ergon/commit/392ee630454787df6cb4e236ed0cb6dbe09b5661))
* **api:** meta.describe on REST and MCP (W2-15) ([#162](https://github.com/zbmowrey/ergon/issues/162)) ([182734b](https://github.com/zbmowrey/ergon/commit/182734bf3f4eaf74ea4f8328f4368b870c672542))
* **api:** rates per actor and per address in transport (W2-15) ([#154](https://github.com/zbmowrey/ergon/issues/154)) ([a3cbc06](https://github.com/zbmowrey/ergon/commit/a3cbc06fb327a71a1ca5f41bd92dc6a68c2d2a8e))
* **api:** routes and tools count the actor's rate (W2-15) ([#158](https://github.com/zbmowrey/ergon/issues/158)) ([db28fad](https://github.com/zbmowrey/ergon/commit/db28fad3bc8d90b3b9e3dd55c0c9a4e31cf2b1e1))
* **api:** setting.set on REST (W2-15) ([#164](https://github.com/zbmowrey/ergon/issues/164)) ([045b104](https://github.com/zbmowrey/ergon/commit/045b104acebe9bdcf360d1d9dd87c6b47ab35e8d))
* **core:** the limits and settings as data (W2-15) ([#160](https://github.com/zbmowrey/ergon/issues/160)) ([235ff9a](https://github.com/zbmowrey/ergon/commit/235ff9ad5debb2e387d4936cdaf82222160d755d))
* **realtime:** channels open to the owner's session only (W2-18) ([#156](https://github.com/zbmowrey/ergon/issues/156)) ([2b0e64a](https://github.com/zbmowrey/ergon/commit/2b0e64a38b7ece698f80eb7c1727bbb1062f0c7d))
* **store:** list the settings that were set (W2-15) ([#161](https://github.com/zbmowrey/ergon/issues/161)) ([d248c29](https://github.com/zbmowrey/ergon/commit/d248c295640860d2851640b73b1b250cf273f96c))
* **ui:** no cross-site posts; sign-out ends the session (W2-18) ([#155](https://github.com/zbmowrey/ergon/issues/155)) ([a8dbb51](https://github.com/zbmowrey/ergon/commit/a8dbb51609681de3e765dce85e7b9672c25e2a3b))
* **ui:** the sign-in page as designed in docs/12 ([#168](https://github.com/zbmowrey/ergon/issues/168)) ([34afd39](https://github.com/zbmowrey/ergon/commit/34afd39c183470817d370a7347fe75493f1391f8))
* **web:** user:owner-login sets the owner's sign-in (W2-18e) ([#165](https://github.com/zbmowrey/ergon/issues/165)) ([ece80cc](https://github.com/zbmowrey/ergon/commit/ece80cc9f17ff9ec018defa6eb2930dba953383c))

## [0.4.0](https://github.com/zbmowrey/ergon/compare/v0.3.2...v0.4.0) (2026-12-13)


### Features

* **api:** actor.me names the token and what it may do (W2-14) ([#142](https://github.com/zbmowrey/ergon/issues/142)) ([f6a8972](https://github.com/zbmowrey/ergon/commit/f6a8972c41d03b36f8bc030ff488c5b7e9e4a7ce))
* **api:** every refusal code mapped on REST and MCP (W2-15) ([#153](https://github.com/zbmowrey/ergon/issues/153)) ([0605549](https://github.com/zbmowrey/ergon/commit/06055491c74fa32a2c6e72fcb2c5e19c8bbce95c))
* **api:** field codes in problems and tool errors (W2-15) ([#150](https://github.com/zbmowrey/ergon/issues/150)) ([206681d](https://github.com/zbmowrey/ergon/commit/206681dd54f1bdfe0f6a9832cd4bf011a550aa99))
* **api:** file a task over REST and MCP (task.create) ([#102](https://github.com/zbmowrey/ergon/issues/102)) ([fc67ae9](https://github.com/zbmowrey/ergon/commit/fc67ae9a5e79bae550d1fc6ae2a4761fa87562d4))
* **api:** issue, list and revoke credentials over REST (W2-14) ([#141](https://github.com/zbmowrey/ergon/issues/141)) ([227500d](https://github.com/zbmowrey/ergon/commit/227500dd66241feb74d24c902c595ed449331cab))
* **api:** owner token bootstrap; env token reads only (W2-14) ([#143](https://github.com/zbmowrey/ergon/issues/143)) ([5c2fbae](https://github.com/zbmowrey/ergon/commit/5c2fbae5a305d865dc9f33ec7c5797c6c014feb9))
* **api:** read a task over REST and MCP (task.get) ([#100](https://github.com/zbmowrey/ergon/issues/100)) ([c0bd84c](https://github.com/zbmowrey/ergon/commit/c0bd84cb9eb6bf5756ddb4c5670cefd20286086f))
* **api:** read events and a task's history over REST and MCP ([#103](https://github.com/zbmowrey/ergon/issues/103)) ([e219293](https://github.com/zbmowrey/ergon/commit/e219293c1543a8f32f9f8e8bd2c1eaacfba04743))
* **api:** S-02 and S-03 done, tested black-box (W2-14) ([#146](https://github.com/zbmowrey/ergon/issues/146)) ([8f00211](https://github.com/zbmowrey/ergon/commit/8f002115839e4cb42db3a1d19976770f2f00af78))
* **api:** the guard turns a credential into the caller (W2-14) ([#140](https://github.com/zbmowrey/ergon/issues/140)) ([6bb16cf](https://github.com/zbmowrey/ergon/commit/6bb16cffc04db1a010c95ba873a5ef1577dcc15b))
* **core:** a code for each failing field (W2-15) ([#148](https://github.com/zbmowrey/ergon/issues/148)) ([f2a3f49](https://github.com/zbmowrey/ergon/commit/f2a3f49cde3442619171d0722820374bfff16306))
* **core:** add actors and their capabilities ([#121](https://github.com/zbmowrey/ergon/issues/121)) ([988f348](https://github.com/zbmowrey/ergon/commit/988f3484291ee3d869bb3ac7d5be04d211085ef9))
* **core:** add credentials with a hashed secret, pure (W2-14) ([#134](https://github.com/zbmowrey/ergon/issues/134)) ([dd6dad3](https://github.com/zbmowrey/ergon/commit/dd6dad311ea3a03fa163946be45d08d5336d7c79))
* **core:** add lanes and rule LN-3 ([#122](https://github.com/zbmowrey/ergon/issues/122)) ([3295d3e](https://github.com/zbmowrey/ergon/commit/3295d3e30bf74e126af97ea8d50910a8b254aad4))
* **core:** add tags and the set-up rows' shared rules ([#117](https://github.com/zbmowrey/ergon/issues/117)) ([56af080](https://github.com/zbmowrey/ergon/commit/56af080f15bea17bb3060505e017be5b4cc2954c))
* **core:** add task.get, task.history and event.list ([#97](https://github.com/zbmowrey/ergon/issues/97)) ([93fce95](https://github.com/zbmowrey/ergon/commit/93fce95397918326de816504c6bf755aad91d908))
* **core:** add the enums and refusal codes of the domain model ([#74](https://github.com/zbmowrey/ergon/issues/74)) ([f119061](https://github.com/zbmowrey/ergon/commit/f119061acb37c772477f54b9bae6a7546e887e26))
* **core:** add the event, key, ordinal and new task to the domain ([#83](https://github.com/zbmowrey/ergon/issues/83)) ([fa6b196](https://github.com/zbmowrey/ergon/commit/fa6b1960bada10c22aff34d05b4a8cb122e95b80))
* **core:** add the task and its field table ([#75](https://github.com/zbmowrey/ergon/issues/75)) ([790bf7d](https://github.com/zbmowrey/ergon/commit/790bf7d5dde2cb1f73512d2b40b06b146f724e77))
* **core:** add the transition table of the state machine ([#77](https://github.com/zbmowrey/ergon/issues/77)) ([3711f3d](https://github.com/zbmowrey/ergon/commit/3711f3dad08529e6455af68465b9f36086f38656))
* **core:** check task input and add the version and ready rules ([#76](https://github.com/zbmowrey/ergon/issues/76)) ([c97134b](https://github.com/zbmowrey/ergon/commit/c97134b3f06cd40f9b8c00b1339acc091fe1c51c))
* **core:** check the caller's actor and capability ([#126](https://github.com/zbmowrey/ergon/issues/126)) ([c178970](https://github.com/zbmowrey/ergon/commit/c1789701c589170104fb2f3bdb9a325e0e6de52c))
* **core:** describe tags with tag.update on REST ([#132](https://github.com/zbmowrey/ergon/issues/132)) ([a74beaa](https://github.com/zbmowrey/ergon/commit/a74beaad93d6b9503bb13803f4f486fa1553f05c))
* **core:** file a task with task.create ([#94](https://github.com/zbmowrey/ergon/issues/94)) ([c98ba60](https://github.com/zbmowrey/ergon/commit/c98ba601d10eefb4105ccbff78188a19d53edfdf))
* **core:** issue and list credentials; scopes narrow (W2-14) ([#136](https://github.com/zbmowrey/ergon/issues/136)) ([f10d672](https://github.com/zbmowrey/ergon/commit/f10d6721843712c85c9f3bd4d690617ca0e3cb60))
* **core:** list lanes, and file tasks only into open lanes ([#129](https://github.com/zbmowrey/ergon/issues/129)) ([6c7c240](https://github.com/zbmowrey/ergon/commit/6c7c2406b74f794a2cdfceae3b82c8022d797b96))
* **core:** make tags on first use, and list them ([#131](https://github.com/zbmowrey/ergon/issues/131)) ([0261844](https://github.com/zbmowrey/ergon/commit/02618441401d7d7c6b31e0ebbb9cb9b6d16f7b93))
* **core:** make the signal the allow-list of rule E-8 ([#92](https://github.com/zbmowrey/ergon/issues/92)) ([0e43379](https://github.com/zbmowrey/ergon/commit/0e4337962d229a63335f5dc33245e1e5f2ef3b85))
* **core:** read the actors: actor.list and actor.me ([#127](https://github.com/zbmowrey/ergon/issues/127)) ([162cebb](https://github.com/zbmowrey/ergon/commit/162cebb189a26710b434c2ee5e928d8a70109224))
* **core:** relay on_behalf_of the owner (W2-14) ([#144](https://github.com/zbmowrey/ergon/issues/144)) ([2ed6bef](https://github.com/zbmowrey/ergon/commit/2ed6befe57b7575398649f9d4d90d2ce1347c71c))
* **core:** remember each keyed write's answer and replay it ([#96](https://github.com/zbmowrey/ergon/issues/96)) ([b38206d](https://github.com/zbmowrey/ergon/commit/b38206da3ccea6d021398b98e593a0b4c2a36a90))
* **core:** revoke a credential, its own or as admin (W2-14) ([#138](https://github.com/zbmowrey/ergon/issues/138)) ([4df17d0](https://github.com/zbmowrey/ergon/commit/4df17d0fa4e834c9a22a8e3a70febbf72bc85736))
* **core:** save and archive lanes on REST, held to LN-3 ([#130](https://github.com/zbmowrey/ergon/issues/130)) ([a148b25](https://github.com/zbmowrey/ergon/commit/a148b253b0d83a349ac38aa351329b3f83b5fa89))
* **core:** save and disable actors on REST ([#128](https://github.com/zbmowrey/ergon/issues/128)) ([22154ce](https://github.com/zbmowrey/ergon/commit/22154cecad47e8f9d1a602fe4f007660423dffac))
* **core:** turn a bearer secret into its identity (W2-14) ([#139](https://github.com/zbmowrey/ergon/issues/139)) ([ab991ae](https://github.com/zbmowrey/ergon/commit/ab991aef778005a7945bee245581a8016ed3f9fe))
* **core:** write events last and signal them after the commit ([#93](https://github.com/zbmowrey/ergon/issues/93)) ([54066cd](https://github.com/zbmowrey/ergon/commit/54066cd8e418c0ddac3b87e9226ea4b1907b1463))
* **store:** add tasks, events, idempotency and settings tables ([#84](https://github.com/zbmowrey/ergon/issues/84)) ([50ae761](https://github.com/zbmowrey/ergon/commit/50ae7616649deef6ef06fc6be72373e89c6e02a8))
* **store:** keep actors, with the built-in system and owner ([#123](https://github.com/zbmowrey/ergon/issues/123)) ([9e18f58](https://github.com/zbmowrey/ergon/commit/9e18f58411b28ac1deda010888d3115b5f82be22))
* **store:** keep credentials by the hash of their secret (W2-14) ([#135](https://github.com/zbmowrey/ergon/issues/135)) ([d34400c](https://github.com/zbmowrey/ergon/commit/d34400c29186041afd4d0ebf2479ca922a011c87))
* **store:** keep lanes, with the built-in lane any ([#124](https://github.com/zbmowrey/ergon/issues/124)) ([7e1022f](https://github.com/zbmowrey/ergon/commit/7e1022fd1baa269b2d9b96f30e5693bbd20c8e45))
* **store:** keep tags, made the first time a task uses one ([#125](https://github.com/zbmowrey/ergon/issues/125)) ([2fd9446](https://github.com/zbmowrey/ergon/commit/2fd94465a8fc9b83e6c44d7cdf7c43073149520e))
* **ui:** only sign-in for guests; wrong passwords slowed (W2-18) ([#152](https://github.com/zbmowrey/ergon/issues/152)) ([d2ba82b](https://github.com/zbmowrey/ergon/commit/d2ba82b2a4b51565a1debce615fbdd2eea1fd5b7))
* **ui:** the login user speaks as its actor (W2-18) ([#149](https://github.com/zbmowrey/ergon/issues/149)) ([db3c187](https://github.com/zbmowrey/ergon/commit/db3c18746891f34fc28803fd8fd7fa3734a0ec1a))
* **web:** count tasks on the live page and in the ticks ([#106](https://github.com/zbmowrey/ergon/issues/106)) ([a730843](https://github.com/zbmowrey/ergon/commit/a7308432eb8e4921b31a8fc062408ee97f4f1e5e))


### Bug Fixes

* **ci:** let typos skip commit hashes in the changelog ([#101](https://github.com/zbmowrey/ergon/issues/101)) ([d9db7f4](https://github.com/zbmowrey/ergon/commit/d9db7f46d326cdd6d66149e0373b107a25277492))

## [0.3.2](https://github.com/zbmowrey/ergon/compare/v0.3.1...v0.3.2) (2026-12-12)


### Bug Fixes

* **deploy:** wait for a fresh release instead of refusing it ([#44](https://github.com/zbmowrey/ergon/issues/44)) ([cb1dbba](https://github.com/zbmowrey/ergon/commit/cb1dbba1f152d969e1517b19b01575338cea1add))

## [0.3.1](https://github.com/zbmowrey/ergon/compare/v0.3.0...v0.3.1) (2026-12-12)


### Bug Fixes

* **deploy:** trust the TLS proxy, read the Reverb key at run time ([#41](https://github.com/zbmowrey/ergon/issues/41)) ([82c36e6](https://github.com/zbmowrey/ergon/commit/82c36e698ece4e1aeb8f7a858f91f62cc222326b))

## [0.3.0](https://github.com/zbmowrey/ergon/compare/v0.2.0...v0.3.0) (2026-12-12)


### Features

* **deploy:** log one request id and serve metrics on own listener ([#38](https://github.com/zbmowrey/ergon/issues/38)) ([fe23e8f](https://github.com/zbmowrey/ergon/commit/fe23e8f799b03f0d65cf8e749569b076a3f2b5e5))

## [0.2.0](https://github.com/zbmowrey/ergon/compare/v0.1.0...v0.2.0) (2026-12-12)


### Features

* **deploy:** add the pin poller, smoke, window and rollback ([#37](https://github.com/zbmowrey/ergon/issues/37)) ([75c98d7](https://github.com/zbmowrey/ergon/commit/75c98d7145aa4bdda6dc8430fda01caefd6ae3af))

## 0.1.0 (2026-12-12)


### Features

* add the framework scaffold and the import rule checks ([#15](https://github.com/zbmowrey/ergon/issues/15)) ([c1f6843](https://github.com/zbmowrey/ergon/commit/c1f68431ca0e6bce433fb1e530dca915c342d082))
* **api:** mount REST and MCP on bare routes behind a bearer ([#29](https://github.com/zbmowrey/ergon/issues/29)) ([59487c5](https://github.com/zbmowrey/ergon/commit/59487c517d16b1f4b5a5f4f8e8a27cce5452b237))
* **core:** add the core skeleton: probe, ports and stores ([#23](https://github.com/zbmowrey/ergon/issues/23)) ([d57c887](https://github.com/zbmowrey/ergon/commit/d57c887ee91d12a3d5f6f7d9a83b48e87fc55073))
* **realtime:** add the signal adapter, live page and ticks ([#26](https://github.com/zbmowrey/ergon/issues/26)) ([b6b0349](https://github.com/zbmowrey/ergon/commit/b6b0349875eb1bc45c24c03b801be388a35a83e6))
