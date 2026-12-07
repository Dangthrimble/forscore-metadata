# Using fn2fm

Back to [README](../README.md). See also [Filenames and metadata](filename-and-metadata.md)
for character limits and how PDF fields are written.

## Running fn2fm

fn2fm writes PDF metadata directly using the bundled pdfcpu library. ExifTool is
no longer required. Keep your editable `names.json` in the folder from which you
run fn2fm (or configure a path as described under Name dictionary), and pass the
PDF filenames as arguments, quoting names with spaces:

```text
fn2fm "O Holy Night ~ AdAd_DaFo[Bb]+.pdf"
fn2fm --names /path/to/names.json "O Holy Night ~ AdAd_DaFo[Bb]+.pdf"
fn2fm names
fn2fm --version
```

Use `--` before a filename that begins with a hyphen.

Files may be explicit paths, directories, or glob patterns:

```text
fn2fm *.pdf
fn2fm ../Scores/*.pdf
fn2fm '*.pdf'
fn2fm .
```

`*.pdf` is expanded by the shell on macOS/Linux; quote it to let fn2fm expand it
itself. A directory argument means every PDF directly inside that directory. The
`.pdf` extension is matched case-insensitively.

Before writing, fn2fm prints the parsed composers, subject slot, key and
accompaniment, then asks `Update N PDFs? [y/N]`. The key line shows the
human-readable key, the filename bracket and the PDF metadata that will be
written, for example:

```text
            Key: A♭ major  [filename: [Ab]; PDF: keysf:-4, keymi:0]
  Original will be retained as: "...pdf_original"
```

After a successful first update, fn2fm confirms the backup path. If a backup
already exists, it is retained unchanged and reported as such.

The preview is always shown before writing. Decline the confirmation to stop
without changing anything; use `--yes` to skip the prompt for scripts.

If the four PDF Info values already match, fn2fm reports that the file is
already up to date and does not append another revision. Use `--compact` to
rewrite the PDF and remove old incremental revisions; this is opt-in and keeps
the usual original backup.

`--version` prints `fn2fm <version>` and exits `0`. It does not need a dictionary or a PDF. A program installed with `go install` prints the module version. A local build prints `dev`. A release archive prints its tag.

Exit status is `0` on success or when the user declines with no rejected
files, `2` for a usage or option error, and `1` when any file is rejected or
fails.

Writer limits, backups, and which PDF fields are updated are described in
[Filenames and metadata](filename-and-metadata.md#pdf-writing-behaviour).

## Guided filename creation

If a PDF does not yet have a conventional filename, `fn2fm rename` collects the
fields needed to create one:

```text
fn2fm rename "Scan.pdf"
```

`fn2fm new` remains an alias for `fn2fm rename`.

By default the PDF opens in the system viewer, followed by the names editor. In
genres mode the genres editor opens in a second browser tab. Edit and save the
dictionaries, then press Enter in the terminal; fn2fm reloads the dictionaries
and continues. This keeps dictionary review in the browser, where existing
entries and similar names are visible.

fn2fm then prompts for the title, an optional revision, composer abbreviation(s),
the subject-slot abbreviation, the key and the accompaniment. Any valid fields
already present in the filename are offered as defaults. Type `!clear` to remove a default and
leave that field empty. The command builds and validates the filename, shows
the proposed name and PDF metadata, and asks before renaming.

On confirmation it renames the PDF, moves any existing `.pdf_original` backup
to the new name, and writes the metadata. It uses the same backup and PDF-write
rules as a normal run. If the update fails, the rename is rolled back.

On Windows, a PDF viewer can keep the file locked against renaming or
replacement. fn2fm cannot close the viewer for you; it reports the lock, asks
you to close the viewer yourself, and retries without making you retype the
fields. `--no-edit` stops fn2fm opening the PDF itself, but a viewer you opened
separately still locks it.

Use `--no-edit` to skip the dictionary editors. With `--no-edit`, `--open` can
still open the PDF before the prompts:

```text
fn2fm rename --no-edit --open "Scan.pdf"
```

`--names`, `--genres` and `--subject` work as they do for a normal run.
`fn2fm rename` accepts one explicit PDF path only; it does not expand directories,
wildcards or globs. Run it once per PDF. It does not embed a PDF viewer or
provide an operating-system file dialog.

## Score naming convention

The naming convention used by fn2fm has been developed to support the needs of our choir [Cambrensis](https://www.cambrensis.org.uk/), uses only [7-bit ASCII printable characters](https://www.ascii-code.com/characters/printable-characters) constrained by the characters to be avoided (see [Filenames and metadata](filename-and-metadata.md)), and supports the following metadata:
- Score Title (the same as the PDF filename, but without the ".pdf" extension)
- Composer(s)
- Arranger(s), written into PDF Subject by default (forScore calls that field Genres; Cambrensis renamed it because arrangers mattered and genres did not)
- Genre(s), the same Subject slot when genres mode is selected
- Initial key signature
- Whether or not the score includes an accompaniment (this is visible in the forScore "Tag(s)")

The filename is constructed from two parts separated by a tilde ("~"):
- The score title
- The score metadata

To minimise uncertainty, the filename must contain exactly one tilde. Filenames without a tilde are rejected. If there are two or more, fn2fm will not know which separates the score title from the metadata and the filename will be rejected.

### Score revisions

If a score is reissued without changing any other filename field, add a revision
to the title, before the tilde:

```text
O Holy Night ~ AdAd_DaFo[Bb]+.pdf          initial
O Holy Night (v2) ~ AdAd_DaFo[Bb]+.pdf     second version
O Holy Night (v3) ~ AdAd_DaFo[Bb]+.pdf     third version
```

The initial version has no suffix. Later versions use `(v2)`, `(v3)` and so on;
`(v1)` is not used. New names written by fn2fm use `(vN)`. Existing names with
legacy `(2)`, `(3)` forms are accepted and canonicalised to `(vN)` when renamed.

There is no separate version tag. The PDF Title is the full filename stem, so
forScore displays the revision as part of the Title. The user chooses the
revision and is responsible for checking whether a later version already exists,
including in other folders. fn2fm does not scan the library or calculate the
highest version.

### Suites and multi-movement works

A suite or other multi-movement work can be represented either as one complete
score or as one PDF per movement. Use a consistent short suite key at the start
of each title so the items stay together in an alphabetical sort:

```text
Let Thy Hand Complete ~ GFHa[G]+.pdf
Let Thy Hand #1 Let Thy Hand Be Strengthened ~ GFHa[G]+.pdf
Let Thy Hand #2 Let Justice And Judgement ~ GFHa[Em]+.pdf
Let Thy Hand #3 Allelujah ~ GFHa[G]+.pdf
```

The suite key and movement number are ordinary title text. forScore has no
suite field, and fn2fm does not parse or validate suite structure. The user
chooses the key, movement titles and whether to include a complete-score
version, then enters the composed title in `fn2fm rename`.

If a suite may have ten or more movements, zero-pad the numbers (`#01`, `#02`,
`#10`) so they sort correctly. The same title, revision and metadata rules apply
to each movement file.

The filename must not contain two or more consecutive spaces outside the key
brackets. forScore appears to compress such runs when it fetches the Title,
which would make the imported Title differ from the filename. Spaces inside the
key brackets are allowed so an empty key can be written as `[   ]`.

The score metadata is formatted as follows and, apart from the restriction on
trailing spaces, each can have leading and trailing spaces if they aid
readability (we just use a single space before and after the tilde):
- <composer(s)\>_<subject slot\>\[<initialKeySignature\>\]<accompanimentIndicator\>

<composer(s)\> and the subject slot are entered in abbreviated form. Composers are checked against `names.json` (e.g. "JoRu" for "John Rutter"; "CtEcMr" for "Chris Tomlin, Ed Cash, Matt Redman"). The subject slot is arrangers from that same file unless genres mode is on, in which case it is checked against `genres.json`. If there are no composers, no text is required between the tilde ("~") and the underscore ("_"). If the subject slot is empty, the underscore ("_") is not required and no text is required before the open square bracket ("\["). The choice of abbreviations is up to the individual.

The key brackets are required, but <initialKeySignature\> may be empty. Specify the actual major or minor key where known, using `#` for sharp, `b` for flat and `m` for minor (e.g. `[C]`, `[F#]` or `[F#m]`). This allows fn2fm to write the forScore "Key" metadata.

If the actual key is not known, use the number of accidentals as a fallback: `[0]` for no sharps or flats, `[1#]` through `[7#]` for sharps, or `[1b]` through `[7b]` for flats. These counts produce no forScore key metadata and do not imply major or minor. They retain key-signature information in the filename, helping distinguish copies of the same song with different key signatures.

Use empty brackets (`[]`) when no key can be specified, for example for an atonal score: `Atonal Score ~ JoRu[]+.pdf`. Brackets containing only spaces are also accepted. These produce no forScore key metadata; any accompaniment tag is still included. Different keys can share the same accidental count, so use the actual key where known.

<accompanimentIndicator\> can be a plus ("+") for a tag that states "With Accompaniment", a hyphen/minus ("-") for a tag that states "Without Accompaniment", or left blank for no accompaniment tag.

## Subject: arrangers or genres

forScore reads PDF Subject as Genres. fn2fm was built for Cambrensis, where arrangers were relevant and genres were not, so an unset subject mode still writes arrangers into Subject. Rename forScore's Genres field to Arrangers when you use that default. Genres mode writes genre labels into the same PDF field and leaves the forScore name as Genres. One library uses one meaning: the filename grammar does not change.

The mode in effect is the first of these that is set:

1. `--subject arrangers` or `--subject genres` for this run
2. `subject` in `fn2fm.json` in the current folder, which is how a shared scores folder pins the choice
3. `subject` saved for this user
4. `arrangers`

```text
fn2fm subject
fn2fm subject genres
fn2fm subject arrangers --library
```

`fn2fm subject` prints the effective mode and where it came from. `fn2fm subject genres` saves the user default. Adding `--library` writes only `{"subject":"..."}` to `./fn2fm.json`. An unknown value is an error.

In genres mode the underscore slot is one abbreviation from `genres.json`. Several genres on one score are one entry whose value is comma-separated, for example `ChrFolk` → `Christmas, Folk`. A missing abbreviation is an error and is not filled in from `names.json`. Composers still come from `names.json`. The command prints `Genre(s):` instead of `Arranger(s):`. `genres.json` is loaded only in genres mode.

## Name dictionary

The repository supplies `names.example.json` as a starter dictionary. Copy it to
`names.json` beside your scores and customise that working copy.

By default, fn2fm loads `names.json` from the current working directory (the
folder from which you run the command). It does not need to be beside the
executable. You can also:

- pass `--names /path/to/names.json` for a single run, or
- open the dictionary editor and choose **Use this dictionary next time**, which
  stores that path in the per-user config file (`fn2fm/config.json` under the
  OS application-config directory).

Resolution order is: `--names`, then the saved path, then `./names.json`. A
saved path that is missing is an error; fn2fm does not fall back silently.

When loading the dictionary, fn2fm warns if an abbreviation or name has leading
or trailing whitespace. Warnings identify the affected entry. Processing continues
with leading and trailing whitespace removed from names before they are used as
composer or arranger metadata. Abbreviations are not automatically corrected, and
the dictionary file is not rewritten during PDF runs. Spaces within names, such
as `Dan Forrest`, are preserved.

### Browser dictionary editor

Launch a local editor in your default browser:

```text
fn2fm names
fn2fm names /path/to/names.json
fn2fm genres
fn2fm genres /path/to/genres.json
```

`fn2fm names` edits composers and arrangers. `fn2fm genres` opens the same editor for `genres.json`.

The command starts a server bound to `127.0.0.1` on a random port, prints a URL
that includes an access token, and opens that URL. Press Ctrl+C in the terminal
to stop. No separate application or internet service is required.

The editor provides:

- a searchable, sortable list of abbreviations and names
- add, edit and delete forms
- suggested abbreviations (you can accept or amend them)
- uniqueness and filename-safety checks
- the path of the dictionary being edited
- Open / New, Reload, and **Use this dictionary next time**

Separate several people in one entry with commas, for example
`Chris Tomlin, Ed Cash, Matt Redman`. Changing or deleting an abbreviation does
not rename existing PDF files; those filenames will fail lookup until updated.

Each successful save writes the JSON with sorted keys and keeps a single rolling
backup beside the file as `names.json.bak`. If the file changed on disk since it
was loaded (for example after a cloud sync), the editor refuses to overwrite and
asks you to reload.

Abbreviation suggestions follow a documented heuristic and are not guaranteed to
match every historical entry. Existing abbreviations are never rewritten
automatically.

### Sharing a dictionary

A small group can keep one `names.json` in a Box, Dropbox, or OneDrive folder.
Install the provider’s desktop app (or another app that syncs or mounts that
folder) so the shared folder appears as a normal folder in Finder, File Explorer,
or your file manager. `fn2fm` only uses a local path.

1. Place the shared `names.json` in the synchronised folder.
2. Each person runs `fn2fm names /path/to/shared/names.json`, then **Use this
   dictionary next time**.
3. Prefer one editor at a time. If two people save close together, reload when
   warned, and recover by hand from `names.json.bak` or a cloud “conflicted
   copy” sibling if one appears.
4. There is no locking or automatic merge; informal coordination is enough for
   infrequent concurrent edits.

PDF processing then uses the same saved path, so the dictionary you maintain is
the one filenames are checked against.

## Genre dictionary

Copy `genres.example.json` to `genres.json` when you use genres mode. The example
includes Christmas, Classical, Folk, Gospel, Hymn, Spiritual, and a combined
Christmas, Folk entry. Edit it with `fn2fm genres`. Path resolution matches
names: `--genres`, then the saved genres path, then `./genres.json`. **Use this
dictionary next time** stores that genres path and does not change subject mode.

## Examples

In all these examples, the forScore Title will be the same as the filename, without the ".pdf" file extension

- O Magnum Mysterium ~ MoLa[2#].pdf
  - Composers: Morten Lauridsen
  - Arrangers:
  - Key:
  - Tags:
- Spirit Of The Season ~ GbAs_DaHa[Ab]+.pdf
  - Composers: Glen Ballard, Alan Silvestri
  - Arrangers: David Hamilton
  - Key: A♭
  - Tags: With Accompaniment
- African Noel ~ _AnTh[2b]+.pdf
  - Composers: 
  - Arrangers: André J Thomas
  - Key:
  - Tags: With Accompaniment
- Total Praise ~ RiSm[5b]-.pdf
  - Composers: Richard Smallwood
  - Arrangers:
  - Key:
  - Tags: Without Accompaniment
- Sing with Joy at Christmas (Stella Natalis) ~ KaJe[C]+.pdf
  - Composers: Karl Jenkins
  - Arrangers:
  - Key: C
  - Tags: With Accompaniment
- The Witness 16 The Victor ~ JaOc[0]+.pdf
  - Composers: Jamie Owens Collins
  - Arrangers:
  - Key:
  - Tags: With Accompaniment
- Carol ~ JoRu_ChrFolk[C]+.pdf (genres mode)
  - Composers: John Rutter
  - Genres: Christmas, Folk
  - Key: C
  - Tags: With Accompaniment
