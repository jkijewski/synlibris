# Troubleshooting and questions

## The phone says "NAS not reachable"

- At home: is the phone on the home Wi-Fi? Does `https://<home address>:<app port>/api/v1/version` open in the phone's browser (after a certificate warning if DSM's own certificate is used)? If not, check the reverse-proxy rule ([Installing](install.md#2-give-the-phone-app-its-own-port)).
- Away: is the port forwarded on the router, and is the remote address set in Settings → Connection? Many routers cannot reach their own public address from inside the home, so test it from mobile data.
- The certificate changed (for example a new Let's Encrypt certificate for another name): press **Read from server** in Settings → Connection and pair the phone again.

## "Please update the app" or "Please update SynLibris on the NAS"

The app and the NAS speak different versions of the interface. Install the newer one from the releases page.

## The browser warns about the certificate when I open the web UI

DSM's own certificate is not known to browsers. Either allow plain HTTP at home and open `http://<NAS IP address>/synlibris/`, or use a DDNS name with a Let's Encrypt certificate: [Opening the web UI without a certificate warning](web.md#opening-the-web-ui-without-a-certificate-warning).

## Signing in over plain HTTP does nothing, or the page switches to HTTPS

**Allow plain HTTP at home** in **Settings → Connection** is off: sign in over HTTPS once, tick it and save. If it is on and the page still switches to HTTPS, DSM redirects HTTP to HTTPS (Login Portal settings or HSTS).

## The web UI says it is available only on the home network

That is by design: the owner's web UI never answers from the internet. Use it at home, or through a VPN into your home network (for example DSM's VPN Server).

## Package Center warns about a third-party package

DSM 7.2 shows this for every package not from Synology. Accept it to install or update.

## A cover photo takes long, or nothing is recognised

Reading text runs on the NAS. On a small NAS it can take 10 to 30 seconds, and the first photo after 10 quiet minutes also loads the models. Photograph the copyright page with the ISBN in good light, flat and sharp; for covers, the title should be the largest text. If nothing helps, **Type a code or words**.

## A barcode is not found

Not every edition is in an open catalogue (many local DVD releases are in none). Use the photo of the front cover or search by title. Check **Settings → Sources** that the catalogues are on and, for records and films, consider free keys for Discogs and TMDB ([Catalogues and keys](sources.md)).

## A friend's browser warns about the shared list

The shared-list port uses DSM's certificate. Use a trusted certificate (for example Let's Encrypt for a DDNS name) on that reverse-proxy rule.

## Where is the log?

On the NAS at `/var/packages/synlibris/var/synlibrisd.log` (needs SSH, as an administrator). It contains no contact details. **Settings → Backups** and the warnings at the top of the web UI show the most common problems without it.

## Questions

**Does it work without internet?** Yes, apart from looking things up in catalogues. The phone needs to reach the NAS, at home or away.

**Is there an iPhone app?** Not yet. The app's interface to the NAS is documented in `api/openapi.yaml`, so one could be written.

**Can several homes share one library?** One NAS holds one library; copies can have places such as "Grandma's house".

**Can family members use the web UI?** No, it is for the owner. Members use the app.

**Games, e-books, audiobooks?** Physical books, music and films only, for now.

**Which languages?** The interface is in English. Catalogue data stays in its own language, and search forgives missing accents in any language.

Found a bug? Please open an [issue](https://github.com/jkijewski/synlibris/issues). Security problems: see [SECURITY.md](../../SECURITY.md).
