# The panel's tests

The views run without a window, in `qmltestrunner`, against a pretend daemon that speaks the socket's format. `go test ./internal/panel` runs them all. The real window, Quickshell and pigeond together are tested in `internal/e2e/screen_test.go`, on a sway without a screen.

| File | What it is |
|---|---|
| `Harness.qml` | The panel without its window, at its real size, with the time fixed |
| `PretendDaemon.qml` | The daemon: answers watches from data that a test sets, and notes requests |
| `PanelCase.qml` | The base of every test file, with helpers |
| `MadeUp.js` | Made-up mail |
| `tst_*.qml` | The tests. `tst_shots.qml` draws the pictures |
| `shots/` | The committed pictures, and `versions.txt` with what drew them |

## Adding a view test

1. Add a function `test_…` to a `tst_*.qml`, or a new file that starts like the others with a `PanelCase`. Each test gets a new panel.
2. Set the data: `daemon.set("list", MadeUp.many(3))`, or `openWithMail()`. Then `daemon.open()`.
3. Use it as a person does, with `keyClick` and `mouseClick`, and check what is shown (`drawn()`, `texts()`, `inbox`) or what was asked (`asked("panel.closed")`).
4. For an open conversation, `read("c1", messages, texts)` opens the panel on it, with rows made by `MadeUp.message` and texts as lists of parts.
5. A new watch or request needs a few lines in `PretendDaemon.qml`, so that it answers.

Any warning from QML fails the run.

## Adding a picture

Add a function to `tst_shots.qml` that brings the panel to the state and calls `shot("name")`. Only Inter is there when pictures are drawn, so use Latin letters.

## When a picture changes

The test fails and leaves old, new and difference in `shots-out/`. **Committed pictures are the ones that GitHub's Arch container draws**, because other versions of Qt and Inter draw differently. With other versions than `shots/versions.txt` records, the test doesn't compare, and asks for new pictures instead.

1. Push the branch. The workflow "Tests" uploads what it drew.
2. Download it:

   ```sh
   run=$(gh api "repos/{owner}/{repo}/actions/runs?branch=$(git branch --show-current)" --jq '[.workflow_runs[] | select(.name == "Tests")][0].id')
   id=$(gh api "repos/{owner}/{repo}/actions/runs/$run/artifacts" --jq '.artifacts[] | select(.name == "shots-test-all") | .id')
   gh api "repos/{owner}/{repo}/actions/artifacts/$id/zip" > /tmp/shots.zip
   rm -rf /tmp/shots && unzip -q /tmp/shots.zip -d /tmp/shots
   ```

   The artifact is stored outside api.github.com. Where that host is blocked, the job's log holds the same files as text, if they aren't the committed ones:

   ```sh
   job=$(gh api "repos/{owner}/{repo}/actions/runs/$run/jobs" --jq '.jobs[] | select(.name == "make (test-all)") | .id')
   rm -rf /tmp/shots && mkdir /tmp/shots
   gh api "repos/{owner}/{repo}/actions/jobs/$job/logs" | sed 's/^[^ ]* //' | sed -n '/^-----BEGIN SHOTS-----/,/^-----END SHOTS-----/{//!p}' | base64 -d | tar -xz -C /tmp/shots
   ```

3. **Look at every picture** in `/tmp/shots/new`, and at `/tmp/shots/diff` if it is there.
4. `make shots-approve FROM=/tmp/shots`, and commit them with the change that caused them. If only the versions changed, commit them on their own.

On a computer with the same versions as GitHub, `make shots-approve` does it in one step.
