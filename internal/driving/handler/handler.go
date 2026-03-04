package handler

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/JoseLuis21/sii-cert-step3/internal/container"
	"github.com/JoseLuis21/sii-cert-step3/internal/driving/controllers"
)

type Handler struct {
	container *container.Container
}

type messageAction int

const (
	actionAck messageAction = iota
	actionNackRetry
	actionAckAndDLQ
)

func NewHandler(container *container.Container) *Handler {
	return &Handler{container: container}
}

func (h *Handler) Run(ctx context.Context) error {
	queueName := h.container.Config.RabbitMQQueue
	if queueName == "" {
		return fmt.Errorf("rabbitmq queue name is required")
	}
	documentController := controllers.NewDocumentController(h.container)

	if _, err := h.container.RabbitMQ.DeclareQueue(queueName, true, false); err != nil {
		return err
	}
	if err := h.container.RabbitMQ.SetQoS(1); err != nil {
		return err
	}

	messages, err := h.container.RabbitMQ.Consume(queueName, "certificacion-consumer", false)
	if err != nil {
		return err
	}

	slog.Info("listening to queue", "queue", queueName)

	for {
		select {
		case <-ctx.Done():
			slog.Info("stop listening to queue", "queue", queueName)
			return ctx.Err()
		case msg, ok := <-messages:
			if !ok {
				return fmt.Errorf("rabbitmq consumer channel closed for queue %s", queueName)
			}
			if len(msg.Body) == 0 {
				slog.Warn("received empty message body", "queue", queueName)
				_ = msg.Ack(false)
				continue
			}

			certificationID, err := documentController.Process(ctx, msg.Body)
			if err != nil {
				slog.Error("process message", "queue", queueName, "err", err)
				if ackErr := msg.Ack(false); ackErr != nil {
					return fmt.Errorf("ack failed message: %w", ackErr)
				}
				continue
			}

			if err := msg.Ack(false); err != nil {
				return fmt.Errorf("ack message: %w", err)
			}

			slog.Info("message processed", "queue", queueName, "certificationId", certificationID)

		}
	}
}
