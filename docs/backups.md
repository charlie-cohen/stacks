# Backups

How backup copies are kept, so a person or an AI agent can follow the same rules.

## The rule

There is **one place** for backup copies: `/srv/backups` on the Proxmox host. Nothing else counts as the backup location, so nothing should be hunted for in scattered `.bak` files.

- It is a dedicated thin-provisioned volume (about 50 GB, ext4) on the host's local LVM storage, mounted with `nofail`, owned by root, mode 700.
- Layout: `/srv/backups/<host>/<YYYY-MM-DD>-<reason>/`, keeping the original relative paths inside. Hosts: `node1`, one folder per container (`ct101-postgres`, `ct102-docker`, `ct104-docs`, and so on), and `opnsense`.
- `/srv/backups/INDEX.md` lists every item (origin host and path, new path, size, modification time, note). `MANIFEST.sha256` holds a checksum for every file.
- Files are mode 600 and directories 700. Backups contain secrets, so their contents are never printed or pasted into chat.

## Making a new backup

1. Before changing a config, copy it next to the original as `<file>.bak-YYYY-MM-DD-<reason>` (`cp -p`) and make the change.
2. Copy that file into `/srv/backups/<host>/<date>-<reason>/` (`cp -a` or `rsync`), keeping the relative path.
3. Append it to `INDEX.md` and `MANIFEST.sha256`, then verify the checksum against the source.
4. Copy, never move. The in-place `.bak` is removed later, and only after the owner approves.

Deleting an original, or anything under `/srv/backups`, needs the owner's approval for each group of files.

## What is not backed up

- Model files, installers and LVM snapshots (re-downloadable or short-lived).
- The old Nextcloud data directory (the primary store is now object storage, see the storage notes).
- Databases are not dumped on a schedule yet.

## Known gaps

- `/srv/backups` lives on the same machine as the originals. It protects against a bad edit, not against losing the server.
- No scheduled Proxmox guest backup jobs exist yet, and nothing runs on a timer.
- No off-box copy exists yet (object storage is the likely target).
- A restore has not been tested end to end.

Anyone proposing to close these gaps should ask first: they change what runs on the host and where data leaves it.
