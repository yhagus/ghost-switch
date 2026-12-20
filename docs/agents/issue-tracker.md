# GitHub Issues

Track specs and tickets in [yhagus/ghost-switch](https://github.com/yhagus/ghost-switch/issues) using `gh`. Before creating the first issue in a session, verify the target with `gh repo view --json nameWithOwner`. If the checkout points elsewhere, confirm the target before publishing.

## Issue workflow

- Fetch a ticket with `gh issue view <number> --json number,title,body,labels,comments`. Read the parent spec and referenced stories when working on a sub-issue.
- List open issues with `gh issue list --state open`. Use `--label` to filter by a [triage label](triage-labels.md).
- Publish a spec or ticket with `gh issue create --title "..." --body-file <file>`. Check for an existing issue first to avoid duplicates.
- Use `gh issue edit` with `--add-label` or `--remove-label` to update triage labels.
- When closing an issue, post the explanation with `gh issue comment` before running `gh issue close`.

## Sub-issues and blockers

Create one native sub-issue per approved ticket under its spec. Record dependencies with GitHub's native blocking relationships. A ticket is unblocked when every blocker is closed. The `ready-for-agent` label alone does not establish that work can start.

Use issue numbers in endpoint paths. Obtain the numeric database ID for a request body with `gh api repos/yhagus/ghost-switch/issues/<number> --jq .id`.

- Attach a child with `gh api --method POST repos/yhagus/ghost-switch/issues/<parent>/sub_issues -F sub_issue_id=<child-id>`.
- Add a blocker with `gh api --method POST repos/yhagus/ghost-switch/issues/<ticket>/dependencies/blocked_by -F issue_id=<blocker-id>`.
- Before starting work, check for open blockers with `gh api --paginate repos/yhagus/ghost-switch/issues/<ticket>/dependencies/blocked_by --jq '.[] | select(.state == "open") | .number'`.

## Pull requests as a triage surface

**PRs as a request surface: no.**
