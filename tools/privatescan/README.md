# privatescan

Fails when a file holds an entry of the private list (D-19, S-21, DOD-S-22). The list lives
outside the repo and is given at run time with `-list <path>` or `$ERGON_PRIVATE_LIST`. A
finding prints `path:line: private string`, never the value. Exit 0 clean, 1 findings, 2 the list
or a file could not be read (a failure, not a pass).

The public exceptions file (`-exceptions tools/privatescan/exceptions.txt`, decisions PS-a, PS-b,
PS-g and PS-h) holds `allow <regexp>` lines, text taken out of a line before the list is matched (each
pattern is matched against the line as read, so their order does not matter), and the
`history-through <commit>` line read by `just scan-private-history`. `just scan-private` also
scans a pull request's messages in CI (`just scan-private-messages`, PS-c).

List format: one entry per line, `#` comments; plain entries match case-insensitively as
substrings; `re:<expr>` entries are Go regular expressions, matched case-insensitively.

    go run ./tools/privatescan -list "$ERGON_PRIVATE_LIST" docs
    go test ./tools/privatescan
