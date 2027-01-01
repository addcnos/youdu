# Server compatibility

[All guides](../README.md) · [API coverage](../../feature.md) · [Verification](verification.md)

The SDK does not probe the server version. Check the version and plugins
on your target deployment. The behaviors below come from the protocol
documentation and local tests. Confirm delivery, display and persistence
in a separate test environment.

## Version requirements

| Minimum Youdu version | Feature |
| --- | --- |
| 2023.2.5 | [Departure, search and restoration by GID](../contacts/employment.md) |
| 2023.3.1 | [Reinstatement by account](../contacts/employment.md#reinstate-a-user) |
| 2023.3.1 | [Short codes and clearing a department position](../contacts/users.md#update-a-position) |
| 2023.3.1 | [Moving a department among siblings](../contacts/departments.md#change-sibling-order) |

## Messaging

| Feature | SDK behavior and what to verify |
| --- | --- |
| [Popups](../messages/popup.md) | The server guide omits the method. The SDK sends POST with `app_id` and `msg_encrypt`. Check display for a single test account. Organization-wide delivery with `toDept="0"` is unspecified. |
| [System notices](../messages/notifications.md#send-a-system-notice) | The SDK sends `onliyOnline` as in the example. The field table uses `onlyOnline`. In an isolated test organization, compare online delivery and delivery after reconnection. |
| [Session content](../sessions/messages.md) | The protocol overview mentions links and articles but gives no payload definitions for them. The SDK supports text, images, files, voice and video. |
| [Session title](../sessions/manage.md#update-a-session) | A non-nil empty title is sent verbatim. Check whether the server accepts an empty title. |

## Directory

| Feature | SDK behavior and what to verify |
| --- | --- |
| [Members including subdepartments](../contacts/users.md#include-subdepartments) | Check that your server and application support `/cgi/dept/user/listall`. Verify the scope of department 0, nested membership and how often a user in multiple departments appears. |
| [User deletion](../contacts/employment.md#delete-accounts) | v3 sends GET with `userId` and never retries it. Verify removal with a disposable account. |
| [Custom fields](../contacts/users.md#update-a-profile) | The SDK uses `attrs` from the example. The parameter table says `arrts`. Check persistence and whether explicit empty arrays clear fields. |
| [Former employees](../contacts/employment.md#search-former-employees) | A successful search may contain no payload. Compare matching and missing accounts before interpreting the JSON. |
| [Avatars](../contacts/avatars.md) | The SDK sends the account in the query and an encrypted `file` form part. Set and retrieve a test image to confirm the required fields. |
| [Department order](../contacts/departments.md#change-sibling-order) | Move a test department to the first position and after another sibling. Read the tree back to check both results. |

## Callbacks

| Feature | What to verify |
| --- | --- |
| [Application messages](../callbacks/messages.md) | Compare string and numeric package IDs on redelivery. Confirm that repeated notifications produce a single business action. |
| [Session audit](../callbacks/sessions.md) | Enable the audit plugin. Single images may arrive as `complex.image_id` or `image.media_id`. Check mixed-part order, missing package IDs, empty titles and redelivery. |
| [Third-party login](../auth/third-party.md) | Deploy the callback first. Exercise accepted, rejected and timed-out logins before switching real users. |
| [Directory notifications](../contacts/organization.md#receive-completion-notifications) | The field description specifies a plain package ID. The response section specifies JSON success. Verify the expected reply and redelivery behavior for your version. |

**Directory replacement may remove accounts and departments.** Test it only
with a complete, backed-up snapshot in an isolated directory. Match the job
ID and check the outcome independently of the acknowledgment format.
