package handler

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/JoseLuis21/sii-cert-step3/internal/container"
	"github.com/JoseLuis21/sii-cert-step3/internal/driving/controllers"
)

type Stage3Handler struct {
	container *container.Container
}

func NewStage3Handler(container *container.Container) *Stage3Handler {
	return &Stage3Handler{container: container}
}

func (h *Stage3Handler) Run(ctx context.Context) error {
	queueName := h.container.Config.Stage3Queue
	if queueName == "" {
		return fmt.Errorf("stage3 rabbitmq queue name is required")
	}

	stage3Controller := controllers.NewStage3Controller(h.container)

	if _, err := h.container.RabbitMQ.DeclareQueue(queueName, true, false); err != nil {
		return err
	}
	if err := h.container.RabbitMQ.SetQoS(1); err != nil {
		return err
	}

	messages, err := h.container.RabbitMQ.Consume(queueName, "certificacion-stage3-consumer", false)
	if err != nil {
		return err
	}

	slog.Info("listening to stage3 queue", "queue", queueName)

	for {
		select {
		case <-ctx.Done():
			slog.Info("stop listening to stage3 queue", "queue", queueName)
			return ctx.Err()
		case msg, ok := <-messages:
			if !ok {
				return fmt.Errorf("rabbitmq consumer channel closed for queue %s", queueName)
			}
			if len(msg.Body) == 0 {
				slog.Warn("received empty stage3 message body", "queue", queueName)
				_ = msg.Ack(false)
				continue
			}

			certificationID, err := stage3Controller.Process(ctx, msg.Body)
			if err != nil {
				slog.Error("process stage3 message", "queue", queueName, "err", err)
				if ackErr := msg.Ack(false); ackErr != nil {
					return fmt.Errorf("ack failed stage3 message: %w", ackErr)
				}
				continue
			}

			if err := msg.Ack(false); err != nil {
				return fmt.Errorf("ack stage3 message: %w", err)
			}

			slog.Info("stage3 message processed", "queue", queueName, "certificationId", certificationID)
		}
	}
}
