# Backlog

Outstanding work and unresolved questions for fn2fm. Order does not imply an
agreed priority, and suggested approaches are not settled decisions. Completed
work and its rationale are in [DEVELOPMENT_HISTORY.md](DEVELOPMENT_HISTORY.md);
current usage starts in [README.md](README.md), with detail in
[docs/usage.md](docs/usage.md) and
[docs/filename-and-metadata.md](docs/filename-and-metadata.md).

## Active work

### Scores and filename creation

- Support renaming files with password-protected metadata. Define the intended
  operation separately from writing encrypted PDFs, which is currently rejected.
- Confirm the intended compatibility of an absent accompaniment marker before
  changing it; the current parser and README permit omission.
- Keep the restricted ASCII filename policy. Reconcile the exact punctuation
  set with tests before any future changes. Preserve the distinction between
  forScore's title restrictions, documented in its 6 March 2024 support reply,
  and fn2fm's broader cloud-storage/ASCII restrictions (see
  [docs/filename-and-metadata.md](docs/filename-and-metadata.md)).
- Resolve the named-key grammar if broadening support: the earlier requirement
  used `[A-G][#b]?m?`, while the implementation accepts a fixed list of keys.
  Accidental counts remain valid and do not imply major or minor. Empty keys
  are supported and are no longer an outstanding item.

### Reliability and command-line behaviour

- Revisit per-file confirmation if batch confirmation proves insufficient.
- Extend the existing regression and integration tests as behaviour changes.
  Standalone command and built-executable tests already exist; do not replace
  the suite wholesale or treat integration testing as entirely absent.

### PDF metadata and forScore compatibility

- Broaden compatibility evidence beyond the tested fixtures and two music scores.
  Current restrictions include encrypted/signed PDFs, PDF versions outside
  1.4–1.7 and hybrid/repaired cross-reference structures. Supporting them requires
  a separate design and tests; no commitment to remove these restrictions is made.
- Investigate shared-setlist compatibility when users have different forScore
  metadata-fetching settings, as described below.
- Manual Windows PDF-reader display checks remain distinct from the successful
  hosted Windows runtime tests. The guided rename lock/retry path now has a
  Windows-only automated test, but a real desktop-reader check is still needed.

#### forScore metadata fetching and shared setlists

The earlier investigation recorded forScore's term **Fetching PDF metadata** and
its [official instructions](https://forscore.co/kb/fetching-pdf-metadata/) for manual
fetching and automatic fetching for newly added files. Recheck the instructions
against the installed version when investigating.

The maintainer supplied these steps for their installed version:

- Automatic: Settings > Advanced options > Metadata > Automatic fetching for new
  files. This was turned off when reported.
- Per file: open the file's properties, tap the ellipsis, select **Fetch…**, then
  tap the tick to save.

Use per-file fetching for comparisons; enabling automatic fetching globally is
unnecessary. Check the actual fetched values. The earlier successful two-score
comparison is recorded in the history and does not resolve shared-setlist behaviour.

The reported corner case is that fetching embedded metadata sometimes changes
how a score is identified within forScore. A setlist may then fail to share with
someone who has the same PDFs but does not fetch their metadata. The cause and
solution have not been established.

A manual test plan is in
[docs/shared-setlists.md](docs/shared-setlists.md). Record results in
[DEVELOPMENT_HISTORY.md](DEVELOPMENT_HISTORY.md) and update this section after
testing.

Investigate which fields affect score identification and setlist references, and
whether fn2fm can preserve compatibility with fetching enabled or disabled. This
is a forScore interoperability issue, not a general filename-normalisation task.

### Code maintenance

- Review use of `:=` to avoid shadowing.
- Review named return parameters and blank returns; move toward idiomatic Go
  where it improves clarity without undoing preserved refactoring.
- Consider named string constants for reusable regex fragments only if regex-based
  parsing improves clarity. Replacing the parser was discussed, not decided.
- Tidy how a missing or invalid dictionary is reported. The CLI still prints
  `Unable to load names.json:` before the underlying error. Behaviour should
  stay the same unless a change is agreed.

## Deferred and decided

- **Filename uniqueness against a library tree:** deferred. Two files in one
  folder cannot share a name, so a useful check needs a configured Box or other
  library root and a recursive scan. Agree the root, comparison rules and
  duplicate policy before implementing an opt-in read-only `--library` check.
- **Configuration retention:** optionally retain configuration between
  invocations, including a predefined output location. Allow a destination on
  Box or Dropbox; choose between a locally synchronised folder and direct cloud
  access during design. Output-folder retention is not implemented. A saved
  dictionary path and `--names` override are implemented.
- **Dictionary extras:** shared `names.json` via a cloud-synchronised folder,
  stale-save detection, `names.json.bak`, and the `fn2fm names` browser editor
  are implemented. Named profiles, layered dictionaries, CSV import/export, URL
  sync and automatic conflict merge remain out of scope unless revisited.
- **Suites and multi-movement works:** represented by a consistent short suite
  key and optional movement number in the title, for example
  `Let Thy Hand #2 Let Justice And Judgement`. This is a naming convention only;
  fn2fm does not parse suite structure and no suite metadata is written.
- **Song revisions:** manual `(vN)` suffix immediately before the tilde. New
  names use `(vN)`; legacy `(N)` names are accepted. The forScore Title includes
  the revision because it is the full filename stem, and no version tag is
  written. fn2fm does not scan the library for the highest version; the user
  chooses it.
- **Working-directory dictionary loading:** default loading from the current
  working directory remains intentional when no saved path or `--names` flag is
  set. Executable-directory lookup is not needed for that workflow.
- **XMP synchronisation:** not approved. The writer preserves XMP to match the
  legacy workflow; Info and XMP may therefore disagree. Acrobat can show older or
  blank properties despite the intended Info values. Treat synchronising both
  stores as a separate behaviour change.
- **Distribution:** dedicated installers and automatic updates are deferred.
  Current packages use manual installation and updates as described in
  [INSTALL.md](INSTALL.md). Numbered GitHub Releases provide durable downloads;
  Actions development artifacts still require sign-in and expire.
- **Signing and notarisation:** deferred until distribution reaches non-technical
  users, a public release requirement appears, or Gatekeeper/SmartScreen friction
  becomes a support burden. v0.7.3 is an unsigned ZIP distribution; checksums
  check integrity only.
- **Download website:** deferred while GitHub Releases and `INSTALL.md` are
  sufficient.
- **Platforms beyond the six configured targets:** deferred. macOS Intel/Apple
  Silicon, Windows x64/ARM64 and Linux x64/ARM64 all passed hosted runtime and
  packaging verification on 27 September 2026; see the development history.
- **Service limits:** verify when extending the no-cost distribution workflow.

## Remaining provenance question

The separate tilde source tree and installed legacy executable were located and
preserved. The maintainer recalls that the executable probably came from a
modification to the Git source after the 2024 forScore email, changing semicolons
to tildes. File timestamps do not establish a contrary sequence. The exact
source/build revision and whether the preserved source is unchanged since that
build remain unverified.
The forScore reason for excluding semicolons is now documented from the 2024
support correspondence; it is no longer an unresolved policy question.
Investigate further only if exact historical build provenance is needed;
this does not block the reconciled tilde-only implementation.
