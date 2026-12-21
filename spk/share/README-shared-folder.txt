SynLibris data folder
=====================

synlibris.db     the catalogue (SQLite). Do not edit while the package runs.
                 (-wal and -shm next to it belong to it while it runs)
covers/          cover images
backups/         synlibris-hyperbackup.db: a checked copy of the database,
                 replaced every day at the time set in Settings > Backups,
                 for Hyper Backup. Also copies made before every upgrade,
                 before every restore and by hand. Each .db has a .json
                 manifest. SynLibris never deletes them; delete old ones
                 here in File Station when you like.
debug-photos/    only while debug mode is on (test builds)

Who may open this folder
------------------------
Give access to this shared folder to DSM administrators only. Anyone who can
write here can set a new owner password (see below) or change the database,
and anyone who can read it can copy the catalogue, friends' contact details
and the backups.

Forgot the owner password? (ACC-030)
------------------------------------
A DSM administrator can set a new one:

1. Create a text file named  reset-owner-password.txt  in this folder.
   Its only line is the new password (at least 8 characters).
2. In Package Center, stop SynLibris and run it again.
3. The file is read at start and then deleted. Sign in with the new password.

Ports
-----
SynLibris listens only on 127.0.0.1 (8787 app API, 8789 web UI, 8788 shared lists).
For the phone app, create one reverse-proxy rule in
Control Panel > Login Portal > Advanced > Reverse Proxy:
  source  HTTPS, hostname *, a port of your choice such as 9443 (not 5000/5001)
  target  HTTP, 127.0.0.1, 8787
In SynLibris Settings > Connection enter the NAS's local address and that
port (used at home), and optionally your public address or DDNS name and the
port forwarded on your router (used only away from home).
The web UI is at https://<nas>/synlibris/ (HTTPS only), on the home network only:
requests from other addresses get "available only on your home network".

Shared lists (optional, off by default): to let family members show the
library to friends as a QR code, create a second reverse-proxy rule
  source  HTTPS, hostname *, another free port such as 9444
  target  HTTP, 127.0.0.1, 8788
and in SynLibris Settings > Connection enter that port as "Shared lists port"
and tick "Shared lists on". Links use the remote address if set (forward the
port on your router for visitors away from your home), otherwise the local
one. This port serves only shared lists, and only while one is valid.

Backups with DSM
----------------
Backups are DSM's job: back up the whole synlibris shared folder with
Hyper Backup (to a USB disk or another NAS; to a cloud such as C2, B2 or S3
only with client-side encryption on). Hyper Backup keeps the versions
(Smart Recycle or a version limit in the task's rotation settings).
If the volume is Btrfs, Snapshot Replication snapshots of the folder help too.
Hyper Backup copies files one by one, so it may catch the live synlibris.db
mid-write. backups/synlibris-hyperbackup.db is always consistent: set its
daily time in Settings > Backups shortly before your Hyper Backup task
(e.g. 09:30 for a task at 10:00).
API keys (Discogs, TMDB, Google Books) are in the backups only encrypted. The
key that opens them is not in this folder; the database holds it encrypted
with the owner's password, so after a restore on another NAS they open again
when the owner signs in to the web UI (sign out and in again if needed).

Restore a backup from backups/
------------------------------
1. In Package Center, stop SynLibris.
2. Create a text file  restore.txt  in this folder. Its only line is the file
   name of the copy, e.g.  synlibris-hyperbackup.db
   (Settings > Backups lists them, with dates and item counts.)
3. In Package Center, run SynLibris. The current database is first saved as a
   ...-before-restore.db copy, so a restore can be undone the same way.
4. The outcome is in  restore-result.txt  in this folder.
Over SSH, "synlibrisd restore" lists the copies and restores one while the
package is stopped (/var/packages/synlibris/target/bin/synlibrisd, with
--data pointing to this folder).

Disaster: a new NAS or a reinstalled DSM
----------------------------------------
1. Restore the synlibris shared folder with Hyper Backup (Restore > Data).
   Keep its name: synlibris.
2. Install the SynLibris package. In the wizard, leave the owner name and
   password empty: the library's owner and password are kept.
3. If SynLibris does not start, or the library looks damaged, restore
   synlibris-hyperbackup.db as above.
4. Sign in to the web UI as the owner: this unlocks the saved API keys.
5. Recreate what lives in DSM, not in this folder: the reverse-proxy rules
   (see Ports below) and the router's port forwarding. A new NAS has a new
   certificate: press "Read from server" in Settings > Connection and pair
   the phones again.
A database from a newer SynLibris is refused: install that version (or newer).
