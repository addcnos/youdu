# Replace the directory and track the job

[All guides](../README.md) · [Callback setup](../callbacks/README.md) · [Youdu API](https://youdu.cn/doc#41-150)

> [!WARNING]
> A full replacement can remove users and departments missing from the snapshot.
> Back up the directory and check for filtered or incomplete pages in the source data.
> For individual changes, use [users](users.md) or [departments](departments.md).

## Prepare the snapshot

- Supply at least one user. Account IDs and nonempty mobile numbers must be
  unique. Each user needs 1–20 department IDs. Positions must refer to those departments.
- If supplied, departments must form a complete tree. Refer to the root with
  `ParentID: 0` and omit the root itself. Use unique aliases and distinct
  explicit sibling `SortID` values, including zero.
- A nil department list omits the field. The SDK rejects an explicit empty
  list. With the field omitted, it cannot verify department references.
  Confirm how your server handles existing departments before proceeding.
- Omit `AuthType` to leave it unspecified or pass `new(youdu.AuthLocal)`
  to explicitly select local authentication. Never log a snapshot or signing token.

## Submit the job

Use your verified `[]youdu.DepartmentSnapshot` and `[]youdu.UserSnapshot`.
To receive completion notifications, register the [handler below](#receive-completion-notifications)
first and set the request's `Callback` field to
`&youdu.OrganizationCallback{URL: callbackURL, Token: signingToken}`.

```go
jobID, err := client.Organization.ReplaceAll(ctx, youdu.ReplaceAllRequest{
	Departments: departments,
	Users:       users,
})
if err != nil {
	return err
}
fmt.Println(jobID)
```

A job ID confirms submission. Save it to track the outcome. The SDK neither
polls nor retries this write. After a lost response, check the directory
and any running job before deciding whether to resubmit.

## Check job status

```go
job, err := client.Organization.Job(ctx, jobID)
if err != nil {
	return err
}
switch job.Status {
case youdu.JobRunning:
	fmt.Println("Still running")
case youdu.JobAlreadyExists:
	fmt.Println("A synchronization job already exists")
case youdu.JobSucceeded:
	fmt.Println("Directory replaced")
case youdu.JobFailed:
	fmt.Println("Replacement failed")
}
```

A nil error means the query succeeded. Only `job.Succeeded()` (status 3)
confirms replacement. Review `job.Description` for personal data before logging it.

## Receive completion notifications

Create a [codec](../callbacks/README.md#create-a-codec) using the signing token
configured on the job. Mount the handler at the URL provided in the request.
It accepts `org_replace_all` events from `sysOrgAssistant`.

```go
func jobEndpoint(
	codec *callback.Codec,
	record func(context.Context, *callback.JobEvent) error,
) http.Handler {
	return callback.NewJobHandler(codec, func(ctx context.Context, event *callback.JobEvent) (callback.Reply, error) {
		if err := record(ctx, event); err != nil {
			return callback.Reply{}, err
		}
		return event.Ack(), nil
	})
}
```

In `record`, use `JobID` to find the job and `PackageID` to deduplicate
redeliveries. The notification's `Succeeded()` checks its business code
for zero. Store the outcome even if the job failed, then acknowledge receipt.

Select **one** reply format for your [server version](../reference/compatibility.md#callbacks).
`event.Ack()` sends the plain package ID. If the server expects a JSON
success envelope, return `callback.Success(), nil` instead. An acknowledgment
only confirms receipt of the notification. If recording fails, see the
[callback HTTP statuses](../callbacks/README.md#troubleshoot-http-responses).
