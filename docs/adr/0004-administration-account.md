# ADR 0004: Separate Administration Account

- **Date**: 2026-12-30
- **Status**: Accepted, before any code
- **Source**: [issue #2581](https://github.com/human-in-command/odea/issues/2581)

## Context

The person who runs an installation currently uses the same account to work (threads, machines, agents) and to administer it. A separate administration account is needed, with its objects and boundaries settled before any code is written.

## Decision

1. **Two kinds of account.** Account kind is a closed list fixed at creation: `person` and `administration`. There is one personal account per person; whoever administers may also have one administration account. There is one administration account per administrator, never a shared one.
   - *Options set aside*: keeping a single account kind for both personal work and administration, or allowing a shared administration account across multiple administrators.

2. **Optional separation.** An existing installation keeps working as it is. A button separates the two roles when the operator wants; every new administrator gets an administration account.
   - *Options set aside*: forcing existing installations to split their first account on upgrade, or granting the administration right to new administrators on their personal accounts.

3. **The administration right.** The administration right (`platform_admin`) is held by `administration` accounts, or by the first account of the installation until it gives it up. A `person` account never receives it after installation; it can only keep it or lose it.
   - *Options set aside*: granting or restoring `platform_admin` on an existing personal account after installation.

4. **Administration never reads content.** Administration manages teams, accounts, forgotten logins, codes, and usage statistics. It sees accounts, machines, and counts, never messages, documents, thread titles, or welcome sheets. Working screens do not look at the right; only the administration screen does.
   - *Options set aside*: allowing a platform administrator to inspect threads, documents, or welcome sheets for support or moderation, or branching working screens on `platform_admin`.

5. **Only the owner stops a session.** An administrator cannot stop individual sessions belonging to another user. In an emergency, the administrator suspends the whole account.
   - *Options set aside*: giving the platform administrator a per-session stop action on other accounts' sessions.

6. **Capabilities of an administration account.** An administration account owns no machine, launches no agent, enters no thread, is a member of no organization or team, holds no subscription, and receives no question. It has its own code and passkeys, and no e-mail address.
   - *Options set aside*: letting an administration account own machines, join organizations or teams, or share credentials or an e-mail address with a personal account.

7. **Deny by default.** An administration account can open the administration screen, "My account", organization management, sign-in, and sign-out; everything else answers with the refusal `administration_account`, which says to sign in with the personal account. For other accounts it does not exist: it cannot be invited or asked, and a machine asking to join it gets "unknown account".
   - *Options set aside*: maintaining an explicit blocklist of forbidden working routes for administration accounts, or exposing administration accounts in invitations, questions, or machine enrollment lookups.

8. **Sign-in and session lifetime.** An administration session lasts 12 hours (30 days for a personal session). Creating an access link, creating an administration account, and withdrawing the administration right ask for the code again. Only one account is signed in at a time per browser.
   - *Options set aside*: keeping a 30-day session for administration accounts, skipping re-authentication for sensitive administration actions, or supporting multiple simultaneous signed-in accounts in one browser.

9. **Access link.** One object (`access_link`) serves both to give a colleague access again and to open a new administration account. Its states are `pending`, `used`, `expired`, and `revoked`. It works once, for 24 hours, with at most one pending link per account. Who created it and when it was used are recorded and shown to the account holder.
   - *Options set aside*: separate objects for code recovery and administration account onboarding, multi-use or longer-lived links, or hiding creation and use metadata from the account holder.

10. **The last administrator cannot disappear.** Nobody can withdraw their own administration right or suspend their own account, and two simultaneous withdrawals cannot leave zero administrators. The only administrator who lost their code uses `odea-server recover`, which shows an access link.
    - *Options set aside*: allowing self-withdrawal or self-suspension of the last administrator, or requiring manual database intervention for recovery.

11. **Platform administrator across organizations.** The platform administrator manages every organization (members, roles, teams, invitations) with the authority of an owner. Organization owners and admins keep working with their personal accounts.
    - *Options set aside*: requiring a platform administrator to be added as a member of each organization to manage its members, roles, teams, or invitations.

12. **Left for later, without changing these objects.** Single sign-on (a new kind of authentication factor; an administration account keeps its code), company groups (which populate existing members and roles), e-mails (another way to hand over the same access link), and an administrator limited to one organization.
    - *Options set aside*: adding SSO, group synchronization, e-mail delivery, or per-organization platform administrators to the initial model now.
