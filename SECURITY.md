# Security policy

## Reporting a vulnerability

Please report security vulnerabilities privately through GitHub's private
vulnerability reporting:

<https://github.com/carlos-sarmiento/decentview/security/advisories/new>

Do not open a public issue, pull request or discussion for a security bug.

Include what you found, how to reproduce it, and the version or commit you
tested.

## Scope

decentview is unauthenticated by design (see the README's "Security model"
section): anyone who can reach it can read, upload and delete shots. Reports
that only restate this are out of scope. Bugs that let an attacker reach
beyond that, such as reading or writing files outside the database, executing
code, or attacking a browser that views the dashboard, are in scope.

## Supported versions

Only the latest commit on the default branch is supported.
