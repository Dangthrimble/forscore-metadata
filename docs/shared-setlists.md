# Shared setlists and metadata fetching

Back to [README](../README.md).

This is a manual test plan for investigating why setlists sometimes fail to
share between devices, and whether forScore metadata fetching affects score or
bookmark matching. It is not an automated test.

## Preconditions

- Use disposable copies of one score that contains at least one bookmark.
- Put the same filenames in the same folder structure on both devices.
- Record the forScore version on each device.
- Do not use live choir setlists or rename the original PDFs.
- Start with fetching disabled on both devices.

## Test matrix

Run each case with both a native forScore setlist and an Open Setlist generated
by `4ss2open4ss`.

| Case | MacBook fetching | iPad fetching |
|---|---|---|
| A | off | off |
| B | on | on |
| C | on | off |
| D | off | on |

## Procedure

1. Confirm both devices show the same score filename and bookmark title.
2. Create a small native setlist containing the score and bookmark.
3. Share or sync that setlist to the other device and record whether it imports,
   matches the score, and matches the bookmark.
4. Convert the same native setlist with `4ss2open4ss`.
5. Share the Open Setlist and record the same results.
6. Change the fetching settings for the next case and repeat.
7. Restore the original fetching settings when finished.

## What to record

For each case and format, record:

- device and forScore version;
- fetching setting on each device;
- setlist import result;
- score matched: yes/no;
- bookmark matched: yes/no;
- displayed Title;
- filename/path shown or referenced;
- any metadata fields that changed;
- whether duplicating or re-importing the PDF changes the result.

## Results

Add results to [DEVELOPMENT_HISTORY.md](../DEVELOPMENT_HISTORY.md) and update the
shared-setlist section of [BACKLOG.md](../BACKLOG.md). Do not present a single
successful pair as a general compatibility guarantee.

## Current status

The cause is unresolved. The working hypothesis is that native setlists can
depend on library paths or internal identifiers, while Open Setlist matches
scores by filename and bookmarks by filename plus title. Metadata fetching may
change the Title used for bookmark matching.
