# Accounts, pairing and connection

**Prefix**: ACC · **Version**: 0.2 · **Status**: Approved · **Design**: [07](../design-docs/07-family-and-activity.md), [11](../design-docs/11-c4-l2-containers.md#authentication-and-access)

## Scope

The owner account and web login, member accounts, pairing phones by QR code, unpairing, and the connection settings carried to phones. Permissions per role are in [FAM](fam-family-and-history.md). Out of scope: DSM account sign-in (later), more than one owner.

## Requirements

### Owner

### ACC-010 Owner created at install
**Priority**: Must · **Milestone**: M1 · **Status**: Implemented · **Design**: [14](../design-docs/14-deployment-dsm-and-android.md)

The install wizard MUST create exactly one owner account with a password chosen there.

**Acceptance**
- Given a fresh install, when the wizard finishes, then the web UI login accepts the owner's name and password and no other account exists.
- Given a password shorter than 8 characters, then the wizard refuses it.

### ACC-020 Web UI login
**Priority**: Must · **Milestone**: M1 · **Status**: Implemented · **Design**: [11](../design-docs/11-c4-l2-containers.md#authentication-and-access), [15](../design-docs/15-security-and-privacy.md)

The web UI MUST accept only the owner, with a password hashed with Argon2id, a session cookie (`HttpOnly`, `Secure`, `SameSite=Strict`) and CSRF protection.

**Acceptance**
- Given 5 wrong passwords within 15 minutes from one device (its network address), then further attempts from that device are refused for 15 minutes; other devices can still sign in, until 50 wrong passwords from all devices together lock sign-in for everyone.
- Given a sign-in request started by a page of another website, then it is refused and does not count as a wrong password.
- Given a member account, then no web login is possible for it (they have no password).

### ACC-030 Owner password reset by a DSM administrator
**Priority**: Must · **Milestone**: M1 · **Status**: Implemented · **Design**: [11](../design-docs/11-c4-l2-containers.md#authentication-and-access)

A DSM administrator MUST be able to set a new owner password from the package's page in DSM. The reset MUST end all web sessions and MUST NOT unpair any phone.

**Acceptance**
- Given a DSM admin resets the password, then the old password and open web sessions stop working, and paired phones keep working.

### Members

### ACC-040 Create and edit accounts
**Priority**: Must · **Milestone**: M2 · **Status**: Implemented · **Design**: [07](../design-docs/07-family-and-activity.md)

The owner MUST be able to create, rename and remove member accounts in the web UI (Users and devices). A member MUST have a name; email and phone are optional. There are no guest accounts (FAM-030 withdrawn): someone who only borrows is a friend (LEND-010).

**Acceptance**
- Given the owner creates a member without a name, then saving is refused.
- Given a request to create a guest account, then it is refused.
- Given an account is removed, then all its phones are unpaired at once (ACC-080) and its shared lists end (SHARE-020).

**Notes**: guest accounts were withdrawn on 2026-12-15 ; see FAM-060 for what happened to existing ones.

### Pairing

### ACC-050 Pairing QR code
**Priority**: Must · **Milestone**: M2 · **Status**: Implemented · **Design**: [11](../design-docs/11-c4-l2-containers.md#authentication-and-access)

For a chosen account, the web UI MUST show a pairing QR code holding: the local (home network) app address and port, the remote (away from home) app address and port if set, the shared-list port, the SHA-256 fingerprint of the NAS certificate, and a one-time pairing code valid for 10 minutes.

**Acceptance**
- Given a pairing code older than 10 minutes, or already used once, then pairing with it is refused.
- Given the QR code is decoded, then it contains no password and no long-lived token.

### ACC-060 Pairing a phone
**Priority**: Must · **Milestone**: M2 · **Status**: Implemented · **Design**: [11](../design-docs/11-c4-l2-containers.md#authentication-and-access)

The app MUST pair only by scanning the pairing QR code; there MUST NOT be a typed address, code or password. Pairing exchanges the code for a device token (256 random bits, stored hashed on the NAS, kept in Keystore-backed storage on the phone).

**Acceptance**
- Given a new phone, when the user scans a valid QR code, then the app opens the library of that account.
- Given the NAS certificate does not match the fingerprint in the QR code, then pairing fails with "This is not your SynLibris NAS".
- Given one account, then several phones can be paired to it.

### ACC-070 Paired devices list
**Priority**: Must · **Milestone**: M2 · **Status**: Implemented · **Design**: [11](../design-docs/11-c4-l2-containers.md#authentication-and-access)

The web UI MUST list every paired phone with account, phone name, paired on and last used.

**Acceptance**
- Given a phone made a request 5 minutes ago, then its "last used" shows that time (to the minute).

### ACC-080 Unpairing
**Priority**: Must · **Milestone**: M2 · **Status**: Implemented · **Design**: [11](../design-docs/11-c4-l2-containers.md#authentication-and-access)

The owner MUST be able to unpair one phone or all phones of an account; a user MUST be able to unpair their own phone in the app. Unpairing takes effect immediately.

**Acceptance**
- Given a phone is unpaired, when it makes its next request, then the NAS refuses it, and the app deletes its token and cover cache and shows the pairing screen with "This phone was unpaired".
- Given the NAS cannot be reached (away, NAS restarting), then the app keeps its pairing and data; only the NAS's "unpaired" answer (401) clears them (decided 2026-12-16).

### Connection settings

### ACC-090 Local and remote app address, dedicated port
**Priority**: Must · **Milestone**: M2 · **Status**: Implemented · **Design**: [11](../design-docs/11-c4-l2-containers.md#authentication-and-access), [14](../design-docs/14-deployment-dsm-and-android.md#dsm-specific-considerations)

The owner MUST set a **local** app address and port (the NAS on the home network) and MAY set a **remote** app address and port (the router's public address or a DDNS name, for use away from home) in Settings → Connection; a remote address without a local one is refused. Both lead to a **dedicated HTTPS port** (DSM reverse-proxy rule to the app listener) that MUST serve only the SynLibris API (no web UI login, no DSM). Addresses MAY be typed without `https://`. **Read from server** reads the certificate fingerprint from the local address and, when a remote address is set, reports whether the remote one shows the same certificate, a different one, or cannot be reached from the NAS (normal for routers without NAT loopback).

**Acceptance**
- Given the app port, when a request for a DSM page or the web UI login is sent to it, then it gets 404.
- Given the setting is changed, then new pairing QR codes carry the new addresses and ports.
- Given a remote address but no local one, then saving is refused.

### ACC-100 Address change for paired phones
**Priority**: Should · **Milestone**: M4 · **Status**: Approved · **Design**: [11](../design-docs/11-c4-l2-containers.md#authentication-and-access)

When the owner changes the address or port, the NAS SHOULD tell each phone the new value at its next successful request at the old one; a phone that can no longer reach the old one MUST be paired again.

**Acceptance**
- Given the address is changed while the old one still works, when a paired phone connects, then it stores and uses the new address from then on.

## Open points

- None.

## Change log

- 0.1, 2026-12-05: first version from design v0.38.
- 0.2, 2026-12-05: ACC-010 minimum owner password 8 characters (was 10). Decided by the maintainer.
