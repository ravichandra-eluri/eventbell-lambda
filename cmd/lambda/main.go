package main

import (
	"context"
	"log"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/ses"
	"github.com/ravichandra-eluri/eventbell-lambda/internal/eventbell"
)

func main() {
	ctx := context.Background()

	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		log.Fatalf("load aws config: %v", err)
	}

	app, err := eventbell.NewService(
		eventbell.LoadConfigFromEnv,
		dynamodb.NewFromConfig(cfg),
		ses.NewFromConfig(cfg),
	)
	if err != nil {
		log.Fatalf("load eventbell config: %v", err)
	}

	lambda.Start(app.Handle)
}
