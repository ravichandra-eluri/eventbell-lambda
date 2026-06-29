# eventbell-lambda

Go AWS Lambda that scans the `eventbell-family-key-dates` DynamoDB table, updates the `Age` attribute from `DOB`, and emails upcoming family events through Amazon SES.

## Environment variables

| Name | Required | Example | Notes |
| --- | --- | --- | --- |
| `TABLE_NAME` | yes | `eventbell-family-key-dates` | DynamoDB table name. |
| `EMAIL_FROM` | yes | `chandra.sk59@gmail.com` | SES verified sender identity. |
| `EMAIL_TO` | yes | `chandra.sk59@gmail.com,other@example.com` | Comma, semicolon, space, or newline separated recipients. |
| `NOTIFY_DAYS_BEFORE` | no | `7,2,1,0` | Sends only when an event is exactly this many days away. Recommended for a daily schedule. |
| `NOTIFY_DAYS_AHEAD` | no | `7` | Backward-compatible fallback if `NOTIFY_DAYS_BEFORE` is not set. Sends for every day in the look-ahead window. |
| `TIMEZONE` | no | `America/New_York` | Used for birthday/anniversary calculations. |
| `TABLE_KEY_NAME` | no | `name` | Partition key attribute. Default is `name`. |
| `TABLE_SORT_KEY_NAME` | no | `createdAt` | Only set this if your table has a sort key. |

## DynamoDB item shape

The Lambda expects these attributes:

```json
{
  "name": { "S": "Ravi Chandra" },
  "relation": { "S": "Mine" },
  "Age": { "S": "" },
  "DOB": { "S": "1993-09-12" },
  "Event": { "S": "Birth Day" }
}
```

Empty `DOB` values are skipped. `Age` is stored as a string because the current table uses string attributes in the AWS console.

## Recommended schedule

Run the Lambda daily from EventBridge Scheduler:

```text
rate(1 day)
```

Use:

```text
NOTIFY_DAYS_BEFORE=7,2,1,0
```

That sends reminders exactly 7 days before, 2 days before, 1 day before, and on the event day.

## Build

```sh
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o bootstrap ./cmd/lambda
zip eventbell-lambda.zip bootstrap
```

Or:

```sh
make package
```

Use Lambda runtime `provided.al2023` for the `bootstrap` binary, or adjust the build/deploy command to your preferred Go Lambda runtime.

## IAM permissions

The Lambda role needs:

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Effect": "Allow",
      "Action": ["dynamodb:Scan", "dynamodb:UpdateItem"],
      "Resource": "arn:aws:dynamodb:REGION:ACCOUNT_ID:table/eventbell-family-key-dates"
    },
    {
      "Effect": "Allow",
      "Action": "ses:SendEmail",
      "Resource": "*"
    }
  ]
}
```

In SES sandbox mode, both sender and recipient emails must be verified.
