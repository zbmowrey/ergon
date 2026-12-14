# MCP answer sizes over 1000 made-up tasks (E3.2, W3-02)

Written by `just mcp-budgets` (internal/mcp/budget_test.go). Bytes are the serialized structured answer; budgets are 05#9.2. A tool with no stated budget shows `-`.

| Tool | Call | Answer bytes | Budget | Status |
|---|---|---|---|---|
| actor_list | all | 2968 | - | no budget stated |
| actor_me |  | 505 | - | no budget stated |
| comment_add | body at its limit | 61793 | 8192 | OVER, known at baseline: W3-10 builds the cap, or a decision moves the budget (comment_add echoes the body) |
| comment_list | limit 100 | 33071 | 32768 | OVER, known at baseline: W3-10 builds the cap, or a decision moves the budget (comment_add echoes the body) |
| event_list | limit 200 (phase 2 maximum; 05#9.2 says 500) | 4157066 | 131072 | OVER, known at baseline: W3-10 builds the cap, or a decision moves the budget (comment_add echoes the body) |
| lane_list | include archived | 85 | - | no budget stated |
| meta_describe | whole | 215 | - | no budget stated |
| tag_list | limit 200 | 13604 | 16384 | within |
| task_create | every text field at its limit | 142 | 8192 | within |
| task_get | view full, include every part | 185092 | 65536 | OVER, known at baseline: W3-10 builds the cap, or a decision moves the budget (comment_add echoes the body) |
| task_get | view summary | 1322 | 1500 | within |
| task_history | limit 200 | 1002554 | 65536 | OVER, known at baseline: W3-10 builds the cap, or a decision moves the budget (comment_add echoes the body) |
| task_list | limit 100, every field | 184787 | 32768 | OVER, known at baseline: W3-10 builds the cap, or a decision moves the budget (comment_add echoes the body) |
| task_list | default (20 rows) | 5927 | 32768 | within |
| task_update | one field | 172 | 8192 | within |
