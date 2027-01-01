# Youdu server API coverage

[All guides](docs/README.md) · [Go reference](https://pkg.go.dev/github.com/addcnos/youdu/v3) · [Server compatibility](docs/reference/compatibility.md) · [Verification](docs/reference/verification.md)

Find an SDK method by HTTP path or follow an example to use it. The tables
cover **47 distinct outbound paths**. Service names omit the `client.` prefix.
The SDK fetches tokens automatically. It chooses [retries](docs/errors.md)
by operation, including when a write uses GET.

[Application messages and tokens](#application-messages-and-tokens) · [Sessions and exports](#sessions-and-exports) · [Accounts](#accounts) · [Departments](#departments) · [Groups](#groups) · [Directory replacement](#directory-replacement) · [Authentication](#authentication) · [Media](#media) · [Message content](#message-content) · [Callbacks](#callbacks)

## Application messages and tokens

| Method | Path | Example | SDK entry point | Test |
| --- | --- | --- | --- | --- |
| POST | `/cgi/gettoken` | [Access tokens](docs/client.md#access-tokens) | `TokenProvider.Token` | `TestTokenProvider` |
| POST | `/cgi/msg/send` | [Send a message](docs/messages/send.md#send-text) | `Messages.Send` | `TestSendText,TestAppContent,TestNoticeContent` |
| POST | `/cgi/set.ent.notice` | [Set a badge](docs/messages/popup.md#set-a-badge) | `Messages.SetBadge` | `TestBadgePopup` |
| POST | `/cgi/popwindow` | [Show a popup](docs/messages/popup.md#show-a-popup) | `Messages.Popup` | `TestBadgePopup` |

## Sessions and exports

| Method | Path | Example | SDK entry point | Test |
| --- | --- | --- | --- | --- |
| POST | `/cgi/session/create` | [Create a session](docs/sessions/manage.md#create-a-session) | `Sessions.Create` | `TestSessionLifecycle` |
| GET | `/cgi/session/get` | [Get a session](docs/sessions/manage.md#get-a-session) | `Sessions.Get` | `TestSessionLifecycle` |
| POST | `/cgi/session/update` | [Update a session](docs/sessions/manage.md#update-a-session) | `Sessions.Update` | `TestSessionLifecycle` |
| POST | `/cgi/session/send` | [Send a message](docs/sessions/messages.md) | `Sessions.Send` | `TestSessionSend` |
| POST | `/cgi/session/msg/download.zip` | [Download a chat export](docs/media/archives.md#authorize-and-download-the-zip) | `Menus.Download` | `TestMenuArchive` |

## Accounts

| Method | Path | Example | SDK entry point | Test |
| --- | --- | --- | --- | --- |
| GET | `/cgi/user/get` | [Get a profile](docs/contacts/users.md#get-a-user) | `Users.Get` | `TestUsersRead` |
| GET | `/cgi/user/list` | [List direct members](docs/contacts/users.md#list-department-members) | `Users.List` | `TestUsersRead` |
| GET | `/cgi/dept/user/listall` | [Include subdepartments](docs/contacts/users.md#include-subdepartments) | `Users.ListAll` | `TestUsersRead` |
| GET | `/cgi/user/simplelist` | [List summaries](docs/contacts/users.md#list-department-members) | `Users.ListSummaries` | `TestUsersRead` |
| POST | `/cgi/user/create` | [Create a user](docs/contacts/users.md#create-a-user) | `Users.Create` | `TestUsersWrite` |
| POST | `/cgi/user/update` | [Update a profile](docs/contacts/users.md#update-a-profile) | `Users.Update` | `TestUsersWrite` |
| POST | `/cgi/user/positionupdate` | [Change a position](docs/contacts/users.md#update-a-position) | `Users.UpdatePosition` | `TestUsersWrite` |
| POST | `/cgi/user/extend/update` | [Require a password change](docs/contacts/users.md#require-a-password-change) | `Users.SetPasswordChangeRequired` | `TestUsersWrite` |
| POST | `/cgi/avatar/set` | [Set an avatar](docs/contacts/avatars.md#set-an-avatar) | `Users.SetAvatar` | `TestUserAvatar` |
| GET | `/cgi/avatar/get` | [Download an avatar](docs/contacts/avatars.md#download-an-avatar) | `Users.Avatar` | `TestUserAvatar` |
| GET | `/cgi/user/enable/state` | [Check activation](docs/contacts/employment.md#check-activation) | `Users.State` | `TestUserStateDelete` |
| POST | `/cgi/user/enable/stateupdate` | [Change activation](docs/contacts/employment.md#change-activation) | `Users.SetState` | `TestUserStateDelete` |
| POST | `/cgi/user/quit` | [Record departures](docs/contacts/employment.md#mark-users-as-departed) | `Users.Quit` | `TestEmployment` |
| POST | `/cgi/user/quit/search` | [Find former employees](docs/contacts/employment.md#search-former-employees) | `Users.SearchQuit` | `TestEmployment` |
| POST | `/cgi/user/restore` | [Reinstate a user](docs/contacts/employment.md#reinstate-a-user) | `Users.Restore` | `TestEmployment` |
| GET | `/cgi/user/delete` | [Delete a user](docs/contacts/employment.md#delete-accounts) | `Users.Delete` | `TestUserStateDelete` |
| POST | `/cgi/user/batchdelete` | [Delete a batch](docs/contacts/employment.md#delete-accounts) | `Users.BatchDelete` | `TestUserStateDelete` |

## Departments

| Method | Path | Example | SDK entry point | Test |
| --- | --- | --- | --- | --- |
| GET | `/cgi/dept/list` | [List departments](docs/contacts/departments.md#list-departments) | `Departments.List` | `TestDepartmentRead` |
| GET | `/cgi/dept/getid` | [List or resolve aliases](docs/contacts/departments.md#resolve-an-alias) | `Departments.Aliases,Departments.IDByAlias` | `TestDepartmentRead` |
| POST | `/cgi/dept/create` | [Create a department](docs/contacts/departments.md#create-a-department) | `Departments.Create` | `TestDepartmentWrite` |
| POST | `/cgi/dept/update` | [Move or rename](docs/contacts/departments.md#move-or-rename-a-department) | `Departments.Update` | `TestDepartmentWrite` |
| POST | `/cgi/dept/sort` | [Reorder siblings](docs/contacts/departments.md#change-sibling-order) | `Departments.MoveAfter` | `TestDepartmentWrite` |
| GET | `/cgi/dept/delete` | [Delete a department](docs/contacts/departments.md#delete-an-empty-department) | `Departments.Delete` | `TestDepartmentWrite` |

## Groups

| Method | Path | Example | SDK entry point | Test |
| --- | --- | --- | --- | --- |
| GET | `/cgi/group/list` | [List or filter groups](docs/contacts/groups.md#list-groups) | `Groups.List,Groups.ListByUser` | `TestGroupsRead` |
| GET | `/cgi/group/info` | [Get group details](docs/contacts/groups.md#get-group-details) | `Groups.Get` | `TestGroupsRead` |
| GET | `/cgi/group/ismember` | [Check membership](docs/contacts/groups.md#check-membership) | `Groups.IsMember` | `TestGroupsRead` |
| POST | `/cgi/group/create` | [Create a group](docs/contacts/groups.md#create-a-group) | `Groups.Create` | `TestGroupsWrite` |
| POST | `/cgi/group/update` | [Rename a group](docs/contacts/groups.md#rename-a-group) | `Groups.Rename` | `TestGroupsWrite` |
| POST | `/cgi/group/addmember` | [Add members](docs/contacts/groups.md#change-membership) | `Groups.AddMembers` | `TestGroupsWrite` |
| POST | `/cgi/group/delmember` | [Remove members](docs/contacts/groups.md#change-membership) | `Groups.RemoveMembers` | `TestGroupsWrite` |
| GET | `/cgi/group/delete` | [Delete a group](docs/contacts/groups.md#delete-a-group) | `Groups.Delete` | `TestGroupsWrite` |

## Directory replacement

| Method | Path | Example | SDK entry point | Test |
| --- | --- | --- | --- | --- |
| POST | `/cgi/org/replaceall` | [Submit a snapshot](docs/contacts/organization.md#submit-the-job) | `Organization.ReplaceAll` | `TestReplaceAll` |
| GET | `/cgi/getjobresult` | [Check job status](docs/contacts/organization.md#check-job-status) | `Organization.Job` | `TestReplaceAll` |

## Authentication

| Method | Path | Example | SDK entry point | Test |
| --- | --- | --- | --- | --- |
| GET | `/cgi/identify` | [Verify identity](docs/auth/sso.md#verify-the-identity) | `SSO.Identify` | `TestIdentify` |
| POST | `/cgi/user/setauth` | [Configure sign-in](docs/auth/third-party.md#enable-third-party-authentication) | `Auth.Set` | `TestSetAuth` |

## Media

| Method | Path | Example | SDK entry point | Test |
| --- | --- | --- | --- | --- |
| POST | `/cgi/media/upload` | [Upload](docs/media/files.md#upload-a-file) | `Media.Upload` | `TestMediaUpload` |
| POST | `/cgi/media/search` | [Look up metadata](docs/media/files.md#look-up-file-information) | `Media.Info` | `TestMediaUpload` |
| POST | `/cgi/media/get` | [Download](docs/media/files.md#download-a-file) | `Media.Download` | `TestMediaDownload` |

## Message content

| Service | Content and examples | Tests |
| --- | --- | --- |
| `Messages.Send` | [Text](docs/messages/send.md#send-text), [Image and File](docs/messages/send.md#send-an-image-or-file), [Link](docs/messages/send.md#send-a-link), [News](docs/messages/send.md#publish-articles), [ExternalLinks](docs/messages/send.md#share-external-links) | `TestSendText`, `TestAppContent` |
| `Messages.Send` | [System](docs/messages/notifications.md#send-a-system-notice), [IncomingSMS](docs/messages/notifications.md#forward-an-sms-reply), [Mail](docs/messages/notifications.md#announce-new-mail) | `TestNoticeContent` |
| `Sessions.Send` | [Text, Image, SessionFile, Voice and Video](docs/sessions/messages.md#choose-another-message-type) | `TestSessionSend` |

[ReadArchive](docs/media/archives.md#read-messages-and-attachments) parses
downloaded ZIP files locally. `TestMenuArchive` covers parsing and download.

## Callbacks

Each callback uses a dedicated URL. [Common verification and reply encoding](docs/callbacks/protocol.md)
are covered by `TestCallbackCodec`. These inbound requests are separate from the outbound tables.

| Example | HTTP handler | Manual parser | Test |
| --- | --- | --- | --- |
| [Application messages and SMS](docs/callbacks/messages.md) | `callback.NewAppMessageHandler` | `callback.ParseAppMessage` | `TestAppMessageHandler` |
| [Session audits](docs/callbacks/sessions.md) | `callback.NewSessionHandler` | `callback.ParseSession` | `TestSessionEvents` |
| [Login verification](docs/auth/third-party.md#handle-login-requests) | `callback.NewAuthHandler` | `callback.ParseAuth` | `TestBusinessCallback` |
| [Directory job notifications](docs/contacts/organization.md#receive-completion-notifications) | `callback.NewJobHandler` | `callback.ParseJob` | `TestBusinessCallback` |
