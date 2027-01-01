# Issues: Writing and Taking

How work is written down and taken on GitHub. An issue is public: the [publication gate](development-workflow.md#publication-gate) applies to its text.

## Writing an issue

- **What becomes an issue**: a confirmed bug, or an enhancement, initiative or study the maintainer has approved. Ideas are not issues: outside ideas go to GitHub Discussions (Ideas); ideas from agents or watchers go to the product owner, who puts each one to the maintainer before anything is published. A study carries the `study` label and opens no branch or pull request until it is decided.
- `Who raised this?`: who noticed it first, a person or an agent, never a name. In doubt, `An agent`.
- Separate what was asked from your own idea, and what you reproduced from what you suppose.
- If the change alters the product's logic, say so in one line, and whether the maintainer accepted it.
- **Every issue carries its level**, set by the PO when it is created: `level:basic` (one precise place, little context), `level:standard` (well-defined work that follows an existing example), `level:advanced` (design choices, or access, data and the connector), `level:expert` (architecture, or a design not settled yet). The session that takes it is launched at that level.
- **Split for parallel work**: one issue, one developer, files that no other open issue touches. When several issues share a file or a function, a small issue handles the shared part first and frees the others. Write what remains as "Blocked by #N" in the issue.
- **A person who knows nothing of our work understands the issue in 30 seconds.** It opens with `### Summary`: what happens, for whom, what changes, in plain words, with one concrete example and no internal word. Then `### Does it change a screen?`: Yes comes with a picture of today's screen and of the accepted one, with invented data only; No comes with an example in a code block. A line `No image: ` or `No example: ` with the reason replaces them. An issue number comes with its subject, except in a `- Blocked by #N` line. The title says what the user gains or what is broken, without `feat:` or `fix:`.
- **Issues follow the organization's forms**: a new issue reproduces the `###` headings of one of the org forms (`human-in-command/.github`: Bug report, Feature or task, Epic). The `issue-template` workflow enforces it on opened and edited issues: a non-conforming issue gets the `needs-template` label and one comment listing what to add, and `issue-gate` refuses our pull requests that close it until it is complete; bots and epics are exempt, `Task`-typed and `study`-labeled issues follow the Feature form.
- **Odea stays generic**: no feature specific to code hosting (branches, pull requests, checks, per-project owner roles). Such workflows are built by users with threads, wake-ups and agents.
- **Labels for issues left aside**: an issue that is not handled right away gets a label when it is created, by level and by how easy the result is to check. `good first issue`: well-defined `level:standard` issues, and `level:advanced` ones whose result is easy to check. `help wanted`: the other `level:advanced` issues, `level:expert`, full epics and delicate backlog items; the approach is agreed in the issue before the pull request. `level:basic` issues: no label, the team does them. Urgent issues, or those touching security, access control, sensitive data, guardrails, unlocked public contracts, or breaking `2.0` changes: no label, the team keeps them. Never create an issue only to have a beginner task; what can be done now is done now. A labeled issue stands on its own: the problem, the files to look at, the expected result and how to check it (a test that fails before and passes after, a command, a precise screen). Without a way to check it, it is not opened to contributors.
- An issue that enters the product board is added explicitly: `gh issue create … --project Odea`. Nothing joins it automatically.

## Taking an issue

- **Assigning issues**: before starting an issue, check that nobody is assigned to it and that no pull request already handles it, then assign it to the project account (agents share it, so the PO keeps track of which agent is on which issue). Release it if the work stops. An issue assigned to someone outside the team is never touched. An outside request to take a free issue is answered by assigning it right away, for 3 days; taking an issue back from someone after that needs the maintainer's agreement.
- Never close, delay or trust an issue because of its origin alone.
- First confirm that the problem or the need still exists in the current code. If it does not, say so in the issue, with what you saw.
- Raised by an agent: the finding may be right, but nobody may have confirmed that the need is real.
- Raised by a person: the need is real, but the cause and the solution written around it may be the author's guess.
- A small fix that restores the documented behavior needs no question.
- If the change alters the product's logic or what users see, and nothing says the maintainer accepted it, ask whoever gave you the task, or in the issue: what changes, and what you recommend. Until you have an answer, leave that part out and say so in the pull request.
- **Labeled issues**: before the team takes a labeled issue itself, check that nobody outside has opened a pull request or said they are on it, then remove the label; if someone is on it, leave it to them.
