# MCP answer sizes over 1000 made-up tasks (E3.2: W3-02, rerun W3-13)

Written by `just mcp-budgets` (internal/mcp/budget_test.go). Bytes are the serialized structured answer; budgets are 05#9.2. A tool with no stated budget shows `-`. A known row is over by worst-case text (every field near its 64 KB limit): the byte caps of 05#9.2 (a page ending early, a long field cut) are not built; decision W3-13a keeps the budgets and owes the caps to a later row.

| Tool | Call | Answer bytes | Budget | Status |
|---|---|---|---|---|
| actor_list | all | 2968 | - | no budget stated |
| actor_me |  | 505 | - | no budget stated |
| attachment_download | text, 256 KB a call | 262612 | 263168 | within |
| attachment_get | one | 395 | - | no budget stated |
| attachment_list | limit 100 | 1301 | 32768 | within |
| attachment_upload | text at its limit | 547 | 8192 | within |
| comment_add | body at its limit | 61793 | 8192 | OVER, known at baseline: byte cap owed (decision W3-13a) |
| comment_list | limit 100 | 33071 | 32768 | OVER, known at baseline: byte cap owed (decision W3-13a) |
| event_list | limit 200 (phase 2 maximum; 05#9.2 says 500) | 4157066 | 131072 | OVER, known at baseline: byte cap owed (decision W3-13a) |
| lane_list | include archived | 85 | - | no budget stated |
| meta_describe | whole | 215 | - | no budget stated |
| tag_list | limit 200 | 13604 | 16384 | within |
| task_bundle | heavy task, default (64 KB) | 329318 | 65536 | OVER, known at baseline: byte cap owed (decision W3-13a) |
| task_bundle | heavy task, max_bytes 200 KB | 329318 | 204800 | OVER, known at baseline: byte cap owed (decision W3-13a) |
| task_bundle | heavy task, max_bytes 200 KB, brief | 324282 | 204800 | OVER, known at baseline: byte cap owed (decision W3-13a) |
| task_bundle | ordinary task, default (64 KB) | 1982 | 65536 | within |
| task_bundle | ordinary task, brief | 1386 | 65536 | within |
| task_create | every text field at its limit | 142 | 8192 | within |
| task_create_batch | 50 items, a description at its limit | 7103 | - | no budget stated |
| task_get | view full, include every part | 186750 | 65536 | OVER, known at baseline: byte cap owed (decision W3-13a) |
| task_get | view summary | 1322 | 1500 | within |
| task_history | limit 200 | 1002554 | 65536 | OVER, known at baseline: byte cap owed (decision W3-13a) |
| task_list | limit 100, every field | 184787 | 32768 | OVER, known at baseline: byte cap owed (decision W3-13a) |
| task_list | default (20 rows) | 5927 | 32768 | within |
| task_search | default (no limit) | 3826 | 4000 | within |
| task_search | limit 25 | 8056 | 8192 | within |
| task_update | one field | 172 | 8192 | within |
