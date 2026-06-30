package persistence

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	pb "github.com/sahbadal/multiplayer-backend-platform/pb/persistence"
)

type SQSPublisher struct {
	client   *sqs.Client
	queueURL string
}

func NewSQSPublisher(client *sqs.Client, queueURL string) *SQSPublisher {
	return &SQSPublisher{
		client:   client,
		queueURL: queueURL,
	}
}

func (p *SQSPublisher) PublishMatchResult(ctx context.Context, req *pb.MatchResultRequest) error {
	if p.queueURL == "" {
		return fmt.Errorf("sqs queue url is empty")
	}

	body, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("marshal match result: %w", err)
	}

	out, err := p.client.SendMessage(ctx, &sqs.SendMessageInput{
		QueueUrl:               aws.String(p.queueURL),
		MessageBody:            aws.String(string(body)),
		MessageGroupId:         aws.String(req.MatchId),
		MessageDeduplicationId: aws.String(req.MatchId),
	})
	if err != nil {
		return fmt.Errorf("send sqs message: %w", err)
	}

	slog.InfoContext(ctx, "match result queued to sqs",
		"matchID", req.MatchId,
		"messageID", aws.ToString(out.MessageId),
	)

	return nil
}
