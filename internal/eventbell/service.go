package eventbell

import (
	"context"
	"fmt"
	"log"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/aws/aws-sdk-go-v2/service/ses"
	sestypes "github.com/aws/aws-sdk-go-v2/service/ses/types"
)

type DynamoDBAPI interface {
	Scan(ctx context.Context, params *dynamodb.ScanInput, optFns ...func(*dynamodb.Options)) (*dynamodb.ScanOutput, error)
	UpdateItem(ctx context.Context, params *dynamodb.UpdateItemInput, optFns ...func(*dynamodb.Options)) (*dynamodb.UpdateItemOutput, error)
}

type SESAPI interface {
	SendEmail(ctx context.Context, params *ses.SendEmailInput, optFns ...func(*ses.Options)) (*ses.SendEmailOutput, error)
}

type Service struct {
	cfg Config
	db  DynamoDBAPI
	ses SESAPI
	now func() time.Time
}

type RunResult struct {
	Scanned      int `json:"scanned"`
	AgeUpdates   int `json:"ageUpdates"`
	Upcoming     int `json:"upcoming"`
	EmailsSentTo int `json:"emailsSentTo"`
}

type familyEvent struct {
	Name     string `dynamodbav:"name"`
	Relation string `dynamodbav:"relation"`
	Age      string `dynamodbav:"Age"`
	DOB      string `dynamodbav:"DOB"`
	Event    string `dynamodbav:"Event"`
	Key      map[string]types.AttributeValue
}

type upcomingEvent struct {
	familyEvent
	Date      time.Time
	Age       int
	DaysUntil int
}

func NewService(loadConfig func() (Config, error), db DynamoDBAPI, emailer SESAPI) (*Service, error) {
	cfg, err := loadConfig()
	if err != nil {
		return nil, err
	}

	return &Service{
		cfg: cfg,
		db:  db,
		ses: emailer,
		now: func() time.Time { return time.Now().In(cfg.Timezone) },
	}, nil
}

func (s *Service) Handle(ctx context.Context) (RunResult, error) {
	today := dateOnly(s.now().In(s.cfg.Timezone))

	events, err := s.scanEvents(ctx)
	if err != nil {
		return RunResult{}, err
	}

	result := RunResult{Scanned: len(events)}
	upcoming := make([]upcomingEvent, 0)

	for _, event := range events {
		if strings.TrimSpace(event.DOB) == "" {
			log.Printf("skip %q: DOB is empty", event.Name)
			continue
		}

		eventDate, err := time.ParseInLocation(eventDateLayout, event.DOB, s.cfg.Timezone)
		if err != nil {
			log.Printf("skip %q: invalid DOB %q: %v", event.Name, event.DOB, err)
			continue
		}

		currentAge := yearsElapsedSince(eventDate, today)
		if strings.TrimSpace(event.Age) != strconv.Itoa(currentAge) {
			if err := s.updateAge(ctx, event, currentAge); err != nil {
				return result, err
			}
			result.AgeUpdates++
		}

		daysUntil := daysUntilNextOccurrence(eventDate, today)
		if s.shouldNotify(daysUntil) {
			upcoming = append(upcoming, upcomingEvent{
				familyEvent: event,
				Date:        eventDate,
				Age:         currentAge,
				DaysUntil:   daysUntil,
			})
		}
	}

	sort.Slice(upcoming, func(i, j int) bool {
		if upcoming[i].DaysUntil == upcoming[j].DaysUntil {
			return upcoming[i].Name < upcoming[j].Name
		}
		return upcoming[i].DaysUntil < upcoming[j].DaysUntil
	})

	result.Upcoming = len(upcoming)
	if len(upcoming) == 0 {
		log.Printf("no events matching reminder days %s", formatReminderDays(s.cfg.NotifyDaysBefore))
		return result, nil
	}

	if err := s.sendEmail(ctx, upcoming, today); err != nil {
		return result, err
	}
	result.EmailsSentTo = len(s.cfg.EmailTo)

	return result, nil
}

func (s *Service) shouldNotify(daysUntil int) bool {
	for _, day := range s.cfg.NotifyDaysBefore {
		if daysUntil == day {
			return true
		}
	}
	return false
}

func (s *Service) scanEvents(ctx context.Context) ([]familyEvent, error) {
	var events []familyEvent
	var lastKey map[string]types.AttributeValue

	for {
		out, err := s.db.Scan(ctx, &dynamodb.ScanInput{
			TableName:         aws.String(s.cfg.TableName),
			ExclusiveStartKey: lastKey,
		})
		if err != nil {
			return nil, fmt.Errorf("scan %s: %w", s.cfg.TableName, err)
		}

		for _, item := range out.Items {
			var event familyEvent
			if err := attributevalue.UnmarshalMap(item, &event); err != nil {
				return nil, fmt.Errorf("unmarshal dynamodb item: %w", err)
			}

			key, err := s.itemKey(item)
			if err != nil {
				return nil, err
			}
			event.Key = key
			events = append(events, event)
		}

		if len(out.LastEvaluatedKey) == 0 {
			break
		}
		lastKey = out.LastEvaluatedKey
	}

	return events, nil
}

func (s *Service) itemKey(item map[string]types.AttributeValue) (map[string]types.AttributeValue, error) {
	key := map[string]types.AttributeValue{}

	pk, ok := item[s.cfg.KeyName]
	if !ok {
		return nil, fmt.Errorf("item missing configured key attribute %q", s.cfg.KeyName)
	}
	key[s.cfg.KeyName] = pk

	if s.cfg.SortKeyName != "" {
		sk, ok := item[s.cfg.SortKeyName]
		if !ok {
			return nil, fmt.Errorf("item missing configured sort key attribute %q", s.cfg.SortKeyName)
		}
		key[s.cfg.SortKeyName] = sk
	}

	return key, nil
}

func (s *Service) updateAge(ctx context.Context, event familyEvent, age int) error {
	_, err := s.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(s.cfg.TableName),
		Key:       event.Key,
		ExpressionAttributeNames: map[string]string{
			"#age": "Age",
		},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":age": &types.AttributeValueMemberS{Value: strconv.Itoa(age)},
		},
		UpdateExpression: aws.String("SET #age = :age"),
	})
	if err != nil {
		return fmt.Errorf("update age for %q: %w", event.Name, err)
	}

	log.Printf("updated age for %q to %d", event.Name, age)
	return nil
}

func (s *Service) sendEmail(ctx context.Context, upcoming []upcomingEvent, today time.Time) error {
	subject := buildEmailSubject(upcoming)
	body := buildEmailBody(upcoming, today)

	_, err := s.ses.SendEmail(ctx, &ses.SendEmailInput{
		Source: aws.String(s.cfg.EmailFrom),
		Destination: &sestypes.Destination{
			ToAddresses: s.cfg.EmailTo,
		},
		Message: &sestypes.Message{
			Subject: &sestypes.Content{
				Charset: aws.String("UTF-8"),
				Data:    aws.String(subject),
			},
			Body: &sestypes.Body{
				Text: &sestypes.Content{
					Charset: aws.String("UTF-8"),
					Data:    aws.String(body),
				},
			},
		},
	})
	if err != nil {
		return fmt.Errorf("send email: %w", err)
	}

	log.Printf("sent notification for %d event(s) to %d recipient(s)", len(upcoming), len(s.cfg.EmailTo))
	return nil
}

func formatReminderDays(days []int) string {
	parts := make([]string, 0, len(days))
	for _, day := range days {
		parts = append(parts, strconv.Itoa(day))
	}
	return strings.Join(parts, ",")
}

func buildEmailSubject(upcoming []upcomingEvent) string {
	if len(upcoming) == 1 {
		event := upcoming[0]
		return fmt.Sprintf("EventBell: %s %s %s", possessive(event.Name), event.Event, reminderPhrase(event.DaysUntil))
	}
	return fmt.Sprintf("EventBell: %d event reminder(s)", len(upcoming))
}

func buildEmailBody(upcoming []upcomingEvent, today time.Time) string {
	var b strings.Builder
	b.WriteString("Hi,\n\n")
	b.WriteString("Here are your upcoming family events:\n\n")

	for _, event := range upcoming {
		nextDate := anniversaryDate(event.Date, today.Year())
		if nextDate.Before(today) {
			nextDate = anniversaryDate(event.Date, today.Year()+1)
		}

		fmt.Fprintf(&b, "- %s %s on %s %s\n", possessive(event.Name), event.Event, formatEventDate(nextDate), reminderPhrase(event.DaysUntil))
		fmt.Fprintf(&b, "- %s\n", event.DOB)
		fmt.Fprintf(&b, "- %s\n\n", ageSummary(event))
	}

	b.WriteString("Best Regards,\n")
	b.WriteString("EventBell\n")
	return b.String()
}

func possessive(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "Someone's"
	}
	if strings.HasSuffix(strings.ToLower(name), "s") {
		return name + "'"
	}
	return name + "'s"
}

func formatEventDate(value time.Time) string {
	return fmt.Sprintf("%s, %s %s", value.Weekday(), value.Month(), ordinalDay(value.Day()))
}

func ordinalDay(day int) string {
	if day%100 >= 11 && day%100 <= 13 {
		return fmt.Sprintf("%dth", day)
	}

	switch day % 10 {
	case 1:
		return fmt.Sprintf("%dst", day)
	case 2:
		return fmt.Sprintf("%dnd", day)
	case 3:
		return fmt.Sprintf("%drd", day)
	default:
		return fmt.Sprintf("%dth", day)
	}
}

func reminderPhrase(daysUntil int) string {
	switch daysUntil {
	case 0:
		return "today"
	case 1:
		return "tomorrow"
	default:
		return fmt.Sprintf("in %d days", daysUntil)
	}
}

func ageSummary(event upcomingEvent) string {
	label := "Age"
	if !isBirthday(event.Event) {
		label = "Years"
	}

	if event.DaysUntil == 0 {
		return fmt.Sprintf("%s: %d today", label, event.Age)
	}

	return fmt.Sprintf("%s: %d now, turning %d %s", label, event.Age, event.Age+1, reminderPhrase(event.DaysUntil))
}

func isBirthday(eventType string) bool {
	return strings.Contains(strings.ToLower(eventType), "birth")
}
