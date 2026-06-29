package eventbell

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/aws/aws-sdk-go-v2/service/ses"
)

type fakeDynamoDB struct {
	items       []map[string]types.AttributeValue
	updatedAges []string
}

func (f *fakeDynamoDB) Scan(ctx context.Context, params *dynamodb.ScanInput, optFns ...func(*dynamodb.Options)) (*dynamodb.ScanOutput, error) {
	return &dynamodb.ScanOutput{Items: f.items}, nil
}

func (f *fakeDynamoDB) UpdateItem(ctx context.Context, params *dynamodb.UpdateItemInput, optFns ...func(*dynamodb.Options)) (*dynamodb.UpdateItemOutput, error) {
	age := params.ExpressionAttributeValues[":age"].(*types.AttributeValueMemberS).Value
	f.updatedAges = append(f.updatedAges, age)
	return &dynamodb.UpdateItemOutput{}, nil
}

type fakeSES struct {
	to      []string
	subject string
	body    string
}

func (f *fakeSES) SendEmail(ctx context.Context, params *ses.SendEmailInput, optFns ...func(*ses.Options)) (*ses.SendEmailOutput, error) {
	f.to = params.Destination.ToAddresses
	f.subject = aws.ToString(params.Message.Subject.Data)
	f.body = aws.ToString(params.Message.Body.Text.Data)
	return &ses.SendEmailOutput{}, nil
}

func TestHandleUpdatesAgeAndSendsUpcomingEvents(t *testing.T) {
	db := &fakeDynamoDB{
		items: []map[string]types.AttributeValue{
			{
				"name":     &types.AttributeValueMemberS{Value: "Ravi Chandra"},
				"relation": &types.AttributeValueMemberS{Value: "Mine"},
				"Age":      &types.AttributeValueMemberS{Value: ""},
				"DOB":      &types.AttributeValueMemberS{Value: "1993-09-12"},
				"Event":    &types.AttributeValueMemberS{Value: "Birth Day"},
			},
			{
				"name":     &types.AttributeValueMemberS{Value: "Unknown Date"},
				"relation": &types.AttributeValueMemberS{Value: "Family"},
				"Age":      &types.AttributeValueMemberS{Value: ""},
				"DOB":      &types.AttributeValueMemberS{Value: ""},
				"Event":    &types.AttributeValueMemberS{Value: "Birth Day"},
			},
		},
	}
	emailer := &fakeSES{}

	service, err := NewService(func() (Config, error) {
		return Config{
			TableName:        "eventbell-family-key-dates",
			KeyName:          "name",
			EmailFrom:        "from@example.com",
			EmailTo:          []string{"one@example.com", "two@example.com"},
			NotifyDaysBefore: []int{7, 2, 1, 0},
			Timezone:         time.UTC,
		}, nil
	}, db, emailer)
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	service.now = func() time.Time {
		return time.Date(2026, time.September, 10, 8, 0, 0, 0, time.UTC)
	}

	result, err := service.Handle(context.Background())
	if err != nil {
		t.Fatalf("Handle() error = %v", err)
	}

	if result.Scanned != 2 || result.AgeUpdates != 1 || result.Upcoming != 1 || result.EmailsSentTo != 2 {
		t.Fatalf("Handle() result = %+v", result)
	}
	if len(db.updatedAges) != 1 || db.updatedAges[0] != "32" {
		t.Fatalf("updated ages = %#v, want [32]", db.updatedAges)
	}
	if len(emailer.to) != 2 {
		t.Fatalf("email recipients = %#v, want 2 recipients", emailer.to)
	}
	if emailer.subject != "EventBell: Ravi Chandra's Birth Day in 2 days" {
		t.Fatalf("email subject = %q", emailer.subject)
	}
	for _, want := range []string{
		"- Ravi Chandra's Birth Day on Saturday, September 12th in 2 days",
		"- 1993-09-12",
		"- Age: 32 now, turning 33 in 2 days",
		"Best Regards,\nEventBell",
	} {
		if !strings.Contains(emailer.body, want) {
			t.Fatalf("email body did not contain %q: %s", want, emailer.body)
		}
	}
}

func TestHandleDoesNotSendForNonReminderDay(t *testing.T) {
	db := &fakeDynamoDB{
		items: []map[string]types.AttributeValue{
			{
				"name":     &types.AttributeValueMemberS{Value: "Ravi Chandra"},
				"relation": &types.AttributeValueMemberS{Value: "Mine"},
				"Age":      &types.AttributeValueMemberS{Value: "32"},
				"DOB":      &types.AttributeValueMemberS{Value: "1993-09-12"},
				"Event":    &types.AttributeValueMemberS{Value: "Birth Day"},
			},
		},
	}
	emailer := &fakeSES{}

	service, err := NewService(func() (Config, error) {
		return Config{
			TableName:        "eventbell-family-key-dates",
			KeyName:          "name",
			EmailFrom:        "from@example.com",
			EmailTo:          []string{"one@example.com"},
			NotifyDaysBefore: []int{7, 2, 1, 0},
			Timezone:         time.UTC,
		}, nil
	}, db, emailer)
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	service.now = func() time.Time {
		return time.Date(2026, time.September, 6, 8, 0, 0, 0, time.UTC)
	}

	result, err := service.Handle(context.Background())
	if err != nil {
		t.Fatalf("Handle() error = %v", err)
	}

	if result.Upcoming != 0 || result.EmailsSentTo != 0 {
		t.Fatalf("Handle() result = %+v, want no email on non-reminder day", result)
	}
	if emailer.body != "" {
		t.Fatalf("email body = %q, want empty", emailer.body)
	}
}
