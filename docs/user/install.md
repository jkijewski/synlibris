# Installing and connecting

## What you need

- A Synology NAS with **DSM 7.2** or newer.
  - **x86_64** models (Intel or AMD, for example DS220+, DS920+, DS1522+): `synlibris-<version>-x86_64.spk`.
  - **64-bit ARM** models (for example DS223, DS124, DS423): `synlibris-<version>-armv8.spk`. **Experimental and completely untested**: it is built from the same code, but the maintainer has no ARM Synology, so it has never run on ARM hardware. Reports are welcome.
  - About 200 MB of free memory while reading cover photos, and room for covers (roughly 1 GB per 5,000 items).
- **Web Station** (Package Center installs it for you if it is missing).
- Android phones with **Android 8.0** or newer, for the app.

Download the `.spk` for your model and `synlibris-<version>.apk` from the [releases page](https://github.com/jkijewski/synlibris/releases). `SHA256SUMS` on the same page lets you check the files.

## 1. Install the package

1. In DSM open **Package Center → Manual Install**, choose the `.spk` and press **Next**.
2. DSM warns that the package is from a third party (DSM 7.2 has no setting for this any more). Accept to continue.
3. The wizard asks for the **owner name and password** (at least 8 characters). This is the account for the web UI.
   Reinstalling, or restoring a `synlibris` shared folder from Hyper Backup? Leave both fields empty: the library keeps its owner.
4. Finish. SynLibris creates a shared folder called **synlibris** for its database, covers and backups. Give access to it to DSM administrators only.

Open SynLibris from the DSM main menu, or go to `https://<your NAS>/synlibris/`. The web UI works only on your home network. It uses HTTPS and switches to it by itself, so with DSM's own certificate the browser shows a certificate warning. To open it without one, see [Opening the web UI without a certificate warning](web.md#opening-the-web-ui-without-a-certificate-warning).

## 2. Give the phone app its own port

Phones talk to SynLibris on a port of its own, so DSM's own login never has to be reachable from outside. In **Control Panel → Login Portal → Advanced → Reverse Proxy → Create**:

| Field | Value |
|---|---|
| Description | SynLibris app |
| Source: protocol, hostname, port | HTTPS, `*`, a free port such as **9443** (not 5000 or 5001) |
| Destination: protocol, hostname, port | HTTP, `127.0.0.1`, **8787** |

Then in the SynLibris web UI open **Settings → Connection**:

1. **At home**: the NAS's address on your home network (for example `192.168.1.10`) and the port from above.
2. Press **Read from server** to store the certificate's fingerprint. Phones check it on every connection, so even DSM's own self-signed certificate is safe to use.
3. **Away from home** (optional): your public address or a DDNS name, and the port. Forward that port on your router to the NAS. Phones use the remote address only when the home address does not answer.

If you change the certificate later (for example to Let's Encrypt), press **Read from server** again and pair the phones again.

## 3. Pair the phones

1. Install the APK on the phone (allow installing from your browser or file manager when Android asks).
2. In the web UI open **Users and devices**. Add each family member by name (the owner is already there).
3. Press **Pair a phone** next to a person. A QR code appears; it works once, for 10 minutes.
4. Open the app on that person's phone and scan the code. Done: the phone knows both addresses and the certificate.

Every person can pair several phones. **Unpair** in the same list, or in the app under More → Settings, removes a phone at once. Lists shared from it stay open until they expire or you press **Stop sharing**; removing the family member ends all their shared lists.

## 4. Optional: shared lists for friends

Family members can show the library or their wishlist to friends as a QR code or a link. That needs a second reverse-proxy rule:

| Field | Value |
|---|---|
| Source | HTTPS, `*`, another free port such as **9444** |
| Destination | HTTP, `127.0.0.1`, **8788** |

Enter that port in **Settings → Connection → Shared lists port** and tick **Shared lists on**. For friends outside your home network, forward the port on your router too. The port only answers for a list that is still valid; everything else gets "not found".

Friends' browsers check the certificate the normal way, so for shared lists a trusted certificate (for example Let's Encrypt for a DDNS name, in **Control Panel → Security → Certificate**, assigned to that reverse-proxy rule) avoids a browser warning.

## Updating

Download the new `.spk`, open **Package Center → Manual Install** and choose it. SynLibris makes a checked copy of the database before it upgrades, keeps the library and its owner, and moves the data to the new version by itself. Update the app by installing the new APK over the old one; the pairing stays. Android accepts it only when it is signed with the same key as the installed app, which every APK from the releases page is. An APK built by someone else (or by yourself) is refused with "App not installed": uninstall the app first and pair the phone again.

The app tells you when the NAS is too old for it ("Please update SynLibris on the NAS"), or the other way round.

## Uninstalling

Package Center → SynLibris → Uninstall. The **synlibris** shared folder stays, with the database, covers and backups. Installing again with the wizard fields left empty picks the library up again. To remove everything, delete the shared folder afterwards.
