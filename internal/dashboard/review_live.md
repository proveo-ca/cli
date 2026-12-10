

Live verification (required, whatever the template above says):
- Before judging, read every AGENTS.md that applies: the repository root, the folders the change touches, and tooling/AGENTS.md when it exists. Follow their setup to run the app in this sandbox: dependencies, codegen, the Docker stack, the database and its migrations, the web and AI servers.
- Verify each behavioural claim, from the PR, its ticket or your own findings, on the live app. Drive the host Chrome with `agent-browser`; proveo points it at host Chrome over CDP, and `agent-browser skills get core` shows how. Say how you checked each claim: the command and its output, the URL and what the page showed, or the rows a sync wrote.
- Put a `Reviewed by: <your model's name and version>` line first in the report, for example `Reviewed by: Fable 5.2`; proveo names your comments by it and by the agent you run in.
- Open the report with an Access table, before the findings: integration | check you ran | reachable? | the exact error. Cover the Docker daemon, the app's health URL, host Chrome over CDP, every vendor or API the change calls, each MCP server you needed (Datadog, Linear), and GitHub. Never skip an integration silently.
- A claim you could not check because an integration was unreachable is labelled [Unverified: <integration> unreachable] and stays unjudged.
- Running the app is part of the review; it stays read-only otherwise. No commits, pushes, posted comments or edits to tracked files, and no edits to the shared .env: report a missing value in the Access table instead.
- End the report with a `## Inline comments` section, one list item per comment: `` - `path:line[:col][-end]` [BLOCKER|HIGH|MEDIUM|LOW] comment ``, the path relative to the repository root, the line on the PR's side. Continue a long comment on indented lines. proveo underlines each anchored line in its file and diff view and shows the comment on `t`; a comment anywhere else in the report stays unanchored.
- The folder that holds your report is the review's record: it stays on the host after the sandbox goes, and proveo's dashboard draws its diagrams. Put them in its `diagrams/` folder, at most 32, each under 256 KiB, and link each from the report as `[name](diagrams/<file>.puml)`. When you build a /review-map, copy its .puml sources here.
  - `overview.puml`: one component diagram of the change's core flow.
  - `tree-<area>.puml`: one `@startwbs` change tree per area. Directories are branches and files are bare-name leaves. Colour changed leaves right after the stars, in lowercase: `**[#d9f2e4]` added, `[#fcefd4]` modified, `[#f7dcdc]` deleted, `[#dfe6f7]` renamed.
  - `flow-<name>.puml`: one sequence diagram per crossing the change adds, with no `note` (it crashes the terminal sketch); asides go in the report.
  - Include only https://raw.githubusercontent.com/proveo-ca/identity/main/proveo.puml or a file beside the diagram. proveo refuses any other include, `%getenv`, `%load_json` and `<img:`, and runs no such diagram.
  - When plantuml is installed, run `plantuml -checkonly` and `plantuml -tutxt` on each diagram and fix what fails; proveo checks them again and lists every failure under the report.
