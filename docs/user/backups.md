# Backups and restore

Backups are DSM's job. SynLibris keeps everything in the **synlibris** shared folder, so back up that folder with **Hyper Backup** (to a USB disk, another NAS, or a cloud with client-side encryption on). Hyper Backup keeps the versions; choose Smart Recycle or a version limit in the task's rotation settings.

## The daily checked copy

Hyper Backup copies files one by one and might catch the live database in the middle of a write. So every day SynLibris replaces one copy, `backups/synlibris-hyperbackup.db`, made with SQLite's `VACUUM INTO` and checked with `PRAGMA integrity_check`. It is always consistent.

In **Settings → Backups** set its time shortly **before** your Hyper Backup task (for example 09:30 for a task at 10:00). The tab also lists all copies with their date and number of items, and warns when the last copy is too old.

When the copy failed its check or is more than 2 days old, every page of the web UI shows a warning, and so does the top of Library in the phone app of the owner (not of the family, who cannot fix it).

SynLibris also makes a copy before every upgrade, before every restore and before **Clear all data**. It never deletes copies; delete old ones in File Station when you like.

API keys are in the backups only encrypted. On another NAS they unlock when the owner signs in to the web UI with the owner password.

## Restore a copy

1. In Package Center, **stop** SynLibris.
2. In the shared folder create a text file `restore.txt` whose only line is the file name of a copy from `backups/`, for example `synlibris-hyperbackup.db`.
3. **Run** SynLibris again. The current database is saved first as a `…-before-restore.db` copy, so a restore can be undone the same way.
4. The outcome is in `restore-result.txt` in the shared folder.

After restoring the whole folder from Hyper Backup on a new NAS, install SynLibris with the wizard fields left empty: it picks up the library and its owner. Phones may need to be paired again if the address or certificate changed.

## Forgotten owner password

A DSM administrator creates a text file `reset-owner-password.txt` in the shared folder with the new password (at least 8 characters) as its only line, then stops and runs SynLibris in Package Center. The file is read and deleted at start. Paired phones keep working.
