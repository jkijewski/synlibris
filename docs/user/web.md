# The web UI

The owner manages SynLibris in the browser at `https://<your NAS>/synlibris/`, or from the SynLibris icon in the DSM main menu. It works only on the home network. Sign in with the owner name and password from the installation; after 5 wrong passwords in 15 minutes sign-in pauses for a while on that device. If the browser warns about the certificate, see [below](#opening-the-web-ui-without-a-certificate-warning).

![The library in the web UI](../images/web-library.png)

| Menu | What it is for |
|---|---|
| **Library** | Search and filter everything (media, status, place, genre, year, language…), sort, select several items for a re-check. The total value of the listed copies appears when values are entered. |
| **Series** | Every series with the volumes you have and those missing; set how many volumes a series has, merge spellings. |
| **Add** | Look up a code, search the catalogues, or **Add manually** (always offered, below the search); a cover picture can be uploaded on the item page afterwards. |
| **Loans** | What is lent out and borrowed, due soon and overdue; friends and their history. |
| **Wishlist** | The owner's own private wishlist. |
| **Reports** | Basic reports (below). |
| **Import** | Bring in a list from another app ([Import and export](import-export.md)). |
| **Covers** | "Fetch missing covers": looks for covers for items without one, or with a small one, slowly in the background. |
| **Re-check** | Ask the catalogues again about the whole library, a filter or selected items: fill only empty fields, or overwrite. About one item a minute, so catalogues are not overloaded; pause, resume and cancel any time. |
| **Users and devices** | Family members, pairing QR codes, paired phones, unpairing. |
| **Settings** | See below. |

An item's page shows everything the catalogues gave, with the source of each field, the cover and its licence note, the copies, loans and the full history. Every change can be undone from the history.

## Reports

![Reports](../images/web-reports.png)

Lent out now, borrowed now, loans per friend, by genre, by publication year, by language, by media type, missing data (cover, ISBN/EAN, year, genre), added per month, by location, top authors and artists, and value by media type. Each report filters by media and status like the library, and every number opens the library with the same filter. **CSV**, **Excel** and **Print** are on every report.

## Settings

| Tab | |
|---|---|
| Sources | Catalogues on or off, their order, daily budgets, API keys with **Test connection** ([Catalogues and keys](sources.md)) |
| Connection | Home and remote address and port, certificate fingerprint, shared lists port and switch, active shared lists ([Installing](install.md)), and **Allow plain HTTP at home** ([below](#opening-the-web-ui-without-a-certificate-warning)) |
| Region | Where most of your collection comes from (its catalogues are asked first) and the currency for values |
| Locations | Rename, merge or delete place labels |
| Lending | The default loan period for the family |
| Wishlist | What happens when someone adds an item on their own wishlist |
| Offline mode | No catalogue connections at all, for example while travelling with the NAS or testing |
| Backups | The daily checked copy for Hyper Backup, its time, and the list of copies ([Backups](backups.md)) |
| Export and data | Exports, loading an export into an empty library, clear all data ([Import and export](import-export.md)) |

## Opening the web UI without a certificate warning

The web UI uses DSM's web server (Web Station, the `/synlibris` alias on ports 80 and 443). Out of the box DSM uses its own self-signed certificate, which browsers do not know, so `https://<NAS IP address>/synlibris/` shows a warning such as "Your connection is not private". Synology's own apps show the same warning at `https://<NAS IP address>/…`. They seem to avoid it only because DSM is usually opened over plain HTTP on port 5000, or through QuickConnect, whose certificate browsers trust.

There are two ways to avoid the warning. Choose one.

### Option 1: plain HTTP at home (simple)

1. In **Settings → Connection → Web UI at home**, tick **Allow plain HTTP at home** and press **Save**.
2. Open `http://<NAS IP address>/synlibris/` (for example `http://192.168.1.10/synlibris/`) and sign in again. The SynLibris icon in the DSM main menu opens this address too.

Nothing changes in DSM: Web Station already serves the alias on port 80. Over HTTP there is no certificate, so there is no warning, the same as DSM on port 5000. The price is that your password and library travel unencrypted over your home network. That is fine on a home network you trust; leave it off on a shared one (a student house, a guest Wi-Fi in the same network). The web UI still answers only the home network, so nobody on the internet can use it, even when port 80 is forwarded on the router.

When the box is not ticked, a page opened over HTTP switches to HTTPS by itself, as before. A session started over HTTPS is not used over HTTP (and the other way round): sign in again after switching.

If DSM is set to redirect HTTP to HTTPS or to send HSTS (**Control Panel → Login Portal**), the browser goes to HTTPS anyway and this option has no effect.

### Option 2: HTTPS with a trusted certificate (DDNS name and Let's Encrypt)

The web UI stays on HTTPS, and the browser trusts the certificate. You need a name for your NAS that resolves at home too.

1. A DDNS name: Synology's own (**Control Panel → External Access → DDNS**, for example `mylibrary.synology.me`) or one from your router.
2. A Let's Encrypt certificate for that name: **Control Panel → Security → Certificate → Add → Get a certificate from Let's Encrypt**. Let's Encrypt checks the name over port 80, so forward port 80 on the router to the NAS while it issues and renews the certificate (every 90 days, automatically).
3. Use the certificate for the web UI: in **Control Panel → Security → Certificate → Settings**, choose it for the service that serves port 443, which carries the `/synlibris` alias (listed as **System default** or as Web Station's **Default server**). This changes the certificate of every page DSM serves on port 443, and with System default also of DSM itself on port 5001.
4. Make the name work at home: your browser must reach the NAS's home address under that name. Many routers do this by themselves ("NAT loopback" or "hairpin NAT"); otherwise add the name with the NAS's home IP address to the router's local DNS, or to a DNS server on your network (for example DSM's DNS Server package).
5. Open `https://<the DDNS name>/synlibris/`. If the browser reaches the NAS through the router's public address, SynLibris sees an address from outside and answers "available only on your home network": then step 4 is missing.

The same certificate can also go on the reverse-proxy rules for the phone app and shared lists ([Installing](install.md)); after changing the app port's certificate press **Read from server** and pair the phones again.
