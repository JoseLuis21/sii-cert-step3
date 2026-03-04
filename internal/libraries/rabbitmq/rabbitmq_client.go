package rabbitmq

import (
	"context"
	"fmt"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

type RabbitMQClient struct {
	Connection *amqp.Connection
	Channel    *amqp.Channel
	URI        string
}

type RabbitMQClientParams struct {
	URI               string
	ReconnectDelay    time.Duration
	MaxReconnectTries int
}

func NewRabbitMQClient(ctx context.Context, p *RabbitMQClientParams) (*RabbitMQClient, error) {
	if p.URI == "" {
		return nil, fmt.Errorf("URI is required")
	}
	if p.ReconnectDelay == 0 {
		p.ReconnectDelay = 5 * time.Second
	}
	if p.MaxReconnectTries == 0 {
		p.MaxReconnectTries = 5
	}

	client := &RabbitMQClient{URI: p.URI}

	var lastErr error
	for i := 0; i < p.MaxReconnectTries; i++ {
		if err := client.connect(); err == nil {
			return client, nil
		} else {
			lastErr = err
		}

		if i == p.MaxReconnectTries-1 {
			break
		}

		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("rabbitmq connect canceled: %w", ctx.Err())
		case <-time.After(p.ReconnectDelay):
		}
	}

	return nil, fmt.Errorf("failed to connect to RabbitMQ after %d attempts: %w", p.MaxReconnectTries, lastErr)
}

func (r *RabbitMQClient) connect() error {
	conn, err := amqp.Dial(r.URI)
	if err != nil {
		return fmt.Errorf("connect to RabbitMQ: %w", err)
	}

	ch, err := conn.Channel()
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("open RabbitMQ channel: %w", err)
	}

	r.Connection = conn
	r.Channel = ch
	return nil
}

func (r *RabbitMQClient) Close() error {
	if r.Channel != nil {
		if err := r.Channel.Close(); err != nil {
			return fmt.Errorf("close channel: %w", err)
		}
	}
	if r.Connection != nil {
		if err := r.Connection.Close(); err != nil {
			return fmt.Errorf("close connection: %w", err)
		}
	}
	return nil
}

func (r *RabbitMQClient) DeclareQueue(name string, durable, autoDelete bool) (amqp.Queue, error) {
	queue, err := r.Channel.QueueDeclare(name, durable, autoDelete, false, false, nil)
	if err != nil {
		return amqp.Queue{}, fmt.Errorf("declare queue: %w", err)
	}
	return queue, nil
}

func (r *RabbitMQClient) DeclareExchange(name, kind string, durable, autoDelete bool) error {
	if err := r.Channel.ExchangeDeclare(name, kind, durable, autoDelete, false, false, nil); err != nil {
		return fmt.Errorf("declare exchange: %w", err)
	}
	return nil
}

func (r *RabbitMQClient) BindQueue(queueName, routingKey, exchangeName string) error {
	if err := r.Channel.QueueBind(queueName, routingKey, exchangeName, false, nil); err != nil {
		return fmt.Errorf("bind queue: %w", err)
	}
	return nil
}

func (r *RabbitMQClient) Publish(ctx context.Context, exchange, routingKey string, body []byte, contentType string) error {
	if contentType == "" {
		contentType = "application/json"
	}
	if err := r.Channel.PublishWithContext(ctx, exchange, routingKey, false, false, amqp.Publishing{
		ContentType:  contentType,
		Body:         body,
		DeliveryMode: amqp.Persistent,
		Timestamp:    time.Now(),
	}); err != nil {
		return fmt.Errorf("publish message: %w", err)
	}
	return nil
}

func (r *RabbitMQClient) PublishWithDelay(ctx context.Context, queueName string, body []byte, delayMs int64, contentType string) error {
	if contentType == "" {
		contentType = "application/json"
	}
	delayQueueName := queueName + "_delay"
	if _, err := r.Channel.QueueDeclare(delayQueueName, true, false, false, false, amqp.Table{
		"x-message-ttl":             delayMs,
		"x-dead-letter-exchange":    "",
		"x-dead-letter-routing-key": queueName,
	}); err != nil {
		return fmt.Errorf("declare delay queue: %w", err)
	}
	if _, err := r.Channel.QueueDeclare(queueName, true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare destination queue: %w", err)
	}
	if err := r.Channel.PublishWithContext(ctx, "", delayQueueName, false, false, amqp.Publishing{
		ContentType:  contentType,
		Body:         body,
		DeliveryMode: amqp.Persistent,
		Timestamp:    time.Now(),
	}); err != nil {
		return fmt.Errorf("publish message to delay queue: %w", err)
	}
	return nil
}

func (r *RabbitMQClient) Consume(queueName, consumerName string, autoAck bool) (<-chan amqp.Delivery, error) {
	msgs, err := r.Channel.Consume(queueName, consumerName, autoAck, false, false, false, nil)
	if err != nil {
		return nil, fmt.Errorf("register consumer: %w", err)
	}
	return msgs, nil
}

func (r *RabbitMQClient) SetQoS(prefetchCount int) error {
	if err := r.Channel.Qos(prefetchCount, 0, false); err != nil {
		return fmt.Errorf("set qos: %w", err)
	}
	return nil
}
